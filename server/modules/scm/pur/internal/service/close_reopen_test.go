package service

import (
	"testing"

	"base-admin/modules/scm/pur/model"
)

func TestRequisitionOpenRemainQty(t *testing.T) {
	items := []model.PurRequisitionItem{
		{Qty: d("100"), LinkedQty: d("40"), Closed: false}, // 剩余 60
		{Qty: d("50"), LinkedQty: d("50"), Closed: false},  // 已全部转单，剩余 0
		{Qty: d("30"), LinkedQty: d("0"), Closed: true},    // 变更单取消行，不参与
		{Qty: d("20"), LinkedQty: d("10"), Closed: false},  // 剩余 10
	}
	got := requisitionOpenRemainQty(items)
	if !got.Equal(d("70")) {
		t.Fatalf("expected remain 70, got %s", got)
	}
	if got := requisitionOpenRemainQty([]model.PurRequisitionItem{{Qty: d("10"), LinkedQty: d("10")}}); got.IsPositive() {
		t.Fatalf("expected no remain when all converted, got %s", got)
	}
}

func TestOrderOpenRemainQtyFromItems(t *testing.T) {
	items := []model.PurOrderItem{
		{Qty: d("100"), LinkedQty: d("40"), Closed: false}, // 剩余 60
		{Qty: d("50"), LinkedQty: d("0"), Closed: true},    // 变更单取消行，不参与
		{Qty: d("20"), LinkedQty: d("20"), Closed: false},  // 已全部下推，剩余 0
	}
	got := orderOpenRemainQtyFromItems(items)
	if !got.Equal(d("60")) {
		t.Fatalf("expected remain 60, got %s", got)
	}
}

func TestEffectiveOrderCostQtyAmount(t *testing.T) {
	// 未关闭订单按订单全量
	qty, amt, ok := effectiveOrderCostQtyAmount(d("100"), d("40"), d("1000.00"), false)
	if !ok || !qty.Equal(d("100")) || !amt.Equal(d("1000.00")) {
		t.Fatalf("open order: unexpected qty=%s amt=%s ok=%v", qty, amt, ok)
	}
	// 已关闭部分执行：按实收数量及比例折算金额
	qty, amt, ok = effectiveOrderCostQtyAmount(d("100"), d("40"), d("1000.00"), true)
	if !ok || !qty.Equal(d("40")) || !amt.Equal(d("400.00")) {
		t.Fatalf("closed partial order: unexpected qty=%s amt=%s ok=%v", qty, amt, ok)
	}
	// 已关闭且未收货：剔除
	_, _, ok = effectiveOrderCostQtyAmount(d("100"), d("0"), d("1000.00"), true)
	if ok {
		t.Fatal("closed unexecuted order line should be excluded")
	}
}
