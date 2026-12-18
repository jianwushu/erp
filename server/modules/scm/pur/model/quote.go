package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// PurQuote 供应商报价单主表（pur_quote）。
type PurQuote struct {
	pgdb.BaseModel
	BillNo             string          `gorm:"column:bill_no;size:40;not null" json:"billNo"`
	RFQID              *uuid.UUID      `gorm:"column:rfq_id;type:uuid" json:"rfqId,omitempty"`
	RFQBillNo          string          `gorm:"column:rfq_bill_no;size:40;not null;default:''" json:"rfqBillNo"`
	SupplierID         uuid.UUID       `gorm:"column:supplier_id;type:uuid;not null" json:"supplierId"`
	QuoteDate          time.Time       `gorm:"column:quote_date;type:date;not null" json:"quoteDate"`
	ValidFrom          time.Time       `gorm:"column:valid_from;type:date;not null" json:"validFrom"`
	ValidTo            *time.Time      `gorm:"column:valid_to;type:date" json:"validTo,omitempty"`
	CurrencyCode       string          `gorm:"column:currency_code;size:10;not null;default:'CNY'" json:"currencyCode"`
	ExchangeRate       decimal.Decimal `gorm:"column:exchange_rate;type:numeric(18,8);not null;default:1" json:"exchangeRate"`
	TaxIncluded        bool            `gorm:"column:tax_included;not null;default:true" json:"taxIncluded"`
	DocStatus          string          `gorm:"column:doc_status;size:16;not null;default:'draft'" json:"docStatus"`
	QuoteStatus        string          `gorm:"column:quote_status;size:16;not null;default:'draft'" json:"quoteStatus"` // draft | confirmed | awarded | rejected | expired
	TotalAmount        decimal.Decimal `gorm:"column:total_amount;type:numeric(20,2);not null;default:0" json:"totalAmount" mask:"erp:field:pur_price" sens:"S2"`
	TotalTaxAmount     decimal.Decimal `gorm:"column:total_tax_amount;type:numeric(20,2);not null;default:0" json:"totalTaxAmount" mask:"erp:field:pur_price" sens:"S2"`
	TotalAmountWithTax decimal.Decimal `gorm:"column:total_amount_with_tax;type:numeric(20,2);not null;default:0" json:"totalAmountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmount         decimal.Decimal `gorm:"column:base_amount;type:numeric(20,2);not null;default:0" json:"baseAmount" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmountWithTax  decimal.Decimal `gorm:"column:base_amount_with_tax;type:numeric(20,2);not null;default:0" json:"baseAmountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	Remark             string          `gorm:"column:remark;size:500;not null;default:''" json:"remark"`
	Version            int             `gorm:"column:version;not null;default:1" json:"version"`
	ApprovedBy         *uuid.UUID      `gorm:"column:approved_by;type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt         *time.Time      `gorm:"column:approved_at" json:"approvedAt,omitempty"`
	WfInstanceID       *uuid.UUID      `gorm:"column:wf_instance_id;type:uuid" json:"wfInstanceId,omitempty"`
}

func (PurQuote) TableName() string { return "pur_quote" }

// PurQuoteItem 供应商报价单明细行（pur_quote_item）。
type PurQuoteItem struct {
	ID            uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	QuoteID       uuid.UUID       `gorm:"column:quote_id;type:uuid;not null" json:"quoteId"`
	RFQItemID     *uuid.UUID      `gorm:"column:rfq_item_id;type:uuid" json:"rfqItemId,omitempty"`
	LineNo        int             `gorm:"column:line_no;not null" json:"lineNo"`
	ItemID        uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	UnitID        uuid.UUID       `gorm:"column:unit_id;type:uuid;not null" json:"unitId"`
	Qty           decimal.Decimal `gorm:"column:qty;type:numeric(20,6);not null;default:0" json:"qty"`
	MinQty        decimal.Decimal `gorm:"column:min_qty;type:numeric(20,6);not null;default:1" json:"minQty"`
	Price         decimal.Decimal `gorm:"column:price;type:numeric(20,6);not null;default:0" json:"price" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate       decimal.Decimal `gorm:"column:tax_rate;type:numeric(10,4);not null;default:13" json:"taxRate"`
	PriceWithTax  decimal.Decimal `gorm:"column:price_with_tax;type:numeric(20,6);not null;default:0" json:"priceWithTax" mask:"erp:field:pur_price" sens:"S2"`
	Amount        decimal.Decimal `gorm:"column:amount;type:numeric(20,2);not null;default:0" json:"amount" mask:"erp:field:pur_price" sens:"S2"`
	TaxAmount     decimal.Decimal `gorm:"column:tax_amount;type:numeric(20,2);not null;default:0" json:"taxAmount" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax decimal.Decimal `gorm:"column:amount_with_tax;type:numeric(20,2);not null;default:0" json:"amountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	LeadTimeDays  int             `gorm:"column:lead_time_days;not null;default:0" json:"leadTimeDays"`
	IsWinner      bool            `gorm:"column:is_winner;not null;default:false" json:"isWinner"`
	WinQty        decimal.Decimal `gorm:"column:win_qty;type:numeric(20,6);not null;default:0" json:"winQty"`
	Remark        string          `gorm:"column:remark;size:500;not null;default:''" json:"remark"`
}

func (PurQuoteItem) TableName() string { return "pur_quote_item" }
