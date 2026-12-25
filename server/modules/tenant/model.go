package tenant

import (
	"database/sql/driver"
	"fmt"
	"strings"
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

// PlatformTenantID 系统内置平台租户固定 ID（不可删除、不可停用）。
var PlatformTenantID = uuid.MustParse("00000000-0000-7000-8000-000000000001")

// UUIDArray 映射 PostgreSQL uuid[] 列。
type UUIDArray []uuid.UUID

func (a *UUIDArray) Scan(src any) error {
	if src == nil {
		*a = nil
		return nil
	}
	var s string
	switch v := src.(type) {
	case string:
		s = v
	case []byte:
		s = string(v)
	default:
		return fmt.Errorf("cannot scan %T into UUIDArray", src)
	}
	s = strings.TrimSpace(strings.Trim(s, "{}"))
	if s == "" {
		*a = UUIDArray{}
		return nil
	}
	parts := strings.Split(s, ",")
	out := make(UUIDArray, 0, len(parts))
	for _, p := range parts {
		p = strings.Trim(strings.TrimSpace(p), `"`)
		if p == "" {
			continue
		}
		id, err := uuid.Parse(p)
		if err != nil {
			return err
		}
		out = append(out, id)
	}
	*a = out
	return nil
}

func (a UUIDArray) Value() (driver.Value, error) {
	if len(a) == 0 {
		return "{}", nil
	}
	parts := make([]string, len(a))
	for i, id := range a {
		parts[i] = id.String()
	}
	return "{" + strings.Join(parts, ",") + "}", nil
}

// SysTenantPackage 租户套餐（平台表，不做 RLS 隔离）。
type SysTenantPackage struct {
	pgdb.BaseModel
	Name          string    `gorm:"size:64;not null" json:"name"`
	MenuIDs       UUIDArray `gorm:"type:uuid[];default:'{}'" json:"menuIds"`
	Status        int16     `gorm:"default:1" json:"status"`
	Remark        string    `gorm:"size:500" json:"remark"`
	CreatedByName string    `gorm:"-" json:"createdByName,omitempty"`
	UpdatedByName string    `gorm:"-" json:"updatedByName,omitempty"`
}

func (SysTenantPackage) TableName() string { return "sys_tenant_package" }

// SysTenant 租户（平台表，不做 RLS 隔离）。
type SysTenant struct {
	pgdb.BaseModel
	Code          string     `gorm:"size:64;not null" json:"code"`
	Name          string     `gorm:"size:128;not null" json:"name"`
	Domain        string     `gorm:"size:200;default:''" json:"domain"`
	PackageID     *uuid.UUID `gorm:"type:uuid" json:"packageId"`
	PackageName   string     `gorm:"-" json:"packageName,omitempty"`
	ContactName   string     `gorm:"size:64;default:''" json:"contactName"`
	ContactPhone  string     `gorm:"size:32;default:''" json:"contactPhone"`
	ExpireAt      *time.Time `json:"expireAt"`
	Status        int16      `gorm:"default:1" json:"status"`
	Remark        string     `gorm:"size:500;default:''" json:"remark"`
	CreatedByName string     `gorm:"-" json:"createdByName,omitempty"`
	UpdatedByName string     `gorm:"-" json:"updatedByName,omitempty"`
}

func (SysTenant) TableName() string { return "sys_tenant" }
