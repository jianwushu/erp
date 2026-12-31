package printhelper

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	printapi "base-admin/modules/print/api"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// DocLoader 加载单条业务单据详情（须由业务 service 内部完成 DataScope 校验与 erpkit/mask 脱敏）。
type DocLoader func(ctx context.Context, id uuid.UUID) (bizNo string, doc any, err error)

type docProvider struct {
	meta   printapi.BizMeta
	loader DocLoader
}

// NewDocProvider 基于标准单据元数据与详情加载函数构建通用打印 Provider。
// 自动生成设计器预览示例数据，并在打印取数时自动归一化日期、二维码载荷及人民币大写金额。
func NewDocProvider(meta printapi.BizMeta, loader DocLoader) printapi.Provider {
	if len(meta.SupportedTypes) == 0 {
		meta.SupportedTypes = []string{printapi.TemplateTypeDoc, printapi.TemplateTypeOverlay}
	}
	if meta.SampleData == nil {
		meta.SampleData = buildSampleData(meta)
	}
	return &docProvider{
		meta:   meta,
		loader: loader,
	}
}

func (p *docProvider) BizType() string      { return p.meta.BizType }
func (p *docProvider) Meta() printapi.BizMeta { return p.meta }

func (p *docProvider) LoadData(ctx context.Context, req printapi.DataReq) ([]printapi.DataItem, error) {
	if p.loader == nil {
		return []printapi.DataItem{}, nil
	}
	out := make([]printapi.DataItem, 0, len(req.IDs))
	for _, rawID := range req.IDs {
		id, err := uuid.Parse(strings.TrimSpace(rawID))
		if err != nil {
			continue
		}
		bizNo, doc, err := p.loader(ctx, id)
		if err != nil {
			return nil, err
		}
		if doc == nil {
			continue
		}
		data, err := structToPrintMap(doc)
		if err != nil {
			return nil, err
		}
		enrichPrintData(data, bizNo)
		out = append(out, printapi.DataItem{
			BizID: id.String(),
			BizNo: bizNo,
			Data:  data,
		})
	}
	return out, nil
}

func structToPrintMap(doc any) (map[string]any, error) {
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if m == nil {
		m = make(map[string]any)
	}
	normalizeMapDates(m)
	return m, nil
}

func enrichPrintData(m map[string]any, bizNo string) {
	if bizNo != "" {
		if _, ok := m["billNo"]; !ok {
			m["billNo"] = bizNo
		}
		if _, ok := m["qrPayload"]; !ok {
			m["qrPayload"] = bizNo
		}
	}
	// 自动补充人民币大写金额（优先含税总额，其次未税/成本总额）
	if _, ok := m["totalAmountUpper"]; !ok {
		for _, k := range []string{"totalAmountWithTax", "totalAmount", "estAmountWithTax", "actualTotalCost"} {
			if raw, exists := m[k]; exists && raw != nil {
				if d, err := parseDecimalValue(raw); err == nil {
					m["totalAmountUpper"] = printapi.ToChineseUpper(d)
					break
				}
			}
		}
	}
	// 兜底单据状态中文文案
	if v, ok := m["statusLabel"]; !ok || strings.TrimSpace(fmt.Sprint(v)) == "" {
		if ds, ok := m["docStatus"].(string); ok && ds != "" {
			m["statusLabel"] = docStatusLabel(ds)
		}
	}
}

func parseDecimalValue(v any) (decimal.Decimal, error) {
	switch x := v.(type) {
	case string:
		s := strings.TrimSpace(x)
		if s == "" || s == "***" {
			return decimal.Zero, fmt.Errorf("empty")
		}
		return decimal.NewFromString(s)
	case float64:
		return decimal.NewFromFloat(x), nil
	default:
		return decimal.NewFromString(fmt.Sprint(x))
	}
}

func normalizeMapDates(m map[string]any) {
	for k, v := range m {
		switch val := v.(type) {
		case string:
			if formatted, ok := tryFormatISO(val); ok {
				m[k] = formatted
			}
		case map[string]any:
			normalizeMapDates(val)
		case []any:
			for idx, elem := range val {
				if row, ok := elem.(map[string]any); ok {
					normalizeMapDates(row)
					if _, hasLineNo := row["lineNo"]; !hasLineNo {
						row["lineNo"] = idx + 1
					}
				}
			}
		}
	}
}

func tryFormatISO(s string) (string, bool) {
	if len(s) < 19 || s[4] != '-' || s[7] != '-' || (s[10] != 'T' && s[10] != ' ') {
		return "", false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			if t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 {
				return t.Format("2006-01-02"), true
			}
			return t.Format("2006-01-02 15:04:05"), true
		}
	}
	return "", false
}

func docStatusLabel(s string) string {
	switch s {
	case "draft":
		return "草稿"
	case "pending":
		return "审批中"
	case "approved":
		return "已审核"
	case "rejected":
		return "已驳回"
	case "voided":
		return "已作废"
	default:
		return s
	}
}

func buildSampleData(meta printapi.BizMeta) map[string]any {
	sample := make(map[string]any, len(meta.HeaderFields)+len(meta.Tables))
	for _, f := range meta.HeaderFields {
		if f.Example != "" {
			sample[f.Key] = f.Example
		} else {
			sample[f.Key] = f.Label
		}
	}
	for _, tbl := range meta.Tables {
		row1 := make(map[string]any, len(tbl.Columns))
		row2 := make(map[string]any, len(tbl.Columns))
		for _, col := range tbl.Columns {
			ex := col.Example
			if ex == "" {
				ex = col.Label
			}
			row1[col.Key] = ex
			if col.Key == "lineNo" {
				row2[col.Key] = "2"
			} else {
				row2[col.Key] = ex
			}
		}
		sample[tbl.Key] = []map[string]any{row1, row2}
	}
	return sample
}
