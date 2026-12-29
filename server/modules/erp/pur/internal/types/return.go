package types

import (
	"time"

	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type ReturnQuery struct {
	BillNo      string
	SupplierID  *uuid.UUID
	WarehouseID *uuid.UUID
	ReceiptID   *uuid.UUID
	DocStatus   string
	Status      string
	Page        int
	PageSize    int
}

type ReturnItemReq struct {
	ReceiptID     *uuid.UUID      `json:"receiptId"`
	ReceiptItemID *uuid.UUID      `json:"receiptItemId"`
	PoID          *uuid.UUID      `json:"poId"`
	PoItemID      *uuid.UUID      `json:"poItemId"`
	ItemID        uuid.UUID       `json:"itemId" binding:"required"`
	UnitID        uuid.UUID       `json:"unitId"`
	Qty           decimal.Decimal `json:"qty"`
	WarehouseID   *uuid.UUID      `json:"warehouseId"`
	LocationID    *uuid.UUID      `json:"locationId"`
	BatchNo       string          `json:"batchNo"`
	SerialNos     []string        `json:"serialNos"`
	SerialPoolID  *uuid.UUID      `json:"serialPoolId"`
	Price         decimal.Decimal `json:"price"`
	TaxRate       decimal.Decimal `json:"taxRate"`
	PriceWithTax  decimal.Decimal `json:"priceWithTax"`
	Remark        string          `json:"remark"`
}

type SaveReturnReq struct {
	BillDate       time.Time       `json:"billDate"`
	SupplierID     *uuid.UUID      `json:"supplierId"`
	WarehouseID    uuid.UUID       `json:"warehouseId"`
	ReceiptID      *uuid.UUID      `json:"receiptId"`
	OrderID        *uuid.UUID      `json:"orderId"`
	CurrencyCode   string          `json:"currencyCode"`
	ExchangeRate   decimal.Decimal `json:"exchangeRate"`
	TaxIncluded    *bool           `json:"taxIncluded"`
	ReturnReason   string          `json:"returnReason"`
	IsQualityIssue bool            `json:"isQualityIssue"`
	SourceChannel  string          `json:"sourceChannel"`
	Remark         string          `json:"remark"`
	Items          []ReturnItemReq `json:"items" binding:"required,min=1"`
}

type PushReceiptToReturnLineReq struct {
	ReceiptItemID uuid.UUID       `json:"receiptItemId" binding:"required"`
	Qty           decimal.Decimal `json:"qty"`
	SerialNos     []string        `json:"serialNos"`
	SerialPoolID  *uuid.UUID      `json:"serialPoolId"`
}

type PushReceiptToReturnReq struct {
	BillDate       time.Time                    `json:"billDate"`
	ReturnReason   string                       `json:"returnReason"`
	IsQualityIssue bool                         `json:"isQualityIssue"`
	Remark         string                       `json:"remark"`
	Lines          []PushReceiptToReturnLineReq `json:"lines"`
}

// ==================== 出参 ====================

type ReturnItemView struct {
	ID                uuid.UUID        `json:"id"`
	ReturnID          uuid.UUID        `json:"returnId"`
	LineNo            int              `json:"lineNo"`
	ReceiptID         *uuid.UUID       `json:"receiptId,omitempty"`
	ReceiptItemID     *uuid.UUID       `json:"receiptItemId,omitempty"`
	PoID              *uuid.UUID       `json:"poId,omitempty"`
	PoItemID          *uuid.UUID       `json:"poItemId,omitempty"`
	ItemID            uuid.UUID        `json:"itemId"`
	ItemCode          string           `json:"itemCode,omitempty"`
	ItemName          string           `json:"itemName,omitempty"`
	Spec              string           `json:"spec,omitempty"`
	UnitID            uuid.UUID        `json:"unitId"`
	UnitName          string           `json:"unitName,omitempty"`
	Qty               decimal.Decimal  `json:"qty"`
	BaseQty           decimal.Decimal  `json:"baseQty"`
	WarehouseID       uuid.UUID        `json:"warehouseId"`
	WarehouseName     string           `json:"warehouseName,omitempty"`
	LocationID        uuid.UUID        `json:"locationId"`
	LocationName      string           `json:"locationName,omitempty"`
	BatchNo           string           `json:"batchNo,omitempty"`
	SerialNos         []string         `json:"serialNos,omitempty"`
	SerialPoolID      *uuid.UUID       `json:"serialPoolId,omitempty"`
	SerialCount       int              `json:"serialCount"`
	SerialPreview     []string         `json:"serialPreview,omitempty"`
	Price             *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate           decimal.Decimal  `json:"taxRate"`
	PriceWithTax      *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Amount            *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxAmount         *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax     *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmount        *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmountWithTax *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	InvUnitCost       *decimal.Decimal `json:"invUnitCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	InvAmount         *decimal.Decimal `json:"invAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark            string           `json:"remark"`
}

type ReturnView struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	BillDate           time.Time        `json:"billDate"`
	SupplierID         *uuid.UUID       `json:"supplierId,omitempty"`
	SupplierCode       string           `json:"supplierCode,omitempty"`
	SupplierName       string           `json:"supplierName,omitempty"`
	WarehouseID        uuid.UUID        `json:"warehouseId"`
	WarehouseName      string           `json:"warehouseName,omitempty"`
	WarehouseNames     []string         `json:"warehouseNames,omitempty"`
	ReceiptID          *uuid.UUID       `json:"receiptId,omitempty"`
	ReceiptBillNo      string           `json:"receiptBillNo,omitempty"`
	OrderID            *uuid.UUID       `json:"orderId,omitempty"`
	OrderBillNo        string           `json:"orderBillNo,omitempty"`
	CurrencyCode       string           `json:"currencyCode"`
	ExchangeRate       decimal.Decimal  `json:"exchangeRate"`
	TaxIncluded        bool             `json:"taxIncluded"`
	ReturnReason       string           `json:"returnReason"`
	IsQualityIssue     bool             `json:"isQualityIssue"`
	SourceChannel      string           `json:"sourceChannel"`
	DocStatus          string           `json:"docStatus"`
	Status             string           `json:"status"`
	StatusLabel        string           `json:"statusLabel"`
	StatusTag          string           `json:"statusTag"`
	PostSeq            int              `json:"postSeq"`
	TotalQty           decimal.Decimal  `json:"totalQty"`
	TotalAmount        *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalTaxAmount     *decimal.Decimal `json:"totalTaxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalAmountWithTax *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmount         *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmountWithTax  *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Remark             string           `json:"remark"`
	Version            int              `json:"version"`
	ApprovedAt         *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt          time.Time        `json:"createdAt"`
	UpdatedAt          time.Time        `json:"updatedAt"`
}

type ReturnDetailResp struct {
	ReturnView
	auditmeta.Names
	Items []ReturnItemView `json:"items"`
}
