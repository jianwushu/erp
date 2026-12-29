package types

import (
	"time"

	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type PriceListFilter struct {
	BillNo     string
	CustomerID *uuid.UUID
	PriceLevel string
	DocStatus  string
	Status     string
	Page       int
	PageSize   int
}

type PriceListItemReq struct {
	ItemID            uuid.UUID       `json:"itemId"`
	UnitID            uuid.UUID       `json:"unitId"`
	MinQty            decimal.Decimal `json:"minQty"`
	Price             decimal.Decimal `json:"price"`
	TaxRate           decimal.Decimal `json:"taxRate"`
	PriceWithTax      decimal.Decimal `json:"priceWithTax"`
	FloorPrice        decimal.Decimal `json:"floorPrice"`
	FloorPriceWithTax decimal.Decimal `json:"floorPriceWithTax"`
	Remark            string          `json:"remark"`
}

type SavePriceListReq struct {
	Name           string             `json:"name"`
	CustomerID     *uuid.UUID         `json:"customerId"`
	PriceLevel     string             `json:"priceLevel"`
	CurrencyCode   string             `json:"currencyCode"`
	TaxIncluded    bool               `json:"taxIncluded"`
	EffectiveFrom  time.Time          `json:"effectiveFrom"`
	EffectiveTo    *time.Time         `json:"effectiveTo"`
	ReplacedFromID *uuid.UUID         `json:"replacedFromId"`
	Remark         string             `json:"remark"`
	Items          []PriceListItemReq `json:"items"`
}

// ==================== 出参 ====================

// PriceListItemDTO 销售价目表明细 DTO（应用 erp:field:sal_price 脱敏）。
type PriceListItemDTO struct {
	ID                uuid.UUID        `json:"id"`
	PriceListID       uuid.UUID        `json:"priceListId"`
	LineNo            int              `json:"lineNo"`
	ItemID            uuid.UUID        `json:"itemId"`
	ItemCode          string           `json:"itemCode,omitempty"`
	ItemName          string           `json:"itemName,omitempty"`
	Spec              string           `json:"spec,omitempty"`
	UnitID            uuid.UUID        `json:"unitId"`
	UnitName          string           `json:"unitName,omitempty"`
	MinQty            decimal.Decimal  `json:"minQty"`
	Price             *decimal.Decimal `json:"price,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxRate           decimal.Decimal  `json:"taxRate"`
	PriceWithTax      *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	FloorPrice        *decimal.Decimal `json:"floorPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	FloorPriceWithTax *decimal.Decimal `json:"floorPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	Closed            bool             `json:"closed"`
	ChangeStatus      string           `json:"changeStatus,omitempty"`
	Remark            string           `json:"remark"`
}

// PriceListListItemDTO 销售价目表列表轻量行模型：仅返回列表展示与行操作所需字段。
type PriceListListItemDTO struct {
	ID               uuid.UUID  `json:"id"`
	BillNo           string     `json:"billNo"`
	Name             string     `json:"name"`
	CustomerID       *uuid.UUID `json:"customerId,omitempty"`
	CustomerCode     string     `json:"customerCode,omitempty"`
	CustomerName     string     `json:"customerName,omitempty"`
	PriceLevel       string     `json:"priceLevel"`
	CurrencyCode     string     `json:"currencyCode"`
	TaxIncluded      bool       `json:"taxIncluded"`
	EffectiveFrom    time.Time  `json:"effectiveFrom"`
	EffectiveTo      *time.Time `json:"effectiveTo,omitempty"`
	DocStatus        string     `json:"docStatus"`
	Closed           bool       `json:"closed"`
	Status           string     `json:"status"`
	StatusLabel      string     `json:"statusLabel"`
	StatusTag        string     `json:"statusTag"`
	Changed          bool       `json:"changed"`
	LastChangeBillNo string     `json:"lastChangeBillNo,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`
}

type PriceListDTO struct {
	ID               uuid.UUID  `json:"id"`
	BillNo           string     `json:"billNo"`
	Name             string     `json:"name"`
	CustomerID       *uuid.UUID `json:"customerId,omitempty"`
	CustomerCode     string     `json:"customerCode,omitempty"`
	CustomerName     string     `json:"customerName,omitempty"`
	PriceLevel       string     `json:"priceLevel"`
	CurrencyCode     string     `json:"currencyCode"`
	TaxIncluded      bool       `json:"taxIncluded"`
	EffectiveFrom    time.Time  `json:"effectiveFrom"`
	EffectiveTo      *time.Time `json:"effectiveTo,omitempty"`
	DocStatus        string     `json:"docStatus"`
	Closed           bool       `json:"closed"`
	Status           string     `json:"status"`
	StatusLabel      string     `json:"statusLabel"`
	StatusTag        string     `json:"statusTag"`
	ClosedBy         *uuid.UUID `json:"closedBy,omitempty"`
	ClosedAt         *time.Time `json:"closedAt,omitempty"`
	CloseReason      string     `json:"closeReason,omitempty"`
	ReplacedFromID   *uuid.UUID `json:"replacedFromId,omitempty"`
	Changed          bool       `json:"changed"`
	LastChangeBillNo string     `json:"lastChangeBillNo,omitempty"`
	Remark           string     `json:"remark"`
	Version          int        `json:"version"`
	ApprovedBy       *uuid.UUID `json:"approvedBy,omitempty"`
	ApprovedAt       *time.Time `json:"approvedAt,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
	auditmeta.Names
	Items []PriceListItemDTO `json:"items,omitempty"`
}
