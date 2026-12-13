package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// PurPriceList 采购价目表主表（pur_price_list）。
type PurPriceList struct {
	pgdb.BaseModel
	BillNo        string     `gorm:"column:bill_no;size:40;not null" json:"billNo"`
	SupplierID    uuid.UUID  `gorm:"column:supplier_id;type:uuid;not null" json:"supplierId"`
	CurrencyCode  string     `gorm:"column:currency_code;size:10;not null" json:"currencyCode"`
	TaxIncluded   bool       `gorm:"column:tax_included;not null;default:true" json:"taxIncluded"`
	EffectiveFrom time.Time  `gorm:"column:effective_from;type:date;not null" json:"effectiveFrom"`
	EffectiveTo   *time.Time `gorm:"column:effective_to;type:date" json:"effectiveTo,omitempty"`
	DocStatus     string     `gorm:"column:doc_status;size:16;not null" json:"docStatus"`
	Remark        string     `gorm:"column:remark;size:500;not null" json:"remark"`
	Version       int        `gorm:"column:version;not null;default:1" json:"version"`
	ApprovedBy    *uuid.UUID `gorm:"column:approved_by;type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt    *time.Time `gorm:"column:approved_at" json:"approvedAt,omitempty"`
}

func (PurPriceList) TableName() string { return "pur_price_list" }

// PurPriceListItem 采购价目表明细表（pur_price_list_item，无软删除）。
type PurPriceListItem struct {
	ID           uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	PriceListID  uuid.UUID       `gorm:"column:price_list_id;type:uuid;not null" json:"priceListId"`
	LineNo       int             `gorm:"column:line_no;not null" json:"lineNo"`
	ItemID       uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	UnitID       uuid.UUID       `gorm:"column:unit_id;type:uuid;not null" json:"unitId"`
	MinQty       decimal.Decimal `gorm:"column:min_qty;type:numeric(20,6);not null" json:"minQty"`
	Price        decimal.Decimal `gorm:"column:price;type:numeric(20,6);not null" json:"price" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate      decimal.Decimal `gorm:"column:tax_rate;type:numeric(10,4);not null" json:"taxRate"`
	PriceWithTax decimal.Decimal `gorm:"column:price_with_tax;type:numeric(20,6);not null" json:"priceWithTax" mask:"erp:field:pur_price" sens:"S2"`
	LeadTimeDays int             `gorm:"column:lead_time_days;not null;default:0" json:"leadTimeDays"`
	Remark       string          `gorm:"column:remark;size:500;not null" json:"remark"`
}

func (PurPriceListItem) TableName() string { return "pur_price_list_item" }
