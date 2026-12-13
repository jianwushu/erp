package scheduler

import (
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

	TriggerCron   = "cron"
	TriggerManual = "manual"
)

type JobDefinition struct {
	pgdb.BaseModel
	JobKey         string     `gorm:"size:128;not null" json:"jobKey"`
	Name           string     `gorm:"size:128;not null" json:"name"`
	CronExpr       string     `gorm:"size:64;not null" json:"cronExpr"`
	Status         int16      `gorm:"default:1" json:"status"`
	LastRunAt      *time.Time `json:"lastRunAt,omitempty"`
	LastStatus     string     `gorm:"size:32;default:''" json:"lastStatus"`
	LastDurationMs int64      `gorm:"default:0" json:"lastDurationMs"`
	LastError      string     `gorm:"type:text;default:''" json:"lastError"`
	Remark         string     `gorm:"size:500;default:''" json:"remark"`
	Version        int        `gorm:"default:1" json:"version"`
}

func (JobDefinition) TableName() string { return "job_definition" }

type JobRunLog struct {
	ID          uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	JobKey      string     `gorm:"size:128;not null" json:"jobKey"`
	JobName     string     `gorm:"size:128;not null" json:"jobName"`
	TriggerType string     `gorm:"size:16;not null;default:cron" json:"triggerType"`
	Status      string     `gorm:"size:32;not null" json:"status"`
	StartedAt   time.Time  `gorm:"not null" json:"startedAt"`
	FinishedAt  *time.Time `json:"finishedAt,omitempty"`
	DurationMs  int64      `gorm:"default:0" json:"durationMs"`
	ErrorMsg    string     `gorm:"type:text;default:''" json:"errorMsg"`
	CreatedAt   time.Time  `gorm:"autoCreateTime" json:"createdAt"`
}

func (JobRunLog) TableName() string { return "job_run_log" }

func (l *JobRunLog) BeforeCreate(_ *gorm.DB) error {
	if l.ID == uuid.Nil {
		l.ID = pgdb.NewID()
	}
	return nil
}
