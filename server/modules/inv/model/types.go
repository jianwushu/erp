package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ReserveAllocation 记录单条出库流水核销的预留明细，供反审核精确恢复。
type ReserveAllocation struct {
	ReserveID uuid.UUID       `json:"reserveId"`
	Qty       decimal.Decimal `json:"qty"`
}

// ReserveAllocationList 用于 inv_ledger.reserve_meta 的 jsonb 存取。
type ReserveAllocationList []ReserveAllocation

func (l ReserveAllocationList) Value() (driver.Value, error) {
	if len(l) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(l)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (l *ReserveAllocationList) Scan(src any) error {
	if src == nil {
		*l = nil
		return nil
	}
	var raw []byte
	switch v := src.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("inv: unsupported reserve_meta scan type %T", src)
	}
	if len(raw) == 0 {
		*l = nil
		return nil
	}
	var out ReserveAllocationList
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	*l = out
	return nil
}

// StringList 用于 jsonb 字符串数组字段（如 serial_nos、notify_roles 等）。
type StringList []string

func (l StringList) Value() (driver.Value, error) {
	if len(l) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(l)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (l *StringList) Scan(src any) error {
	if src == nil {
		*l = nil
		return nil
	}
	var raw []byte
	switch v := src.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("inv: unsupported json string list scan type %T", src)
	}
	if len(raw) == 0 {
		*l = nil
		return nil
	}
	var out StringList
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	*l = out
	return nil
}

// CountFilterConfig 盘点方案范围过滤条件（jsonb）。
type CountFilterConfig struct {
	ItemIDs     []uuid.UUID `json:"itemIds,omitempty"`
	LocationIDs []uuid.UUID `json:"locationIds,omitempty"`
	CategoryIDs []uuid.UUID `json:"categoryIds,omitempty"`
	MovedDays   int         `json:"movedDays,omitempty"`
	AbcClass    string      `json:"abcClass,omitempty"`
	SampleRatio float64     `json:"sampleRatio,omitempty"`
}

func (c CountFilterConfig) Value() (driver.Value, error) {
	b, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (c *CountFilterConfig) Scan(src any) error {
	if src == nil {
		*c = CountFilterConfig{}
		return nil
	}
	var raw []byte
	switch v := src.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("inv: unsupported count filter config scan type %T", src)
	}
	if len(raw) == 0 {
		*c = CountFilterConfig{}
		return nil
	}
	return json.Unmarshal(raw, c)
}

// 调拨模式与在途状态常量。
const (
	TransferModeOneStep = "one_step"
	TransferModeTwoStep = "two_step"

	TransferInStatusNone      = "none"
	TransferInStatusInTransit = "in_transit"
	TransferInStatusReceived  = "received"
)

// 盘点类型常量（字典 inv_count_type）。
const (
	CountTypeFull     = "full"
	CountTypeCycle    = "cycle"
	CountTypeSpot     = "spot"
	CountTypeMoved    = "moved"
	CountTypeLocation = "location"
	CountTypeCategory = "category"
)

// 盘点方案与盘点单状态常量。
const (
	CountStatusDraft         = "draft"
	CountStatusCounting      = "counting"
	CountStatusRecounting    = "recounting"
	CountStatusDiffGenerated = "diff_generated"
	CountStatusCompleted     = "completed"
	CountStatusCancelled     = "cancelled"
)

// 6 类库存预警类型常量（字典 inv_alert_type）。
const (
	AlertTypeBelowSafety = "below_safety"
	AlertTypeBelowROP    = "below_rop"
	AlertTypeAboveMax    = "above_max"
	AlertTypeNearExpiry  = "near_expiry"
	AlertTypeExpired     = "expired"
	AlertTypeSlowMoving  = "slow_moving"
)

// 预警状态与级别常量。
const (
	AlertStatusActive   = "active"
	AlertStatusResolved = "resolved"

	AlertLevelWarn   = "warn"
	AlertLevelUrgent = "urgent"
)
