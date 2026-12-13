package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

// WfTask 审批待办/已办任务。
type WfTask struct {
	pgdb.BaseModel
	InstanceID           uuid.UUID  `gorm:"type:uuid;not null" json:"instanceId"`
	NodeIndex            int        `gorm:"not null" json:"nodeIndex"`
	NodeKey              string     `gorm:"size:64;not null" json:"nodeKey"`
	NodeID               string     `gorm:"size:64;default:''" json:"nodeId"`
	NodeName             string     `gorm:"size:128;not null" json:"nodeName"`
	ApproveMode          string     `gorm:"size:16;default:any" json:"approveMode"`
	ApprovePercent       int        `gorm:"default:0" json:"approvePercent"`
	SeqOrder             int        `gorm:"default:0" json:"seqOrder"`
	ParentTaskID         *uuid.UUID `gorm:"type:uuid" json:"parentTaskId,omitempty"`
	AddSignType          string     `gorm:"size:16;default:''" json:"addSignType,omitempty"`
	AssigneeID           uuid.UUID  `gorm:"type:uuid;not null" json:"assigneeId"`
	AssigneeName         string     `gorm:"size:64" json:"assigneeName"`
	OriginalAssigneeID   *uuid.UUID `gorm:"type:uuid" json:"originalAssigneeId,omitempty"`
	OriginalAssigneeName string     `gorm:"size:64;default:''" json:"originalAssigneeName,omitempty"`
	Status               string     `gorm:"size:32;default:pending" json:"status"`
	Comment              string     `gorm:"size:500" json:"comment"`
	DueAt                *time.Time `json:"dueAt,omitempty"`
	HandledAt            *time.Time `json:"handledAt,omitempty"`
}

func (WfTask) TableName() string { return "wf_task" }
