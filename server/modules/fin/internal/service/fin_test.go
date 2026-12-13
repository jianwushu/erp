package service

import (
	"testing"

	"base-admin/modules/fin/model"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestValidateVoucherBalance(t *testing.T) {
	okItems := []model.FinVoucherItem{
		{AccountCode: "1403", Direction: "debit", DebitAmount: decimal.NewFromInt(1000)},
		{AccountCode: "2221.01", Direction: "debit", DebitAmount: decimal.NewFromInt(130)},
		{AccountCode: "2202", Direction: "credit", CreditAmount: decimal.NewFromInt(1130)},
	}
	d, c, err := ValidateVoucherBalance(okItems)
	if err != nil {
		t.Fatalf("expected balanced, got err: %v", err)
	}
	if d.StringFixed(2) != "1130.00" || c.StringFixed(2) != "1130.00" {
		t.Fatalf("unexpected totals: %s / %s", d, c)
	}

	badItems := []model.FinVoucherItem{
		{AccountCode: "1403", Direction: "debit", DebitAmount: decimal.NewFromInt(1000)},
		{AccountCode: "2202", Direction: "credit", CreditAmount: decimal.NewFromInt(1130)},
	}
	if _, _, err := ValidateVoucherBalance(badItems); err == nil {
		t.Fatalf("expected unbalanced error, got nil")
	}
}

func TestBuildVoucherEntries_APTemplate(t *testing.T) {
	entries := []VoucherTplEntry{
		{Direction: "debit", AccountCode: "1403", AccountName: "原材料", AmountExpr: "amount"},
		{Direction: "debit", AccountCode: "2221.01", AccountName: "进项税", AmountExpr: "tax_amount"},
		{Direction: "credit", AccountCode: "2202", AccountName: "应付账款", AmountExpr: "amount_with_tax", AuxPartner: true},
	}
	pid := uuid.New()
	items, d, c, err := BuildVoucherEntries(entries, map[string]decimal.Decimal{
		"amount":          decimal.RequireFromString("1000.00"),
		"tax_amount":      decimal.RequireFromString("130.00"),
		"amount_with_tax": decimal.RequireFromString("1130.00"),
	}, "采购入库应付", "supplier", &pid, "华南精密", "AP202612120001")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(items) != 3 || d.StringFixed(2) != "1130.00" || c.StringFixed(2) != "1130.00" {
		t.Fatalf("unexpected build result: len=%d d=%s c=%s", len(items), d, c)
	}
	if items[2].AuxPartnerName != "华南精密" {
		t.Fatalf("expected aux partner name, got %q", items[2].AuxPartnerName)
	}
}

func TestPlanFIFOSettlementAndInvariantI10(t *testing.T) {
	id1, id2, id3 := uuid.New(), uuid.New(), uuid.New()
	plans := PlanFIFOSettlement(decimal.RequireFromString("1500.00"), []FIFOCandidate{
		{ID: id1, Balance: decimal.RequireFromString("800.00")},
		{ID: id2, Balance: decimal.RequireFromString("1000.00")},
		{ID: id3, Balance: decimal.RequireFromString("500.00")},
	})
	if len(plans) != 2 {
		t.Fatalf("expected 2 FIFO allocations, got %d", len(plans))
	}
	if plans[0].TargetID != id1 || plans[0].Amount.StringFixed(2) != "800.00" {
		t.Fatalf("unexpected plan[0]: %+v", plans[0])
	}
	if plans[1].TargetID != id2 || plans[1].Amount.StringFixed(2) != "700.00" {
		t.Fatalf("unexpected plan[1]: %+v", plans[1])
	}

	if err := AssertBalanceInvariant(
		decimal.RequireFromString("1000.00"),
		decimal.RequireFromString("700.00"),
		decimal.RequireFromString("300.00"),
	); err != nil {
		t.Fatalf("invariant I10 should pass: %v", err)
	}
	if err := AssertBalanceInvariant(
		decimal.RequireFromString("1000.00"),
		decimal.RequireFromString("700.00"),
		decimal.RequireFromString("299.00"),
	); err == nil {
		t.Fatalf("invariant I10 should fail on mismatch")
	}
}
