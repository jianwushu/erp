package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// 领料与退料类型常量。
const (
	PickTypeKit  = "kit"  // 按工单配套领料
	PickTypeLine = "line" // 按行领料
	PickTypeOver = "over" // 超领

	ReturnTypeSurplus = "surplus" // 余料退库
	ReturnTypeDefect  = "defect"  // 来料不良退库
)

// MfgPick 生产领料单主表（mfg_pick）。
type MfgPick struct {
	pgdb.BaseModel
	BillNo          string          `gorm:"type:varchar(64);not null" json:"billNo"`
	BillDate        time.Time       `gorm:"type:date;not null" json:"billDate"`
	OrderID         uuid.UUID       `gorm:"type:uuid;not null;index" json:"orderId"`
	OrderBillNo     string          `gorm:"type:varchar(64);not null;default:''" json:"orderBillNo"`
	WarehouseID     *uuid.UUID      `gorm:"type:uuid" json:"warehouseId,omitempty"`
	PickType        string          `gorm:"type:varchar(20);not null;default:'kit'" json:"pickType"`
	KitQty          decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"kitQty"`
	IsOverPick      bool            `gorm:"not null;default:false" json:"isOverPick"`
	OverReason      string          `gorm:"type:text;not null;default:''" json:"overReason"`
	PlanTrackNo     string          `gorm:"type:varchar(64);not null;default:''" json:"planTrackNo"`
	SourceChannel   string          `gorm:"type:varchar(20);not null;default:'manual'" json:"sourceChannel"`
	DocStatus       string          `gorm:"type:varchar(20);not null;default:'draft'" json:"docStatus"`
	PostSeq         int             `gorm:"not null;default:0" json:"postSeq"`
	TotalQty        decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"totalQty"`
	TotalCostAmount        decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"totalCostAmount"`
	TotalTaxAmount         decimal.Decimal `gorm:"column:total_tax_amount;type:numeric(20,2);not null;default:0" json:"totalTaxAmount"`
	TotalCostAmountWithTax decimal.Decimal `gorm:"column:total_cost_amount_with_tax;type:numeric(20,2);not null;default:0" json:"totalCostAmountWithTax"`
	Remark                 string          `gorm:"type:text;not null;default:''" json:"remark"`
	Version         int             `gorm:"not null;default:1" json:"version"`
	ApprovedBy      *uuid.UUID      `gorm:"type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt      *time.Time      `json:"approvedAt,omitempty"`
	Items           []MfgPickItem   `gorm:"foreignKey:PickID;references:ID" json:"items,omitempty"`
}

func (MfgPick) TableName() string { return "mfg_pick" }

// MfgPickItem 生产领料单明细（mfg_pick_item）。
type MfgPickItem struct {
	ID            uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	PickID        uuid.UUID       `gorm:"type:uuid;not null;index" json:"pickId"`
	LineNo        int             `gorm:"not null;default:1" json:"lineNo"`
	OrderID       uuid.UUID       `gorm:"type:uuid;not null;index" json:"orderId"`
	OrderBomID    *uuid.UUID      `gorm:"type:uuid" json:"orderBomId,omitempty"`
	ItemID        uuid.UUID       `gorm:"type:uuid;not null;index" json:"itemId"`
	UnitID        uuid.UUID       `gorm:"type:uuid;not null" json:"unitId"`
	Qty           decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"qty"`
	BaseQty       decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"baseQty"`
	OverQty       decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"overQty"`
	WarehouseID   uuid.UUID       `gorm:"type:uuid;not null" json:"warehouseId"`
	LocationID    *uuid.UUID      `gorm:"type:uuid" json:"locationId,omitempty"`
	BatchNo       string          `gorm:"type:varchar(64);not null;default:''" json:"batchNo"`
	SerialNos     string          `gorm:"type:text;not null;default:''" json:"serialNos"`
	SerialPoolID  *uuid.UUID      `gorm:"column:serial_pool_id;type:uuid" json:"serialPoolId,omitempty"`
	SerialCount   int             `gorm:"column:serial_count;not null;default:0" json:"serialCount"`
	CostUnitPrice        decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"costUnitPrice"`
	CostAmount           decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"costAmount"`
	TaxRate              decimal.Decimal `gorm:"column:tax_rate;type:numeric(8,4);not null;default:0" json:"taxRate"`
	CostUnitPriceWithTax decimal.Decimal `gorm:"column:cost_unit_price_with_tax;type:numeric(20,6);not null;default:0" json:"costUnitPriceWithTax"`
	TaxAmount            decimal.Decimal `gorm:"column:tax_amount;type:numeric(20,2);not null;default:0" json:"taxAmount"`
	CostAmountWithTax    decimal.Decimal `gorm:"column:cost_amount_with_tax;type:numeric(20,2);not null;default:0" json:"costAmountWithTax"`
	Remark               string          `gorm:"type:text;not null;default:''" json:"remark"`
	CreatedAt     time.Time       `json:"createdAt"`
	UpdatedAt     time.Time       `json:"updatedAt"`
}

func (MfgPickItem) TableName() string { return "mfg_pick_item" }

func (m *MfgPickItem) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = pgdb.NewID()
	}
	return nil
}

// MfgReturn 生产退料单主表（mfg_return）。
type MfgReturn struct {
	pgdb.BaseModel
	BillNo          string          `gorm:"type:varchar(64);not null" json:"billNo"`
	BillDate        time.Time       `gorm:"type:date;not null" json:"billDate"`
	OrderID         uuid.UUID       `gorm:"type:uuid;not null;index" json:"orderId"`
	OrderBillNo     string          `gorm:"type:varchar(64);not null;default:''" json:"orderBillNo"`
	WarehouseID     *uuid.UUID      `gorm:"type:uuid" json:"warehouseId,omitempty"`
	ReturnType      string          `gorm:"type:varchar(20);not null;default:'surplus'" json:"returnType"`
	ReturnReason    string          `gorm:"type:text;not null;default:''" json:"returnReason"`
	PlanTrackNo     string          `gorm:"type:varchar(64);not null;default:''" json:"planTrackNo"`
	SourceChannel   string          `gorm:"type:varchar(20);not null;default:'manual'" json:"sourceChannel"`
	DocStatus       string          `gorm:"type:varchar(20);not null;default:'draft'" json:"docStatus"`
	PostSeq         int             `gorm:"not null;default:0" json:"postSeq"`
	TotalQty        decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"totalQty"`
	TotalCostAmount        decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"totalCostAmount"`
	TotalTaxAmount         decimal.Decimal `gorm:"column:total_tax_amount;type:numeric(20,2);not null;default:0" json:"totalTaxAmount"`
	TotalCostAmountWithTax decimal.Decimal `gorm:"column:total_cost_amount_with_tax;type:numeric(20,2);not null;default:0" json:"totalCostAmountWithTax"`
	Remark                 string          `gorm:"type:text;not null;default:''" json:"remark"`
	Version         int             `gorm:"not null;default:1" json:"version"`
	ApprovedBy      *uuid.UUID      `gorm:"type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt      *time.Time      `json:"approvedAt,omitempty"`
	Items           []MfgReturnItem `gorm:"foreignKey:ReturnID;references:ID" json:"items,omitempty"`
}

func (MfgReturn) TableName() string { return "mfg_return" }

// MfgReturnItem 生产退料单明细（mfg_return_item）。
type MfgReturnItem struct {
	ID            uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	ReturnID      uuid.UUID       `gorm:"type:uuid;not null;index" json:"returnId"`
	LineNo        int             `gorm:"not null;default:1" json:"lineNo"`
	OrderID       uuid.UUID       `gorm:"type:uuid;not null;index" json:"orderId"`
	OrderBomID    *uuid.UUID      `gorm:"type:uuid" json:"orderBomId,omitempty"`
	ItemID        uuid.UUID       `gorm:"type:uuid;not null;index" json:"itemId"`
	UnitID        uuid.UUID       `gorm:"type:uuid;not null" json:"unitId"`
	Qty           decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"qty"`
	BaseQty       decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"baseQty"`
	WarehouseID   uuid.UUID       `gorm:"type:uuid;not null" json:"warehouseId"`
	LocationID    *uuid.UUID      `gorm:"type:uuid" json:"locationId,omitempty"`
	BatchNo       string          `gorm:"type:varchar(64);not null;default:''" json:"batchNo"`
	SerialNos     string          `gorm:"type:text;not null;default:''" json:"serialNos"`
	SerialPoolID  *uuid.UUID      `gorm:"column:serial_pool_id;type:uuid" json:"serialPoolId,omitempty"`
	SerialCount   int             `gorm:"column:serial_count;not null;default:0" json:"serialCount"`
	CostUnitPrice        decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"costUnitPrice"`
	CostAmount           decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"costAmount"`
	TaxRate              decimal.Decimal `gorm:"column:tax_rate;type:numeric(8,4);not null;default:0" json:"taxRate"`
	CostUnitPriceWithTax decimal.Decimal `gorm:"column:cost_unit_price_with_tax;type:numeric(20,6);not null;default:0" json:"costUnitPriceWithTax"`
	TaxAmount            decimal.Decimal `gorm:"column:tax_amount;type:numeric(20,2);not null;default:0" json:"taxAmount"`
	CostAmountWithTax    decimal.Decimal `gorm:"column:cost_amount_with_tax;type:numeric(20,2);not null;default:0" json:"costAmountWithTax"`
	Remark               string          `gorm:"type:text;not null;default:''" json:"remark"`
	CreatedAt     time.Time       `json:"createdAt"`
	UpdatedAt     time.Time       `json:"updatedAt"`
}

func (MfgReturnItem) TableName() string { return "mfg_return_item" }

func (m *MfgReturnItem) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = pgdb.NewID()
	}
	return nil
}

// MfgReceipt 生产完工入库单主表（mfg_receipt）。
type MfgReceipt struct {
	pgdb.BaseModel
	BillNo          string           `gorm:"type:varchar(64);not null" json:"billNo"`
	BillDate        time.Time        `gorm:"type:date;not null" json:"billDate"`
	OrderID         uuid.UUID        `gorm:"type:uuid;not null;index" json:"orderId"`
	OrderBillNo     string           `gorm:"type:varchar(64);not null;default:''" json:"orderBillNo"`
	WarehouseID     *uuid.UUID       `gorm:"type:uuid" json:"warehouseId,omitempty"`
	PlanTrackNo     string           `gorm:"type:varchar(64);not null;default:''" json:"planTrackNo"`
	SourceChannel   string           `gorm:"type:varchar(20);not null;default:'manual'" json:"sourceChannel"`
	DocStatus       string           `gorm:"type:varchar(20);not null;default:'draft'" json:"docStatus"`
	PostSeq         int              `gorm:"not null;default:0" json:"postSeq"`
	TotalGoodQty    decimal.Decimal  `gorm:"type:numeric(20,6);not null;default:0" json:"totalGoodQty"`
	TotalScrapQty   decimal.Decimal  `gorm:"type:numeric(20,6);not null;default:0" json:"totalScrapQty"`
	TotalCostAmount        decimal.Decimal  `gorm:"type:numeric(20,2);not null;default:0" json:"totalCostAmount"`
	TotalTaxAmount         decimal.Decimal  `gorm:"column:total_tax_amount;type:numeric(20,2);not null;default:0" json:"totalTaxAmount"`
	TotalCostAmountWithTax decimal.Decimal  `gorm:"column:total_cost_amount_with_tax;type:numeric(20,2);not null;default:0" json:"totalCostAmountWithTax"`
	Remark                 string           `gorm:"type:text;not null;default:''" json:"remark"`
	Version         int              `gorm:"not null;default:1" json:"version"`
	ApprovedBy      *uuid.UUID       `gorm:"type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt      *time.Time       `json:"approvedAt,omitempty"`
	Items           []MfgReceiptItem `gorm:"foreignKey:ReceiptID;references:ID" json:"items,omitempty"`
}

func (MfgReceipt) TableName() string { return "mfg_receipt" }

// MfgReceiptItem 生产完工入库单明细（mfg_receipt_item）。
type MfgReceiptItem struct {
	ID            uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	ReceiptID     uuid.UUID       `gorm:"type:uuid;not null;index" json:"receiptId"`
	LineNo        int             `gorm:"not null;default:1" json:"lineNo"`
	OrderID       uuid.UUID       `gorm:"type:uuid;not null;index" json:"orderId"`
	ItemID        uuid.UUID       `gorm:"type:uuid;not null;index" json:"itemId"`
	UnitID        uuid.UUID       `gorm:"type:uuid;not null" json:"unitId"`
	GoodQty       decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"goodQty"`
	ScrapQty      decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"scrapQty"`
	WarehouseID   uuid.UUID       `gorm:"type:uuid;not null" json:"warehouseId"`
	LocationID    *uuid.UUID      `gorm:"type:uuid" json:"locationId,omitempty"`
	BatchNo       string          `gorm:"type:varchar(64);not null;default:''" json:"batchNo"`
	SerialNos     string          `gorm:"type:text;not null;default:''" json:"serialNos"`
	SerialPoolID  *uuid.UUID      `gorm:"column:serial_pool_id;type:uuid" json:"serialPoolId,omitempty"`
	SerialCount   int             `gorm:"column:serial_count;not null;default:0" json:"serialCount"`
	CostUnitPrice        decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"costUnitPrice"`
	CostAmount           decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"costAmount"`
	TaxRate              decimal.Decimal `gorm:"column:tax_rate;type:numeric(8,4);not null;default:0" json:"taxRate"`
	CostUnitPriceWithTax decimal.Decimal `gorm:"column:cost_unit_price_with_tax;type:numeric(20,6);not null;default:0" json:"costUnitPriceWithTax"`
	TaxAmount            decimal.Decimal `gorm:"column:tax_amount;type:numeric(20,2);not null;default:0" json:"taxAmount"`
	CostAmountWithTax    decimal.Decimal `gorm:"column:cost_amount_with_tax;type:numeric(20,2);not null;default:0" json:"costAmountWithTax"`
	Remark               string          `gorm:"type:text;not null;default:''" json:"remark"`
	CreatedAt     time.Time       `json:"createdAt"`
	UpdatedAt     time.Time       `json:"updatedAt"`
}

func (MfgReceiptItem) TableName() string { return "mfg_receipt_item" }

func (m *MfgReceiptItem) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = pgdb.NewID()
	}
	return nil
}
