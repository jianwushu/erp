package engine

import (
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// ParseDecimal 将任意标量值解析为精确有理数 *big.Rat，避免 float64 舍入误差。
func ParseDecimal(v any) (*big.Rat, bool) {
	if v == nil {
		return nil, false
	}
	switch x := v.(type) {
	case *big.Rat:
		if x == nil {
			return nil, false
		}
		return new(big.Rat).Set(x), true
	case int:
		return big.NewRat(int64(x), 1), true
	case int32:
		return big.NewRat(int64(x), 1), true
	case int64:
		return big.NewRat(x, 1), true
	case uint:
		return new(big.Rat).SetInt(new(big.Int).SetUint64(uint64(x))), true
	case uint64:
		return new(big.Rat).SetInt(new(big.Int).SetUint64(x)), true
	case float32:
		s := strconv.FormatFloat(float64(x), 'f', -1, 32)
		r, ok := new(big.Rat).SetString(s)
		return r, ok
	case float64:
		s := strconv.FormatFloat(x, 'f', -1, 64)
		r, ok := new(big.Rat).SetString(s)
		return r, ok
	case json.Number:
		r, ok := new(big.Rat).SetString(strings.TrimSpace(x.String()))
		return r, ok
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return nil, false
		}
		r, ok := new(big.Rat).SetString(s)
		return r, ok
	default:
		s := strings.TrimSpace(fmt.Sprint(v))
		if s == "" {
			return nil, false
		}
		r, ok := new(big.Rat).SetString(s)
		return r, ok
	}
}

// FormatDecimal 将 *big.Rat 按指定小数位四舍五入格式化为十进制字符串。
func FormatDecimal(r *big.Rat, precision int) string {
	if r == nil {
		return "0"
	}
	if precision < 0 {
		precision = 2
	}
	if precision > 8 {
		precision = 8
	}
	return r.FloatString(precision)
}

// RatToJSONNumber 将精确十进制字符串转为 json.Number（JSON 序列化输出为数值字面量且无浮点误差）。
func RatToJSONNumber(r *big.Rat, precision int) json.Number {
	return json.Number(FormatDecimal(r, precision))
}
