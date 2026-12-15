package service

import (
	"testing"

	purapi "base-admin/modules/scm/pur/api"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func d(s string) decimal.Decimal {
	return decimal.RequireFromString(s)
}

func TestCalcCompositeScore(t *testing.T) {
	s1 := CalcCompositeScore(d("100"), d("100"), 5, 5, d("90"), decimal.Zero, decimal.Zero, decimal.Zero)
	if !s1.Equal(d("98")) {
		t.Fatalf("expected 98, got %s", s1)
	}
	s2 := CalcCompositeScore(d("125"), d("100"), 10, 5, d("100"), d("60"), d("20"), d("20"))
	if !s2.Equal(d("78")) {
		t.Fatalf("expected 78, got %s", s2)
	}
}

func TestPurPriceMasking(t *testing.T) {
	resp := &purapi.PriceCandidatesResp{
		Items: []purapi.ItemPriceCandidates{
			{
				ItemID:       uuid.New(),
				RefPurPrice:  decPtr(d("100")),
				RefAmount:    decPtr(d("1000")),
				RefAmountTax: decPtr(d("1130")),
				Candidates: []purapi.SupplierPriceCandidate{
					{
						SupplierID:    uuid.New(),
						Price:         decPtr(d("95")),
						PriceWithTax:  decPtr(d("107.35")),
						Amount:        decPtr(d("950")),
						TaxAmount:     decPtr(d("123.5")),
						AmountWithTax: decPtr(d("1073.5")),
					},
				},
			},
		},
		LowestPlan: purapi.CostPlanTotals{
			Amount:        decPtr(d("950")),
			TaxAmount:     decPtr(d("123.5")),
			AmountWithTax: decPtr(d("1073.5")),
		},
	}

	mask.ApplyWithChecker(resp, func(code string) bool { return false }, false, mask.S3)
	if resp.Items[0].RefPurPrice != nil || resp.Items[0].Candidates[0].Price != nil || resp.Items[0].Candidates[0].AmountWithTax != nil || resp.LowestPlan.AmountWithTax != nil {
		t.Fatalf("expected pur price fields to be masked when lacking erp:field:pur_price")
	}
}
