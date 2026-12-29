package types

import (
	"time"

	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type PriceChangeQuery struct {
	PriceListID     *uuid.UUID
	PriceListBillNo string
	DocStatus       string
	Status          string
	Page            int
	PageSize        int
}

type PriceChangeItemReq struct {
	ChangeType           string          `json:"changeType"` // modify | add | cancel
	PriceListItemID      *uuid.UUID      `json:"priceListItemId"`
	ItemID               uuid.UUID       `json:"itemId"`
	UnitID               uuid.UUID       `json:"unitId"`
	MinQty               decimal.Decimal `json:"minQty"`
	NewPrice             decimal.Decimal `json:"newPrice"`
	NewTaxRate           decimal.Decimal `json:"newTaxRate"`
	NewPriceWithTax      decimal.Decimal `json:"newPriceWithTax"`
	NewFloorPrice        decimal.Decimal `json:"newFloorPrice"`
	NewFloorPriceWithTax decimal.Decimal `json:"newFloorPriceWithTax"`
	NewClosed            bool            `json:"newClosed"`
	Remark               string          `json:"remark"`
}

type SavePriceChangeReq struct {
	PriceListID  uuid.UUID            `json:"priceListId"`
	BillDate     *time.Time           `json:"billDate"`
	ChangeReason string               `json:"changeReason"`
	Remark       string               `json:"remark"`
	Items        []PriceChangeItemReq `json:"items"`
}

// ==================== 出参 ====================

type PriceChangeView struct {
	ID              uuid.UUID  `json:"id"`
	BillNo          string     `json:"billNo"`
	BillDate        string     `json:"billDate"`
	PriceListID     uuid.UUID  `json:"priceListId"`
	PriceListBillNo string     `json:"priceListBillNo"`
	CustomerID      *uuid.UUID `json:"customerId,omitempty"`
	CustomerName    string     `json:"customerName,omitempty"`
	PriceLevel      string     `json:"priceLevel"`
	CurrencyCode    string     `json:"currencyCode"`
	TaxIncluded     bool       `json:"taxIncluded"`
	ChangeSeq       int        `json:"changeSeq"`
	ChangeReason    string     `json:"changeReason"`
	DocStatus       string     `json:"docStatus"`
	Status          string     `json:"status"`
	StatusLabel     string     `json:"statusLabel"`
	StatusTag       string     `json:"statusTag"`
	Remark          string     `json:"remark,omitempty"`
	ApprovedAt      *time.Time `json:"approvedAt,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
}

type PriceChangeItemView struct {
	ID                   uuid.UUID        `json:"id"`
	LineNo               int              `json:"lineNo"`
	ChangeType           string           `json:"changeType"`
	PriceListItemID      *uuid.UUID       `json:"priceListItemId,omitempty"`
	ItemID               uuid.UUID        `json:"itemId"`
	ItemCode             string           `json:"itemCode,omitempty"`
	ItemName             string           `json:"itemName,omitempty"`
	Spec                 string           `json:"spec,omitempty"`
	UnitID               uuid.UUID        `json:"unitId"`
	UnitName             string           `json:"unitName,omitempty"`
	MinQty               decimal.Decimal  `json:"minQty"`
	OldPrice             *decimal.Decimal `json:"oldPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewPrice             *decimal.Decimal `json:"newPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldTaxRate           decimal.Decimal  `json:"oldTaxRate"`
	NewTaxRate           decimal.Decimal  `json:"newTaxRate"`
	OldPriceWithTax      *decimal.Decimal `json:"oldPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewPriceWithTax      *decimal.Decimal `json:"newPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldFloorPrice        *decimal.Decimal `json:"oldFloorPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewFloorPrice        *decimal.Decimal `json:"newFloorPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldFloorPriceWithTax *decimal.Decimal `json:"oldFloorPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewFloorPriceWithTax *decimal.Decimal `json:"newFloorPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldClosed            bool             `json:"oldClosed"`
	NewClosed            bool             `json:"newClosed"`
	Remark               string           `json:"remark"`
}

type PriceChangeDetailResp struct {
	PriceChangeView
	auditmeta.Names
	UpdatedAt time.Time             `json:"updatedAt"`
	Items     []PriceChangeItemView `json:"items"`
}

type PriceLineChangeRow struct {
	ChangeID             uuid.UUID        `json:"changeId"`
	ChangeBillNo         string           `json:"changeBillNo"`
	ChangeSeq            int              `json:"changeSeq"`
	BillDate             string           `json:"billDate"`
	ChangeReason         string           `json:"changeReason"`
	ChangeType           string           `json:"changeType"`
	ApprovedAt           *time.Time       `json:"approvedAt,omitempty"`
	OldPrice             *decimal.Decimal `json:"oldPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewPrice             *decimal.Decimal `json:"newPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldPriceWithTax      *decimal.Decimal `json:"oldPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewPriceWithTax      *decimal.Decimal `json:"newPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldFloorPrice        *decimal.Decimal `json:"oldFloorPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewFloorPrice        *decimal.Decimal `json:"newFloorPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldFloorPriceWithTax *decimal.Decimal `json:"oldFloorPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewFloorPriceWithTax *decimal.Decimal `json:"newFloorPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldTaxRate           decimal.Decimal  `json:"oldTaxRate"`
	NewTaxRate           decimal.Decimal  `json:"newTaxRate"`
	OldClosed            bool             `json:"oldClosed"`
	NewClosed            bool             `json:"newClosed"`
	Remark               string           `json:"remark"`
}
