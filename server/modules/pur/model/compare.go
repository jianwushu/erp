package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// PurCompare 比价定标单主表（pur_compare）。
type PurCompare struct {
	pgdb.BaseModel
	BillNo             string          `gorm:"column:bill_no;size:40;not null" json:"billNo"`
	BillDate           time.Time       `gorm:"column:bill_date;type:date;not null" json:"billDate"`
	RfqID              uuid.UUID       `gorm:"column:rfq_id;type:uuid;not null" json:"rfqId"`
	DocStatus          string          `gorm:"column:doc_status;size:16;not null" json:"docStatus"`
	SyncToPriceList    bool            `gorm:"column:sync_to_price_list;not null;default:false" json:"syncToPriceList"`
	HasNonLowest       bool            `gorm:"column:has_non_lowest;not null;default:false" json:"hasNonLowest"`
	OverrideReason     string          `gorm:"column:override_reason;size:500;not null" json:"overrideReason"`
	TotalAmount        decimal.Decimal `gorm:"column:total_amount;type:numeric(20,2);not null" json:"totalAmount" mask:"erp:field:pur_price" sens:"S2"`
	TotalTaxAmount     decimal.Decimal `gorm:"column:total_tax_amount;type:numeric(20,2);not null" json:"totalTaxAmount" mask:"erp:field:pur_price" sens:"S2"`
	TotalAmountWithTax decimal.Decimal `gorm:"column:total_amount_with_tax;type:numeric(20,2);not null" json:"totalAmountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	Remark             string          `gorm:"column:remark;size:500;not null" json:"remark"`
	Version            int             `gorm:"column:version;not null;default:1" json:"version"`
	ApprovedBy         *uuid.UUID      `gorm:"column:approved_by;type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt         *time.Time      `gorm:"column:approved_at" json:"approvedAt,omitempty"`
}

func (PurCompare) TableName() string { return "pur_compare" }

// PurCompareItem 比价定标单明细表（pur_compare_item，无软删除）。
type PurCompareItem struct {
	ID              uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	CompareID       uuid.UUID       `gorm:"column:compare_id;type:uuid;not null" json:"compareId"`
	LineNo          int             `gorm:"column:line_no;not null" json:"lineNo"`
	RfqItemID       uuid.UUID       `gorm:"column:rfq_item_id;type:uuid;not null" json:"rfqItemId"`
	ItemID          uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	UnitID          uuid.UUID       `gorm:"column:unit_id;type:uuid;not null" json:"unitId"`
	DemandQty       decimal.Decimal `gorm:"column:demand_qty;type:numeric(20,6);not null" json:"demandQty"`
	AwardSupplierID uuid.UUID       `gorm:"column:award_supplier_id;type:uuid;not null" json:"awardSupplierId"`
	QuoteID         uuid.UUID       `gorm:"column:quote_id;type:uuid;not null" json:"quoteId"`
	QuoteItemID     uuid.UUID       `gorm:"column:quote_item_id;type:uuid;not null" json:"quoteItemId"`
	AwardQty        decimal.Decimal `gorm:"column:award_qty;type:numeric(20,6);not null" json:"awardQty"`
	Price           decimal.Decimal `gorm:"column:price;type:numeric(20,6);not null" json:"price" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate         decimal.Decimal `gorm:"column:tax_rate;type:numeric(10,4);not null" json:"taxRate"`
	PriceWithTax    decimal.Decimal `gorm:"column:price_with_tax;type:numeric(20,6);not null" json:"priceWithTax" mask:"erp:field:pur_price" sens:"S2"`
	Amount          decimal.Decimal `gorm:"column:amount;type:numeric(20,2);not null" json:"amount" mask:"erp:field:pur_price" sens:"S2"`
	TaxAmount       decimal.Decimal `gorm:"column:tax_amount;type:numeric(20,2);not null" json:"taxAmount" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax   decimal.Decimal `gorm:"column:amount_with_tax;type:numeric(20,2);not null" json:"amountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	LeadTimeDays    int             `gorm:"column:lead_time_days;not null;default:0" json:"leadTimeDays"`
	IsLowest        bool            `gorm:"column:is_lowest;not null;default:true" json:"isLowest"`
	NonLowestReason string          `gorm:"column:non_lowest_reason;size:500;not null" json:"nonLowestReason"`
	Remark          string          `gorm:"column:remark;size:500;not null" json:"remark"`
}

func (PurCompareItem) TableName() string { return "pur_compare_item" }
