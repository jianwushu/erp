package engine

import (
	"fmt"
	"math/big"
	"strings"
	"unicode"

	wfapi "base-admin/modules/workflow/api"
)

// ValidateFormula 校验受限白名单算术公式语法（仅允许标识符、数字、+ - * / 与括号）。
func ValidateFormula(expr string, allowedVars map[string]bool) error {
	p := newFormulaParser(expr, func(ident string) (*big.Rat, error) {
		if allowedVars != nil && !allowedVars[ident] {
			return nil, fmt.Errorf("未知列变量 %q", ident)
		}
		return big.NewRat(1, 1), nil
	})
	if _, err := p.parse(); err != nil {
		return err
	}
	return nil
}

// EvalFormula 使用 *big.Rat 精确求值受限算术公式（零 float 误差）。
func EvalFormula(expr string, row map[string]any) (*big.Rat, error) {
	p := newFormulaParser(expr, func(ident string) (*big.Rat, error) {
		v, ok := row[ident]
		if !ok || v == nil || strings.TrimSpace(fmt.Sprint(v)) == "" {
			return big.NewRat(0, 1), nil
		}
		r, ok := ParseDecimal(v)
		if !ok {
			return nil, fmt.Errorf("字段 %q 不是有效数值: %v", ident, v)
		}
		return r, nil
	})
	return p.parse()
}

// RecomputeFormData 按表单 Schema 在服务端用精确十进制复算所有明细行公式与 sumFrom 汇总字段，
// 并校验明细行上下限。直接就地更新并返回规范化后的 formData。
func RecomputeFormData(schema []wfapi.FormField, formData map[string]any) (map[string]any, error) {
	if formData == nil {
		formData = map[string]any{}
	}
	subtableSums := make(map[string]*big.Rat) // "items.subtotal" -> total

	for _, f := range schema {
		if f.Type != "subtable" {
			continue
		}
		rows := toRowSlice(formData[f.Key])
		maxRows := f.MaxRows
		if maxRows <= 0 {
			maxRows = 200
		}
		if f.MinRows > 0 && len(rows) < f.MinRows {
			return nil, fmt.Errorf("明细「%s」至少需要填写 %d 行", f.Label, f.MinRows)
		}
		if len(rows) > maxRows {
			return nil, fmt.Errorf("明细「%s」最多允许 %d 行", f.Label, maxRows)
		}

		// 计算每行的行内公式，并累加各数值列汇总
		outRows := make([]map[string]any, 0, len(rows))
		for idx, row := range rows {
			cloned := make(map[string]any, len(row)+2)
			for k, v := range row {
				cloned[k] = v
			}
			for _, col := range f.Columns {
				if strings.TrimSpace(col.Formula) != "" {
					val, err := EvalFormula(col.Formula, cloned)
					if err != nil {
						return nil, fmt.Errorf("明细「%s」第 %d 行计算列「%s」失败: %w", f.Label, idx+1, col.Label, err)
					}
					prec := 2
					if col.Precision != nil {
						prec = *col.Precision
					}
					cloned[col.Key] = RatToJSONNumber(val, prec)
				}
				if col.Type == "number" || col.Type == "money" {
					if r, ok := ParseDecimal(cloned[col.Key]); ok {
						sumKey := f.Key + "." + col.Key
						acc := subtableSums[sumKey]
						if acc == nil {
							acc = big.NewRat(0, 1)
						}
						acc.Add(acc, r)
						subtableSums[sumKey] = acc
					}
				}
			}
			outRows = append(outRows, cloned)
		}
		formData[f.Key] = outRows
	}

	// 复算 sumFrom 汇总字段
	for _, f := range schema {
		sf := strings.TrimSpace(f.SumFrom)
		if sf == "" {
			continue
		}
		acc := subtableSums[sf]
		if acc == nil {
			acc = big.NewRat(0, 1)
		}
		prec := 2
		if f.Precision != nil {
			prec = *f.Precision
		}
		formData[f.Key] = RatToJSONNumber(acc, prec)
	}
	return formData, nil
}

func toRowSlice(v any) []map[string]any {
	if v == nil {
		return nil
	}
	switch arr := v.(type) {
	case []map[string]any:
		return arr
	case []any:
		out := make([]map[string]any, 0, len(arr))
		for _, item := range arr {
			if m, ok := item.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	default:
		return nil
	}
}

// ==================== 受限递归下降算术解析器 ====================

type formulaParser struct {
	src     string
	pos     int
	resolve func(ident string) (*big.Rat, error)
}

func newFormulaParser(src string, resolve func(string) (*big.Rat, error)) *formulaParser {
	return &formulaParser{src: src, resolve: resolve}
}

func (p *formulaParser) parse() (*big.Rat, error) {
	p.skipSpace()
	if p.pos >= len(p.src) {
		return nil, fmt.Errorf("公式不能为空")
	}
	val, err := p.parseAddSub()
	if err != nil {
		return nil, err
	}
	p.skipSpace()
	if p.pos < len(p.src) {
		return nil, fmt.Errorf("公式存在多余字符 %q", p.src[p.pos:])
	}
	return val, nil
}

func (p *formulaParser) parseAddSub() (*big.Rat, error) {
	left, err := p.parseMulDiv()
	if err != nil {
		return nil, err
	}
	for {
		p.skipSpace()
		if p.pos >= len(p.src) {
			break
		}
		ch := p.src[p.pos]
		if ch != '+' && ch != '-' {
			break
		}
		p.pos++
		right, err := p.parseMulDiv()
		if err != nil {
			return nil, err
		}
		if ch == '+' {
			left = new(big.Rat).Add(left, right)
		} else {
			left = new(big.Rat).Sub(left, right)
		}
	}
	return left, nil
}

func (p *formulaParser) parseMulDiv() (*big.Rat, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for {
		p.skipSpace()
		if p.pos >= len(p.src) {
			break
		}
		ch := p.src[p.pos]
		if ch != '*' && ch != '/' {
			break
		}
		p.pos++
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		if ch == '*' {
			left = new(big.Rat).Mul(left, right)
		} else {
			if right.Sign() == 0 {
				return big.NewRat(0, 1), nil
			}
			left = new(big.Rat).Quo(left, right)
		}
	}
	return left, nil
}

func (p *formulaParser) parseUnary() (*big.Rat, error) {
	p.skipSpace()
	if p.pos < len(p.src) && p.src[p.pos] == '-' {
		p.pos++
		v, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return new(big.Rat).Neg(v), nil
	}
	if p.pos < len(p.src) && p.src[p.pos] == '+' {
		p.pos++
		return p.parseUnary()
	}
	return p.parsePrimary()
}

func (p *formulaParser) parsePrimary() (*big.Rat, error) {
	p.skipSpace()
	if p.pos >= len(p.src) {
		return nil, fmt.Errorf("公式意外结束")
	}
	ch := p.src[p.pos]
	if ch == '(' {
		p.pos++
		v, err := p.parseAddSub()
		if err != nil {
			return nil, err
		}
		p.skipSpace()
		if p.pos >= len(p.src) || p.src[p.pos] != ')' {
			return nil, fmt.Errorf("缺少右括号 ')'")
		}
		p.pos++
		return v, nil
	}
	if (ch >= '0' && ch <= '9') || ch == '.' {
		start := p.pos
		for p.pos < len(p.src) && ((p.src[p.pos] >= '0' && p.src[p.pos] <= '9') || p.src[p.pos] == '.') {
			p.pos++
		}
		numStr := p.src[start:p.pos]
		r, ok := new(big.Rat).SetString(numStr)
		if !ok {
			return nil, fmt.Errorf("无效数字 %q", numStr)
		}
		return r, nil
	}
	if isIdentStart(rune(ch)) {
		start := p.pos
		for p.pos < len(p.src) && isIdentPart(rune(p.src[p.pos])) {
			p.pos++
		}
		ident := p.src[start:p.pos]
		return p.resolve(ident)
	}
	return nil, fmt.Errorf("公式中存在非法字符 %q", string(ch))
}

func (p *formulaParser) skipSpace() {
	for p.pos < len(p.src) && unicode.IsSpace(rune(p.src[p.pos])) {
		p.pos++
	}
}

func isIdentStart(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_'
}

func isIdentPart(r rune) bool {
	return isIdentStart(r) || (r >= '0' && r <= '9')
}
