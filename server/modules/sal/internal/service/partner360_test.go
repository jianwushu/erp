package service

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestCalculateCustomerScore_WithFin(t *testing.T) {
	w := DefaultCustomerScoreWeights()
	evalAvg := decimal.NewFromInt(90)
	out := CalculateCustomerScore(CustomerScoreInput{
		HasFinData:          true,
		PaymentOnTimeRate:   decimal.NewFromInt(95),
		OutboundQty:         decimal.NewFromInt(200),
		NonQualityReturnQty: decimal.NewFromInt(10),
		OrderCount:          10,
		CancelledCount:      1,
		EvalAvg:             &evalAvg,
	}, w)

	// 95*0.35=33.25, 95*0.20=19.00, 90*0.15=13.50, 90*0.30=27.00 => 92.75 (A)
	if out.TotalScore.StringFixed(2) != "92.75" {
		t.Fatalf("expected totalScore 92.75, got %s", out.TotalScore.StringFixed(2))
	}
	if out.Grade != "A" {
		t.Fatalf("expected grade A, got %s", out.Grade)
	}
}

func TestCalculateCustomerScore_WithoutFinReallocatesWeight(t *testing.T) {
	w := DefaultCustomerScoreWeights()
	evalAvg := decimal.NewFromInt(80)
	out := CalculateCustomerScore(CustomerScoreInput{
		HasFinData:          false,
		OutboundQty:         decimal.NewFromInt(100),
		NonQualityReturnQty: decimal.Zero,
		OrderCount:          10,
		CancelledCount:      0,
		EvalAvg:             &evalAvg,
		IncidentDeduct:      decimal.NewFromInt(5),
	}, w)

	// Without fin: payment 35 split into fulfill (+11.67 => 26.67) and eval (+23.33 => 53.33)
	// return 100*0.20=20, fulfill 100*0.2667=26.67, eval 80*0.5333=42.66 => 89.33 - 5 = 84.33 (B)
	if !out.PaymentScore.IsZero() {
		t.Fatalf("expected paymentScore 0 when HasFinData=false, got %s", out.PaymentScore)
	}
	if out.TotalScore.StringFixed(2) != "84.33" {
		t.Fatalf("expected totalScore 84.33, got %s", out.TotalScore.StringFixed(2))
	}
	if out.Grade != "B" {
		t.Fatalf("expected grade B, got %s", out.Grade)
	}
}
