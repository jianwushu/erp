package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// --- 物料主档及子表 ---

type Item struct {
	pgdb.BaseModel
	ItemCode         string          `gorm:"size:64;not null" json:"itemCode"`
	ItemName         string          `gorm:"size:128;not null" json:"itemName"`
	Spec             string          `gorm:"size:200;not null;default:''" json:"spec"`
	Model            string          `gorm:"size:100;not null;default:''" json:"model"`
	Barcode          string          `gorm:"size:64;not null;default:''" json:"barcode"`
	CategoryID       *uuid.UUID      `gorm:"type:uuid" json:"categoryId,omitempty"`
	ItemType         string          `gorm:"size:20;not null;default:'goods'" json:"itemType"`
	SupplyType       string          `gorm:"size:20;not null;default:'buy'" json:"supplyType"`
	BaseUnitID       uuid.UUID       `gorm:"type:uuid;not null" json:"baseUnitId"`
	TrackMode        string          `gorm:"size:16;not null;default:'none'" json:"trackMode"`
	EnableExpiry     bool            `gorm:"not null;default:false" json:"enableExpiry"`
	ShelfLifeDays    int             `gorm:"not null;default:0" json:"shelfLifeDays"`
	SafetyStock      decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"safetyStock"`
	ReorderPoint     decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"reorderPoint"`
	MinStock         decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"minStock"`
	MaxStock         decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"maxStock"`
	LeadTimeDays     int             `gorm:"not null;default:0" json:"leadTimeDays"`
	PlanStrategy     string          `gorm:"size:16;not null;default:'mts'" json:"planStrategy"`
	LotRule          string          `gorm:"size:16;not null;default:'lfl'" json:"lotRule"`
	MinOrderQty      decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"minOrderQty"`
	LotMultiple      decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"lotMultiple"`
	RefPurPrice      decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"refPurPrice"`
	RefSalPrice      decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"refSalPrice"`
	StdCost          decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"stdCost"`
	StdLaborCost     decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"stdLaborCost"`
	StdOverheadCost  decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"stdOverheadCost"`
	DefaultTaxRateID *uuid.UUID      `gorm:"type:uuid" json:"defaultTaxRateId,omitempty"`
	DefaultWhID      *uuid.UUID      `gorm:"type:uuid" json:"defaultWhId,omitempty"`
	CoverFileID      *uuid.UUID      `gorm:"type:uuid" json:"coverFileId,omitempty"`
	ExtAttrs         JSONMap         `gorm:"type:jsonb;not null;default:'{}'" json:"extAttrs"`
	Status           string          `gorm:"size:16;not null;default:'active'" json:"status"`
	Remark           string          `gorm:"size:500;not null;default:''" json:"remark"`
}

func (Item) TableName() string { return "mdm_item" }

type ItemUom struct {
	ID             uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	ItemID         uuid.UUID       `gorm:"type:uuid;not null;index" json:"itemId"`
	UnitID         uuid.UUID       `gorm:"type:uuid;not null" json:"unitId"`
	ConversionRate decimal.Decimal `gorm:"type:numeric(20,6);not null;default:1" json:"conversionRate"`
	Barcode        string          `gorm:"size:64;not null;default:''" json:"barcode"`
	IsPurDefault   bool            `gorm:"not null;default:false" json:"isPurDefault"`
	IsSalDefault   bool            `gorm:"not null;default:false" json:"isSalDefault"`
	CreatedAt      time.Time       `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt      time.Time       `gorm:"autoUpdateTime" json:"updatedAt"`
}

func (ItemUom) TableName() string { return "mdm_item_uom" }

type ItemImage struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	ItemID    uuid.UUID `gorm:"type:uuid;not null;index" json:"itemId"`
	FileID    uuid.UUID `gorm:"type:uuid;not null" json:"fileId"`
	IsCover   bool      `gorm:"not null;default:false" json:"isCover"`
	Sort      int       `gorm:"not null;default:0" json:"sort"`
	CreatedAt time.Time `gorm:"autoCreateTime" json:"createdAt"`
}

func (ItemImage) TableName() string { return "mdm_item_image" }
