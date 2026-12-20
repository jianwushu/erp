package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

// WfInstance 审批流程实例。
type WfInstance struct {
	pgdb.BaseModel
	DefinitionID      uuid.UUID     `gorm:"type:uuid;not null" json:"definitionId"`
	DefinitionCode    string        `gorm:"size:64;not null" json:"definitionCode"`
	DefinitionName    string        `gorm:"size:128;not null" json:"definitionName"`
	DefinitionVersion int           `gorm:"default:1" json:"definitionVersion"`
	NodesSnapshot      NodeList      `gorm:"type:jsonb;default:'[]'" json:"nodesSnapshot"`
	GraphSnapshot      WorkflowGraph `gorm:"type:jsonb;default:'{}'" json:"graphSnapshot"`
	FormSchemaSnapshot FormFieldList `gorm:"type:jsonb;default:'[]'" json:"formSchemaSnapshot"`
	ActiveNodes        StringList    `gorm:"type:jsonb;default:'[]'" json:"activeNodes"`
	BizType           string        `gorm:"size:64" json:"bizType"`
	BizID             *uuid.UUID    `gorm:"type:uuid" json:"bizId,omitempty"`
	Title             string        `gorm:"size:200;not null" json:"title"`
	Summary           string        `gorm:"size:500" json:"summary"`
	FormData          JSONMap       `gorm:"type:jsonb;default:'{}'" json:"formData"`
	InitiatorID       uuid.UUID     `gorm:"type:uuid;not null" json:"initiatorId"`
	InitiatorName     string        `gorm:"size:64" json:"initiatorName"`
	InitiatorDeptID   *uuid.UUID    `gorm:"type:uuid" json:"initiatorDeptId,omitempty"`
	CurrentNodeIndex  int           `gorm:"default:0" json:"currentNodeIndex"`
	CurrentNodeName   string        `gorm:"size:128" json:"currentNodeName"`
	Status            string        `gorm:"size:32;default:pending" json:"status"`
	FinishedAt        *time.Time    `json:"finishedAt,omitempty"`
	Version           int           `gorm:"default:1" json:"version"`
}

func (WfInstance) TableName() string { return "wf_instance" }
