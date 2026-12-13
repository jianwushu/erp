package service

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestCalculateSupplierScore_FullAndGrades(t *testing.T) {
	w := DefaultSupplierScoreWeights()
	evalAvg := decimal.NewFromInt(92)
	out := CalculateSupplierScore(SupplierScoreInput{
		ReceiptLines:     10,
		OnTimeLines:      9,
		ReceiptQty:       decimal.NewFromInt(100),
		QualityReturnQty: decimal.NewFromInt(2),
		QuoteCount:       5,
		WinCount:         4,
		EvalAvg:          &evalAvg,
		IncidentDeduct:   decimal.NewFromInt(0),
	}, w)

	// 90*0.30=27, 98*0.25=24.5, 80*0.15=12, 92*0.30=27.6 => 91.10 (Grade A)
	if out.OnTimeRate.StringFixed(2) != "90.00" {
		t.Fatalf("expected onTimeRate 90.00, got %s", out.OnTimeRate.StringFixed(2))
	}
	if out.QualityRate.StringFixed(2) != "98.00" {
		t.Fatalf("expected qualityRate 98.00, got %s", out.QualityRate.StringFixed(2))
	}
	if out.TotalScore.StringFixed(2) != "91.10" {
		t.Fatalf("expected totalScore 91.10, got %s", out.TotalScore.StringFixed(2))
	}
	if out.Grade != "A" {
		t.Fatalf("expected grade A, got %s", out.Grade)
	}
}

func TestCalculateSupplierScore_IncidentDeductAndFloor(t *testing.T) {
	w := DefaultSupplierScoreWeights()
	evalAvg := decimal.NewFromInt(50)
	out := CalculateSupplierScore(SupplierScoreInput{
		ReceiptLines:     4,
		OnTimeLines:      2,
		ReceiptQty:       decimal.NewFromInt(100),
		QualityReturnQty: decimal.NewFromInt(40),
		QuoteCount:       4,
		WinCount:         1,
		EvalAvg:          &evalAvg,
		IncidentDeduct:   decimal.NewFromInt(30),
	}, w)

	// 50*0.30=15, 60*0.25=15, 25*0.15=3.75, 50*0.30=15 => 48.75 - 30 = 18.75 (Grade D)
	if out.TotalScore.StringFixed(2) != "18.75" {
		t.Fatalf("expected totalScore 18.75, got %s", out.TotalScore.StringFixed(2))
	}
	if out.Grade != "D" {
		t.Fatalf("expected grade D, got %s", out.Grade)
	}

	// 扣分超额不低于 0
	outZero := CalculateSupplierScore(SupplierScoreInput{
		IncidentDeduct: decimal.NewFromInt(999),
	}, w)
	if !outZero.TotalScore.IsZero() || outZero.Grade != "D" {
		t.Fatalf("expected 0/D, got %s/%s", outZero.TotalScore, outZero.Grade)
	}
}
