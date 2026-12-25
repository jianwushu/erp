package model

import (
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

type SysDept struct {
	pgdb.BaseModel
	ParentID      *uuid.UUID `gorm:"type:uuid" json:"parentId"`
	Ancestors     UUIDArray  `gorm:"type:uuid[];default:'{}'" json:"ancestors"`
	Name          string     `gorm:"size:64;not null" json:"name"`
	Sort          int        `gorm:"default:0" json:"sort"`
	Leader        string     `gorm:"size:64" json:"leader"`
	Phone         string     `gorm:"size:32" json:"phone"`
	Email         string     `gorm:"size:128" json:"email"`
	Status        int16      `gorm:"default:1" json:"status"`
	Children      []*SysDept `gorm:"-" json:"children,omitempty"`
	CreatedByName string     `gorm:"-" json:"createdByName,omitempty"`
	UpdatedByName string     `gorm:"-" json:"updatedByName,omitempty"`
}

func (SysDept) TableName() string { return "sys_dept" }
