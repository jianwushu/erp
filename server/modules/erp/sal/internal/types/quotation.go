package types

import (
	"time"

	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type QuotationFilter struct {
	BillNo     string
	CustomerID *uuid.UUID
	DocStatus  string
	Status     string
	Page       int
	PageSize   int
}

type QuotationItemReq struct {
	ItemID       uuid.UUID       `json:"itemId"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty"`
	Price        decimal.Decimal `json:"price"`
	TaxRate      decimal.Decimal `json:"taxRate"`
	PriceWithTax decimal.Decimal `json:"priceWithTax"`
	DiscountRate decimal.Decimal `json:"discountRate"`
	PriceSource  string          `json:"priceSource"`
	DeliveryDate *time.Time      `json:"deliveryDate"`
	SrcType      string          `json:"srcType"`
	SrcID        *uuid.UUID      `json:"srcId"`
	SrcLineID    *uuid.UUID      `json:"srcLineId"`
	Remark       string          `json:"remark"`
}

type SaveQuotationReq struct {
	BillDate      time.Time          `json:"billDate"`
	CustomerID    uuid.UUID          `json:"customerId"`
	OwnerID       *uuid.UUID         `json:"ownerId"`
	DeptID        *uuid.UUID         `json:"deptId"`
	QuoteVersion  int                `json:"quoteVersion"`
	ValidFrom     time.Time          `json:"validFrom"`
	ValidTo       time.Time          `json:"validTo"`
	CurrencyCode  string             `json:"currencyCode"`
	ExchangeRate  decimal.Decimal    `json:"exchangeRate"`
	TaxIncluded   bool               `json:"taxIncluded"`
	PaymentTermID *uuid.UUID         `json:"paymentTermId"`
	SourceChannel string             `json:"sourceChannel"`
	Remark        string             `json:"remark"`
	Items         []QuotationItemReq `json:"items"`
}

// ==================== 出参 ====================

type QuotationItemDTO struct {
	ID                uuid.UUID        `json:"id"`
	QuotationID       uuid.UUID        `json:"quotationId"`
	LineNo            int              `json:"lineNo"`
	ItemID            uuid.UUID        `json:"itemId"`
	ItemCode          string           `json:"itemCode,omitempty"`
	ItemName          string           `json:"itemName,omitempty"`
	Spec              string           `json:"spec,omitempty"`
	UnitID            uuid.UUID        `json:"unitId"`
	UnitName          string           `json:"unitName,omitempty"`
	Qty               decimal.Decimal  `json:"qty"`
	BaseQty           decimal.Decimal  `json:"baseQty"`
	LinkedQty         decimal.Decimal  `json:"linkedQty"`
	ExecutedQty       decimal.Decimal  `json:"executedQty"`
	Price             *decimal.Decimal `json:"price,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxRate           decimal.Decimal  `json:"taxRate"`
	PriceWithTax      *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	DiscountRate      decimal.Decimal  `json:"discountRate"`
	Amount            *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxAmount         *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	AmountWithTax     *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmount        *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmountWithTax *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	PriceSource       string           `json:"priceSource"`
	FloorPrice        *decimal.Decimal `json:"floorPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BelowFloor        bool             `json:"belowFloor"`
	DeliveryDate      *time.Time       `json:"deliveryDate,omitempty"`
	SrcType           string           `json:"srcType,omitempty"`
	SrcID             *uuid.UUID       `json:"srcId,omitempty"`
	SrcLineID         *uuid.UUID       `json:"srcLineId,omitempty"`
	Closed            bool             `json:"closed"`
	Remark            string           `json:"remark"`
}

// QuotationListItemDTO 销售报价单列表轻量行模型：仅返回列表展示与行操作所需字段。
type QuotationListItemDTO struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	BillDate           time.Time        `json:"billDate"`
	CustomerID         uuid.UUID        `json:"customerId"`
	CustomerName       string           `json:"customerName,omitempty"`
	QuoteVersion       int              `json:"quoteVersion"`
	ValidFrom          time.Time        `json:"validFrom"`
	ValidTo            time.Time        `json:"validTo"`
	CurrencyCode       string           `json:"currencyCode"`
	TotalQty           decimal.Decimal  `json:"totalQty"`
	TotalAmountWithTax *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	EstProfit          *decimal.Decimal `json:"estProfit,omitempty" mask:"erp:field:margin" sens:"S2"`
	EstMarginRate      *decimal.Decimal `json:"estMarginRate,omitempty" mask:"erp:field:margin" sens:"S2"`
	BelowFloorPrice    bool             `json:"belowFloorPrice"`
	LowMargin          bool             `json:"lowMargin"`
	DocStatus          string           `json:"docStatus"`
	ExecStatus         string           `json:"execStatus"`
	Closed             bool             `json:"closed"`
	Status             string           `json:"status"`
	StatusLabel        string           `json:"statusLabel"`
	StatusTag          string           `json:"statusTag"`
	RemainQty          decimal.Decimal  `json:"remainQty"`
	CreatedAt          time.Time        `json:"createdAt"`
}

type QuotationDTO struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	BillDate           time.Time        `json:"billDate"`
	CustomerID         uuid.UUID        `json:"customerId"`
	CustomerCode       string           `json:"customerCode,omitempty"`
	CustomerName       string           `json:"customerName,omitempty"`
	OwnerID            *uuid.UUID       `json:"ownerId,omitempty"`
	OwnerName          string           `json:"ownerName,omitempty"`
	OwnerDeptName      string           `json:"ownerDeptName,omitempty"`
	DeptID             *uuid.UUID       `json:"deptId,omitempty"`
	QuoteVersion       int              `json:"quoteVersion"`
	ValidFrom          time.Time        `json:"validFrom"`
	ValidTo            time.Time        `json:"validTo"`
	CurrencyCode       string           `json:"currencyCode"`
	ExchangeRate       decimal.Decimal  `json:"exchangeRate"`
	TaxIncluded        bool             `json:"taxIncluded"`
	PaymentTermID      *uuid.UUID       `json:"paymentTermId,omitempty"`
	PaymentTermCode    string           `json:"paymentTermCode,omitempty"`
	PaymentTermName    string           `json:"paymentTermName,omitempty"`
	BelowFloorPrice    bool             `json:"belowFloorPrice"`
	LowMargin          bool             `json:"lowMargin"`
	SourceChannel      string           `json:"sourceChannel"`
	DocStatus          string           `json:"docStatus"`
	ExecStatus         string           `json:"execStatus"`
	Closed             bool             `json:"closed"`
	ClosedBy           *uuid.UUID       `json:"closedBy,omitempty"`
	ClosedAt           *time.Time       `json:"closedAt,omitempty"`
	CloseReason        string           `json:"closeReason,omitempty"`
	Status             string           `json:"status"`
	StatusLabel        string           `json:"statusLabel"`
	StatusTag          string           `json:"statusTag"`
	TotalQty           decimal.Decimal  `json:"totalQty"`
	TotalAmount        *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalTaxAmount     *decimal.Decimal `json:"totalTaxAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalAmountWithTax *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmount         *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmountWithTax  *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	EstCost            *decimal.Decimal `json:"estCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstProfit          *decimal.Decimal `json:"estProfit,omitempty" mask:"erp:field:margin" sens:"S2"`
	EstMarginRate      *decimal.Decimal `json:"estMarginRate,omitempty" mask:"erp:field:margin" sens:"S2"`
	RemainQty          decimal.Decimal  `json:"remainQty"`
	Remark             string           `json:"remark"`
	Version            int              `json:"version"`
	ApprovedBy         *uuid.UUID       `json:"approvedBy,omitempty"`
	ApprovedAt         *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt          time.Time        `json:"createdAt"`
	UpdatedAt          time.Time        `json:"updatedAt"`
	auditmeta.Names
	Items []QuotationItemDTO `json:"items,omitempty"`
}
