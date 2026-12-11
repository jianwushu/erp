package pgdb

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ZeroUUID 全零哨兵 UUID，用于库存维度中未启用库位/批次时的非 NULL 占位，确保 PG 复合唯一索引生效。
var ZeroUUID = uuid.UUID{}

// NewUUIDv7 生成 RFC 9562 有序 UUIDv7（与 PG18 内置 uuidv7() 保持一致）。
func NewUUIDv7() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New()
	}
	return id
}

// BaseModel 平台级表基模型（无 tenant_id）。
type BaseModel struct {
	ID        uuid.UUID      `json:"id" gorm:"type:uuid;primaryKey"`
	CreatedBy string         `json:"createdBy" gorm:"type:varchar(64);not null;default:''"`
	UpdatedBy string         `json:"updatedBy" gorm:"type:varchar(64);not null;default:''"`
	CreatedAt time.Time      `json:"createdAt" gorm:"type:timestamptz;not null;autoCreateTime"`
	UpdatedAt time.Time      `json:"updatedAt" gorm:"type:timestamptz;not null;autoUpdateTime"`
	DeletedAt gorm.DeletedAt `json:"-" gorm:"type:timestamptz;index"`
}

func (m *BaseModel) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = NewUUIDv7()
	}
	if m.UpdatedBy == "" {
		m.UpdatedBy = m.CreatedBy
	}
	return nil
}

// TenantModel 租户业务表基模型：自动触发 appkit/tenant.GormPlugin 隔离校验。
type TenantModel struct {
	ID        uuid.UUID      `json:"id" gorm:"type:uuid;primaryKey"`
	TenantID  uuid.UUID      `json:"tenantId" gorm:"type:uuid;not null;index"`
	CreatedBy string         `json:"createdBy" gorm:"type:varchar(64);not null;default:''"`
	UpdatedBy string         `json:"updatedBy" gorm:"type:varchar(64);not null;default:''"`
	CreatedAt time.Time      `json:"createdAt" gorm:"type:timestamptz;not null;autoCreateTime"`
	UpdatedAt time.Time      `json:"updatedAt" gorm:"type:timestamptz;not null;autoUpdateTime"`
	DeletedAt gorm.DeletedAt `json:"-" gorm:"type:timestamptz;index"`
}

func (TenantModel) TenantScoped() bool { return true }

func (m *TenantModel) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = NewUUIDv7()
	}
	if m.UpdatedBy == "" {
		m.UpdatedBy = m.CreatedBy
	}
	return nil
}
