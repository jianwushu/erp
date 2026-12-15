package service

import (
	"testing"

	"base-admin/modules/scm/mfg/model"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestCalcKitPickLines(t *testing.T) {
	b1 := uuid.New()
	b2 := uuid.New()
	boms := []model.MfgOrderBom{
		{ID: b1, RequiredQty: decimal.NewFromInt(100), IssuedQty: decimal.NewFromInt(20), ReturnedQty: decimal.Zero},
		{ID: b2, RequiredQty: decimal.NewFromInt(50), IssuedQty: decimal.NewFromInt(40), ReturnedQty: decimal.Zero},
	}
	// 计划 10 套，本次配套领 4 套：b1 按比例 40（剩 80 -> 40），b2 按比例 20（仅剩 10 -> 截断为 10）
	got := CalcKitPickLines(decimal.NewFromInt(10), decimal.NewFromInt(4), boms)
	if !got[b1].Equal(decimal.NewFromInt(40)) {
		t.Fatalf("expected b1=40, got %s", got[b1])
	}
	if !got[b2].Equal(decimal.NewFromInt(10)) {
		t.Fatalf("expected b2 capped to remaining 10, got %s", got[b2])
	}
}

func TestCalcBatchReceiptUnitCost(t *testing.T) {
	// 1. 未领料时回退 est_unit_cost
	unpicked := model.MfgOrder{
		PlanQty:            decimal.NewFromInt(10),
		EstUnitCost:        decimal.NewFromFloat(45.5),
		ActualMaterialCost: decimal.Zero,
	}
	if got := CalcBatchReceiptUnitCost(unpicked, decimal.NewFromInt(3)); !got.Equal(decimal.NewFromFloat(45.5)) {
		t.Fatalf("expected fallback estUnitCost=45.5, got %s", got)
	}

	// 2. 已领料正常分批入库：(300 + 100 + 50) / max(10, 0+4) = 45
	normal := model.MfgOrder{
		PlanQty:            decimal.NewFromInt(10),
		CompletedQty:       decimal.Zero,
		ActualMaterialCost: decimal.NewFromInt(300),
		EstLaborCost:       decimal.NewFromInt(100),
		EstOverheadCost:    decimal.NewFromInt(50),
	}
	if got := CalcBatchReceiptUnitCost(normal, decimal.NewFromInt(4)); !got.Equal(decimal.NewFromInt(45)) {
		t.Fatalf("expected normal batch unitCost=45, got %s", got)
	}

	// 3. 超产分批入库：completed=8 + incoming=4 = 12 > plan=10 -> (300+120+60)/12 = 40
	overProd := model.MfgOrder{
		PlanQty:            decimal.NewFromInt(10),
		CompletedQty:       decimal.NewFromInt(8),
		ActualMaterialCost: decimal.NewFromInt(300),
		EstLaborCost:       decimal.NewFromInt(120),
		EstOverheadCost:    decimal.NewFromInt(60),
	}
	if got := CalcBatchReceiptUnitCost(overProd, decimal.NewFromInt(4)); !got.Equal(decimal.NewFromInt(40)) {
		t.Fatalf("expected over-production unitCost=40, got %s", got)
	}
}
