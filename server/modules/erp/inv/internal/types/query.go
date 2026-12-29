package types

import (
	"time"

	"base-admin/modules/erp/inv/model"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type StockQuery struct {
	WarehouseID  *uuid.UUID
	ItemID       *uuid.UUID
	LocationID   *uuid.UUID
	BatchID      *uuid.UUID
	StockStatus  string
	OnlyNonZero  bool
	IncludeDraft bool
	Page         int
	PageSize     int
}

type LedgerQuery struct {
	WarehouseID *uuid.UUID
	LocationID  *uuid.UUID
	ItemID      *uuid.UUID
	BatchID     *uuid.UUID
	BillType    string
	BillNo      string
	Direction   string
	DateFrom    *time.Time
	DateTo      *time.Time
	Page        int
	PageSize    int
}

type ReserveQuery struct {
	WarehouseID *uuid.UUID
	ItemID      *uuid.UUID
	BillType    string
	BillNo      string
	Status      string
	PlanTrackNo string
	Page        int
	PageSize    int
}

type BatchQuery struct {
	ItemID   *uuid.UUID
	BatchNo  string
	Status   string
	Page     int
	PageSize int
}

type SerialQuery struct {
	WarehouseID *uuid.UUID
	ItemID      *uuid.UUID
	SerialNo    string
	Status      string
	Page        int
	PageSize    int
}

// ==================== 出参 ====================

type StockView struct {
	ID                    uuid.UUID        `json:"id"`
	WarehouseID           uuid.UUID        `json:"warehouseId"`
	WhCode                string           `json:"whCode,omitempty"`
	WhName                string           `json:"whName,omitempty"`
	LocationID            uuid.UUID        `json:"locationId"`
	LocCode               string           `json:"locCode,omitempty"`
	LocName               string           `json:"locName,omitempty"`
	ItemID                uuid.UUID        `json:"itemId"`
	ItemCode              string           `json:"itemCode,omitempty"`
	ItemName              string           `json:"itemName,omitempty"`
	Spec                  string           `json:"spec,omitempty"`
	UnitName              string           `json:"unitName,omitempty"`
	CoverFileID           *uuid.UUID       `json:"coverFileId,omitempty"`
	ImageFileIDs          []uuid.UUID      `json:"imageFileIds,omitempty"`
	BatchID               uuid.UUID        `json:"batchId"`
	BatchNo               string           `json:"batchNo,omitempty"`
	ExpiryDate            *time.Time       `json:"expiryDate,omitempty"`
	StockStatus           string           `json:"stockStatus"`
	OnHandQty             decimal.Decimal  `json:"onHandQty"`
	ReservedQty           decimal.Decimal  `json:"reservedQty"`
	AvailableQty          decimal.Decimal  `json:"availableQty"`
	InTransitQty          decimal.Decimal  `json:"inTransitQty"`
	ExpectedInQty         decimal.Decimal  `json:"expectedInQty"`
	ExpectedOutQty        decimal.Decimal  `json:"expectedOutQty"`
	ProjectedAvailableQty decimal.Decimal  `json:"projectedAvailableQty"`
	AvgCost               *decimal.Decimal `json:"avgCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	StockAmount           *decimal.Decimal `json:"stockAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	AvgCostWithTax        *decimal.Decimal `json:"avgCostWithTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	StockTaxAmount        *decimal.Decimal `json:"stockTaxAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	StockAmountWithTax    *decimal.Decimal `json:"stockAmountWithTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	UpdatedAt             time.Time        `json:"updatedAt"`
}

type LedgerView struct {
	ID              uuid.UUID        `json:"id"`
	LedgerNo        string           `json:"ledgerNo"`
	WarehouseID     uuid.UUID        `json:"warehouseId"`
	WhName          string           `json:"whName,omitempty"`
	LocationID      uuid.UUID        `json:"locationId"`
	LocCode         string           `json:"locCode,omitempty"`
	LocName         string           `json:"locName,omitempty"`
	ItemID          uuid.UUID        `json:"itemId"`
	ItemCode        string           `json:"itemCode,omitempty"`
	ItemName        string           `json:"itemName,omitempty"`
	BatchID         uuid.UUID        `json:"batchId"`
	StockStatus     string           `json:"stockStatus"`
	BillType        string           `json:"billType"`
	BillID          uuid.UUID        `json:"billId"`
	BillNo          string           `json:"billNo"`
	BillLineID      uuid.UUID        `json:"billLineId"`
	PostSeq         int              `json:"postSeq"`
	Direction       string           `json:"direction"`
	Qty             decimal.Decimal  `json:"qty"`
	BeforeQty       decimal.Decimal  `json:"beforeQty"`
	AfterQty        decimal.Decimal  `json:"afterQty"`
	UnitCost        *decimal.Decimal `json:"unitCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Amount          *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	TaxRate         *decimal.Decimal `json:"taxRate,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	UnitCostWithTax *decimal.Decimal `json:"unitCostWithTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	TaxAmount       *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	AmountWithTax   *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	CostMethod      string           `json:"costMethod"`
	ReversalOf      *uuid.UUID       `json:"reversalOf,omitempty"`
	Remark          string           `json:"remark"`
	PostedAt        time.Time        `json:"postedAt"`
	PostedBy        *uuid.UUID       `json:"postedBy,omitempty"`
	PostedByName    string           `json:"postedByName,omitempty"`
}

type SerialTraceResp struct {
	Serial model.InvSerial        `json:"serial"`
	Traces []model.InvSerialTrace `json:"traces"`
}

// BatchView 批次档案列表视图（附带物料编码/名称）。
type BatchView struct {
	model.InvBatch
	ItemCode string `json:"itemCode,omitempty"`
	ItemName string `json:"itemName,omitempty"`
	Spec     string `json:"spec,omitempty"`
}

// SerialView 序列号台账列表视图（附带物料与仓库名称）。
type SerialView struct {
	model.InvSerial
	ItemCode string `json:"itemCode,omitempty"`
	ItemName string `json:"itemName,omitempty"`
	WhName   string `json:"whName,omitempty"`
}

// StockDetailResp 物料实时库存多维明细聚合响应（库存分布 + 生效中预留占用 + 近期出入库流水）。
type StockDetailResp struct {
	ItemID         uuid.UUID          `json:"itemId"`
	ItemCode       string             `json:"itemCode,omitempty"`
	ItemName       string             `json:"itemName,omitempty"`
	Spec           string             `json:"spec,omitempty"`
	UnitName       string             `json:"unitName,omitempty"`
	CoverFileID    *uuid.UUID         `json:"coverFileId,omitempty"`
	ImageFileIDs   []uuid.UUID        `json:"imageFileIds,omitempty"`
	WarehouseID    *uuid.UUID         `json:"warehouseId,omitempty"`
	TotalOnHand    decimal.Decimal    `json:"totalOnHand"`
	TotalReserved  decimal.Decimal    `json:"totalReserved"`
	TotalAvailable decimal.Decimal    `json:"totalAvailable"`
	TotalInTransit decimal.Decimal    `json:"totalInTransit"`
	Stocks         []StockView        `json:"stocks"`
	Reserves       []model.InvReserve `json:"reserves"`
	Ledgers        []LedgerView       `json:"ledgers"`
}
