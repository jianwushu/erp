package service

import (
	"context"
	"fmt"
	"time"

	billapi "base-admin/modules/erp/bill/api"
	"base-admin/modules/erp/pur/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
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
// 工作台指标按单据归属叠加行级数据权限：采购申请按需求部门/申请人，采购订单按采购员部门/采购员。
func (s *Service) DashboardMetrics(ctx context.Context) (map[string]any, error) {
	db := pgdb.DB(ctx)
	now := time.Now()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	sixMonthsAgo := monthStart.AddDate(0, -5, 0)

	canSeePrice := mask.HasFieldPerm(ctx, mask.PermPurPrice, mask.S2)

	var monthStats struct {
		OrderCount int64           `gorm:"column:cnt"`
		Amount     decimal.Decimal `gorm:"column:amt"`
	}
	_ = applyDataScope(ctx, db.Model(&model.PurOrder{}), "dept_id", "buyer_id").
		Select("COUNT(*) AS cnt, COALESCE(SUM(base_amount_with_tax), 0) AS amt").
		Where("doc_status = ? AND bill_date >= ?", docstate.Approved, monthStart).
		Scan(&monthStats).Error

	// 实际采购额（收料+直推入库口径）：本月已审收料单 + 未经收料单直推的已审入库单 - 本月已审核退料
	var monthReceiveAgg, monthReceiptAgg, monthReturnAgg struct {
		Amt decimal.Decimal `gorm:"column:amt"`
	}
	_ = db.Model(&model.PurReceive{}).
		Select("COALESCE(SUM(base_amount_with_tax), 0) AS amt").
		Where("deleted_at IS NULL AND doc_status = ? AND bill_date >= ?", docstate.Approved, monthStart).
		Scan(&monthReceiveAgg).Error
	_ = db.Model(&model.PurReceipt{}).
		Select("COALESCE(SUM(base_amount_with_tax), 0) AS amt").
		Where("deleted_at IS NULL AND doc_status = ? AND receive_id IS NULL AND bill_date >= ?", docstate.Approved, monthStart).
		Scan(&monthReceiptAgg).Error
	_ = db.Model(&model.PurReturn{}).
		Select("COALESCE(SUM(base_amount_with_tax), 0) AS amt").
		Where("deleted_at IS NULL AND doc_status = ? AND bill_date >= ?", docstate.Approved, monthStart).
		Scan(&monthReturnAgg).Error
	monthReceiptNet := monthReceiveAgg.Amt.Add(monthReceiptAgg.Amt).Sub(monthReturnAgg.Amt).Round(2)

	// 本月关闭订单的未执行金额（备查）：按关闭时的剩余数量（qty - executed_qty）折算含税金额
	var closedUnexec struct {
		Amt decimal.Decimal `gorm:"column:amt"`
	}
	_ = applyDataScope(ctx, db.Table("pur_order_item AS i").
		Joins("JOIN pur_order AS h ON h.id = i.order_id"), "h.dept_id", "h.buyer_id").
		Select("COALESCE(SUM(CASE WHEN i.qty > i.executed_qty AND i.qty > 0 THEN (i.qty - i.executed_qty) * i.base_amount_with_tax / i.qty ELSE 0 END), 0) AS amt").
		Where("h.deleted_at IS NULL AND h.doc_status = ? AND h.closed = true AND h.closed_at >= ?", docstate.Approved, monthStart).
		Scan(&closedUnexec).Error

	var openReceiptPOs int64
	_ = applyDataScope(ctx, db.Model(&model.PurOrder{}), "dept_id", "buyer_id").
		Where("doc_status = ? AND closed = false AND exec_status <> ?", docstate.Approved, docstate.ExecDone).
		Count(&openReceiptPOs).Error

	var pendingCount int64
	for _, tbl := range []string{"pur_requisition", "pur_price_list", "pur_price_change", "pur_order", "pur_order_change", "pur_receive", "pur_receipt", "pur_return"} {
		var c int64
		q := db.Table(tbl).Where("doc_status = ? AND deleted_at IS NULL", docstate.Pending)
		q = applyPurTableDataScope(ctx, q, tbl)
		_ = q.Count(&c).Error
		pendingCount += c
	}

	var aiDraftCount int64
	for _, tbl := range []string{"pur_requisition", "pur_order"} {
		var c int64
		q := db.Table(tbl).Where("source_channel = 'mcp' AND doc_status = ? AND deleted_at IS NULL", docstate.Draft)
		q = applyPurTableDataScope(ctx, q, tbl)
		_ = q.Count(&c).Error
		aiDraftCount += c
	}

	type monthPoint struct {
		Month  string          `gorm:"column:ym" json:"month"`
		Amount decimal.Decimal `gorm:"column:amt" json:"-"`
	}
	var rawTrend []monthPoint
	_ = applyDataScope(ctx, db.Model(&model.PurOrder{}), "dept_id", "buyer_id").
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
		res["monthAmount"] = monthStats.Amount.StringFixed(2) // 下单额（含已关闭订单全额）
		res["monthReceiptAmount"] = monthReceiptNet.StringFixed(2)
		res["monthClosedUnexecutedAmount"] = closedUnexec.Amt.Round(2).StringFixed(2)
	} else {
		res["monthAmount"] = nil
		res["monthReceiptAmount"] = nil
		res["monthClosedUnexecutedAmount"] = nil
	}
	return res, nil
}

// applyPurTableDataScope 按采购单据表名应用对应的行级数据权限口径（无部门维度的单据维持权限码控制）。
func applyPurTableDataScope(ctx context.Context, db *gorm.DB, table string) *gorm.DB {
	switch table {
	case "pur_requisition":
		return applyDataScope(ctx, db, "dept_id", "applicant_id")
	case "pur_order", "pur_rfq":
		return applyDataScope(ctx, db, "dept_id", "buyer_id")
	default:
		return db
	}
}
