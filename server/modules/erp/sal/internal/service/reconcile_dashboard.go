package service

import (
	"context"
	"fmt"
	"time"

	billapi "base-admin/modules/erp/bill/api"
	"base-admin/modules/erp/sal/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const maxSalReconcileSamples = 50

// ReconcileChecks 执行销售模块不变式检查：I4（上游行关系反写一致）与 I8（出库/退货单据与库存流水一致）。
func (s *Service) ReconcileChecks(ctx context.Context) ([]billapi.ReconcileCheckResult, error) {
	return []billapi.ReconcileCheckResult{
		s.checkI4SalLinks(ctx),
		s.checkI8SalDocs(ctx),
	}, nil
}

func (s *Service) checkI4SalLinks(ctx context.Context) billapi.ReconcileCheckResult {
	res := billapi.ReconcileCheckResult{
		Code:   "I4_SAL",
		Name:   "销售单据上下游关系与反写一致（SQ/SO linked & executed）",
		Module: "sal",
		Status: "passed",
	}
	if s.bill == nil {
		return res
	}
	db := pgdb.DB(ctx)

	type lineRow struct {
		ID          uuid.UUID       `gorm:"column:id"`
		LinkedQty   decimal.Decimal `gorm:"column:linked_qty"`
		ExecutedQty decimal.Decimal `gorm:"column:executed_qty"`
	}
	sources := []struct {
		bt    string
		table string
	}{
		{billtype.SalQuotation, "sal_quotation_item"},
		{billtype.SalOrder, "sal_order_item"},
	}

	for _, src := range sources {
		aggMap, err := s.bill.AggregateSourceLinks(ctx, src.bt)
		if err != nil {
			res.Status = "failed"
			res.DiffCount++
			res.Error = err.Error()
			return res
		}
		var lines []lineRow
		if err := db.Table(src.table).Select("id, linked_qty, executed_qty").Scan(&lines).Error; err != nil {
			res.Status = "failed"
			res.DiffCount++
			res.Error = err.Error()
			return res
		}
		for _, ln := range lines {
			agg := aggMap[ln.ID]
			if !ln.LinkedQty.Equal(agg.LinkedQty) || !ln.ExecutedQty.Equal(agg.ExecutedQty) {
				res.DiffCount++
				if len(res.Samples) < maxSalReconcileSamples {
					res.Samples = append(res.Samples, billapi.ReconcileDiff{
						Key:      fmt.Sprintf("%s:%s", src.bt, ln.ID.String()),
						Summary:  "销售上游行 linked_qty / executed_qty 与 bill_link 聚合不一致",
						Expected: fmt.Sprintf("linked=%s, executed=%s", agg.LinkedQty.String(), agg.ExecutedQty.String()),
						Actual:   fmt.Sprintf("linked=%s, executed=%s", ln.LinkedQty.String(), ln.ExecutedQty.String()),
					})
				}
			}
		}
	}
	if res.DiffCount > 0 {
		res.Status = "failed"
	}
	return res
}

func (s *Service) checkI8SalDocs(ctx context.Context) billapi.ReconcileCheckResult {
	res := billapi.ReconcileCheckResult{
		Code:   "I8_SAL",
		Name:   "销售出库/退货单据与库存流水一致",
		Module: "sal",
		Status: "passed",
	}
	if s.inv == nil {
		return res
	}
	db := pgdb.DB(ctx)
	type docRow struct {
		ID        uuid.UUID `gorm:"column:id"`
		BillNo    string    `gorm:"column:bill_no"`
		DocStatus string    `gorm:"column:doc_status"`
	}
	tables := []struct {
		bt    string
		table string
	}{
		{billtype.SalOutbound, "sal_outbound"},
		{billtype.SalReturn, "sal_return"},
	}
	for _, t := range tables {
		activeMap, err := s.inv.ActiveLedgerBillIDs(ctx, t.bt)
		if err != nil {
			res.Status = "failed"
			res.DiffCount++
			res.Error = err.Error()
			return res
		}
		var rows []docRow
		if err := db.Table(t.table).Select("id, bill_no, doc_status").Where("deleted_at IS NULL").Scan(&rows).Error; err != nil {
			res.Status = "failed"
			res.DiffCount++
			res.Error = err.Error()
			return res
		}
		for _, r := range rows {
			has := activeMap[r.ID]
			if r.DocStatus == docstate.Approved && !has {
				res.DiffCount++
				if len(res.Samples) < maxSalReconcileSamples {
					res.Samples = append(res.Samples, billapi.ReconcileDiff{
						Key:      fmt.Sprintf("%s:%s", t.bt, r.BillNo),
						Summary:  "已审核销售库存单据缺少有效库存流水",
						Expected: "存在未冲销流水",
						Actual:   "无有效流水",
					})
				}
			} else if (r.DocStatus == docstate.Draft || r.DocStatus == docstate.Rejected || r.DocStatus == docstate.Voided) && has {
				res.DiffCount++
				if len(res.Samples) < maxSalReconcileSamples {
					res.Samples = append(res.Samples, billapi.ReconcileDiff{
						Key:      fmt.Sprintf("%s:%s", t.bt, r.BillNo),
						Summary:  fmt.Sprintf("%s 状态销售单据存在未冲销库存流水", r.DocStatus),
						Expected: "无有效流水",
						Actual:   "存在未冲销流水",
					})
				}
			}
		}
	}
	if res.DiffCount > 0 {
		res.Status = "failed"
	}
	return res
}

// DashboardMetrics 返回销售模块驾驶舱指标（本月销售额、毛利/毛利率、待出库 SO、待审数、AI 草稿数、近 6 月销售与毛利趋势）。
func (s *Service) DashboardMetrics(ctx context.Context) (map[string]any, error) {
	db := pgdb.DB(ctx)
	now := time.Now()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	sixMonthsAgo := monthStart.AddDate(0, -5, 0)

	canSeePrice := mask.HasFieldPerm(ctx, mask.PermSalPrice, mask.S2)
	canSeeMargin := mask.HasFieldPerm(ctx, mask.PermMargin, mask.S2)

	var monthStats struct {
		OrderCount int64           `gorm:"column:cnt"`
		Amount     decimal.Decimal `gorm:"column:amt"`
		EstRev     decimal.Decimal `gorm:"column:est_rev"`
		EstProfit  decimal.Decimal `gorm:"column:est_profit"`
	}
	_ = applyDataScope(ctx, db.Model(&model.SalOrder{}), "dept_id", "owner_id").
		Select("COUNT(*) AS cnt, COALESCE(SUM(base_amount_with_tax), 0) AS amt, COALESCE(SUM(base_amount), 0) AS est_rev, COALESCE(SUM(est_profit), 0) AS est_profit").
		Where("doc_status = ? AND bill_date >= ?", docstate.Approved, monthStart).
		Scan(&monthStats).Error

	marginRate := decimal.Zero
	if monthStats.EstRev.IsPositive() {
		marginRate = monthStats.EstProfit.Div(monthStats.EstRev).Mul(decimal.NewFromInt(100))
	}

	var openOutboundSOs int64
	_ = applyDataScope(ctx, db.Model(&model.SalOrder{}), "dept_id", "owner_id").
		Where("doc_status = ? AND closed = false AND exec_status <> ?", docstate.Approved, docstate.ExecDone).
		Count(&openOutboundSOs).Error

	var pendingCount int64
	for _, tbl := range []string{"sal_price_list", "sal_price_change", "sal_order_change", "sal_outbound", "sal_return"} {
		var c int64
		_ = db.Table(tbl).Where("doc_status = ? AND deleted_at IS NULL", docstate.Pending).Count(&c).Error
		pendingCount += c
	}
	for _, tbl := range []string{"sal_quotation", "sal_order"} {
		var c int64
		_ = applyDataScope(ctx, db.Table(tbl), "dept_id", "owner_id").
			Where("doc_status = ? AND deleted_at IS NULL", docstate.Pending).
			Count(&c).Error
		pendingCount += c
	}

	var aiDraftCount int64
	for _, tbl := range []string{"sal_quotation", "sal_order"} {
		var c int64
		_ = applyDataScope(ctx, db.Table(tbl), "dept_id", "owner_id").
			Where("source_channel = 'mcp' AND doc_status = ? AND deleted_at IS NULL", docstate.Draft).
			Count(&c).Error
		aiDraftCount += c
	}

	type monthPoint struct {
		Month  string          `gorm:"column:ym"`
		Amount decimal.Decimal `gorm:"column:amt"`
		Profit decimal.Decimal `gorm:"column:profit"`
	}
	var rawTrend []monthPoint
	_ = applyDataScope(ctx, db.Model(&model.SalOrder{}), "dept_id", "owner_id").
		Select("TO_CHAR(bill_date, 'YYYY-MM') AS ym, COALESCE(SUM(base_amount_with_tax), 0) AS amt, COALESCE(SUM(est_profit), 0) AS profit").
		Where("doc_status = ? AND bill_date >= ?", docstate.Approved, sixMonthsAgo).
		Group("TO_CHAR(bill_date, 'YYYY-MM')").
		Order("ym ASC").
		Scan(&rawTrend).Error

	trend := make([]map[string]any, 0, len(rawTrend))
	for _, pt := range rawTrend {
		item := map[string]any{"month": pt.Month}
		if canSeePrice {
			item["amount"] = pt.Amount.StringFixed(2)
		} else {
			item["amount"] = nil
		}
		if canSeeMargin {
			item["profit"] = pt.Profit.StringFixed(2)
		} else {
			item["profit"] = nil
		}
		trend = append(trend, item)
	}

	res := map[string]any{
		"monthOrderCount": monthStats.OrderCount,
		"openOutboundSos": openOutboundSOs,
		"pendingCount":    pendingCount,
		"aiDraftCount":    aiDraftCount,
		"priceMasked":     !canSeePrice,
		"marginMasked":    !canSeeMargin,
		"monthlyTrend":    trend,
	}
	if canSeePrice {
		res["monthAmount"] = monthStats.Amount.StringFixed(2)
	} else {
		res["monthAmount"] = nil
	}
	if canSeeMargin {
		res["monthProfit"] = monthStats.EstProfit.StringFixed(2)
		res["monthMarginRate"] = marginRate.StringFixed(2)
	} else {
		res["monthProfit"] = nil
		res["monthMarginRate"] = nil
	}
	return res, nil
}
