package impexp

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

const (
	JobTypeImport = "import"
	JobTypeExport = "export"

	StatusQueued        = "queued"
	StatusRunning       = "running"
	StatusSuccess       = "success"
	StatusPartialFailed = "partial_failed"
	StatusFailed        = "failed"

	ImportModeAtomic  = "atomic"
	ImportModePartial = "partial"
)

// JSONMap 用于 PostgreSQL jsonb 字段的轻量扫描与序列化。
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
		return fmt.Errorf("impexp: unsupported jsonb scan type %T", src)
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

// ImpexpJob 导入导出任务持久化模型（模型中不含 tenant_id，注册 tenant 模块时由 GORM 全局回调实现租户隔离）。
type ImpexpJob struct {
	pgdb.BaseModel
	JobType      string     `gorm:"size:16;not null" json:"jobType"`
	ProviderKey  string     `gorm:"size:64;not null" json:"providerKey"`
	ProviderName string     `gorm:"size:128;not null;default:''" json:"providerName"`
	Status       string     `gorm:"size:32;not null;default:'queued'" json:"status"`
	FileID       *uuid.UUID `gorm:"type:uuid" json:"fileId,omitempty"`
	ErrorFileID  *uuid.UUID `gorm:"type:uuid" json:"errorFileId,omitempty"`
	TotalRows    int        `gorm:"not null;default:0" json:"totalRows"`
	SuccessRows  int        `gorm:"not null;default:0" json:"successRows"`
	FailedRows   int        `gorm:"not null;default:0" json:"failedRows"`
	Summary      JSONMap    `gorm:"type:jsonb;not null;default:'{}'::jsonb" json:"summary"`
	FinishedAt   *time.Time `json:"finishedAt,omitempty"`
}

func (ImpexpJob) TableName() string { return "impexp_job" }
