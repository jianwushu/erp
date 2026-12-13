package pricing

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/shopspring/decimal"
)

type testVector struct {
	Name     string   `json:"name"`
	Input    DocInput `json:"input"`
	Expected struct {
		Amount             decimal.Decimal `json:"amount"`
		TaxAmount          decimal.Decimal `json:"taxAmount"`
		AmountWithTax      decimal.Decimal `json:"amountWithTax"`
		AmountLocal        decimal.Decimal `json:"amountLocal"`
		TaxAmountLocal     decimal.Decimal `json:"taxAmountLocal"`
		AmountWithTaxLocal decimal.Decimal `json:"amountWithTaxLocal"`
		Lines              []struct {
			Price         decimal.Decimal `json:"price"`
			PriceWithTax  decimal.Decimal `json:"priceWithTax"`
			Amount        decimal.Decimal `json:"amount"`
			TaxAmount     decimal.Decimal `json:"taxAmount"`
			AmountWithTax decimal.Decimal `json:"amountWithTax"`
		} `json:"lines"`
	} `json:"expected"`
}

func TestCalcDocSharedVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "vectors.json"))
	if err != nil {
		t.Fatalf("read vectors: %v", err)
	}
	var vectors []testVector
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatalf("unmarshal vectors: %v", err)
	}

	for _, tc := range vectors {
		t.Run(tc.Name, func(t *testing.T) {
			got, err := CalcDoc(tc.Input)
			if err != nil {
				t.Fatalf("CalcDoc failed: %v", err)
			}

			// 校验不变式 I6/I7
			var sumAmt, sumTax, sumWithTax decimal.Decimal
			for i, l := range got.Lines {
				if !l.Amount.Add(l.TaxAmount).Equal(l.AmountWithTax) {
					t.Fatalf("line %d invariant I7 violated: %s + %s != %s", i, l.Amount, l.TaxAmount, l.AmountWithTax)
				}
				if !l.AmountLocal.Add(l.TaxAmountLocal).Equal(l.AmountWithTaxLocal) {
					t.Fatalf("line %d local invariant violated", i)
				}
				sumAmt = sumAmt.Add(l.Amount)
				sumTax = sumTax.Add(l.TaxAmount)
				sumWithTax = sumWithTax.Add(l.AmountWithTax)
			}
			if !sumAmt.Equal(got.Amount) || !sumTax.Equal(got.TaxAmount) || !sumWithTax.Equal(got.AmountWithTax) {
				t.Fatalf("doc invariant I6 violated")
			}

			assertDecEq(t, "Amount", tc.Expected.Amount, got.Amount)
			assertDecEq(t, "TaxAmount", tc.Expected.TaxAmount, got.TaxAmount)
			assertDecEq(t, "AmountWithTax", tc.Expected.AmountWithTax, got.AmountWithTax)
			assertDecEq(t, "AmountLocal", tc.Expected.AmountLocal, got.AmountLocal)
			assertDecEq(t, "TaxAmountLocal", tc.Expected.TaxAmountLocal, got.TaxAmountLocal)
			assertDecEq(t, "AmountWithTaxLocal", tc.Expected.AmountWithTaxLocal, got.AmountWithTaxLocal)

			if len(got.Lines) != len(tc.Expected.Lines) {
				t.Fatalf("lines len: want %d, got %d", len(tc.Expected.Lines), len(got.Lines))
			}
			for i, wantLine := range tc.Expected.Lines {
				assertDecEq(t, "line.Price", wantLine.Price, got.Lines[i].Price)
				assertDecEq(t, "line.PriceWithTax", wantLine.PriceWithTax, got.Lines[i].PriceWithTax)
				assertDecEq(t, "line.Amount", wantLine.Amount, got.Lines[i].Amount)
				assertDecEq(t, "line.TaxAmount", wantLine.TaxAmount, got.Lines[i].TaxAmount)
				assertDecEq(t, "line.AmountWithTax", wantLine.AmountWithTax, got.Lines[i].AmountWithTax)
			}
		})
	}
}

func assertDecEq(t *testing.T, label string, want, got decimal.Decimal) {
	t.Helper()
	if !want.Equal(got) {
		t.Errorf("%s: want %s, got %s", label, want.String(), got.String())
	}
}
