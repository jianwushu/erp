package service

import (
	"context"
	"fmt"
	"time"

	billapi "base-admin/modules/bill/api"
	"base-admin/modules/pur/model"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const maxPurReconcileSamples = 50

// ReconcileChecks 执行采购模块不变式检查：I4（上游行关系与反写一致）与 I8（入库/退料单据与库存流水一致）。
func (s *Service) ReconcileChecks(ctx context.Context) ([]billapi.ReconcileCheckResult, error) {
	return []billapi.ReconcileCheckResult{
		s.checkI4PurLinks(ctx),
		s.checkI8PurDocs(ctx),
	}, nil
}

func (s *Service) checkI4PurLinks(ctx context.Context) billapi.ReconcileCheckResult {
	res := billapi.ReconcileCheckResult{
		Code:   "I4_PUR",
		Name:   "采购单据上下游关系与反写一致（PR/PO linked & executed）",
		Module: "pur",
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
		{billtype.PurRequisition, "pur_requisition_item"},
		{billtype.PurOrder, "pur_order_item"},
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
				if len(res.Samples) < maxPurReconcileSamples {
					res.Samples = append(res.Samples, billapi.ReconcileDiff{
						Key:      fmt.Sprintf("%s:%s", src.bt, ln.ID.String()),
						Summary:  "采购上游行 linked_qty / executed_qty 与 bill_link 聚合不一致",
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

func (s *Service) checkI8PurDocs(ctx context.Context) billapi.ReconcileCheckResult {
	res := billapi.ReconcileCheckResult{
		Code:   "I8_PUR",
		Name:   "采购入库/退料单据与库存流水一致",
		Module: "pur",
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
		{billtype.PurReceipt, "pur_receipt"},
		{billtype.PurReturn, "pur_return"},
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
				if len(res.Samples) < maxPurReconcileSamples {
					res.Samples = append(res.Samples, billapi.ReconcileDiff{
						Key:      fmt.Sprintf("%s:%s", t.bt, r.BillNo),
						Summary:  "已审核采购库存单据缺少有效库存流水",
						Expected: "存在未冲销流水",
						Actual:   "无有效流水",
					})
				}
			} else if (r.DocStatus == docstate.Draft || r.DocStatus == docstate.Rejected || r.DocStatus == docstate.Voided) && has {
				res.DiffCount++
				if len(res.Samples) < maxPurReconcileSamples {
					res.Samples = append(res.Samples, billapi.ReconcileDiff{
						Key:      fmt.Sprintf("%s:%s", t.bt, r.BillNo),
						Summary:  fmt.Sprintf("%s 状态采购单据存在未冲销库存流水", r.DocStatus),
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

// DashboardMetrics 返回采购模块驾驶舱指标（本月采购额、待入库 PO、待审数、AI 草稿数、近 6 月采购趋势）。
func (s *Service) DashboardMetrics(ctx context.Context) (map[string]any, error) {
	db := pgdb.DB(ctx)
	now := time.Now()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	sixMonthsAgo := monthStart.AddDate(0, -5, 0)

	canSeePrice := false
	if sc, ok := authz.FromCtx(ctx); ok && sc != nil {
		canSeePrice = sc.HasPerm("erp:field:pur_price")
	}

	var monthStats struct {
		OrderCount int64           `gorm:"column:cnt"`
		Amount     decimal.Decimal `gorm:"column:amt"`
	}
	_ = db.Model(&model.PurOrder{}).
		Select("COUNT(*) AS cnt, COALESCE(SUM(base_amount_with_tax), 0) AS amt").
		Where("doc_status = ? AND bill_date >= ?", docstate.Approved, monthStart).
		Scan(&monthStats).Error

	var openReceiptPOs int64
	_ = db.Model(&model.PurOrder{}).
		Where("doc_status = ? AND closed = false AND exec_status <> ?", docstate.Approved, docstate.ExecDone).
		Count(&openReceiptPOs).Error

	var pendingCount int64
	for _, tbl := range []string{"pur_requisition", "pur_price_list", "pur_price_change", "pur_order", "pur_order_change", "pur_receipt", "pur_return"} {
		var c int64
		_ = db.Table(tbl).Where("doc_status = ? AND deleted_at IS NULL", docstate.Pending).Count(&c).Error
		pendingCount += c
	}

	var aiDraftCount int64
	for _, tbl := range []string{"pur_requisition", "pur_order"} {
		var c int64
		_ = db.Table(tbl).Where("source_channel = 'mcp' AND doc_status = ? AND deleted_at IS NULL", docstate.Draft).Count(&c).Error
		aiDraftCount += c
	}

	type monthPoint struct {
		Month  string          `gorm:"column:ym" json:"month"`
		Amount decimal.Decimal `gorm:"column:amt" json:"-"`
	}
	var rawTrend []monthPoint
	_ = db.Model(&model.PurOrder{}).
		Select("TO_CHAR(bill_date, 'YYYY-MM') AS ym, COALESCE(SUM(base_amount_with_tax), 0) AS amt").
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
		trend = append(trend, item)
	}

	res := map[string]any{
		"monthOrderCount": monthStats.OrderCount,
		"openReceiptPos":  openReceiptPOs,
		"pendingCount":    pendingCount,
		"aiDraftCount":    aiDraftCount,
		"priceMasked":     !canSeePrice,
		"monthlyTrend":    trend,
	}
	if canSeePrice {
		res["monthAmount"] = monthStats.Amount.StringFixed(2)
	} else {
		res["monthAmount"] = nil
	}
	return res, nil
}
