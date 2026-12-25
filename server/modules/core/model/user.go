package model

import (
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

type SysUser struct {
	pgdb.BaseModel
	DeptID        *uuid.UUID  `gorm:"type:uuid" json:"deptId"`
	Username      string      `gorm:"size:64;not null" json:"username"`
	PasswordHash  string      `gorm:"size:128;not null" json:"-"`
	Nickname      string      `gorm:"size:64" json:"nickname"`
	Email         string      `gorm:"size:128" json:"email"`
	Phone         string      `gorm:"size:32" json:"phone"`
	Gender        string      `gorm:"size:16;default:unknown" json:"gender"`
	Avatar        string      `gorm:"size:255" json:"avatar"`
	Status        int16       `gorm:"default:1" json:"status"`
	TokenVersion  int         `gorm:"default:1" json:"-"`
	Remark        string      `gorm:"size:500" json:"remark"`
	Ext           JSONMap     `gorm:"type:jsonb;default:'{}'" json:"ext"`
	DeptName      string      `gorm:"-" json:"deptName,omitempty"`
	RoleIDs       []uuid.UUID `gorm:"-" json:"roleIds,omitempty"`
	CreatedByName string      `gorm:"-" json:"createdByName,omitempty"`
	UpdatedByName string      `gorm:"-" json:"updatedByName,omitempty"`
}

func (SysUser) TableName() string { return "sys_user" }

type SysUserRole struct {
	UserID uuid.UUID `gorm:"type:uuid;primaryKey"`
	RoleID uuid.UUID `gorm:"type:uuid;primaryKey"`
}

func (SysUserRole) TableName() string { return "sys_user_role" }
