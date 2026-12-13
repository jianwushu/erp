package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"

	"base-admin/modules/bill/api"
)

// JSONMap 用于 PostgreSQL jsonb 对象字段的扫描与序列化。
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
		return fmt.Errorf("bill: unsupported jsonb map scan type %T", src)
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

// JSONStrings 用于 PostgreSQL jsonb 字符串数组字段。
type JSONStrings []string

func (s JSONStrings) Value() (driver.Value, error) {
	if s == nil {
		return "[]", nil
	}
	b, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (s *JSONStrings) Scan(src any) error {
	if src == nil {
		*s = JSONStrings{}
		return nil
	}
	var raw []byte
	switch v := src.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("bill: unsupported jsonb strings scan type %T", src)
	}
	if len(raw) == 0 {
		*s = JSONStrings{}
		return nil
	}
	var out JSONStrings
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	*s = out
	return nil
}

// BizActionList 用于 PostgreSQL jsonb 业务动作列表字段。
type BizActionList []api.BizAction

func (a BizActionList) Value() (driver.Value, error) {
	if a == nil {
		return "[]", nil
	}
	b, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (a *BizActionList) Scan(src any) error {
	if src == nil {
		*a = BizActionList{}
		return nil
	}
	var raw []byte
	switch v := src.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("bill: unsupported jsonb actions scan type %T", src)
	}
	if len(raw) == 0 {
		*a = BizActionList{}
		return nil
	}
	var out BizActionList
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	*a = out
	return nil
}
