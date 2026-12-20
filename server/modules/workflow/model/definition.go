package model

import "base-admin/pkg/appkit/pgdb"

// WfDefinition 流程定义。
type WfDefinition struct {
	pgdb.BaseModel
	Code        string           `gorm:"size:64;not null" json:"code"`
	Name        string           `gorm:"size:128;not null" json:"name"`
	BizType     string           `gorm:"size:64;not null;default:''" json:"bizType"`
	Category    string           `gorm:"size:64;default:general" json:"category"`
	Description string           `gorm:"size:500" json:"description"`
	Nodes       NodeList         `gorm:"type:jsonb;default:'[]'" json:"nodes"`
	Graph       WorkflowGraph    `gorm:"type:jsonb;default:'{}'" json:"graph"`
	Settings    WorkflowSettings `gorm:"type:jsonb;default:'{}'" json:"settings"`
	FormSchema  FormFieldList    `gorm:"type:jsonb;default:'[]'" json:"formSchema"`
	Status      int16            `gorm:"default:1" json:"status"`
	Version     int              `gorm:"default:1" json:"version"`
}

func (WfDefinition) TableName() string { return "wf_definition" }
