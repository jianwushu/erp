package service

import (
	"testing"

	"base-admin/pkg/erpkit/pricing"
	"github.com/shopspring/decimal"
)

func TestCoreSalPricing(t *testing.T) {
	res, err := pricing.CalcLine(pricing.LineInput{
		Qty:          decimal.NewFromInt(10),
		PriceWithTax: decimal.NewFromInt(113),
		TaxRate:      decimal.NewFromInt(13),
	}, true, decimal.NewFromInt(1))
	if err != nil {
		t.Fatalf("pricing.CalcLine failed: %v", err)
	}
	if !res.Amount.Equal(decimal.NewFromInt(1000)) || !res.AmountWithTax.Equal(decimal.NewFromInt(1130)) {
		t.Fatalf("unexpected calc result: %+v", res)
	}
}
