package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// 供应商报价单业务状态常量（对齐 docs/20-业务模块/23-采购管理.md）。
const (
	QuoteStatusDraft     = "draft"
	QuoteStatusConfirmed = "confirmed"
	QuoteStatusExpired   = "expired"
)

// PurQuote 供应商报价单主表（pur_quote）。
type PurQuote struct {
	pgdb.BaseModel
	BillNo             string          `gorm:"column:bill_no;size:40;not null" json:"billNo"`
	BillDate           time.Time       `gorm:"column:bill_date;type:date;not null" json:"billDate"`
	RfqID              *uuid.UUID      `gorm:"column:rfq_id;type:uuid" json:"rfqId,omitempty"`
	SupplierID         uuid.UUID       `gorm:"column:supplier_id;type:uuid;not null" json:"supplierId"`
	CurrencyCode       string          `gorm:"column:currency_code;size:10;not null" json:"currencyCode"`
	TaxIncluded        bool            `gorm:"column:tax_included;not null;default:true" json:"taxIncluded"`
	ValidFrom          *time.Time      `gorm:"column:valid_from;type:date" json:"validFrom,omitempty"`
	ValidTo            *time.Time      `gorm:"column:valid_to;type:date" json:"validTo,omitempty"`
	PaymentTermID      *uuid.UUID      `gorm:"column:payment_term_id;type:uuid" json:"paymentTermId,omitempty"`
	QuoteStatus        string          `gorm:"column:quote_status;size:16;not null" json:"quoteStatus"`
	TotalAmount        decimal.Decimal `gorm:"column:total_amount;type:numeric(20,2);not null" json:"totalAmount" mask:"erp:field:pur_price" sens:"S2"`
	TotalTaxAmount     decimal.Decimal `gorm:"column:total_tax_amount;type:numeric(20,2);not null" json:"totalTaxAmount" mask:"erp:field:pur_price" sens:"S2"`
	TotalAmountWithTax decimal.Decimal `gorm:"column:total_amount_with_tax;type:numeric(20,2);not null" json:"totalAmountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	Remark             string          `gorm:"column:remark;size:500;not null" json:"remark"`
	Version            int             `gorm:"column:version;not null;default:1" json:"version"`
}

func (PurQuote) TableName() string { return "pur_quote" }

// PurQuoteItem 供应商报价单明细表（pur_quote_item，无软删除）。
type PurQuoteItem struct {
	ID            uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	QuoteID       uuid.UUID       `gorm:"column:quote_id;type:uuid;not null" json:"quoteId"`
	LineNo        int             `gorm:"column:line_no;not null" json:"lineNo"`
	RfqItemID     *uuid.UUID      `gorm:"column:rfq_item_id;type:uuid" json:"rfqItemId,omitempty"`
	ItemID        uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	UnitID        uuid.UUID       `gorm:"column:unit_id;type:uuid;not null" json:"unitId"`
	Qty           decimal.Decimal `gorm:"column:qty;type:numeric(20,6);not null" json:"qty"`
	Price         decimal.Decimal `gorm:"column:price;type:numeric(20,6);not null" json:"price" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate       decimal.Decimal `gorm:"column:tax_rate;type:numeric(10,4);not null" json:"taxRate"`
	PriceWithTax  decimal.Decimal `gorm:"column:price_with_tax;type:numeric(20,6);not null" json:"priceWithTax" mask:"erp:field:pur_price" sens:"S2"`
	Amount        decimal.Decimal `gorm:"column:amount;type:numeric(20,2);not null" json:"amount" mask:"erp:field:pur_price" sens:"S2"`
	TaxAmount     decimal.Decimal `gorm:"column:tax_amount;type:numeric(20,2);not null" json:"taxAmount" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax decimal.Decimal `gorm:"column:amount_with_tax;type:numeric(20,2);not null" json:"amountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	LeadTimeDays  int             `gorm:"column:lead_time_days;not null;default:0" json:"leadTimeDays"`
	Remark        string          `gorm:"column:remark;size:500;not null" json:"remark"`
}

func (PurQuoteItem) TableName() string { return "pur_quote_item" }
