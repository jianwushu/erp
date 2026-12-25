package model

import (
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

type SysRole struct {
	pgdb.BaseModel
	Name          string      `gorm:"size:64;not null" json:"name"`
	Code          string      `gorm:"size:64;not null" json:"code"`
	Sort          int         `gorm:"default:0" json:"sort"`
	DataScope     int16       `gorm:"default:5" json:"dataScope"`
	Status        int16       `gorm:"default:1" json:"status"`
	IsBuiltin     bool        `gorm:"default:false" json:"isBuiltin"`
	Remark        string      `gorm:"size:500" json:"remark"`
	MenuIDs       []uuid.UUID `gorm:"-" json:"menuIds,omitempty"`
	DeptIDs       []uuid.UUID `gorm:"-" json:"deptIds,omitempty"`
	CreatedByName string      `gorm:"-" json:"createdByName,omitempty"`
	UpdatedByName string      `gorm:"-" json:"updatedByName,omitempty"`
}

func (SysRole) TableName() string { return "sys_role" }

type SysRoleMenu struct {
	RoleID uuid.UUID `gorm:"type:uuid;primaryKey"`
	MenuID uuid.UUID `gorm:"type:uuid;primaryKey"`
}

func (SysRoleMenu) TableName() string { return "sys_role_menu" }

type SysRoleDept struct {
	RoleID uuid.UUID `gorm:"type:uuid;primaryKey"`
	DeptID uuid.UUID `gorm:"type:uuid;primaryKey"`
}

func (SysRoleDept) TableName() string { return "sys_role_dept" }
