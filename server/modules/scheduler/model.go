package scheduler

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	StatusDisabled int16 = 0
	StatusEnabled  int16 = 1

	RunStatusRunning = "running"
	RunStatusSuccess = "success"
	RunStatusFailed  = "failed"
	RunStatusSkipped = "skipped"
	RunStatusTimeout = "timeout"

	TriggerCron   = "cron"
	TriggerManual = "manual"

	DefaultTimeoutSec = 300
	MaxTimeoutSec     = 86400
)

// JSONMap 用于 PostgreSQL jsonb 字段的任务参数。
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
		return fmt.Errorf("scheduler: unsupported jsonb scan type %T", src)
	}
	if len(raw) == 0 {
		*m = JSONMap{}
		return nil
	}
	out := JSONMap{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	*m = out
	return nil
}

func (m JSONMap) Clone() JSONMap {
	out := make(JSONMap, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

type JobDefinition struct {
	pgdb.BaseModel
	JobKey         string     `gorm:"size:128;not null" json:"jobKey"`
	Name           string     `gorm:"size:128;not null" json:"name"`
	CronExpr       string     `gorm:"size:64;not null" json:"cronExpr"`
	Status         int16      `gorm:"default:1" json:"status"`
	TimeoutSec     int        `gorm:"not null;default:300" json:"timeoutSec"`
	Params         JSONMap    `gorm:"type:jsonb;not null;default:'{}'::jsonb" json:"params"`
	LastRunAt      *time.Time `json:"lastRunAt,omitempty"`
	LastStatus     string     `gorm:"size:32;default:''" json:"lastStatus"`
	LastDurationMs int64      `gorm:"default:0" json:"lastDurationMs"`
	LastError      string     `gorm:"type:text;default:''" json:"lastError"`
	Remark         string     `gorm:"size:500;default:''" json:"remark"`
	Version        int        `gorm:"default:1" json:"version"`
	Registered     bool       `gorm:"-" json:"registered"`
	CreatedByName  string     `gorm:"-" json:"createdByName,omitempty"`
	UpdatedByName  string     `gorm:"-" json:"updatedByName,omitempty"`
}

func (JobDefinition) TableName() string { return "job_definition" }

type JobRunLog struct {
	ID              uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	JobKey          string     `gorm:"size:128;not null" json:"jobKey"`
	JobName         string     `gorm:"size:128;not null" json:"jobName"`
	TriggerType     string     `gorm:"size:16;not null;default:cron" json:"triggerType"`
	Status          string     `gorm:"size:32;not null" json:"status"`
	Params          JSONMap    `gorm:"type:jsonb;not null;default:'{}'::jsonb" json:"params"`
	TimeoutSec      int        `gorm:"not null;default:0" json:"timeoutSec"`
	TriggeredBy     *uuid.UUID `gorm:"type:uuid" json:"triggeredBy,omitempty"`
	TriggeredByName string     `gorm:"-" json:"triggeredByName,omitempty"`
	StartedAt       time.Time  `gorm:"not null" json:"startedAt"`
	FinishedAt      *time.Time `json:"finishedAt,omitempty"`
	DurationMs      int64      `gorm:"default:0" json:"durationMs"`
	ErrorMsg        string     `gorm:"type:text;default:''" json:"errorMsg"`
	CreatedAt       time.Time  `gorm:"autoCreateTime" json:"createdAt"`
}

func (JobRunLog) TableName() string { return "job_run_log" }

func (l *JobRunLog) BeforeCreate(_ *gorm.DB) error {
	if l.ID == uuid.Nil {
		l.ID = pgdb.NewID()
	}
	return nil
}
