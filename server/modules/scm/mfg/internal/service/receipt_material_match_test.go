package service

import (
	"strings"
	"testing"

	"base-admin/modules/scm/mfg/model"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestEvaluateReceiptMaterialMatch(t *testing.T) {
	d := decimal.NewFromInt
	order := model.MfgOrder{
		BillNo:  "MO-001",
		PlanQty: d(10),
	}

	t.Run("no bom allows receipt", func(t *testing.T) {
		lines, maxRecv, hasBom, ok := EvaluateReceiptMaterialMatch(order, nil, decimal.Zero, d(5))
		if hasBom || !ok || len(lines) != 0 {
			t.Fatalf("expected no-bom order to pass, hasBom=%v ok=%v lines=%d", hasBom, ok, len(lines))
		}
		if !maxRecv.Equal(d(10)) {
			t.Fatalf("expected maxRecv=10, got %s", maxRecv)
		}
	})

	t.Run("unpicked blocks receipt", func(t *testing.T) {
		boms := []model.MfgOrderBom{
			{ID: uuid.New(), LineNo: 1, ChildItemID: uuid.New(), RequiredQty: d(20), QtyPer: d(2), IssuedQty: d(0), ReturnedQty: d(0)},
		}
		lines, maxRecv, hasBom, ok := EvaluateReceiptMaterialMatch(order, boms, decimal.Zero, d(1))
		if !hasBom || ok {
			t.Fatalf("expected unpicked to fail, hasBom=%v ok=%v", hasBom, ok)
		}
		if !maxRecv.IsZero() {
			t.Fatalf("expected maxRecv=0, got %s", maxRecv)
		}
		if !lines[0].NeedQty.Equal(d(2)) || !lines[0].ShortageQty.Equal(d(2)) || lines[0].Satisfied {
			t.Fatalf("unexpected line: %+v", lines[0])
		}
		err := formatMaterialShortageErr(lines)
		if err == nil || !strings.Contains(err.Error(), "领用物料库存不足") {
			t.Fatalf("expected clear shortage error, got %v", err)
		}
	})

	t.Run("partial pick supports batch receipt and blocks overflow", func(t *testing.T) {
		// 计划 10 件：子件 A 需 20 已领 10（可做 5 件），子件 B 需 30 已领 12（可做 4 件） -> 最大可入 4 件
		boms := []model.MfgOrderBom{
			{ID: uuid.New(), LineNo: 1, ChildItemID: uuid.New(), RequiredQty: d(20), QtyPer: d(2), IssuedQty: d(10), ReturnedQty: d(0)},
			{ID: uuid.New(), LineNo: 2, ChildItemID: uuid.New(), RequiredQty: d(30), QtyPer: d(3), IssuedQty: d(12), ReturnedQty: d(0)},
		}
		// 第 1 批入 3 件：允许
		_, maxRecv, _, ok := EvaluateReceiptMaterialMatch(order, boms, decimal.Zero, d(3))
		if !ok || !maxRecv.Equal(d(4)) {
			t.Fatalf("expected first batch 3 to pass with maxRecv=4, ok=%v maxRecv=%s", ok, maxRecv)
		}
		// 第 2 批再入 2 件（累计 5 件 > 4 件）：子件 B 缺口 3，拒绝
		lines, maxRecv2, _, ok2 := EvaluateReceiptMaterialMatch(order, boms, d(3), d(2))
		if ok2 || !maxRecv2.Equal(d(1)) {
			t.Fatalf("expected second batch 2 to fail with maxRecv=1, ok=%v maxRecv=%s", ok2, maxRecv2)
		}
		if !lines[0].Satisfied || lines[1].Satisfied || !lines[1].ShortageQty.Equal(d(3)) {
			t.Fatalf("unexpected batch2 lines: %+v", lines)
		}
	})

	t.Run("return reduces net issued qty", func(t *testing.T) {
		// 已领 10 已退 4 -> 净已领 6，仅可支撑 3 件
		boms := []model.MfgOrderBom{
			{ID: uuid.New(), LineNo: 1, ChildItemID: uuid.New(), RequiredQty: d(20), QtyPer: d(2), IssuedQty: d(10), ReturnedQty: d(4)},
		}
		_, maxRecv, _, ok := EvaluateReceiptMaterialMatch(order, boms, decimal.Zero, d(4))
		if ok || !maxRecv.Equal(d(3)) {
			t.Fatalf("expected net issued 6 to cap at 3, ok=%v maxRecv=%s", ok, maxRecv)
		}
	})

	t.Run("repeating decimal ratio no rounding drift", func(t *testing.T) {
		ord3 := model.MfgOrder{PlanQty: d(3)}
		boms := []model.MfgOrderBom{
			{ID: uuid.New(), LineNo: 1, ChildItemID: uuid.New(), RequiredQty: d(1), IssuedQty: d(1)},
		}
		// 分 3 批各入 1 件，最后 1 批累计 3 件需 1.000000 <= 1，应放行
		_, _, _, ok1 := EvaluateReceiptMaterialMatch(ord3, boms, d(0), d(1))
		_, _, _, ok2 := EvaluateReceiptMaterialMatch(ord3, boms, d(1), d(1))
		_, _, _, ok3 := EvaluateReceiptMaterialMatch(ord3, boms, d(2), d(1))
		if !ok1 || !ok2 || !ok3 {
			t.Fatalf("expected all 3 batches to pass, got %v %v %v", ok1, ok2, ok3)
		}
	})

	t.Run("zero good qty with scrap does not block", func(t *testing.T) {
		boms := []model.MfgOrderBom{
			{ID: uuid.New(), LineNo: 1, ChildItemID: uuid.New(), RequiredQty: d(20), IssuedQty: d(0)},
		}
		_, _, _, ok := EvaluateReceiptMaterialMatch(order, boms, decimal.Zero, decimal.Zero)
		if !ok {
			t.Fatal("expected zero incoming good qty not to fail")
		}
	})
}
