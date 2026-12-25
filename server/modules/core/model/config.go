package model

import "base-admin/pkg/appkit/pgdb"

type SysConfig struct {
	pgdb.BaseModel
	Name          string `gorm:"size:64;not null" json:"name"`
	Key           string `gorm:"size:100;not null" json:"key"`
	Value         string `gorm:"type:text" json:"value"`
	IsBuiltin     bool   `gorm:"default:false" json:"isBuiltin"`
	Remark        string `gorm:"size:500" json:"remark"`
	CreatedByName string `gorm:"-" json:"createdByName,omitempty"`
	UpdatedByName string `gorm:"-" json:"updatedByName,omitempty"`
}

func (SysConfig) TableName() string { return "sys_config" }
