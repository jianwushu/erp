package inventory

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Stock 实时库存汇总表（仅由 inventory/core 引擎修改）
type Stock struct {
	ID           uuid.UUID       `json:"id" gorm:"type:uuid;primaryKey"`
	TenantID     uuid.UUID       `json:"tenantId" gorm:"type:uuid;not null"`
	WarehouseID  uuid.UUID       `json:"warehouseId" gorm:"type:uuid;not null"`
	LocationID   uuid.UUID       `json:"locationId" gorm:"type:uuid;not null"`
	ItemID       uuid.UUID       `json:"itemId" gorm:"type:uuid;not null"`
	BatchID      uuid.UUID       `json:"batchId" gorm:"type:uuid;not null"`
	OnHandQty    decimal.Decimal `json:"onHandQty" gorm:"type:numeric(18,4);not null;default:0"`
	LockedQty    decimal.Decimal `json:"lockedQty" gorm:"type:numeric(18,4);not null;default:0"`
	InTransitQty decimal.Decimal `json:"inTransitQty" gorm:"type:numeric(18,4);not null;default:0"`
	AvgCost      decimal.Decimal `json:"avgCost" gorm:"type:numeric(18,6);not null;default:0"`
	Version      int             `json:"version" gorm:"not null;default:1"`
	UpdatedAt    time.Time       `json:"updatedAt" gorm:"type:timestamptz;not null"`
}

func (Stock) TableName() string  { return "inv_stock" }
func (Stock) TenantScoped() bool { return true }

// Ledger 不可变库存流水账（Append-Only，单一事实来源）
type Ledger struct {
	ID          uuid.UUID       `json:"id" gorm:"type:uuid;primaryKey"`
	TenantID    uuid.UUID       `json:"tenantId" gorm:"type:uuid;not null"`
	LedgerNo    string          `json:"ledgerNo" gorm:"type:varchar(64);not null"`
	WarehouseID uuid.UUID       `json:"warehouseId" gorm:"type:uuid;not null"`
	LocationID  uuid.UUID       `json:"locationId" gorm:"type:uuid;not null"`
	ItemID      uuid.UUID       `json:"itemId" gorm:"type:uuid;not null"`
	BatchID     uuid.UUID       `json:"batchId" gorm:"type:uuid;not null"`
	BizType     string          `json:"bizType" gorm:"type:varchar(32);not null"`
	BizID       uuid.UUID       `json:"bizId" gorm:"type:uuid;not null"`
	BizNo       string          `json:"bizNo" gorm:"type:varchar(64);not null"`
	BizItemID   uuid.UUID       `json:"bizItemId" gorm:"type:uuid;not null"`
	Direction   string          `json:"direction" gorm:"type:varchar(8);not null"`
	ChangeQty   decimal.Decimal `json:"changeQty" gorm:"type:numeric(18,4);not null"`
	BeforeQty   decimal.Decimal `json:"beforeQty" gorm:"type:numeric(18,4);not null"`
	AfterQty    decimal.Decimal `json:"afterQty" gorm:"type:numeric(18,4);not null"`
	UnitCost    decimal.Decimal `json:"unitCost" gorm:"type:numeric(18,6);not null"`
	TotalCost   decimal.Decimal `json:"totalCost" gorm:"type:numeric(18,2);not null"`
	PostedAt    time.Time       `json:"postedAt" gorm:"type:timestamptz;not null"`
	PostedBy    string          `json:"postedBy" gorm:"type:varchar(64);not null"`
	Remark      string          `json:"remark" gorm:"type:varchar(255);not null;default:''"`
}

func (Ledger) TableName() string  { return "inv_stock_ledger" }
func (Ledger) TenantScoped() bool { return true }

// StockLock 库存预留明细表
type StockLock struct {
	ID          uuid.UUID       `json:"id" gorm:"type:uuid;primaryKey"`
	TenantID    uuid.UUID       `json:"tenantId" gorm:"type:uuid;not null"`
	BizType     string          `json:"bizType" gorm:"type:varchar(32);not null"`
	BizID       uuid.UUID       `json:"bizId" gorm:"type:uuid;not null"`
	BizNo       string          `json:"bizNo" gorm:"type:varchar(64);not null"`
	BizItemID   uuid.UUID       `json:"bizItemId" gorm:"type:uuid;not null"`
	WarehouseID uuid.UUID       `json:"warehouseId" gorm:"type:uuid;not null"`
	LocationID  uuid.UUID       `json:"locationId" gorm:"type:uuid;not null"`
	ItemID      uuid.UUID       `json:"itemId" gorm:"type:uuid;not null"`
	BatchID     uuid.UUID       `json:"batchId" gorm:"type:uuid;not null"`
	LockedQty   decimal.Decimal `json:"lockedQty" gorm:"type:numeric(18,4);not null"`
	ConsumedQty decimal.Decimal `json:"consumedQty" gorm:"type:numeric(18,4);not null;default:0"`
	ReleasedQty decimal.Decimal `json:"releasedQty" gorm:"type:numeric(18,4);not null;default:0"`
	Status      string          `json:"status" gorm:"type:varchar(16);not null;default:'active'"`
	CreatedBy   string          `json:"createdBy" gorm:"type:varchar(64);not null;default:''"`
	CreatedAt   time.Time       `json:"createdAt" gorm:"type:timestamptz;not null"`
	UpdatedAt   time.Time       `json:"updatedAt" gorm:"type:timestamptz;not null"`
}

func (StockLock) TableName() string  { return "inv_stock_lock" }
func (StockLock) TenantScoped() bool { return true }

// Batch 批次档案
type Batch struct {
	ID         uuid.UUID  `json:"id" gorm:"type:uuid;primaryKey"`
	TenantID   uuid.UUID  `json:"tenantId" gorm:"type:uuid;not null"`
	ItemID     uuid.UUID  `json:"itemId" gorm:"type:uuid;not null"`
	BatchNo    string     `json:"batchNo" gorm:"type:varchar(64);not null"`
	ProdDate   *time.Time `json:"prodDate" gorm:"type:date"`
	ExpiryDate *time.Time `json:"expiryDate" gorm:"type:date"`
	SupplierID *uuid.UUID `json:"supplierId" gorm:"type:uuid"`
	Status     int16      `json:"status" gorm:"not null;default:1"`
	CreatedBy  string     `json:"createdBy" gorm:"type:varchar(64);not null;default:''"`
	CreatedAt  time.Time  `json:"createdAt" gorm:"type:timestamptz;not null"`
	UpdatedAt  time.Time  `json:"updatedAt" gorm:"type:timestamptz;not null"`
}

func (Batch) TableName() string  { return "inv_batch" }
func (Batch) TenantScoped() bool { return true }

// SerialTrace 序列号全生命周期追溯记录
type SerialTrace struct {
	ID          uuid.UUID  `json:"id" gorm:"type:uuid;primaryKey"`
	TenantID    uuid.UUID  `json:"tenantId" gorm:"type:uuid;not null"`
	SerialID    uuid.UUID  `json:"serialId" gorm:"type:uuid;not null"`
	SerialNo    string     `json:"serialNo" gorm:"type:varchar(100);not null"`
	ItemID      uuid.UUID  `json:"itemId" gorm:"type:uuid;not null"`
	BizType     string     `json:"bizType" gorm:"type:varchar(32);not null"`
	BizID       uuid.UUID  `json:"bizId" gorm:"type:uuid;not null"`
	BizNo       string     `json:"bizNo" gorm:"type:varchar(64);not null"`
	WarehouseID *uuid.UUID `json:"warehouseId" gorm:"type:uuid"`
	PartnerName string     `json:"partnerName" gorm:"type:varchar(200);not null;default:''"`
	OperatedAt  time.Time  `json:"operatedAt" gorm:"type:timestamptz;not null"`
	OperatedBy  string     `json:"operatedBy" gorm:"type:varchar(64);not null;default:''"`
	Remark      string     `json:"remark" gorm:"type:varchar(255);not null;default:''"`
}

func (SerialTrace) TableName() string  { return "inv_serial_trace" }
func (SerialTrace) TenantScoped() bool { return true }
