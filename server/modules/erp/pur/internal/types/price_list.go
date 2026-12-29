package types

import (
	"time"

	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type PriceListQuery struct {
	BillNo        string
	Scope         string
	PriceType     string
	SupplierID    *uuid.UUID
	DocStatus     string
	Status        string
	EffectiveDate *time.Time
	OnlyEffective bool
	Page          int
	PageSize      int
}

type PriceListItemReq struct {
	ItemID       uuid.UUID       `json:"itemId" binding:"required"`
	UnitID       uuid.UUID       `json:"unitId"`
	MinQty       decimal.Decimal `json:"minQty"`
	Price        decimal.Decimal `json:"price"`
	TaxRate      decimal.Decimal `json:"taxRate"`
	PriceWithTax decimal.Decimal `json:"priceWithTax"`
	LeadTimeDays int             `json:"leadTimeDays"`
	Remark       string          `json:"remark"`
}

type SavePriceListReq struct {
	Name           string             `json:"name"`
	Scope          string             `json:"scope"`
	SupplierID     *uuid.UUID         `json:"supplierId"`
	PriceType      string             `json:"priceType"`
	IsDefault      bool               `json:"isDefault"`
	CurrencyCode   string             `json:"currencyCode"`
	TaxIncluded    *bool              `json:"taxIncluded"`
	EffectiveFrom  time.Time          `json:"effectiveFrom"`
	EffectiveTo    *time.Time         `json:"effectiveTo"`
	ReplacedFromID *uuid.UUID         `json:"replacedFromId"`
	Remark         string             `json:"remark"`
	Items          []PriceListItemReq `json:"items" binding:"required,min=1"`
}

type ClosePriceListReq struct {
	EffectiveTo *time.Time `json:"effectiveTo"`
	Immediate   *bool      `json:"immediate"`
	Reason      string     `json:"reason"`
}

// ==================== 出参 ====================

// BestPriceView 前端选料取价接口响应：报价来自价目表/通用价目表/历史订单，基础资料参考价仅只读返回作参考。
type BestPriceView struct {
	Matched      bool             `json:"matched"`
	PriceSource  string           `json:"priceSource"`
	PriceScope   string           `json:"priceScope,omitempty"`
	PriceType    string           `json:"priceType,omitempty"`
	SourceBillNo string           `json:"sourceBillNo,omitempty"`
	Price        *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate      decimal.Decimal  `json:"taxRate"`
	PriceWithTax *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LeadTimeDays int              `json:"leadTimeDays"`
	CurrencyCode string           `json:"currencyCode"`
	RefPurPrice  *decimal.Decimal `json:"refPurPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
}

type PriceListItemView struct {
	ID           uuid.UUID        `json:"id"`
	PriceListID  uuid.UUID        `json:"priceListId"`
	LineNo       int              `json:"lineNo"`
	ItemID       uuid.UUID        `json:"itemId"`
	ItemCode     string           `json:"itemCode,omitempty"`
	ItemName     string           `json:"itemName,omitempty"`
	Spec         string           `json:"spec,omitempty"`
	UnitID       uuid.UUID        `json:"unitId"`
	UnitName     string           `json:"unitName,omitempty"`
	MinQty       decimal.Decimal  `json:"minQty"`
	Price        *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate      decimal.Decimal  `json:"taxRate"`
	PriceWithTax *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LeadTimeDays int              `json:"leadTimeDays"`
	Closed       bool             `json:"closed"`
	ChangeStatus string           `json:"changeStatus"`
	ChangeBillNo string           `json:"changeBillNo,omitempty"`
	ChangeSeq    int              `json:"changeSeq,omitempty"`
	ChangeAt     *time.Time       `json:"changeAt,omitempty"`
	ChangeCount  int              `json:"changeCount"`
	Remark       string           `json:"remark"`
}

type PriceListView struct {
	ID                 uuid.UUID  `json:"id"`
	BillNo             string     `json:"billNo"`
	Name               string     `json:"name"`
	Scope              string     `json:"scope"`
	SupplierID         *uuid.UUID `json:"supplierId,omitempty"`
	PriceType          string     `json:"priceType"`
	IsDefault          bool       `json:"isDefault"`
	CurrencyCode       string     `json:"currencyCode"`
	TaxIncluded        bool       `json:"taxIncluded"`
	EffectiveFrom      time.Time  `json:"effectiveFrom"`
	EffectiveTo        *time.Time `json:"effectiveTo,omitempty"`
	DocStatus          string     `json:"docStatus"`
	Closed             bool       `json:"closed"`
	ClosedBy           *uuid.UUID `json:"closedBy,omitempty"`
	ClosedAt           *time.Time `json:"closedAt,omitempty"`
	CloseReason        string     `json:"closeReason"`
	ReplacedFromID     *uuid.UUID `json:"replacedFromId,omitempty"`
	Remark             string     `json:"remark"`
	Version            int        `json:"version"`
	ApprovedBy         *uuid.UUID `json:"approvedBy,omitempty"`
	ApprovedAt         *time.Time `json:"approvedAt,omitempty"`
	WfInstanceID       *uuid.UUID `json:"wfInstanceId,omitempty"`
	CreatedBy          *uuid.UUID `json:"createdBy,omitempty"`
	CreatedAt          time.Time  `json:"createdAt"`
	UpdatedBy          *uuid.UUID `json:"updatedBy,omitempty"`
	UpdatedAt          time.Time  `json:"updatedAt"`
	Status             string     `json:"status"`
	StatusLabel        string     `json:"statusLabel"`
	StatusTag          string     `json:"statusTag"`
	SupplierCode       string     `json:"supplierCode,omitempty"`
	SupplierName       string     `json:"supplierName,omitempty"`
	ReplacedFromBillNo string     `json:"replacedFromBillNo,omitempty"`
	EffectiveStatus    string     `json:"effectiveStatus,omitempty"`
	ItemCount          int        `json:"itemCount,omitempty"`
	Changed            bool       `json:"changed"`
	LastChangeBillNo   string     `json:"lastChangeBillNo,omitempty"`
	LastChangeType     string     `json:"lastChangeType,omitempty"`
}

type PriceListDetailResp struct {
	PriceListView
	auditmeta.Names
	Items []PriceListItemView `json:"items"`
}
