package model

import (
	"time"

	"github.com/google/uuid"
)

// WfHistory 审批流转记录（不可修改/软删，仅追加）。
type WfHistory struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	InstanceID   uuid.UUID  `gorm:"type:uuid;not null" json:"instanceId"`
	TaskID       *uuid.UUID `gorm:"type:uuid" json:"taskId,omitempty"`
	NodeKey      string     `gorm:"size:64" json:"nodeKey"`
	NodeName     string     `gorm:"size:128" json:"nodeName"`
	Action       string     `gorm:"size:32;not null" json:"action"`
	OperatorID   *uuid.UUID `gorm:"type:uuid" json:"operatorId,omitempty"`
	OperatorName string     `gorm:"size:64" json:"operatorName"`
	Comment      string     `gorm:"size:500" json:"comment"`
	CreatedAt    time.Time  `json:"createdAt"`
}

func (WfHistory) TableName() string { return "wf_history" }
