package money

import (
	"fmt"

	"github.com/shopspring/decimal"
)

// 全系统统一精度常量（对齐 91 §7）。
const (
	ScaleQty    int32 = 6
	ScalePrice  int32 = 6
	ScaleAmount int32 = 2
	ScaleRate   int32 = 4
	ScaleFx     int32 = 8
	ScaleUom    int32 = 8
)

var (
	Zero    = decimal.Zero
	One     = decimal.NewFromInt(1)
	Hundred = decimal.NewFromInt(100)
)

// RoundAmount 金额四舍五入保留 2 位小数（ROUND_HALF_UP）。
func RoundAmount(d decimal.Decimal) decimal.Decimal {
	return d.Round(ScaleAmount)
}

// RoundPrice 单价四舍五入保留 6 位小数。
func RoundPrice(d decimal.Decimal) decimal.Decimal {
	return d.Round(ScalePrice)
}

// RoundQty 按计量单位精度四舍五入（precision 钳制在 0~6）。
func RoundQty(d decimal.Decimal, precision int32) decimal.Decimal {
	if precision < 0 {
		precision = 0
	}
	if precision > ScaleQty {
		precision = ScaleQty
	}
	return d.Round(precision)
}

// TruncQty 按计量单位精度截位存储（对齐 91 §7）。
func TruncQty(d decimal.Decimal, precision int32) decimal.Decimal {
	if precision < 0 {
		precision = 0
	}
	if precision > ScaleQty {
		precision = ScaleQty
	}
	return d.Truncate(precision)
}

// Parse 解析字符串为 Decimal，空串返回 0。
func Parse(s string) (decimal.Decimal, error) {
	if s == "" {
		return Zero, nil
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return Zero, fmt.Errorf("invalid decimal %q: %w", s, err)
	}
	return d, nil
}

// MustParse 解析常量字符串（仅用于测试或编译期常量）。
func MustParse(s string) decimal.Decimal {
	d, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return d
}
