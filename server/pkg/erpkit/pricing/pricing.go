package pricing

import (
	"errors"

	"github.com/shopspring/decimal"

	"base-admin/pkg/erpkit/money"
)

var (
	ErrInvalidExchangeRate = errors.New("exchange rate must be positive")
	ErrInvalidTaxRate      = errors.New("tax rate must be non-negative")
	ErrInvalidDiscountRate = errors.New("discount rate must be between 0 and 100")
)

// LineInput 单行价税计算输入（对齐 docs/10-核心机制/11-数据一致性总则.md §6）。
type LineInput struct {
	Qty          decimal.Decimal `json:"qty"`
	Price        decimal.Decimal `json:"price"`        // 未税单价（TaxIncluded=false 时使用）
	PriceWithTax decimal.Decimal `json:"priceWithTax"` // 含税单价（TaxIncluded=true 时使用）
	TaxRate      decimal.Decimal `json:"taxRate"`      // 百分数，如 13 表示 13%
	DiscountRate decimal.Decimal `json:"discountRate"` // 百分数，如 10 表示折扣 10%（即 9 折）
}

// LineResult 单行价税计算输出。
type LineResult struct {
	Qty                decimal.Decimal `json:"qty"`
	Price              decimal.Decimal `json:"price"`
	PriceWithTax       decimal.Decimal `json:"priceWithTax"`
	TaxRate            decimal.Decimal `json:"taxRate"`
	DiscountRate       decimal.Decimal `json:"discountRate"`
	Amount             decimal.Decimal `json:"amount"`
	TaxAmount          decimal.Decimal `json:"taxAmount"`
	AmountWithTax      decimal.Decimal `json:"amountWithTax"`
	AmountLocal        decimal.Decimal `json:"amountLocal"`
	TaxAmountLocal     decimal.Decimal `json:"taxAmountLocal"`
	AmountWithTaxLocal decimal.Decimal `json:"amountWithTaxLocal"`
}

// DocInput 整单价税计算输入。
type DocInput struct {
	TaxIncluded         bool             `json:"taxIncluded"`
	ExchangeRate        decimal.Decimal  `json:"exchangeRate"`                  // 本位币填 0 或 1，默认 1
	TargetAmountWithTax *decimal.Decimal `json:"targetAmountWithTax,omitempty"` // 可选整单改价目标含税总额，按行比例分摊、末行担尾差
	Lines               []LineInput      `json:"lines"`
}

// DocResult 整单价税计算输出（满足不变式 I6/I7：头金额 = ∑行金额，每行 amount + taxAmount = amountWithTax）。
type DocResult struct {
	Lines              []LineResult    `json:"lines"`
	Amount             decimal.Decimal `json:"amount"`
	TaxAmount          decimal.Decimal `json:"taxAmount"`
	AmountWithTax      decimal.Decimal `json:"amountWithTax"`
	AmountLocal        decimal.Decimal `json:"amountLocal"`
	TaxAmountLocal     decimal.Decimal `json:"taxAmountLocal"`
	AmountWithTaxLocal decimal.Decimal `json:"amountWithTaxLocal"`
}

// CalcLine 计算单行价税（不含整单分摊）。
func CalcLine(in LineInput, taxIncluded bool, exchangeRate decimal.Decimal) (LineResult, error) {
	if exchangeRate.IsZero() {
		exchangeRate = money.One
	}
	if !exchangeRate.GreaterThan(decimal.Zero) {
		return LineResult{}, ErrInvalidExchangeRate
	}
	if in.TaxRate.IsNegative() {
		return LineResult{}, ErrInvalidTaxRate
	}
	if in.DiscountRate.IsNegative() || in.DiscountRate.GreaterThan(money.Hundred) {
		return LineResult{}, ErrInvalidDiscountRate
	}

	discountFactor := money.One.Sub(in.DiscountRate.Div(money.Hundred))
	taxFactor := money.One.Add(in.TaxRate.Div(money.Hundred))

	var amount, taxAmount, amountWithTax, price, priceWithTax decimal.Decimal

	if taxIncluded {
		priceWithTax = money.RoundPrice(in.PriceWithTax)
		amountWithTax = money.RoundAmount(in.Qty.Mul(in.PriceWithTax).Mul(discountFactor))
		amount = money.RoundAmount(amountWithTax.Div(taxFactor))
		taxAmount = amountWithTax.Sub(amount)
		if !in.Qty.IsZero() {
			price = money.RoundPrice(amount.Div(in.Qty))
		}
	} else {
		price = money.RoundPrice(in.Price)
		amount = money.RoundAmount(in.Qty.Mul(in.Price).Mul(discountFactor))
		taxAmount = money.RoundAmount(amount.Mul(in.TaxRate).Div(money.Hundred))
		amountWithTax = amount.Add(taxAmount)
		if !in.Qty.IsZero() {
			priceWithTax = money.RoundPrice(amountWithTax.Div(in.Qty))
		}
	}

	return withLocal(LineResult{
		Qty:           in.Qty,
		Price:         price,
		PriceWithTax:  priceWithTax,
		TaxRate:       in.TaxRate,
		DiscountRate:  in.DiscountRate,
		Amount:        amount,
		TaxAmount:     taxAmount,
		AmountWithTax: amountWithTax,
	}, exchangeRate), nil
}

// CalcDoc 计算整单价税（先算各行，若有整单改价则按行含税额比例分摊且末行担尾差，最后头由行严格求和）。
func CalcDoc(in DocInput) (DocResult, error) {
	fx := in.ExchangeRate
	if fx.IsZero() {
		fx = money.One
	}
	if !fx.GreaterThan(decimal.Zero) {
		return DocResult{}, ErrInvalidExchangeRate
	}

	lines := make([]LineResult, len(in.Lines))
	sumWithTax := decimal.Zero
	for i, li := range in.Lines {
		r, err := CalcLine(li, in.TaxIncluded, fx)
		if err != nil {
			return DocResult{}, err
		}
		lines[i] = r
		sumWithTax = sumWithTax.Add(r.AmountWithTax)
	}

	// 整单改价 / 整单折扣分摊：按原行 amountWithTax 比例分摊，末行承担尾差，再按含税公式重算各行
	if in.TargetAmountWithTax != nil && len(lines) > 0 && !sumWithTax.IsZero() {
		target := money.RoundAmount(*in.TargetAmountWithTax)
		allocated := decimal.Zero
		lastNonZero := len(lines) - 1
		for i := len(lines) - 1; i >= 0; i-- {
			if !lines[i].AmountWithTax.IsZero() {
				lastNonZero = i
				break
			}
		}
		for i := range lines {
			var lineTarget decimal.Decimal
			if i == lastNonZero {
				lineTarget = target.Sub(allocated)
			} else {
				lineTarget = money.RoundAmount(target.Mul(lines[i].AmountWithTax).Div(sumWithTax))
				allocated = allocated.Add(lineTarget)
			}
			taxFactor := money.One.Add(lines[i].TaxRate.Div(money.Hundred))
			amt := money.RoundAmount(lineTarget.Div(taxFactor))
			tax := lineTarget.Sub(amt)
			var p, pwt decimal.Decimal
			if !lines[i].Qty.IsZero() {
				p = money.RoundPrice(amt.Div(lines[i].Qty))
				pwt = money.RoundPrice(lineTarget.Div(lines[i].Qty))
			}
			lines[i] = withLocal(LineResult{
				Qty:           lines[i].Qty,
				Price:         p,
				PriceWithTax:  pwt,
				TaxRate:       lines[i].TaxRate,
				DiscountRate:  lines[i].DiscountRate,
				Amount:        amt,
				TaxAmount:     tax,
				AmountWithTax: lineTarget,
			}, fx)
		}
	}

	res := DocResult{Lines: lines}
	for _, r := range lines {
		res.Amount = res.Amount.Add(r.Amount)
		res.TaxAmount = res.TaxAmount.Add(r.TaxAmount)
		res.AmountWithTax = res.AmountWithTax.Add(r.AmountWithTax)
		res.AmountLocal = res.AmountLocal.Add(r.AmountLocal)
		res.TaxAmountLocal = res.TaxAmountLocal.Add(r.TaxAmountLocal)
		res.AmountWithTaxLocal = res.AmountWithTaxLocal.Add(r.AmountWithTaxLocal)
	}
	return res, nil
}

func withLocal(r LineResult, fx decimal.Decimal) LineResult {
	r.AmountWithTaxLocal = money.RoundAmount(r.AmountWithTax.Mul(fx))
	r.AmountLocal = money.RoundAmount(r.Amount.Mul(fx))
	r.TaxAmountLocal = r.AmountWithTaxLocal.Sub(r.AmountLocal)
	return r
}
