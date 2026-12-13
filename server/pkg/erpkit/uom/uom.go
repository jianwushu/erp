package uom

import (
	"errors"

	"github.com/shopspring/decimal"

	"base-admin/pkg/erpkit/money"
)

var ErrInvalidRate = errors.New("uom conversion rate must be positive")

// ToBase 将单据单位数量换算为基本单位数量：baseQty = qty * rate（1 辅助单位 = rate 基本单位）。
func ToBase(qty, rate decimal.Decimal, basePrecision int32) (decimal.Decimal, error) {
	if !rate.GreaterThan(decimal.Zero) {
		return decimal.Zero, ErrInvalidRate
	}
	return money.RoundQty(qty.Mul(rate), basePrecision), nil
}

// FromBase 将基本单位数量换算为目标辅助单位数量：qty = baseQty / rate。
func FromBase(baseQty, rate decimal.Decimal, targetPrecision int32) (decimal.Decimal, error) {
	if !rate.GreaterThan(decimal.Zero) {
		return decimal.Zero, ErrInvalidRate
	}
	return money.RoundQty(baseQty.Div(rate), targetPrecision), nil
}
