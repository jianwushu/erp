package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
)

// WfDefinition 流程定义表（单版本：同时维护草稿态与生效发布态）。
type WfDefinition struct {
	pgdb.BaseModel
	Code             string           `gorm:"type:varchar(64);not null" json:"code"`
	Name             string           `gorm:"type:varchar(128);not null" json:"name"`
	BizType          string           `gorm:"type:varchar(64);not null;default:''" json:"bizType"`
	Category         string           `gorm:"type:varchar(64);not null;default:'general'" json:"category"`
	Description      string           `gorm:"type:varchar(500);not null;default:''" json:"description"`
	Icon             string           `gorm:"type:varchar(64);not null;default:''" json:"icon"`
	Sort             int              `gorm:"not null;default:0" json:"sort"`
	Status           int16            `gorm:"not null;default:0" json:"status"` // 1 启用 0 停用
	StartScope       StartScope       `gorm:"type:jsonb;not null;default:'{\"mode\":\"all\"}'" json:"startScope"`
	Settings         WorkflowSettings `gorm:"type:jsonb;not null;default:'{}'" json:"settings"`
	DraftFlow        FlowTree         `gorm:"type:jsonb;not null;default:'{}'" json:"draftFlow"`
	DraftForm        FormSchema       `gorm:"type:jsonb;not null;default:'[]'" json:"draftForm"`
	PublishedFlow    FlowTree         `gorm:"type:jsonb;not null;default:'{}'" json:"publishedFlow"`
	PublishedForm    FormSchema       `gorm:"type:jsonb;not null;default:'[]'" json:"publishedForm"`
	PublishedVersion int              `gorm:"not null;default:0" json:"publishedVersion"`
	PublishedAt      *time.Time       `json:"publishedAt,omitempty"`
	Version          int              `gorm:"not null;default:1" json:"version"`
}

func (WfDefinition) TableName() string { return "wf_definition" }
