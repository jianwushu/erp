package model

import "base-admin/pkg/appkit/pgdb"

// BillBizFlow 业务流程编排（bill_biz_flow）。
type BillBizFlow struct {
	pgdb.BaseModel
	BillType     string        `gorm:"column:bill_type;size:40;not null" json:"billType"`
	TriggerEvent string        `gorm:"column:trigger_event;size:32;not null" json:"triggerEvent"`
	Name         string        `gorm:"column:name;size:80;not null" json:"name"`
	Actions      BizActionList `gorm:"column:actions;type:jsonb;not null" json:"actions"`
	Enabled      bool          `gorm:"column:enabled;not null" json:"enabled"`
	Remark       string        `gorm:"column:remark;size:255;not null" json:"remark"`
	Version      int           `gorm:"column:version;not null;default:1" json:"version"`
}

func (BillBizFlow) TableName() string { return "bill_biz_flow" }
