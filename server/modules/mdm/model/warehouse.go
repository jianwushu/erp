package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

// --- 仓库、库位与角色仓库权限（L4） ---

type Warehouse struct {
	pgdb.BaseModel
	WhCode         string     `gorm:"size:32;not null" json:"whCode"`
	WhName         string     `gorm:"size:80;not null" json:"whName"`
	WhType         string     `gorm:"size:16;not null;default:'normal'" json:"whType"`
	ManagerID      *uuid.UUID `gorm:"type:uuid" json:"managerId,omitempty"`
	Address        string     `gorm:"size:255;not null;default:''" json:"address"`
	AllowNegative  bool       `gorm:"not null;default:false" json:"allowNegative"`
	EnableLocation bool       `gorm:"not null;default:false" json:"enableLocation"`
	IsMrpIncluded  bool       `gorm:"not null;default:true" json:"isMrpIncluded"`
	Status         string     `gorm:"size:16;not null;default:'active'" json:"status"`
	Remark         string     `gorm:"size:255;not null;default:''" json:"remark"`
}

func (Warehouse) TableName() string { return "mdm_warehouse" }

type Location struct {
	pgdb.BaseModel
	WarehouseID uuid.UUID `gorm:"type:uuid;not null;index" json:"warehouseId"`
	LocCode     string    `gorm:"size:32;not null" json:"locCode"`
	LocName     string    `gorm:"size:80;not null" json:"locName"`
	Zone        string    `gorm:"size:32;not null;default:''" json:"zone"`
	Status      string    `gorm:"size:16;not null;default:'active'" json:"status"`
	Remark      string    `gorm:"size:255;not null;default:''" json:"remark"`
}

func (Location) TableName() string { return "mdm_location" }

type RoleExt struct {
	ID           uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	RoleID       uuid.UUID `gorm:"type:uuid;not null" json:"roleId"`
	AllWarehouse bool      `gorm:"not null;default:false" json:"allWarehouse"`
	UpdatedAt    time.Time `gorm:"autoUpdateTime" json:"updatedAt"`
}

func (RoleExt) TableName() string { return "mdm_role_ext" }

type RoleWarehouse struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	RoleID      uuid.UUID `gorm:"type:uuid;not null;index" json:"roleId"`
	WarehouseID uuid.UUID `gorm:"type:uuid;not null" json:"warehouseId"`
	CreatedAt   time.Time `gorm:"autoCreateTime" json:"createdAt"`
}

func (RoleWarehouse) TableName() string { return "mdm_role_warehouse" }
