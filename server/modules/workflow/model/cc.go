package model

import (
	"time"

	"github.com/google/uuid"
)

// WfCC 审批抄送记录。
type WfCC struct {
	ID         uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	InstanceID uuid.UUID  `gorm:"type:uuid;not null" json:"instanceId"`
	NodeID     string     `gorm:"size:64;default:''" json:"nodeId"`
	NodeName   string     `gorm:"size:128;default:''" json:"nodeName"`
	UserID     uuid.UUID  `gorm:"type:uuid;not null" json:"userId"`
	UserName   string     `gorm:"size:64;default:''" json:"userName"`
	IsRead     bool       `gorm:"default:false" json:"isRead"`
	ReadAt     *time.Time `json:"readAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
}

func (WfCC) TableName() string { return "wf_cc" }
