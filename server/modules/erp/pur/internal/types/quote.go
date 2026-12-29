package types

import (
	"time"

	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type QuoteQuery struct {
	BillNo      string
	RFQID       *uuid.UUID
	SupplierID  *uuid.UUID
	QuoteStatus string
	DocStatus   string
	// Status 按统一状态过滤（见 erpkit/docstate.Status）
	Status   string
	Page     int
	PageSize int
}

type QuoteItemReq struct {
	RFQItemID    *uuid.UUID      `json:"rfqItemId"`
	ItemID       uuid.UUID       `json:"itemId"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty"`
	MinQty       decimal.Decimal `json:"minQty"`
	Price        decimal.Decimal `json:"price"`
	TaxRate      decimal.Decimal `json:"taxRate"`
	PriceWithTax decimal.Decimal `json:"priceWithTax"`
	LeadTimeDays int             `json:"leadTimeDays"`
	Remark       string          `json:"remark"`
}

type SaveQuoteReq struct {
	RFQID        *uuid.UUID      `json:"rfqId"`
	SupplierID   uuid.UUID       `json:"supplierId"`
	QuoteDate    *time.Time      `json:"quoteDate"`
	ValidFrom    *time.Time      `json:"validFrom"`
	ValidTo      *time.Time      `json:"validTo"`
	CurrencyCode string          `json:"currencyCode"`
	ExchangeRate decimal.Decimal `json:"exchangeRate"`
	TaxIncluded  *bool           `json:"taxIncluded"`
	Remark       string          `json:"remark"`
	AutoConfirm  bool            `json:"autoConfirm"`
	Items        []QuoteItemReq  `json:"items"`
}

// ==================== 出参 ====================

type QuoteView struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	RFQID              *uuid.UUID       `json:"rfqId,omitempty"`
	RFQBillNo          string           `json:"rfqBillNo,omitempty"`
	SupplierID         uuid.UUID        `json:"supplierId"`
	SupplierCode       string           `json:"supplierCode,omitempty"`
	SupplierName       string           `json:"supplierName,omitempty"`
	QuoteDate          string           `json:"quoteDate"`
	ValidFrom          string           `json:"validFrom"`
	ValidTo            *string          `json:"validTo,omitempty"`
	CurrencyCode       string           `json:"currencyCode"`
	ExchangeRate       decimal.Decimal  `json:"exchangeRate"`
	TaxIncluded        bool             `json:"taxIncluded"`
	DocStatus          string           `json:"docStatus"`
	QuoteStatus        string           `json:"quoteStatus"`
	Status             string           `json:"status"`
	StatusLabel        string           `json:"statusLabel"`
	StatusTag          string           `json:"statusTag"`
	ItemCount          int              `json:"itemCount"`
	TotalAmount        *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalTaxAmount     *decimal.Decimal `json:"totalTaxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalAmountWithTax *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Remark             string           `json:"remark"`
	ApprovedAt         *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt          time.Time        `json:"createdAt"`
}

type QuoteItemView struct {
	ID            uuid.UUID        `json:"id"`
	QuoteID       uuid.UUID        `json:"quoteId"`
	RFQItemID     *uuid.UUID       `json:"rfqItemId,omitempty"`
	LineNo        int              `json:"lineNo"`
	ItemID        uuid.UUID        `json:"itemId"`
	ItemCode      string           `json:"itemCode,omitempty"`
	ItemName      string           `json:"itemName,omitempty"`
	Spec          string           `json:"spec,omitempty"`
	UnitID        uuid.UUID        `json:"unitId"`
	UnitName      string           `json:"unitName,omitempty"`
	Qty           decimal.Decimal  `json:"qty"`
	MinQty        decimal.Decimal  `json:"minQty"`
	Price         *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate       decimal.Decimal  `json:"taxRate"`
	PriceWithTax  *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Amount        *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxAmount     *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LeadTimeDays  int              `json:"leadTimeDays"`
	IsWinner      bool             `json:"isWinner"`
	WinQty        decimal.Decimal  `json:"winQty"`
	Remark        string           `json:"remark"`
}

type QuoteDetailResp struct {
	QuoteView
	auditmeta.Names
	UpdatedAt time.Time       `json:"updatedAt"`
	Items     []QuoteItemView `json:"items"`
}
