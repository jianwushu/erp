package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// UUIDArray 映射 PostgreSQL uuid[] 列（用于 mdm_category.ancestors）。
type UUIDArray []uuid.UUID

func (a UUIDArray) Value() (driver.Value, error) {
	if len(a) == 0 {
		return "{}", nil
	}
	parts := make([]string, len(a))
	for i, id := range a {
		parts[i] = id.String()
	}
	return "{" + strings.Join(parts, ",") + "}", nil
}

func (a *UUIDArray) Scan(src any) error {
	if src == nil {
		*a = UUIDArray{}
		return nil
	}
	var s string
	switch v := src.(type) {
	case string:
		s = v
	case []byte:
		s = string(v)
	default:
		return fmt.Errorf("mdm: unsupported UUIDArray scan type %T", src)
	}
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "{")
	s = strings.TrimSuffix(s, "}")
	if s == "" {
		*a = UUIDArray{}
		return nil
	}
	parts := strings.Split(s, ",")
	out := make(UUIDArray, 0, len(parts))
	for _, p := range parts {
		id, err := uuid.Parse(strings.Trim(strings.TrimSpace(p), `"`))
		if err != nil {
			return err
		}
		out = append(out, id)
	}
	*a = out
	return nil
}

// JSONMap 映射 PostgreSQL jsonb 对象列。
type JSONMap map[string]any

func (m JSONMap) Value() (driver.Value, error) {
	if m == nil {
		return "{}", nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (m *JSONMap) Scan(src any) error {
	if src == nil {
		*m = JSONMap{}
		return nil
	}
	var raw []byte
	switch v := src.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("mdm: unsupported jsonb map scan type %T", src)
	}
	if len(raw) == 0 {
		*m = JSONMap{}
		return nil
	}
	out := make(JSONMap)
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	*m = out
	return nil
}

// PaymentStage 结算条件分期定义。
type PaymentStage struct {
	Name   string          `json:"name"`
	Ratio  decimal.Decimal `json:"ratio"`  // 百分比，如 30 表示 30%
	Days   int             `json:"days"`   // 账期天数
	Remark string          `json:"remark,omitempty"`
}

// PaymentStageList 映射 PostgreSQL jsonb 分期数组。
type PaymentStageList []PaymentStage

func (l PaymentStageList) Value() (driver.Value, error) {
	if l == nil {
		return "[]", nil
	}
	b, err := json.Marshal(l)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (l *PaymentStageList) Scan(src any) error {
	if src == nil {
		*l = PaymentStageList{}
		return nil
	}
	var raw []byte
	switch v := src.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("mdm: unsupported jsonb stage list scan type %T", src)
	}
	if len(raw) == 0 {
		*l = PaymentStageList{}
		return nil
	}
	var out PaymentStageList
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	*l = out
	return nil
}
