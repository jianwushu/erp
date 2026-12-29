package types

import (
	"time"

	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type OtherInItemReq struct {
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

type SaveOtherInReq struct {
	BillDate      time.Time        `json:"billDate"`
	WarehouseID   uuid.UUID        `json:"warehouseId" binding:"required"`
	TaxIncluded   bool             `json:"taxIncluded"`
	ReasonCode    string           `json:"reasonCode"`
	DeptID        *uuid.UUID       `json:"deptId"`
	HandlerID     *uuid.UUID       `json:"handlerId"`
	DocStatus     string           `json:"docStatus"`
	SourceChannel string           `json:"sourceChannel"`
	Remark        string           `json:"remark"`
	Items         []OtherInItemReq `json:"items" binding:"required,min=1"`
}

type OtherOutItemReq struct {
	ItemID       uuid.UUID       `json:"itemId" binding:"required"`
	LocationID   uuid.UUID       `json:"locationId"`
	BatchID      uuid.UUID       `json:"batchId"`
	BatchNo      string          `json:"batchNo"`
	StockStatus  string          `json:"stockStatus"`
	Qty          decimal.Decimal `json:"qty"`
	SerialNos    []string        `json:"serialNos"`
	SerialPoolID *uuid.UUID      `json:"serialPoolId"`
	SrcType      string          `json:"srcType"`
	SrcID        *uuid.UUID      `json:"srcId"`
	SrcLineID    *uuid.UUID      `json:"srcLineId"`
	Remark       string          `json:"remark"`
}

type SaveOtherOutReq struct {
	BillDate      time.Time         `json:"billDate"`
	WarehouseID   uuid.UUID         `json:"warehouseId" binding:"required"`
	ReasonCode    string            `json:"reasonCode"`
	DeptID        *uuid.UUID        `json:"deptId"`
	HandlerID     *uuid.UUID        `json:"handlerId"`
	DocStatus     string            `json:"docStatus"`
	SourceChannel string            `json:"sourceChannel"`
	Remark        string            `json:"remark"`
	Items         []OtherOutItemReq `json:"items" binding:"required,min=1"`
}

// ==================== 出参 ====================

// OtherInListItem 其他入库单轻量列表项。
type OtherInListItem struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	BillDate           time.Time        `json:"billDate"`
	WarehouseID        uuid.UUID        `json:"warehouseId"`
	WhName             string           `json:"whName,omitempty"`
	ReasonCode         string           `json:"reasonCode"`
	DeptID             *uuid.UUID       `json:"deptId,omitempty"`
	DeptName           string           `json:"deptName,omitempty"`
	HandlerID          *uuid.UUID       `json:"handlerId,omitempty"`
	HandlerName        string           `json:"handlerName,omitempty"`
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

// OtherInItemView 其他入库单明细视图（含物料与库位只读展示名称）。
type OtherInItemView struct {
	ID              uuid.UUID        `json:"id"`
	OtherInID       uuid.UUID        `json:"otherInId"`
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

type OtherInDetailResp struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	BillDate           time.Time        `json:"billDate"`
	WarehouseID        uuid.UUID        `json:"warehouseId"`
	WhName             string           `json:"whName,omitempty"`
	ReasonCode         string           `json:"reasonCode"`
	DeptID             *uuid.UUID       `json:"deptId,omitempty"`
	HandlerID          *uuid.UUID       `json:"handlerId,omitempty"`
	HandlerName        string           `json:"handlerName,omitempty"`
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
	Items []OtherInItemView `json:"items"`
}

// OtherOutListItem 其他出库单轻量列表项。
type OtherOutListItem struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	BillDate           time.Time        `json:"billDate"`
	WarehouseID        uuid.UUID        `json:"warehouseId"`
	WhName             string           `json:"whName,omitempty"`
	ReasonCode         string           `json:"reasonCode"`
	DeptID             *uuid.UUID       `json:"deptId,omitempty"`
	DeptName           string           `json:"deptName,omitempty"`
	HandlerID          *uuid.UUID       `json:"handlerId,omitempty"`
	HandlerName        string           `json:"handlerName,omitempty"`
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

// OtherOutItemView 其他出库单明细视图（含物料与库位只读展示名称）。
type OtherOutItemView struct {
	ID              uuid.UUID        `json:"id"`
	OtherOutID      uuid.UUID        `json:"otherOutId"`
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
	BatchID         uuid.UUID        `json:"batchId"`
	BatchNo         string           `json:"batchNo"`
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
	SrcType         string           `json:"srcType,omitempty"`
	SrcID           *uuid.UUID       `json:"srcId,omitempty"`
	SrcLineID       *uuid.UUID       `json:"srcLineId,omitempty"`
	Remark          string           `json:"remark"`
}

type OtherOutDetailResp struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	BillDate           time.Time        `json:"billDate"`
	WarehouseID        uuid.UUID        `json:"warehouseId"`
	WhName             string           `json:"whName,omitempty"`
	ReasonCode         string           `json:"reasonCode"`
	DeptID             *uuid.UUID       `json:"deptId,omitempty"`
	HandlerID          *uuid.UUID       `json:"handlerId,omitempty"`
	HandlerName        string           `json:"handlerName,omitempty"`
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
	Items []OtherOutItemView `json:"items"`
}
