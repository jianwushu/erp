package service

import (
	"os"
	"strings"
	"testing"

	invapi "base-admin/modules/erp/inv/api"
	invtypes "base-admin/modules/erp/inv/internal/types"
	"base-admin/modules/erp/inv/model"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestEvaluateCountLineAndBlindMode(t *testing.T) {
	for _, ct := range []string{model.CountTypeFull, model.CountTypeCycle, model.CountTypeSpot, model.CountTypeMoved, model.CountTypeLocation, model.CountTypeCategory} {
		if !IsValidCountType(ct) {
			t.Fatalf("expected valid count type: %s", ct)
		}
	}
	if IsValidCountType("invalid") {
		t.Fatalf("invalid count type should fail")
	}

	rateTh := decimal.NewFromFloat(0.05)
	amtTh := decimal.NewFromInt(1000)
	bookQty := decimal.NewFromInt(100)
	unitCost := decimal.NewFromInt(50)

	first := decimal.NewFromInt(90)
	ev1 := EvaluateCountLine(bookQty, &first, nil, unitCost, rateTh, amtTh)
	if !ev1.DiffQty.Equal(decimal.NewFromInt(-10)) || !ev1.NeedRecount {
		t.Fatalf("unexpected first count eval: %+v", ev1)
	}

	recount := decimal.NewFromInt(92)
	ev2 := EvaluateCountLine(bookQty, &first, &recount, unitCost, rateTh, amtTh)
	if !ev2.FinalQty.Equal(decimal.NewFromInt(92)) || !ev2.DiffQty.Equal(decimal.NewFromInt(-8)) || ev2.NeedRecount {
		t.Fatalf("unexpected recount eval: %+v", ev2)
	}
}

func TestAggregatePeriodSummaryAndMasking(t *testing.T) {
	whID := uuid.New()
	itemA := uuid.New()
	itemB := uuid.New()

	before := []model.InvLedger{
		{WarehouseID: whID, ItemID: itemA, Direction: invapi.DirectionIn, Qty: decimal.NewFromInt(10), Amount: decimal.NewFromInt(100)},
	}
	ledgers := []model.InvLedger{
		{WarehouseID: whID, ItemID: itemA, Direction: invapi.DirectionIn, Qty: decimal.NewFromInt(20), Amount: decimal.NewFromInt(260)},
		{WarehouseID: whID, ItemID: itemA, Direction: invapi.DirectionOut, Qty: decimal.NewFromInt(5), Amount: decimal.NewFromInt(60)},
		{WarehouseID: whID, ItemID: itemB, Direction: invapi.DirectionIn, Qty: decimal.NewFromInt(10), Amount: decimal.NewFromInt(100)},
		{WarehouseID: whID, ItemID: itemB, Direction: invapi.DirectionOut, Qty: decimal.NewFromInt(10), Amount: decimal.NewFromInt(100)},
	}

	rows := AggregatePeriodSummary(before, ledgers)
	if len(rows) != 2 {
		t.Fatalf("expected 2 summary rows, got %d", len(rows))
	}
	rowMap := map[uuid.UUID]invtypes.PeriodSummaryRow{}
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

	maskedRows := append([]invtypes.PeriodSummaryRow(nil), rows...)
	mask.ApplyWithChecker(&maskedRows, func(string) bool { return false }, false, mask.S3)
	for _, r := range maskedRows {
		if r.BeginAmount != nil || r.InAmount != nil || r.OutAmount != nil || r.EndAmount != nil || r.AvgCost != nil {
			t.Fatalf("expected all cost/amount fields masked without inv_cost perm, got %+v", r)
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
		"inv/ledger/index",
		"inv/trace/index",
		"inv/init/index",
		"inv/other-in/index",
		"inv/other-out/index",
		"inv/transfer/index",
		"inv/count/index",
		"inv/summary/index",
	}
	for _, comp := range components {
		if !strings.Contains(content, "'"+comp+"'") {
			t.Errorf("seed.sql 缺少菜单组件: %s", comp)
		}
	}

	for _, dict := range []string{"inv_count_type", "inv_transfer_mode"} {
		if !strings.Contains(content, "'"+dict+"'") {
			t.Errorf("seed.sql 缺少字典: %s", dict)
		}
	}
}
