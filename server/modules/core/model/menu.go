package model

import (
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

type SysMenu struct {
	pgdb.BaseModel
	ParentID      *uuid.UUID `gorm:"type:uuid" json:"parentId"`
	Module        string     `gorm:"size:64;default:core" json:"module"`
	MenuType      string     `gorm:"size:1;not null" json:"menuType"` // D目录 M菜单 B按钮
	Name          string     `gorm:"size:64;not null" json:"name"`
	I18nKey       string     `gorm:"size:128;default:''" json:"i18nKey"`
	Path          string     `gorm:"size:200" json:"path"`
	Component     string     `gorm:"size:200" json:"component"`
	Perms         string     `gorm:"size:128" json:"perms"`
	Icon          string     `gorm:"size:64" json:"icon"`
	Sort          int        `gorm:"default:0" json:"sort"`
	Visible       bool       `gorm:"default:true" json:"visible"`
	Status        int16      `gorm:"default:1" json:"status"`
	Children      []*SysMenu `gorm:"-" json:"children,omitempty"`
	CreatedByName string     `gorm:"-" json:"createdByName,omitempty"`
	UpdatedByName string     `gorm:"-" json:"updatedByName,omitempty"`
}

func (SysMenu) TableName() string { return "sys_menu" }
