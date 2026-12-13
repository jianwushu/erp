package service

import (
	"context"
	"testing"
	"time"

	"base-admin/modules/bill/api"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestFormatBillCodeAndScopeKey(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 30, 0, 0, time.UTC)

	got := FormatBillCode("PO", "yyyyMMdd", 4, 1, now, nil)
	if got != "PO202612120001" {
		t.Fatalf("want PO202612120001, got %s", got)
	}

	gotVars := FormatBillCode("PO-{WH}-", "yyyyMM", 5, 42, now, map[string]string{"WH": "SZ"})
	if gotVars != "PO-SZ-20261200042" {
		t.Fatalf("want PO-SZ-20261200042, got %s", gotVars)
	}

	if k := computeScopeKey(ResetDay, now); k != "20261212" {
		t.Fatalf("ResetDay want 20261212, got %s", k)
	}
	if k := computeScopeKey(ResetMonth, now); k != "202612" {
		t.Fatalf("ResetMonth want 202612, got %s", k)
	}
	if k := computeScopeKey(ResetYear, now); k != "2026" {
		t.Fatalf("ResetYear want 2026, got %s", k)
	}
	if k := computeScopeKey(ResetNever, now); k != "ALL" {
		t.Fatalf("ResetNever want ALL, got %s", k)
	}
}

func TestCheckOverTolerance(t *testing.T) {
	qty := decimal.RequireFromString("100")
	// 0% 容差
	if maxA, exceeded := CheckOverTolerance(qty, decimal.RequireFromString("100"), decimal.Zero); exceeded || !maxA.Equal(qty) {
		t.Fatalf("exact qty should pass, max=%s exceeded=%v", maxA, exceeded)
	}
	if _, exceeded := CheckOverTolerance(qty, decimal.RequireFromString("100.0001"), decimal.Zero); !exceeded {
		t.Fatalf("exceeding 0%% tolerance should fail")
	}
	// 5% 容差
	if maxA, exceeded := CheckOverTolerance(qty, decimal.RequireFromString("105"), decimal.RequireFromString("5")); exceeded || !maxA.Equal(decimal.RequireFromString("105")) {
		t.Fatalf("105 within 5%% tolerance should pass, max=%s exceeded=%v", maxA, exceeded)
	}
	if _, exceeded := CheckOverTolerance(qty, decimal.RequireFromString("105.01"), decimal.RequireFromString("5")); !exceeded {
		t.Fatalf("105.01 exceeding 5%% tolerance should fail")
	}
}

func TestValidateParamValue(t *testing.T) {
	if err := ValidateParamValue("bool", "true", nil); err != nil {
		t.Fatalf("bool true failed: %v", err)
	}
	if err := ValidateParamValue("bool", "yes", nil); err == nil {
		t.Fatal("bool yes should fail")
	}
	if err := ValidateParamValue("int", "3", nil); err != nil {
		t.Fatalf("int 3 failed: %v", err)
	}
	if err := ValidateParamValue("int", "3.5", nil); err == nil {
		t.Fatal("int 3.5 should fail")
	}
	if err := ValidateParamValue("decimal", "10000.50", nil); err != nil {
		t.Fatalf("decimal failed: %v", err)
	}
	if err := ValidateParamValue("enum", "warn", []string{"off", "warn", "block"}); err != nil {
		t.Fatalf("enum warn failed: %v", err)
	}
	if err := ValidateParamValue("enum", "invalid", []string{"off", "warn", "block"}); err == nil {
		t.Fatal("enum invalid should fail")
	}
}

func TestEvalBizCondition(t *testing.T) {
	vars := map[string]any{
		"amount":   15000.5,
		"priority": "high",
		"approved": true,
	}
	cases := []struct {
		expr string
		want bool
	}{
		{"", true},
		{"amount >= 10000", true},
		{"amount > 20000", false},
		{"priority == 'high' && amount >= 10000", true},
		{"priority != 'low' && approved == true", true},
		{"priority == 'low'", false},
	}
	for _, tc := range cases {
		if got := EvalBizCondition(tc.expr, vars); got != tc.want {
			t.Errorf("EvalBizCondition(%q) = %v, want %v", tc.expr, got, tc.want)
		}
	}
}

func TestNextOutboxBackoff(t *testing.T) {
	if d := NextOutboxBackoff(1); d != 5*time.Second {
		t.Fatalf("retry 1 want 5s, got %v", d)
	}
	if d := NextOutboxBackoff(2); d != 30*time.Second {
		t.Fatalf("retry 2 want 30s, got %v", d)
	}
	if d := NextOutboxBackoff(8); d != 4*time.Hour {
		t.Fatalf("retry 8 want 4h, got %v", d)
	}
	if d := NextOutboxBackoff(99); d != 4*time.Hour {
		t.Fatalf("retry 99 cap want 4h, got %v", d)
	}
}

func TestLifecycleMCPGuard(t *testing.T) {
	svc := New(nil)
	docID := uuid.New()
	svc.RegisterBillType(api.BillTypeSpec{
		BillType: "pur_order",
		Name:     "采购订单",
		LoadState: func(_ context.Context, _ uuid.UUID, _ bool) (*api.BillState, error) {
			return &api.BillState{
				ID:            docID,
				BillNo:        "PO202612120001",
				BillDate:      time.Now(),
				DocStatus:     docstate.Draft,
				SourceChannel: docstate.ChannelMCP,
				AIConfirmed:   false,
			}, nil
		},
		UpdateState: func(_ context.Context, _ uuid.UUID, _ api.StatePatch) error {
			return nil
		},
	})

	// 1. MCP 身份禁止直接提交
	if _, err := svc.Submit(context.Background(), api.ActionReq{
		BillType:    "pur_order",
		BillID:      docID,
		IsMCPCaller: true,
	}); err == nil {
		t.Fatal("MCP caller submit should be forbidden")
	}

	// 2. AI/MCP 草稿未人工确认时禁止提交
	if _, err := svc.Submit(context.Background(), api.ActionReq{
		BillType:    "pur_order",
		BillID:      docID,
		IsMCPCaller: false,
	}); err == nil {
		t.Fatal("unconfirmed MCP draft submit should fail")
	}
}

func TestBuiltinConvertRulesAndPurParams(t *testing.T) {
	rules := BuiltinConvertRules()
	if len(rules) != 11 {
		t.Fatalf("expected 11 builtin convert rules, got %d", len(rules))
	}
	seen := make(map[string]bool, len(rules))
	for _, r := range rules {
		if r.RuleCode == "" || seen[r.RuleCode] {
			t.Fatalf("invalid or duplicate convert rule: %+v", r)
		}
		seen[r.RuleCode] = true
	}

	requiredParams := []string{
		"pur.compare.amount_threshold",
		"pur.compare.min_quotes",
		"pur.compare.enforce",
		"pur.compare.weight_price",
		"pur.compare.weight_lead",
		"pur.compare.weight_credit",
	}
	for _, key := range requiredParams {
		if _, ok := lookupBuiltinParam(key); !ok {
			t.Errorf("missing builtin param: %s", key)
		}
	}
}
