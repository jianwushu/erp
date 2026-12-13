package service

import (
	"context"
	"fmt"

	billapi "base-admin/modules/bill/api"
	invapi "base-admin/modules/inv/api"
	"base-admin/modules/inv/model"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const maxReconcileSamples = 50

// ActiveLedgerBillIDs 返回指定单据类型下存在有效（未冲销）库存流水的单据 ID 集合（供各业务模块 I8 对账使用）。
func (s *Service) ActiveLedgerBillIDs(ctx context.Context, billType string) (map[uuid.UUID]bool, error) {
	db := pgdb.DB(ctx)
	var all []struct {
		ID         uuid.UUID  `gorm:"column:id"`
		BillID     uuid.UUID  `gorm:"column:bill_id"`
		ReversalOf *uuid.UUID `gorm:"column:reversal_of"`
	}
	if err := db.Model(&model.InvLedger{}).
		Select("id, bill_id, reversal_of").
		Where("bill_type = ?", billType).
		Scan(&all).Error; err != nil {
		return nil, err
	}
	reversed := make(map[uuid.UUID]bool)
	for _, r := range all {
		if r.ReversalOf != nil {
			reversed[*r.ReversalOf] = true
		}
	}
	active := make(map[uuid.UUID]bool)
	for _, r := range all {
		if r.ReversalOf == nil && !reversed[r.ID] {
			active[r.BillID] = true
		}
	}
	return active, nil
}

// DiffDecimalMaps 对比期望值与实际值映射，返回差异列表（纯函数，便于单测）。
func DiffDecimalMaps(expected, actual map[string]decimal.Decimal, label string) (int, []billapi.ReconcileDiff) {
	seen := make(map[string]bool, len(expected)+len(actual))
	var diffs []billapi.ReconcileDiff
	total := 0
	check := func(k string) {
		if seen[k] {
			return
		}
		seen[k] = true
		e := expected[k]
		a := actual[k]
		if !e.Equal(a) {
			total++
			if len(diffs) < maxReconcileSamples {
				diffs = append(diffs, billapi.ReconcileDiff{
					Key:      k,
					Summary:  fmt.Sprintf("%s 不一致", label),
					Expected: e.String(),
					Actual:   a.String(),
					Diff:     a.Sub(e).String(),
				})
			}
		}
	}
	for k := range expected {
		check(k)
	}
	for k := range actual {
		check(k)
	}
	return total, diffs
}

// ReconcileChecks 执行 inv 模块不变式检查：I1 库存账实、I2 预留账实、I3 存货成本、I8 库内单据流水一致性。
func (s *Service) ReconcileChecks(ctx context.Context) ([]billapi.ReconcileCheckResult, error) {
	results := make([]billapi.ReconcileCheckResult, 0, 4)
	results = append(results,
		s.checkI1StockLedger(ctx),
		s.checkI2ReserveStock(ctx),
		s.checkI3CostLedger(ctx),
		s.checkI8InvDocs(ctx),
	)
	return results, nil
}

func dimString(whID, locID, itemID, batchID uuid.UUID, status string) string {
	return fmt.Sprintf("%s|%s|%s|%s|%s", whID.String(), locID.String(), itemID.String(), batchID.String(), status)
}

func (s *Service) checkI1StockLedger(ctx context.Context) billapi.ReconcileCheckResult {
	db := pgdb.DB(ctx)
	res := billapi.ReconcileCheckResult{
		Code:   "I1",
		Name:   "库存账实一致（inv_stock vs inv_ledger）",
		Module: "inv",
		Status: "passed",
	}

	var stocks []model.InvStock
	if err := db.Find(&stocks).Error; err != nil {
		res.Status = "failed"
		res.DiffCount = 1
		res.Error = err.Error()
		return res
	}
	actual := make(map[string]decimal.Decimal, len(stocks))
	for _, st := range stocks {
		actual[dimString(st.WarehouseID, st.LocationID, st.ItemID, st.BatchID, st.StockStatus)] = st.OnHandQty
	}

	type ledgerAgg struct {
		WarehouseID uuid.UUID       `gorm:"column:warehouse_id"`
		LocationID  uuid.UUID       `gorm:"column:location_id"`
		ItemID      uuid.UUID       `gorm:"column:item_id"`
		BatchID     uuid.UUID       `gorm:"column:batch_id"`
		StockStatus string          `gorm:"column:stock_status"`
		NetQty      decimal.Decimal `gorm:"column:net_qty"`
	}
	var aggs []ledgerAgg
	if err := db.Model(&model.InvLedger{}).
		Select("warehouse_id, location_id, item_id, batch_id, stock_status, COALESCE(SUM(CASE WHEN direction = 'in' THEN qty ELSE -qty END), 0) AS net_qty").
		Group("warehouse_id, location_id, item_id, batch_id, stock_status").
		Scan(&aggs).Error; err != nil {
		res.Status = "failed"
		res.DiffCount = 1
		res.Error = err.Error()
		return res
	}
	expected := make(map[string]decimal.Decimal, len(aggs))
	for _, a := range aggs {
		expected[dimString(a.WarehouseID, a.LocationID, a.ItemID, a.BatchID, a.StockStatus)] = a.NetQty
	}

	diffCount, samples := DiffDecimalMaps(expected, actual, "现存量")
	res.DiffCount = diffCount
	res.Samples = samples
	if diffCount > 0 {
		res.Status = "failed"
	}
	return res
}

func (s *Service) checkI2ReserveStock(ctx context.Context) billapi.ReconcileCheckResult {
	db := pgdb.DB(ctx)
	res := billapi.ReconcileCheckResult{
		Code:   "I2",
		Name:   "预留账实一致（inv_stock.reserved_qty vs inv_reserve）",
		Module: "inv",
		Status: "passed",
	}

	var stocks []model.InvStock
	if err := db.Find(&stocks).Error; err != nil {
		res.Status = "failed"
		res.DiffCount = 1
		res.Error = err.Error()
		return res
	}
	actual := make(map[string]decimal.Decimal, len(stocks))
	for _, st := range stocks {
		if !st.ReservedQty.IsZero() {
			actual[dimString(st.WarehouseID, st.LocationID, st.ItemID, st.BatchID, st.StockStatus)] = st.ReservedQty
		}
	}

	type resAgg struct {
		WarehouseID uuid.UUID       `gorm:"column:warehouse_id"`
		LocationID  uuid.UUID       `gorm:"column:location_id"`
		ItemID      uuid.UUID       `gorm:"column:item_id"`
		BatchID     uuid.UUID       `gorm:"column:batch_id"`
		StockStatus string          `gorm:"column:stock_status"`
		OpenQty     decimal.Decimal `gorm:"column:open_qty"`
	}
	var aggs []resAgg
	if err := db.Model(&model.InvReserve{}).
		Select("warehouse_id, location_id, item_id, batch_id, stock_status, COALESCE(SUM(qty - consumed_qty - released_qty), 0) AS open_qty").
		Where("reserve_type = ? AND status IN ?", invapi.ReserveTypeHard, []string{invapi.ReserveStatusActive, invapi.ReserveStatusPartial}).
		Group("warehouse_id, location_id, item_id, batch_id, stock_status").
		Scan(&aggs).Error; err != nil {
		res.Status = "failed"
		res.DiffCount = 1
		res.Error = err.Error()
		return res
	}
	expected := make(map[string]decimal.Decimal, len(aggs))
	for _, a := range aggs {
		if !a.OpenQty.IsZero() {
			expected[dimString(a.WarehouseID, a.LocationID, a.ItemID, a.BatchID, a.StockStatus)] = a.OpenQty
		}
	}

	diffCount, samples := DiffDecimalMaps(expected, actual, "预留量")
	res.DiffCount = diffCount
	res.Samples = samples
	if diffCount > 0 {
		res.Status = "failed"
	}
	return res
}

func (s *Service) checkI3CostLedger(ctx context.Context) billapi.ReconcileCheckResult {
	db := pgdb.DB(ctx)
	res := billapi.ReconcileCheckResult{
		Code:   "I3",
		Name:   "存货成本一致（inv_cost vs inv_ledger）",
		Module: "inv",
		Status: "passed",
	}

	var costs []model.InvCost
	if err := db.Find(&costs).Error; err != nil {
		res.Status = "failed"
		res.DiffCount = 1
		res.Error = err.Error()
		return res
	}
	actualQty := make(map[string]decimal.Decimal, len(costs))
	actualAmt := make(map[string]decimal.Decimal, len(costs))
	for _, c := range costs {
		k := fmt.Sprintf("%s|%s", c.ScopeID.String(), c.ItemID.String())
		actualQty[k] = c.Qty
		actualAmt[k] = c.Amount
	}

	type costAgg struct {
		CostScopeID uuid.UUID       `gorm:"column:cost_scope_id"`
		ItemID      uuid.UUID       `gorm:"column:item_id"`
		NetQty      decimal.Decimal `gorm:"column:net_qty"`
		NetAmount   decimal.Decimal `gorm:"column:net_amount"`
	}
	var aggs []costAgg
	if err := db.Model(&model.InvLedger{}).
		Select("cost_scope_id, item_id, COALESCE(SUM(CASE WHEN direction = 'in' THEN qty ELSE -qty END), 0) AS net_qty, COALESCE(SUM(CASE WHEN direction = 'in' THEN amount ELSE -amount END), 0) AS net_amount").
		Group("cost_scope_id, item_id").
		Scan(&aggs).Error; err != nil {
		res.Status = "failed"
		res.DiffCount = 1
		res.Error = err.Error()
		return res
	}
	expectedQty := make(map[string]decimal.Decimal, len(aggs))
	expectedAmt := make(map[string]decimal.Decimal, len(aggs))
	for _, a := range aggs {
		k := fmt.Sprintf("%s|%s", a.CostScopeID.String(), a.ItemID.String())
		expectedQty[k] = a.NetQty
		expectedAmt[k] = a.NetAmount
	}

	qCount, qSamples := DiffDecimalMaps(expectedQty, actualQty, "成本数量")
	aCount, aSamples := DiffDecimalMaps(expectedAmt, actualAmt, "成本金额")
	res.DiffCount = qCount + aCount
	res.Samples = append(res.Samples, qSamples...)
	for _, sp := range aSamples {
		if len(res.Samples) < maxReconcileSamples {
			res.Samples = append(res.Samples, sp)
		}
	}
	if res.DiffCount > 0 {
		res.Status = "failed"
	}
	return res
}

func (s *Service) checkI8InvDocs(ctx context.Context) billapi.ReconcileCheckResult {
	db := pgdb.DB(ctx)
	res := billapi.ReconcileCheckResult{
		Code:   "I8_INV",
		Name:   "库内单据与库存流水一致（期初/其他出入/调拨/盘盈亏）",
		Module: "inv",
		Status: "passed",
	}

	type docRow struct {
		ID        uuid.UUID `gorm:"column:id"`
		BillNo    string    `gorm:"column:bill_no"`
		DocStatus string    `gorm:"column:doc_status"`
	}
	tables := []struct {
		bt     string
		table  string
		noCol  string
		hasDel bool
	}{
		{billtype.InvInit, "inv_init", "bill_no", true},
		{billtype.InvOtherIn, "inv_other_in", "bill_no", true},
		{billtype.InvOtherOut, "inv_other_out", "bill_no", true},
		{billtype.InvTransfer, "inv_transfer", "bill_no", true},
		{billtype.InvCountDiff, "inv_count_diff", "bill_no", true},
	}

	for _, t := range tables {
		activeMap, err := s.ActiveLedgerBillIDs(ctx, t.bt)
		if err != nil {
			res.Status = "failed"
			res.DiffCount++
			res.Error = err.Error()
			return res
		}
		var rows []docRow
		q := db.Table(t.table).Select("id, " + t.noCol + " AS bill_no, doc_status")
		if t.hasDel {
			q = q.Where("deleted_at IS NULL")
		}
		if err := q.Scan(&rows).Error; err != nil {
			res.Status = "failed"
			res.DiffCount++
			res.Error = err.Error()
			return res
		}
		for _, r := range rows {
			hasLedger := activeMap[r.ID]
			if r.DocStatus == docstate.Approved && !hasLedger {
				res.DiffCount++
				if len(res.Samples) < maxReconcileSamples {
					res.Samples = append(res.Samples, billapi.ReconcileDiff{
						Key:      fmt.Sprintf("%s:%s", t.bt, r.BillNo),
						Summary:  "已审核库存单据缺少有效库存流水",
						Expected: "存在未冲销流水",
						Actual:   "无有效流水",
					})
				}
			} else if (r.DocStatus == docstate.Draft || r.DocStatus == docstate.Rejected || r.DocStatus == docstate.Voided) && hasLedger {
				res.DiffCount++
				if len(res.Samples) < maxReconcileSamples {
					res.Samples = append(res.Samples, billapi.ReconcileDiff{
						Key:      fmt.Sprintf("%s:%s", t.bt, r.BillNo),
						Summary:  fmt.Sprintf("%s 状态单据存在未冲销库存流水", r.DocStatus),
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

// DashboardMetrics 返回库存模块驾驶舱指标（库存资金、SKU 数、活跃预警分布、待审库内单据数）。
func (s *Service) DashboardMetrics(ctx context.Context) (map[string]any, error) {
	db := pgdb.DB(ctx)

	var stockStats struct {
		SkuCount int64           `gorm:"column:sku_count"`
		TotalQty decimal.Decimal `gorm:"column:total_qty"`
	}
	_ = db.Model(&model.InvStock{}).
		Select("COUNT(DISTINCT item_id) AS sku_count, COALESCE(SUM(on_hand_qty), 0) AS total_qty").
		Where("on_hand_qty > 0").
		Scan(&stockStats).Error

	var totalValue decimal.Decimal
	_ = db.Model(&model.InvCost{}).
		Select("COALESCE(SUM(amount), 0)").
		Scan(&totalValue).Error

	canSeeCost := false
	if sc, ok := authz.FromCtx(ctx); ok && sc != nil {
		canSeeCost = sc.HasPerm("erp:field:inv_cost")
	}

	var activeAlertCount int64
	_ = db.Model(&model.InvAlertLog{}).Where("status = ?", "active").Count(&activeAlertCount).Error

	type alertTypeCount struct {
		AlertType string `gorm:"column:alert_type" json:"alertType"`
		Count     int64  `gorm:"column:cnt" json:"count"`
	}
	var byType []alertTypeCount
	_ = db.Model(&model.InvAlertLog{}).
		Select("alert_type, COUNT(*) AS cnt").
		Where("status = ?", "active").
		Group("alert_type").
		Scan(&byType).Error

	var topAlerts []model.InvAlertLog
	_ = db.Model(&model.InvAlertLog{}).
		Where("status = ?", "active").
		Order("first_raised_at DESC").
		Limit(5).
		Find(&topAlerts).Error

	var pendingCount int64
	for _, tbl := range []string{"inv_init", "inv_other_in", "inv_other_out", "inv_transfer", "inv_count_diff"} {
		var c int64
		_ = db.Table(tbl).Where("doc_status = ? AND deleted_at IS NULL", docstate.Pending).Count(&c).Error
		pendingCount += c
	}

	res := map[string]any{
		"skuCount":         stockStats.SkuCount,
		"totalQty":         stockStats.TotalQty.StringFixed(2),
		"costMasked":       !canSeeCost,
		"activeAlertCount": activeAlertCount,
		"alertsByType":     byType,
		"recentAlerts":     topAlerts,
		"pendingCount":     pendingCount,
	}
	if canSeeCost {
		res["totalValue"] = totalValue.StringFixed(2)
	} else {
		res["totalValue"] = nil
	}
	return res, nil
}
