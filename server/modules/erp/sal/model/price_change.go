package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// SalPriceChange 销售价目变更单主表（针对已审核生效的销售价目表发起局部调价/增行/停用留痕）。
// 审核生效后原子更新目标价目表明细并保留变更前后单价与底价快照，不支持反审核。
type SalPriceChange struct {
	pgdb.BaseModel
	BillNo          string               `gorm:"column:bill_no;type:varchar(40);not null" json:"billNo"`
	BillDate        time.Time            `gorm:"column:bill_date;type:date;not null" json:"billDate"`
	PriceListID     uuid.UUID            `gorm:"column:price_list_id;type:uuid;not null" json:"priceListId"`
	PriceListBillNo string               `gorm:"column:price_list_bill_no;type:varchar(40);not null;default:''" json:"priceListBillNo"`
	CustomerID      *uuid.UUID           `gorm:"column:customer_id;type:uuid" json:"customerId,omitempty"`
	PriceLevel      string               `gorm:"column:price_level;type:varchar(32);not null;default:''" json:"priceLevel"`
	CurrencyCode    string               `gorm:"column:currency_code;type:varchar(16);not null;default:'CNY'" json:"currencyCode"`
	TaxIncluded     bool                 `gorm:"column:tax_included;not null;default:true" json:"taxIncluded"`
	ChangeSeq       int                  `gorm:"column:change_seq;not null;default:1" json:"changeSeq"`
	ChangeReason    string               `gorm:"column:change_reason;type:varchar(500);not null;default:''" json:"changeReason"`
	DocStatus       string               `gorm:"column:doc_status;type:varchar(20);not null;default:'draft'" json:"docStatus"`
	Remark          string               `gorm:"column:remark;type:varchar(500);not null;default:''" json:"remark"`
	Version         int                  `gorm:"column:version;not null;default:1" json:"version"`
	ApprovedBy      *uuid.UUID           `gorm:"column:approved_by;type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt      *time.Time           `gorm:"column:approved_at;type:timestamptz" json:"approvedAt,omitempty"`
	WfInstanceID    *uuid.UUID           `gorm:"column:wf_instance_id;type:uuid" json:"wfInstanceId,omitempty"`
	Items           []SalPriceChangeItem `gorm:"foreignKey:ChangeID" json:"items,omitempty"`
}

func (SalPriceChange) TableName() string { return "sal_price_change" }

// SalPriceChangeItem 销售价目变更单明细行。
type SalPriceChangeItem struct {
	ID                   uuid.UUID       `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	ChangeID             uuid.UUID       `gorm:"column:change_id;type:uuid;not null;index" json:"changeId"`
	LineNo               int             `gorm:"column:line_no;not null" json:"lineNo"`
	ChangeType           string          `gorm:"column:change_type;type:varchar(16);not null;default:'modify'" json:"changeType"` // modify | add | cancel
	PriceListItemID      *uuid.UUID      `gorm:"column:price_list_item_id;type:uuid" json:"priceListItemId,omitempty"`
	ItemID               uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	UnitID               uuid.UUID       `gorm:"column:unit_id;type:uuid;not null" json:"unitId"`
	MinQty               decimal.Decimal `gorm:"column:min_qty;type:numeric(20,6);not null;default:1" json:"minQty"`
	OldPrice             decimal.Decimal `gorm:"column:old_price;type:numeric(20,6);not null;default:0" json:"oldPrice"`
	NewPrice             decimal.Decimal `gorm:"column:new_price;type:numeric(20,6);not null;default:0" json:"newPrice"`
	OldTaxRate           decimal.Decimal `gorm:"column:old_tax_rate;type:numeric(7,4);not null;default:0" json:"oldTaxRate"`
	NewTaxRate           decimal.Decimal `gorm:"column:new_tax_rate;type:numeric(7,4);not null;default:0" json:"newTaxRate"`
	OldPriceWithTax      decimal.Decimal `gorm:"column:old_price_with_tax;type:numeric(20,6);not null;default:0" json:"oldPriceWithTax"`
	NewPriceWithTax      decimal.Decimal `gorm:"column:new_price_with_tax;type:numeric(20,6);not null;default:0" json:"newPriceWithTax"`
	OldFloorPrice        decimal.Decimal `gorm:"column:old_floor_price;type:numeric(20,6);not null;default:0" json:"oldFloorPrice"`
	NewFloorPrice        decimal.Decimal `gorm:"column:new_floor_price;type:numeric(20,6);not null;default:0" json:"newFloorPrice"`
	OldFloorPriceWithTax decimal.Decimal `gorm:"column:old_floor_price_with_tax;type:numeric(20,6);not null;default:0" json:"oldFloorPriceWithTax"`
	NewFloorPriceWithTax decimal.Decimal `gorm:"column:new_floor_price_with_tax;type:numeric(20,6);not null;default:0" json:"newFloorPriceWithTax"`
	OldClosed            bool            `gorm:"column:old_closed;not null;default:false" json:"oldClosed"`
	NewClosed            bool            `gorm:"column:new_closed;not null;default:false" json:"newClosed"`
	Remark               string          `gorm:"column:remark;type:varchar(255);not null;default:''" json:"remark"`
}

func (SalPriceChangeItem) TableName() string { return "sal_price_change_item" }

func (m *SalPriceChangeItem) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = pgdb.NewID()
	}
	return nil
}
