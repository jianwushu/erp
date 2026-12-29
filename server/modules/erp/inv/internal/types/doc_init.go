package types

import (
	"time"

	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type InitItemReq struct {
	ItemID          uuid.UUID       `json:"itemId" binding:"required"`
	LocationID      uuid.UUID       `json:"locationId"`
	BatchNo         string          `json:"batchNo"`
	ProdDate        *time.Time      `json:"prodDate"`
	ExpiryDate      *time.Time      `json:"expiryDate"`
	StockStatus     string          `json:"stockStatus"`
	Qty             decimal.Decimal `json:"qty"`
	UnitCost        decimal.Decimal `json:"unitCost"`
	UnitCostWithTax decimal.Decimal `json:"unitCostWithTax"`
	TaxRate         decimal.Decimal `json:"taxRate"`
	Amount          decimal.Decimal `json:"amount"`
	SerialNos       []string        `json:"serialNos"`
	SerialPoolID    *uuid.UUID      `json:"serialPoolId"`
	Remark          string          `json:"remark"`
}

type SaveInitReq struct {
	BillDate      time.Time     `json:"billDate"`
	WarehouseID   uuid.UUID     `json:"warehouseId" binding:"required"`
	TaxIncluded   bool          `json:"taxIncluded"`
	DocStatus     string        `json:"docStatus"` // draft | pending
	SourceChannel string        `json:"sourceChannel"`
	Remark        string        `json:"remark"`
	Items         []InitItemReq `json:"items" binding:"required,min=1"`
}

// ==================== 出参 ====================

// InitListItem 期初库存单轻量列表项。
type InitListItem struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	BillDate           time.Time        `json:"billDate"`
	WarehouseID        uuid.UUID        `json:"warehouseId"`
	WhName             string           `json:"whName,omitempty"`
	DocStatus          string           `json:"docStatus"`
	TaxIncluded        bool             `json:"taxIncluded"`
	TotalQty           decimal.Decimal  `json:"totalQty"`
	TotalAmount        *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	TotalTaxAmount     *decimal.Decimal `json:"totalTaxAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	TotalAmountWithTax *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	SourceChannel      string           `json:"sourceChannel"`
	Remark             string           `json:"remark"`
	ApprovedAt         *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt          time.Time        `json:"createdAt"`
	UpdatedAt          time.Time        `json:"updatedAt"`
}

// InitItemView 期初库存单明细视图（含物料与库位只读展示名称）。
type InitItemView struct {
	ID              uuid.UUID        `json:"id"`
	InitID          uuid.UUID        `json:"initId"`
	LineNo          int              `json:"lineNo"`
	ItemID          uuid.UUID        `json:"itemId"`
	ItemCode        string           `json:"itemCode,omitempty"`
	ItemName        string           `json:"itemName,omitempty"`
	Spec            string           `json:"spec,omitempty"`
	UnitName        string           `json:"unitName,omitempty"`
	TrackMode       string           `json:"trackMode,omitempty"`
	LocationID      uuid.UUID        `json:"locationId"`
	LocCode         string           `json:"locCode,omitempty"`
	LocName         string           `json:"locName,omitempty"`
	BatchNo         string           `json:"batchNo"`
	ProdDate        *time.Time       `json:"prodDate,omitempty"`
	ExpiryDate      *time.Time       `json:"expiryDate,omitempty"`
	StockStatus     string           `json:"stockStatus"`
	Qty             decimal.Decimal  `json:"qty"`
	UnitCost        *decimal.Decimal `json:"unitCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Amount          *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	TaxRate         decimal.Decimal  `json:"taxRate"`
	UnitCostWithTax *decimal.Decimal `json:"unitCostWithTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	TaxAmount       *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	AmountWithTax   *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	SerialPoolID    *uuid.UUID       `json:"serialPoolId,omitempty"`
	SerialCount     int              `json:"serialCount"`
	SerialPreview   []string         `json:"serialPreview,omitempty"`
	Remark          string           `json:"remark"`
}

type InitDetailResp struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	BillDate           time.Time        `json:"billDate"`
	WarehouseID        uuid.UUID        `json:"warehouseId"`
	WhName             string           `json:"whName,omitempty"`
	DocStatus          string           `json:"docStatus"`
	PostSeq            int              `json:"postSeq"`
	TotalQty           decimal.Decimal  `json:"totalQty"`
	TotalAmount        *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	TaxIncluded        bool             `json:"taxIncluded"`
	TotalTaxAmount     *decimal.Decimal `json:"totalTaxAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	TotalAmountWithTax *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	SourceChannel      string           `json:"sourceChannel"`
	Remark             string           `json:"remark"`
	Version            int              `json:"version"`
	CreatedBy          *uuid.UUID       `json:"createdBy,omitempty"`
	UpdatedBy          *uuid.UUID       `json:"updatedBy,omitempty"`
	ApprovedBy         *uuid.UUID       `json:"approvedBy,omitempty"`
	ApprovedAt         *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt          time.Time        `json:"createdAt"`
	UpdatedAt          time.Time        `json:"updatedAt"`
	auditmeta.Names
	Items []InitItemView `json:"items"`
}
