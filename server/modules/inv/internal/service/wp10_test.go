package service

import (
	"os"
	"strings"
	"testing"
	"time"

	invapi "base-admin/modules/inv/api"
	"base-admin/modules/inv/model"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestBuildProjectionTimelineAndAlerts(t *testing.T) {
	base := time.Date(2026, 5, 10, 0, 0, 0, 0, time.UTC)
	whID := uuid.New()
	itemID := uuid.New()

	sdItems := []invapi.SupplyDemandItem{
		// 逾期单据归入第 0 天
		{
			Direction:     invapi.DirectionOut,
			Stage:         invapi.SupplyDemandStagePendingAudit,
			BillNo:        "OOT-000",
			WarehouseID:   whID,
			ItemID:        itemID,
			ExpectedDate:  base.AddDate(0, 0, -2),
			Qty:           decimal.NewFromInt(15),
			UnreservedQty: decimal.NewFromInt(15),
		},
		// 第 1 天出库 20 -> 结余 15（跌破安全库存 20）
		{
			Direction:     invapi.DirectionOut,
			Stage:         invapi.SupplyDemandStageOpenOrder,
			BillNo:        "SO-001",
			WarehouseID:   whID,
			ItemID:        itemID,
			ExpectedDate:  base.AddDate(0, 0, 1),
			Qty:           decimal.NewFromInt(20),
			UnreservedQty: decimal.NewFromInt(20),
		},
		// 第 2 天出库 25（其中已预留 5，未预留 20）-> 结余 -5（跌破 0）
		{
			Direction:     invapi.DirectionOut,
			Stage:         invapi.SupplyDemandStageOpenOrder,
			BillNo:        "SO-002",
			WarehouseID:   whID,
			ItemID:        itemID,
			ExpectedDate:  base.AddDate(0, 0, 2),
			Qty:           decimal.NewFromInt(25),
			UnreservedQty: decimal.NewFromInt(20),
		},
		// 第 3 天在途入库 40 -> 结余 35（恢复正常）
		{
			Direction:    invapi.DirectionIn,
			Stage:        invapi.SupplyDemandStageOpenOrder,
			BillNo:       "TRF-001",
			WarehouseID:  whID,
			ItemID:       itemID,
			ExpectedDate: base.AddDate(0, 0, 3),
			Qty:          decimal.NewFromInt(40),
		},
	}

	resp := BuildProjectionTimeline(base, 5, decimal.NewFromInt(50), decimal.NewFromInt(20), sdItems)
	if len(resp.Timeline) != 5 {
		t.Fatalf("expected 5 days, got %d", len(resp.Timeline))
	}

	// Day 0: 50 - 15 = 35
	if !resp.Timeline[0].EndingQty.Equal(decimal.NewFromInt(35)) {
		t.Fatalf("day 0 ending expected 35, got %s", resp.Timeline[0].EndingQty)
	}
	if resp.Timeline[0].BelowSafety || resp.Timeline[0].BelowZero {
		t.Fatalf("day 0 should not trigger alerts")
	}

	// Day 1: 35 - 20 = 15 (< safety 20)
	if !resp.Timeline[1].EndingQty.Equal(decimal.NewFromInt(15)) || !resp.Timeline[1].BelowSafety || resp.Timeline[1].BelowZero {
		t.Fatalf("day 1 unexpected state: %+v", resp.Timeline[1])
	}
	if resp.FirstBelowSafetyDate != "2026-05-11" {
		t.Fatalf("expected firstBelowSafetyDate 2026-05-11, got %s", resp.FirstBelowSafetyDate)
	}

	// Day 2: 15 - 20(unreserved) = -5 (< 0)
	if !resp.Timeline[2].EndingQty.Equal(decimal.NewFromInt(-5)) || !resp.Timeline[2].BelowZero || !resp.Timeline[2].BelowSafety {
		t.Fatalf("day 2 unexpected state: %+v", resp.Timeline[2])
	}
	if resp.FirstBelowZeroDate != "2026-05-12" {
		t.Fatalf("expected firstBelowZeroDate 2026-05-12, got %s", resp.FirstBelowZeroDate)
	}

	// Day 3: -5 + 40 = 35 (recovered)
	if !resp.Timeline[3].EndingQty.Equal(decimal.NewFromInt(35)) || resp.Timeline[3].BelowZero || resp.Timeline[3].BelowSafety {
		t.Fatalf("day 3 should recover to 35, got %+v", resp.Timeline[3])
	}
}

func TestEvaluateCountLineAndBlindMode(t *testing.T) {
	for _, ct := range []string{model.CountTypeFull, model.CountTypeCycle, model.CountTypeSpot, model.CountTypeMoved, model.CountTypeLocation, model.CountTypeCategory} {
		if !IsValidCountType(ct) {
			t.Fatalf("expected valid count type: %s", ct)
		}
	}
	if IsValidCountType("invalid") {
		t.Fatalf("invalid count type should fail")
	}

	rateTh := decimal.NewFromFloat(0.05) // 5%
	amtTh := decimal.NewFromInt(1000)
	bookQty := decimal.NewFromInt(100)
	unitCost := decimal.NewFromInt(50)

	// 一盘 90 -> 差异 -10，差异率 10% > 5%，需要复盘
	first := decimal.NewFromInt(90)
	ev1 := EvaluateCountLine(bookQty, &first, nil, unitCost, rateTh, amtTh)
	if !ev1.DiffQty.Equal(decimal.NewFromInt(-10)) {
		t.Fatalf("expected diffQty -10, got %s", ev1.DiffQty)
	}
	if !ev1.DiffRate.Equal(decimal.NewFromFloat(0.1)) {
		t.Fatalf("expected diffRate 0.1, got %s", ev1.DiffRate)
	}
	if !ev1.DiffAmount.Equal(decimal.NewFromInt(-500)) {
		t.Fatalf("expected diffAmount -500, got %s", ev1.DiffAmount)
	}
	if !ev1.NeedRecount {
		t.Fatalf("expected needRecount=true when diffRate 10%% > 5%%")
	}

	// 复盘录入 92 -> 最终数 92，差异 -8，复盘完成 needRecount=false
	recount := decimal.NewFromInt(92)
	ev2 := EvaluateCountLine(bookQty, &first, &recount, unitCost, rateTh, amtTh)
	if !ev2.FinalQty.Equal(decimal.NewFromInt(92)) || !ev2.DiffQty.Equal(decimal.NewFromInt(-8)) || ev2.NeedRecount {
		t.Fatalf("unexpected recount eval: %+v", ev2)
	}

	// 盲盘测试：counting 状态下隐藏 bookQty 与 diffQty；completed 状态下可见
	bq := decimal.NewFromInt(100)
	dq := decimal.NewFromInt(-10)
	dr := decimal.NewFromFloat(0.1)
	da := decimal.NewFromInt(-500)
	views := []CountItemView{{
		ID:         uuid.New(),
		BookQty:    &bq,
		DiffQty:    &dq,
		DiffRate:   &dr,
		DiffAmount: &da,
	}}
	blindViews := ApplyBlindMode(views, true, model.CountStatusCounting)
	if blindViews[0].BookQty != nil || blindViews[0].DiffQty != nil || blindViews[0].DiffRate != nil || blindViews[0].DiffAmount != nil {
		t.Fatalf("blind mode should hide bookQty and diff fields during counting")
	}
	doneViews := ApplyBlindMode(views, true, model.CountStatusCompleted)
	if doneViews[0].BookQty == nil || !doneViews[0].BookQty.Equal(bq) {
		t.Fatalf("blind mode should reveal bookQty once completed")
	}
}

func TestAlertEvaluationDedupAndAutoResolve(t *testing.T) {
	whID := uuid.New()
	item1 := uuid.New()
	item2 := uuid.New()
	item3 := uuid.New()
	now := time.Now()

	enabled := map[string]bool{
		model.AlertTypeBelowSafety: true,
		model.AlertTypeBelowROP:    true,
		model.AlertTypeAboveMax:    true,
	}

	// item1: 可用 8 < 安全库存 10，预计可用 15 <= 再订货点 20
	alerts1 := EvaluateStockAlerts(
		invapi.AvailableSummary{
			WarehouseID:           whID,
			ItemID:                item1,
			OnHandQty:             decimal.NewFromInt(10),
			ReservedQty:           decimal.NewFromInt(2),
			AvailableQty:          decimal.NewFromInt(8),
			ProjectedAvailableQty: decimal.NewFromInt(15),
		},
		mdmapi.ItemInfo{
			ID:           item1,
			SafetyStock:  decimal.NewFromInt(10),
			ReorderPoint: decimal.NewFromInt(20),
			MaxStock:     decimal.NewFromInt(100),
		},
		false,
		enabled,
	)
	if len(alerts1) != 2 {
		t.Fatalf("expected 2 alerts (below_safety + below_rop), got %d", len(alerts1))
	}

	// item2: 现存 120 > 最高库存 100 -> above_max
	alerts2 := EvaluateStockAlerts(
		invapi.AvailableSummary{
			WarehouseID:           whID,
			ItemID:                item2,
			OnHandQty:             decimal.NewFromInt(120),
			AvailableQty:          decimal.NewFromInt(120),
			ProjectedAvailableQty: decimal.NewFromInt(120),
		},
		mdmapi.ItemInfo{
			ID:       item2,
			MaxStock: decimal.NewFromInt(100),
		},
		false,
		enabled,
	)
	if len(alerts2) != 1 || alerts2[0].AlertType != model.AlertTypeAboveMax {
		t.Fatalf("expected above_max alert, got %+v", alerts2)
	}

	// 对账去重与自动恢复：
	// activeLogs 包含 (whID, item1, below_safety) 与 (whID, item3, below_rop)
	// 本次检测到 item1 的 below_safety + below_rop，以及 item2 的 above_max（item3 已恢复）
	activeID1 := uuid.New()
	activeID3 := uuid.New()
	activeLogs := []model.InvAlertLog{
		{ID: activeID1, WarehouseID: whID, ItemID: item1, AlertType: model.AlertTypeBelowSafety, Status: model.AlertStatusActive},
		{ID: activeID3, WarehouseID: whID, ItemID: item3, AlertType: model.AlertTypeBelowROP, Status: model.AlertStatusActive},
	}
	detected := append(alerts1, alerts2...)
	plan := ReconcileAlerts(activeLogs, detected, now)

	if len(plan.ToRefresh) != 1 || plan.ToRefresh[0].ID != activeID1 {
		t.Fatalf("expected 1 refreshed alert (activeID1), got %+v", plan.ToRefresh)
	}
	if len(plan.ToCreate) != 2 {
		t.Fatalf("expected 2 new alerts (item1 below_rop + item2 above_max), got %d", len(plan.ToCreate))
	}
	if len(plan.ToResolve) != 1 || plan.ToResolve[0] != activeID3 {
		t.Fatalf("expected 1 auto-resolved alert (activeID3), got %+v", plan.ToResolve)
	}
}

func TestAggregatePeriodSummaryAndMasking(t *testing.T) {
	whID := uuid.New()
	itemA := uuid.New()
	itemB := uuid.New()

	prev := []model.InvPeriodBalance{
		{
			WarehouseID: whID,
			ItemID:      itemA,
			EndQty:      decimal.NewFromInt(10),
			EndAmount:   decimal.NewFromInt(100),
		},
	}
	ledgers := []model.InvLedger{
		{WarehouseID: whID, ItemID: itemA, Direction: invapi.DirectionIn, Qty: decimal.NewFromInt(20), Amount: decimal.NewFromInt(260)},
		{WarehouseID: whID, ItemID: itemA, Direction: invapi.DirectionOut, Qty: decimal.NewFromInt(5), Amount: decimal.NewFromInt(60)},
		// itemB 入 10 出 10 结余归零 -> 期末金额必须归零
		{WarehouseID: whID, ItemID: itemB, Direction: invapi.DirectionIn, Qty: decimal.NewFromInt(10), Amount: decimal.NewFromInt(100)},
		{WarehouseID: whID, ItemID: itemB, Direction: invapi.DirectionOut, Qty: decimal.NewFromInt(10), Amount: decimal.NewFromInt(100)},
	}

	rows := AggregatePeriodSummary(prev, ledgers)
	if len(rows) != 2 {
		t.Fatalf("expected 2 summary rows, got %d", len(rows))
	}

	rowMap := map[uuid.UUID]PeriodSummaryRow{}
	for _, r := range rows {
		rowMap[r.ItemID] = r
	}
	rA := rowMap[itemA]
	if !rA.BeginQty.Equal(decimal.NewFromInt(10)) ||
		!rA.InQty.Equal(decimal.NewFromInt(20)) ||
		!rA.OutQty.Equal(decimal.NewFromInt(5)) ||
		!rA.EndQty.Equal(decimal.NewFromInt(25)) ||
		!rA.EndAmount.Equal(decimal.NewFromInt(300)) ||
		!rA.AvgCost.Equal(decimal.NewFromInt(12)) {
		t.Fatalf("unexpected itemA summary: %+v", rA)
	}
	rB := rowMap[itemB]
	if !rB.EndQty.IsZero() || !rB.EndAmount.IsZero() {
		t.Fatalf("expected zero ending qty and amount for itemB, got qty=%s amt=%s", rB.EndQty, rB.EndAmount)
	}

	// 无 erp:field:inv_cost 权限 -> 金额列全部脱敏为 nil，数量保留
	maskedRows := append([]PeriodSummaryRow(nil), rows...)
	mask.ApplyWithChecker(&maskedRows, func(string) bool { return false }, false, mask.S3)
	for _, r := range maskedRows {
		if r.BeginAmount != nil || r.InAmount != nil || r.OutAmount != nil || r.EndAmount != nil || r.AvgCost != nil {
			t.Fatalf("expected all cost/amount fields masked without inv_cost perm, got %+v", r)
		}
	}

	// 有 erp:field:inv_cost 权限 -> 金额列完整保留
	permRows := AggregatePeriodSummary(prev, ledgers)
	mask.ApplyWithChecker(&permRows, func(code string) bool { return code == mask.PermInvCost }, false, mask.S3)
	for _, r := range permRows {
		if r.EndAmount == nil || r.AvgCost == nil {
			t.Fatalf("expected cost/amount fields preserved with inv_cost perm")
		}
	}
}

func TestWP10SeedMenusAndDicts(t *testing.T) {
	raw, err := os.ReadFile("../../sql/seed.sql")
	if err != nil {
		t.Fatalf("read seed.sql failed: %v", err)
	}
	content := string(raw)

	components := []string{
		"inv/stock/index",
		"inv/projection/index",
		"inv/ledger/index",
		"inv/trace/index",
		"inv/init/index",
		"inv/other-in/index",
		"inv/other-out/index",
		"inv/transfer/index",
		"inv/count/index",
		"inv/alert/index",
		"inv/summary/index",
	}
	for _, comp := range components {
		if !strings.Contains(content, "'"+comp+"'") {
			t.Errorf("seed.sql 缺少菜单组件: %s", comp)
		}
	}

	for _, dict := range []string{"inv_count_type", "inv_alert_type", "inv_transfer_mode"} {
		if !strings.Contains(content, "'"+dict+"'") {
			t.Errorf("seed.sql 缺少字典: %s", dict)
		}
	}
}
