package types

import (
	"time"

	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type TransferItemReq struct {
	ItemID         uuid.UUID       `json:"itemId" binding:"required"`
	FromLocationID uuid.UUID       `json:"fromLocationId"`
	ToLocationID   uuid.UUID       `json:"toLocationId"`
	BatchID        uuid.UUID       `json:"batchId"`
	BatchNo        string          `json:"batchNo"`
	StockStatus    string          `json:"stockStatus"`
	Qty            decimal.Decimal `json:"qty"`
	SerialNos      []string        `json:"serialNos"`
	SerialPoolID   *uuid.UUID      `json:"serialPoolId"`
	Remark         string          `json:"remark"`
}

type SaveTransferReq struct {
	BillDate      time.Time         `json:"billDate"`
	FromWhID      uuid.UUID         `json:"fromWhId" binding:"required"`
	ToWhID        uuid.UUID         `json:"toWhId" binding:"required"`
	TransferMode  string            `json:"transferMode"` // one_step | two_step
	DocStatus     string            `json:"docStatus"`
	SourceChannel string            `json:"sourceChannel"`
	Remark        string            `json:"remark"`
	Items         []TransferItemReq `json:"items" binding:"required,min=1"`
}

// ==================== 出参 ====================

// TransferListItem 调拨单轻量列表项。
type TransferListItem struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	BillDate           time.Time        `json:"billDate"`
	FromWhID           uuid.UUID        `json:"fromWhId"`
	FromWhName         string           `json:"fromWhName,omitempty"`
	ToWhID             uuid.UUID        `json:"toWhId"`
	ToWhName           string           `json:"toWhName,omitempty"`
	TransferMode       string           `json:"transferMode"`
	InStatus           string           `json:"inStatus"`
	DocStatus          string           `json:"docStatus"`
	TotalQty           decimal.Decimal  `json:"totalQty"`
	TotalAmount        *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	TotalTaxAmount     *decimal.Decimal `json:"totalTaxAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	TotalAmountWithTax *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	SourceChannel      string           `json:"sourceChannel"`
	Remark             string           `json:"remark"`
	ApprovedAt         *time.Time       `json:"approvedAt,omitempty"`
	ReceivedAt         *time.Time       `json:"receivedAt,omitempty"`
	CreatedAt          time.Time        `json:"createdAt"`
	UpdatedAt          time.Time        `json:"updatedAt"`
}

// TransferItemView 调拨单明细视图（含物料与调出/调入库位只读展示名称）。
type TransferItemView struct {
	ID              uuid.UUID        `json:"id"`
	TransferID      uuid.UUID        `json:"transferId"`
	LineNo          int              `json:"lineNo"`
	ItemID          uuid.UUID        `json:"itemId"`
	ItemCode        string           `json:"itemCode,omitempty"`
	ItemName        string           `json:"itemName,omitempty"`
	Spec            string           `json:"spec,omitempty"`
	UnitName        string           `json:"unitName,omitempty"`
	TrackMode       string           `json:"trackMode,omitempty"`
	FromLocationID  uuid.UUID        `json:"fromLocationId"`
	FromLocCode     string           `json:"fromLocCode,omitempty"`
	FromLocName     string           `json:"fromLocName,omitempty"`
	ToLocationID    uuid.UUID        `json:"toLocationId"`
	ToLocCode       string           `json:"toLocCode,omitempty"`
	ToLocName       string           `json:"toLocName,omitempty"`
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
	Remark          string           `json:"remark"`
}

type TransferDetailResp struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	BillDate           time.Time        `json:"billDate"`
	FromWhID           uuid.UUID        `json:"fromWhId"`
	FromWhName         string           `json:"fromWhName,omitempty"`
	ToWhID             uuid.UUID        `json:"toWhId"`
	ToWhName           string           `json:"toWhName,omitempty"`
	TransferMode       string           `json:"transferMode"`
	InStatus           string           `json:"inStatus"`
	DocStatus          string           `json:"docStatus"`
	PostSeq            int              `json:"postSeq"`
	ReceivePostSeq     int              `json:"receivePostSeq"`
	TotalQty           decimal.Decimal  `json:"totalQty"`
	TotalAmount        *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	TotalTaxAmount     *decimal.Decimal `json:"totalTaxAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	TotalAmountWithTax *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	SourceChannel      string           `json:"sourceChannel"`
	Remark             string           `json:"remark"`
	Version            int              `json:"version"`
	CreatedBy          *uuid.UUID       `json:"createdBy,omitempty"`
	UpdatedBy          *uuid.UUID       `json:"updatedBy,omitempty"`
	ApprovedBy         *uuid.UUID       `json:"approvedBy,omitempty"`
	ApprovedAt         *time.Time       `json:"approvedAt,omitempty"`
	ReceivedBy         *uuid.UUID       `json:"receivedBy,omitempty"`
	ReceivedAt         *time.Time       `json:"receivedAt,omitempty"`
	CreatedAt          time.Time        `json:"createdAt"`
	UpdatedAt          time.Time        `json:"updatedAt"`
	auditmeta.Names
	Items []TransferItemView `json:"items"`
}
