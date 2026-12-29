package types

import (
	"time"

	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type OutboundFilter struct {
	BillNo      string
	CustomerID  *uuid.UUID
	WarehouseID *uuid.UUID
	DocStatus   string
	Status      string
	Page        int
	PageSize    int
}

type OutboundItemReq struct {
	SOID         *uuid.UUID      `json:"soId"`
	SOItemID     *uuid.UUID      `json:"soItemId"`
	ItemID       uuid.UUID       `json:"itemId"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty"`
	WarehouseID  uuid.UUID       `json:"warehouseId"`
	LocationID   *uuid.UUID      `json:"locationId"`
	BatchNo      string          `json:"batchNo"`
	SerialNos    string          `json:"serialNos"`
	SerialPoolID *uuid.UUID      `json:"serialPoolId"`
	Price        decimal.Decimal `json:"price"`
	TaxRate      decimal.Decimal `json:"taxRate"`
	PriceWithTax decimal.Decimal `json:"priceWithTax"`
	Remark       string          `json:"remark"`
}

type SaveOutboundReq struct {
	BillDate      time.Time         `json:"billDate"`
	CustomerID    uuid.UUID         `json:"customerId"`
	WarehouseID   uuid.UUID         `json:"warehouseId"`
	OrderID       *uuid.UUID        `json:"orderId"`
	CurrencyCode  string            `json:"currencyCode"`
	ExchangeRate  decimal.Decimal   `json:"exchangeRate"`
	TaxIncluded   bool              `json:"taxIncluded"`
	SourceChannel string            `json:"sourceChannel"`
	Remark        string            `json:"remark"`
	Items         []OutboundItemReq `json:"items"`
}

// ==================== 出参 ====================

type OutboundItemDTO struct {
	ID                uuid.UUID        `json:"id"`
	OutboundID        uuid.UUID        `json:"outboundId"`
	LineNo            int              `json:"lineNo"`
	SOID              *uuid.UUID       `json:"soId,omitempty"`
	SOItemID          *uuid.UUID       `json:"soItemId,omitempty"`
	ItemID            uuid.UUID        `json:"itemId"`
	ItemCode          string           `json:"itemCode,omitempty"`
	ItemName          string           `json:"itemName,omitempty"`
	Spec              string           `json:"spec,omitempty"`
	UnitID            uuid.UUID        `json:"unitId"`
	UnitName          string           `json:"unitName,omitempty"`
	Qty               decimal.Decimal  `json:"qty"`
	BaseQty           decimal.Decimal  `json:"baseQty"`
	LinkedQty         decimal.Decimal  `json:"linkedQty"`
	ReturnedQty       decimal.Decimal  `json:"returnedQty"`
	WarehouseID       uuid.UUID        `json:"warehouseId"`
	WarehouseName     string           `json:"warehouseName,omitempty"`
	LocationID        *uuid.UUID       `json:"locationId,omitempty"`
	LocationCode      string           `json:"locationCode,omitempty"`
	LocationName      string           `json:"locationName,omitempty"`
	BatchNo           string           `json:"batchNo"`
	SerialNos         string           `json:"serialNos"`
	SerialPoolID      *uuid.UUID       `json:"serialPoolId,omitempty"`
	SerialCount       int              `json:"serialCount"`
	SerialPreview     []string         `json:"serialPreview,omitempty"`
	Price             *decimal.Decimal `json:"price,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxRate           decimal.Decimal  `json:"taxRate"`
	PriceWithTax      *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	Amount            *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxAmount         *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	AmountWithTax     *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmount        *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmountWithTax *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	CostUnitPrice     *decimal.Decimal `json:"costUnitPrice,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	CostAmount        *decimal.Decimal `json:"costAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	LineProfit        *decimal.Decimal `json:"lineProfit,omitempty" mask:"erp:field:margin" sens:"S2"`
	OnTime            *bool            `json:"onTime,omitempty"`
	Remark            string           `json:"remark"`
}

// OutboundListItemDTO 销售出库单列表轻量行模型：仅返回列表展示与行操作所需字段。
type OutboundListItemDTO struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	BillDate           time.Time        `json:"billDate"`
	CustomerID         uuid.UUID        `json:"customerId"`
	CustomerName       string           `json:"customerName,omitempty"`
	WarehouseID        uuid.UUID        `json:"warehouseId"`
	WarehouseName      string           `json:"warehouseName,omitempty"`
	WarehouseNames     []string         `json:"warehouseNames,omitempty"`
	OrderID            *uuid.UUID       `json:"orderId,omitempty"`
	OrderBillNo        string           `json:"orderBillNo,omitempty"`
	CurrencyCode       string           `json:"currencyCode"`
	TotalQty           decimal.Decimal  `json:"totalQty"`
	TotalAmountWithTax *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalCostAmount    *decimal.Decimal `json:"totalCostAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualProfit       *decimal.Decimal `json:"actualProfit,omitempty" mask:"erp:field:margin" sens:"S2"`
	ActualMarginRate   *decimal.Decimal `json:"actualMarginRate,omitempty" mask:"erp:field:margin" sens:"S2"`
	OnTimeDelivery     *bool            `json:"onTimeDelivery,omitempty"`
	DocStatus          string           `json:"docStatus"`
	ExecStatus         string           `json:"execStatus"`
	Status             string           `json:"status"`
	StatusLabel        string           `json:"statusLabel"`
	StatusTag          string           `json:"statusTag"`
	RemainQty          decimal.Decimal  `json:"remainQty"`
	CreatedAt          time.Time        `json:"createdAt"`
}

type OutboundDTO struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	BillDate           time.Time        `json:"billDate"`
	CustomerID         uuid.UUID        `json:"customerId"`
	CustomerCode       string           `json:"customerCode,omitempty"`
	CustomerName       string           `json:"customerName,omitempty"`
	WarehouseID        uuid.UUID        `json:"warehouseId"`
	WarehouseName      string           `json:"warehouseName,omitempty"`
	WarehouseNames     []string         `json:"warehouseNames,omitempty"`
	OrderID            *uuid.UUID       `json:"orderId,omitempty"`
	OrderBillNo        string           `json:"orderBillNo,omitempty"`
	CurrencyCode       string           `json:"currencyCode"`
	ExchangeRate       decimal.Decimal  `json:"exchangeRate"`
	TaxIncluded        bool             `json:"taxIncluded"`
	SourceChannel      string           `json:"sourceChannel"`
	DocStatus          string           `json:"docStatus"`
	ExecStatus         string           `json:"execStatus"`
	Status             string           `json:"status"`
	StatusLabel        string           `json:"statusLabel"`
	StatusTag          string           `json:"statusTag"`
	PostSeq            int              `json:"postSeq"`
	TotalQty           decimal.Decimal  `json:"totalQty"`
	TotalAmount        *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalTaxAmount     *decimal.Decimal `json:"totalTaxAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalAmountWithTax *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmount         *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmountWithTax  *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalCostAmount    *decimal.Decimal `json:"totalCostAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualProfit       *decimal.Decimal `json:"actualProfit,omitempty" mask:"erp:field:margin" sens:"S2"`
	ActualMarginRate   *decimal.Decimal `json:"actualMarginRate,omitempty" mask:"erp:field:margin" sens:"S2"`
	OnTimeDelivery     *bool            `json:"onTimeDelivery,omitempty"`
	RemainQty          decimal.Decimal  `json:"remainQty"`
	Remark             string           `json:"remark"`
	Version            int              `json:"version"`
	ApprovedBy         *uuid.UUID       `json:"approvedBy,omitempty"`
	ApprovedAt         *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt          time.Time        `json:"createdAt"`
	UpdatedAt          time.Time        `json:"updatedAt"`
	auditmeta.Names
	Items []OutboundItemDTO `json:"items,omitempty"`
}
