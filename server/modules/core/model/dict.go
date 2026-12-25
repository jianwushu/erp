package model

import "base-admin/pkg/appkit/pgdb"

type SysDictType struct {
	pgdb.BaseModel
	Name          string `gorm:"size:64;not null" json:"name"`
	Code          string `gorm:"size:64;not null" json:"code"`
	Status        int16  `gorm:"default:1" json:"status"`
	Remark        string `gorm:"size:500" json:"remark"`
	CreatedByName string `gorm:"-" json:"createdByName,omitempty"`
	UpdatedByName string `gorm:"-" json:"updatedByName,omitempty"`
}

func (SysDictType) TableName() string { return "sys_dict_type" }

type SysDictData struct {
	pgdb.BaseModel
	DictCode      string  `gorm:"size:64;not null" json:"dictCode"`
	Label         string  `gorm:"size:64;not null" json:"label"`
	LabelI18n     I18nMap `gorm:"type:jsonb;default:'{}'" json:"labelI18n"`
	Value         string  `gorm:"size:64;not null" json:"value"`
	TagType       string  `gorm:"size:32" json:"tagType"`
	Sort          int     `gorm:"default:0" json:"sort"`
	Status        int16   `gorm:"default:1" json:"status"`
	Remark        string  `gorm:"size:500" json:"remark"`
	CreatedByName string  `gorm:"-" json:"createdByName,omitempty"`
	UpdatedByName string  `gorm:"-" json:"updatedByName,omitempty"`
}

func (SysDictData) TableName() string { return "sys_dict_data" }
