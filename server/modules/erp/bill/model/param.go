package model

import "base-admin/pkg/appkit/pgdb"

// BillParam 业务参数（bill_param）。
type BillParam struct {
	pgdb.BaseModel
	ParamKey   string      `gorm:"column:param_key;size:80;not null" json:"paramKey"`
	Module     string      `gorm:"column:module;size:32;not null" json:"module"`
	Name       string      `gorm:"column:name;size:80;not null" json:"name"`
	ValueType  string      `gorm:"column:value_type;size:16;not null" json:"valueType"`
	ParamValue string      `gorm:"column:param_value;size:500;not null" json:"paramValue"`
	Options    JSONStrings `gorm:"column:options;type:jsonb;not null" json:"options"`
	Remark     string      `gorm:"column:remark;size:255;not null" json:"remark"`
	Version    int         `gorm:"column:version;not null;default:1" json:"version"`
}

func (BillParam) TableName() string { return "bill_param" }
