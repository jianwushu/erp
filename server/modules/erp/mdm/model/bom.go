package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// BOM 类型常量（对齐 docs/21 §5.1）。
const (
	BomTypeStandard    = "standard"    // 标准 BOM
	BomTypeEngineering = "engineering" // 工程 BOM
	BomTypeCustomer    = "customer"    // 客户定制 BOM
	BomTypeTrial       = "trial"       // 试产 BOM
)

// BOM 图纸分类标签常量（对齐 docs/21 §5.1）。
const (
	BomImageTagAssembly  = "assembly"  // 装配效果图
	BomImageTagExploded  = "exploded"  // 爆炸图
	BomImageTagBlueprint = "blueprint" // 工程图纸
	BomImageTagLabel     = "label"     // 包装标签
)

// BOM 子件角色常量。
const (
	BomItemRoleRequired = "required" // 必选件
	BomItemRoleOptional = "optional" // 可选件
	BomItemRolePhantom  = "phantom"  // 虚拟件
)

// BOM 替代料类型与状态常量。
const (
	BomSubTypeReplace    = "replace"  // 完全替代
	BomSubTypePartial    = "partial"  // 部分替代
	BomSubStatusActive   = "active"   // 启用
	BomSubStatusDisabled = "disabled" // 停用
)

// Bom BOM 主表（mdm_bom）。
type Bom struct {
	pgdb.BaseModel
	BomCode       string          `gorm:"size:64;not null" json:"bomCode"`
	ParentItemID  uuid.UUID       `gorm:"type:uuid;not null;index" json:"parentItemId"`
	BomName       string          `gorm:"size:128;not null" json:"bomName"`
	BomType       string          `gorm:"size:20;not null;default:'standard'" json:"bomType"`
	Version       string          `gorm:"size:32;not null;default:'V1.0'" json:"version"`
	IsDefault     bool            `gorm:"not null;default:false" json:"isDefault"`
	BaseQty       decimal.Decimal `gorm:"type:numeric(20,6);not null;default:1" json:"baseQty"`
	EffectiveFrom *time.Time      `gorm:"type:timestamptz" json:"effectiveFrom,omitempty"`
	EffectiveTo   *time.Time      `gorm:"type:timestamptz" json:"effectiveTo,omitempty"`
	DocStatus     string          `gorm:"size:16;not null;default:'draft'" json:"docStatus"`
	CoverFileID   *uuid.UUID      `gorm:"type:uuid" json:"coverFileId,omitempty"`
	SourceBomID   *uuid.UUID      `gorm:"type:uuid" json:"sourceBomId,omitempty"`
	CustomAttrs   JSONMap         `gorm:"type:jsonb;not null;default:'{}'" json:"customAttrs"`
	Remark        string          `gorm:"size:500;not null;default:''" json:"remark"`
}

func (Bom) TableName() string { return "mdm_bom" }

// BomItem BOM 子件明细（mdm_bom_item）。
type BomItem struct {
	ID          uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	BomID       uuid.UUID       `gorm:"type:uuid;not null;index" json:"bomId"`
	LineNo      int             `gorm:"not null;default:1" json:"lineNo"`
	ChildItemID uuid.UUID       `gorm:"type:uuid;not null;index" json:"childItemId"`
	UnitID      uuid.UUID       `gorm:"type:uuid;not null" json:"unitId"`
	Qty         decimal.Decimal `gorm:"type:numeric(20,6);not null" json:"qty"`
	ScrapRate   decimal.Decimal `gorm:"type:numeric(7,4);not null;default:0" json:"scrapRate"`
	PositionNo  string          `gorm:"size:64;not null;default:''" json:"positionNo"`
	IsKey       bool            `gorm:"not null;default:false" json:"isKey"`
	ItemRole    string          `gorm:"size:16;not null;default:'required'" json:"itemRole"`
	OptionGroup string          `gorm:"size:64;not null;default:''" json:"optionGroup"`
	Sort        int             `gorm:"not null;default:0" json:"sort"`
	IssueWhID   *uuid.UUID      `gorm:"type:uuid" json:"issueWhId,omitempty"`
	ChildBomID  *uuid.UUID      `gorm:"type:uuid" json:"childBomId,omitempty"`
	Remark      string          `gorm:"size:255;not null;default:''" json:"remark"`
	CreatedAt   time.Time       `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt   time.Time       `gorm:"autoUpdateTime" json:"updatedAt"`
}

func (BomItem) TableName() string { return "mdm_bom_item" }

// BomSubstitute BOM 替代料（mdm_bom_substitute）。
type BomSubstitute struct {
	ID             uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	BomID          uuid.UUID       `gorm:"type:uuid;not null;index" json:"bomId"`
	BomItemID      uuid.UUID       `gorm:"type:uuid;not null;index" json:"bomItemId"`
	SubItemID      uuid.UUID       `gorm:"type:uuid;not null" json:"subItemId"`
	ConversionRate decimal.Decimal `gorm:"type:numeric(20,6);not null;default:1" json:"conversionRate"`
	Priority       int             `gorm:"not null;default:1" json:"priority"`
	SubType        string          `gorm:"size:16;not null;default:'replace'" json:"subType"`
	GroupNo        string          `gorm:"size:32;not null;default:''" json:"groupNo"`
	Status         string          `gorm:"size:16;not null;default:'active'" json:"status"`
	Remark         string          `gorm:"size:255;not null;default:''" json:"remark"`
	CreatedAt      time.Time       `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt      time.Time       `gorm:"autoUpdateTime" json:"updatedAt"`
}

func (BomSubstitute) TableName() string { return "mdm_bom_substitute" }

// BomImage BOM 图纸与图片（mdm_bom_image）。
type BomImage struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	BomID     uuid.UUID `gorm:"type:uuid;not null;index" json:"bomId"`
	FileID    uuid.UUID `gorm:"type:uuid;not null" json:"fileId"`
	Tag       string    `gorm:"size:24;not null;default:'assembly'" json:"tag"`
	Caption   string    `gorm:"size:255;not null;default:''" json:"caption"`
	Version   string    `gorm:"size:32;not null;default:''" json:"version"`
	IsCover   bool      `gorm:"not null;default:false" json:"isCover"`
	Sort      int       `gorm:"not null;default:0" json:"sort"`
	CreatedAt time.Time `gorm:"autoCreateTime" json:"createdAt"`
}

func (BomImage) TableName() string { return "mdm_bom_image" }
