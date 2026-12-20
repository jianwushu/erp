package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// SalPriceList 销售价目表主表（按客户专属或客户等级维护标准售价与底价）。
type SalPriceList struct {
	pgdb.BaseModel
	BillNo        string             `gorm:"type:varchar(64);not null" json:"billNo"`
	Name          string             `gorm:"type:varchar(128);not null;default:''" json:"name"`
	CustomerID    *uuid.UUID         `gorm:"type:uuid" json:"customerId,omitempty"`
	PriceLevel    string             `gorm:"type:varchar(32);not null;default:''" json:"priceLevel"`
	CurrencyCode  string             `gorm:"type:varchar(16);not null;default:'CNY'" json:"currencyCode"`
	TaxIncluded   bool               `gorm:"not null;default:true" json:"taxIncluded"`
	EffectiveFrom time.Time          `gorm:"type:date;not null" json:"effectiveFrom"`
	EffectiveTo   *time.Time         `gorm:"type:date" json:"effectiveTo,omitempty"`
	DocStatus     string             `gorm:"type:varchar(20);not null;default:'draft'" json:"docStatus"`
	Closed         bool               `gorm:"not null;default:false" json:"closed"`
	ClosedBy       *uuid.UUID         `gorm:"type:uuid" json:"closedBy,omitempty"`
	ClosedAt       *time.Time         `json:"closedAt,omitempty"`
	CloseReason    string             `gorm:"type:text;not null;default:''" json:"closeReason"`
	ReplacedFromID *uuid.UUID         `gorm:"column:replaced_from_id;type:uuid" json:"replacedFromId,omitempty"`
	Remark         string             `gorm:"type:text;not null;default:''" json:"remark"`
	Version       int                `gorm:"not null;default:1" json:"version"`
	WfInstanceID  *uuid.UUID         `gorm:"type:uuid" json:"wfInstanceId,omitempty"`
	ApprovedBy    *uuid.UUID         `gorm:"type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt    *time.Time         `json:"approvedAt,omitempty"`
	Items         []SalPriceListItem `gorm:"foreignKey:PriceListID;references:ID" json:"items,omitempty"`
}

func (SalPriceList) TableName() string { return "sal_price_list" }

// SalPriceListItem 销售价目表明细。
type SalPriceListItem struct {
	ID                uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	PriceListID       uuid.UUID       `gorm:"type:uuid;not null;index" json:"priceListId"`
	LineNo            int             `gorm:"not null;default:1" json:"lineNo"`
	ItemID            uuid.UUID       `gorm:"type:uuid;not null;index" json:"itemId"`
	UnitID            uuid.UUID       `gorm:"type:uuid;not null" json:"unitId"`
	MinQty            decimal.Decimal `gorm:"type:numeric(20,6);not null;default:1" json:"minQty"`
	Price             decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"price"`
	TaxRate           decimal.Decimal `gorm:"type:numeric(7,4);not null;default:13" json:"taxRate"`
	PriceWithTax      decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"priceWithTax"`
	FloorPrice        decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"floorPrice"`
	FloorPriceWithTax decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"floorPriceWithTax"`
	Closed            bool            `gorm:"not null;default:false" json:"closed"`
	Remark            string          `gorm:"type:text;not null;default:''" json:"remark"`
	CreatedAt         time.Time       `json:"createdAt"`
	UpdatedAt         time.Time       `json:"updatedAt"`
}

func (SalPriceListItem) TableName() string { return "sal_price_list_item" }

func (m *SalPriceListItem) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = pgdb.NewID()
	}
	return nil
}
