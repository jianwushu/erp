package service

import (
	"testing"

	"base-admin/modules/scm/mfg/model"
	"github.com/shopspring/decimal"
)

func TestAssertPickReversible(t *testing.T) {
	bom := model.MfgOrderBom{
		IssuedQty:   decimal.NewFromInt(10),
		ReturnedQty: decimal.NewFromInt(2),
	}
	// 已领 10 已退 2，反审核 8 后净已领 2 >= 已退 2，允许
	if err := assertPickReversible(bom, decimal.NewFromInt(8)); err != nil {
		t.Fatalf("expected reversible, got %v", err)
	}
	// 反审核 9 后净已领 1 < 已退 2，拒绝
	if err := assertPickReversible(bom, decimal.NewFromInt(9)); err == nil {
		t.Fatal("expected error when reversing pick makes net issued below returned")
	}
	// 无数量行不拦截
	if err := assertPickReversible(bom, decimal.Zero); err != nil {
		t.Fatalf("expected zero qty to pass, got %v", err)
	}
}

func TestCheckReturnableQty(t *testing.T) {
	bom := model.MfgOrderBom{
		IssuedQty:   decimal.NewFromInt(10),
		ReturnedQty: decimal.NewFromInt(2),
	}
	if err := checkReturnableQty(bom, decimal.NewFromInt(8)); err != nil {
		t.Fatalf("expected returnable qty 8, got %v", err)
	}
	if err := checkReturnableQty(bom, decimal.NewFromInt(9)); err == nil {
		t.Fatal("expected error when return exceeds issued-returned")
	}
}

func TestCalcReserveRestore(t *testing.T) {
	d := decimal.NewFromInt
	cases := []struct {
		name                                      string
		required, issued, shortage, reserved, qty decimal.Decimal
		want                                      decimal.Decimal
	}{
		// 足额预扣：领 4 后 reserved=6，反审核回补 4
		{"full reserve", d(10), d(0), d(0), d(6), d(4), d(4)},
		// 部分预扣：required=10 原 reserved=4 shortage=6，领 6 后 reserved=0，反审核只能回补 4
		{"partial shortage", d(10), d(0), d(6), d(0), d(6), d(4)},
		// 超领：原 reserved=0 shortage=10，超领 12 反审核不回补预扣
		{"over pick", d(10), d(0), d(10), d(0), d(12), d(0)},
		// 后续再预扣：领 2 后再补扣 4，反审核领料回补 2
		{"after re-reserve", d(10), d(0), d(2), d(6), d(2), d(2)},
		// 仍有已领量占用空间：无回补空间
		{"no room", d(10), d(5), d(5), d(0), d(3), d(0)},
	}
	for _, tc := range cases {
		got := calcReserveRestore(tc.required, tc.issued, tc.shortage, tc.reserved, tc.qty)
		if !got.Equal(tc.want) {
			t.Errorf("%s: expected %s, got %s", tc.name, tc.want, got)
		}
	}
}
