package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"base-admin/modules/erp/bill/api"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

// ReconcileCheckList JSONB 包装类型，存放单次对账的各项不变式检查明细。
type ReconcileCheckList []api.ReconcileCheckResult

func (l ReconcileCheckList) Value() (driver.Value, error) {
	if l == nil {
		return "[]", nil
	}
	b, err := json.Marshal(l)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (l *ReconcileCheckList) Scan(src any) error {
	if src == nil {
		*l = ReconcileCheckList{}
		return nil
	}
	var data []byte
	switch v := src.(type) {
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		return fmt.Errorf("ReconcileCheckList: unsupported type %T", src)
	}
	if len(data) == 0 {
		*l = ReconcileCheckList{}
		return nil
	}
	return json.Unmarshal(data, l)
}

// BillReconcileLog 每日/手动/关账前不变式对账日志表（bill_reconcile_log）。
type BillReconcileLog struct {
	pgdb.BaseModel
	RunNo        string             `gorm:"column:run_no;size:40;not null" json:"runNo"`
	TriggerType  string             `gorm:"column:trigger_type;size:16;not null;default:'manual'" json:"triggerType"` // scheduled | manual | period_close
	Status       string             `gorm:"column:status;size:16;not null;default:'passed'" json:"status"`           // passed | failed
	TotalChecks  int                `gorm:"column:total_checks;not null;default:0" json:"totalChecks"`
	PassedChecks int                `gorm:"column:passed_checks;not null;default:0" json:"passedChecks"`
	DiffCount    int                `gorm:"column:diff_count;not null;default:0" json:"diffCount"`
	DurationMs   int64              `gorm:"column:duration_ms;not null;default:0" json:"durationMs"`
	Items        ReconcileCheckList `gorm:"column:items;type:jsonb;not null;default:'[]'" json:"items"`
	TriggeredBy  *uuid.UUID         `gorm:"column:triggered_by;type:uuid" json:"triggeredBy,omitempty"`
	StartedAt    time.Time          `gorm:"column:started_at;not null" json:"startedAt"`
	FinishedAt   time.Time          `gorm:"column:finished_at;not null" json:"finishedAt"`
}

func (BillReconcileLog) TableName() string { return "bill_reconcile_log" }
