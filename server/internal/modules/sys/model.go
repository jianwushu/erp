package sys

import (
	"encoding/json"
	"time"

	"github.com/erp-base/appkit/pgdb"
	"github.com/google/uuid"
)

// ==================== 平台控制面模型（Platform DB） ====================

type PlatTenant struct {
	pgdb.BaseModel
	TenantCode    string          `json:"tenantCode" gorm:"type:varchar(64);not null"`
	TenantName    string          `json:"tenantName" gorm:"type:varchar(128);not null"`
	LogoURL       string          `json:"logoUrl" gorm:"type:varchar(500);not null;default:''"`
	IsolationMode string          `json:"isolationMode" gorm:"type:varchar(16);not null;default:'shared'"`
	DatasourceID  *uuid.UUID      `json:"datasourceId" gorm:"type:uuid"`
	PackageID     uuid.UUID       `json:"packageId" gorm:"type:uuid;not null"`
	Status        string          `json:"status" gorm:"type:varchar(16);not null;default:'active'"`
	MaxUsers      int             `json:"maxUsers" gorm:"not null;default:0"`
	ExpireAt      *time.Time      `json:"expireAt" gorm:"type:timestamptz"`
	ContactName   string          `json:"contactName" gorm:"type:varchar(64);not null;default:''"`
	ContactPhone  string          `json:"contactPhone" gorm:"type:varchar(32);not null;default:''"`
	ExtConfig     json.RawMessage `json:"extConfig" gorm:"type:jsonb;not null;default:'{}'"`
	Remark        string          `json:"remark" gorm:"type:varchar(500);not null;default:''"`
}

func (PlatTenant) TableName() string { return "plat_tenant" }

type PlatDatasource struct {
	pgdb.BaseModel
	DSCode       string     `json:"dsCode" gorm:"type:varchar(64);not null"`
	DSName       string     `json:"dsName" gorm:"type:varchar(128);not null"`
	Host         string     `json:"host" gorm:"type:varchar(128);not null"`
	Port         int        `json:"port" gorm:"not null;default:5432"`
	DBName       string     `json:"dbName" gorm:"type:varchar(128);not null"`
	Username     string     `json:"username" gorm:"type:varchar(128);not null"`
	PasswordEnc  string     `json:"-" gorm:"type:text;not null"`
	SSLMode      string     `json:"sslMode" gorm:"type:varchar(16);not null;default:'disable'"`
	MaxOpenConns int        `json:"maxOpenConns" gorm:"not null;default:10"`
	MaxIdleConns int        `json:"maxIdleConns" gorm:"not null;default:2"`
	Status       string     `json:"status" gorm:"type:varchar(16);not null;default:'active'"`
	LastHealthAt *time.Time `json:"lastHealthAt"`
}

func (PlatDatasource) TableName() string { return "plat_datasource" }

type PlatAdmin struct {
	ID           uuid.UUID `json:"id" gorm:"type:uuid;primaryKey"`
	Username     string    `json:"username" gorm:"type:varchar(64);not null"`
	PasswordHash string    `json:"-" gorm:"type:varchar(255);not null"`
	Nickname     string    `json:"nickname" gorm:"type:varchar(64);not null"`
	Status       int16     `json:"status" gorm:"not null;default:1"`
}

func (PlatAdmin) TableName() string { return "plat_admin" }

// ==================== 租户侧系统与 RBAC 模型 ====================

type SysDept struct {
	pgdb.TenantModel
	ParentID *uuid.UUID `json:"parentId" gorm:"type:uuid"`
	DeptCode string     `json:"deptCode" gorm:"type:varchar(64);not null"`
	DeptName string     `json:"deptName" gorm:"type:varchar(128);not null"`
	TreePath string     `json:"treePath" gorm:"type:varchar(512);not null;default:'/'"`
	LeaderID *uuid.UUID `json:"leaderId" gorm:"type:uuid"`
	Phone    string     `json:"phone" gorm:"type:varchar(32);not null;default:''"`
	Sort     int        `json:"sort" gorm:"not null;default:0"`
	Status   int16      `json:"status" gorm:"not null;default:1"`
}

func (SysDept) TableName() string { return "sys_dept" }

type SysUser struct {
	pgdb.TenantModel
	DeptID        *uuid.UUID `json:"deptId" gorm:"type:uuid"`
	Username      string     `json:"username" gorm:"type:varchar(64);not null"`
	PasswordHash  string     `json:"-" gorm:"type:varchar(255);not null"`
	Nickname      string     `json:"nickname" gorm:"type:varchar(64);not null;default:''"`
	Phone         string     `json:"phone" gorm:"type:varchar(32);not null;default:''"`
	Email         string     `json:"email" gorm:"type:varchar(128);not null;default:''"`
	IsTenantAdmin bool       `json:"isTenantAdmin" gorm:"not null;default:false"`
	Status        int16      `json:"status" gorm:"not null;default:1"`
	LastLoginAt   *time.Time `json:"lastLoginAt"`
}

func (SysUser) TableName() string { return "sys_user" }

type SysRole struct {
	pgdb.TenantModel
	RoleCode  string          `json:"roleCode" gorm:"type:varchar(64);not null"`
	RoleName  string          `json:"roleName" gorm:"type:varchar(128);not null"`
	DataScope int16           `json:"dataScope" gorm:"not null;default:1"`
	ExtScopes json.RawMessage `json:"extScopes" gorm:"type:jsonb;not null;default:'{\"warehouseScope\":\"all\"}'"`
	Sort      int             `json:"sort" gorm:"not null;default:0"`
	Status    int16           `json:"status" gorm:"not null;default:1"`
	Remark    string          `json:"remark" gorm:"type:varchar(500);not null;default:''"`
}

func (SysRole) TableName() string { return "sys_role" }

type SysMenu struct {
	pgdb.TenantModel
	ParentID  *uuid.UUID `json:"parentId" gorm:"type:uuid"`
	MenuCode  string     `json:"menuCode" gorm:"type:varchar(64);not null"`
	MenuType  int16      `json:"menuType" gorm:"not null;default:1"`
	Title     string     `json:"title" gorm:"type:varchar(128);not null"`
	Path      string     `json:"path" gorm:"type:varchar(255);not null;default:''"`
	Component string     `json:"component" gorm:"type:varchar(255);not null;default:''"`
	Icon      string     `json:"icon" gorm:"type:varchar(64);not null;default:''"`
	Perms     string     `json:"perms" gorm:"type:varchar(128);not null;default:''"`
	Visible   bool       `json:"visible" gorm:"not null;default:true"`
	Sort      int        `json:"sort" gorm:"not null;default:0"`
	Status    int16      `json:"status" gorm:"not null;default:1"`
}

func (SysMenu) TableName() string { return "sys_menu" }

type SysCodeRule struct {
	pgdb.TenantModel
	RuleCode      string `json:"ruleCode" gorm:"type:varchar(32);not null"`
	RuleName      string `json:"ruleName" gorm:"type:varchar(128);not null"`
	Prefix        string `json:"prefix" gorm:"type:varchar(16);not null"`
	DateFormat    string `json:"dateFormat" gorm:"type:varchar(16);not null;default:'YYYYMMDD'"`
	SeqLength     int16  `json:"seqLength" gorm:"not null;default:4"`
	Separator     string `json:"separator" gorm:"type:varchar(4);not null;default:'-'"`
	CurrentBucket string `json:"currentBucket" gorm:"type:varchar(16);not null;default:''"`
	CurrentSeq    int64  `json:"currentSeq" gorm:"not null;default:0"`
}

func (SysCodeRule) TableName() string { return "sys_code_rule" }
