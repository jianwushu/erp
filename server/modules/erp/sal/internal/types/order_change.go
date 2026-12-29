package types

import (
	"time"

	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type OrderChangeQuery struct {
	OrderID     *uuid.UUID
	OrderBillNo string
	DocStatus   string
	Status      string
	Page        int
	PageSize    int
}

type OrderChangeItemReq struct {
	ChangeType      string          `json:"changeType"` // modify | add | cancel
	OrderItemID     *uuid.UUID      `json:"orderItemId"`
	ItemID          uuid.UUID       `json:"itemId"`
	UnitID          uuid.UUID       `json:"unitId"`
	NewQty          decimal.Decimal `json:"newQty"`
	NewPrice        decimal.Decimal `json:"newPrice"`
	NewPriceWithTax decimal.Decimal `json:"newPriceWithTax"`
	NewTaxRate      decimal.Decimal `json:"newTaxRate"`
	NewExpectedDate *time.Time      `json:"newExpectedDate"`
	NewClosed       bool            `json:"newClosed"`
	Remark          string          `json:"remark"`
}

type SaveOrderChangeReq struct {
	OrderID      uuid.UUID            `json:"orderId"`
	BillDate     *time.Time           `json:"billDate"`
	ChangeReason string               `json:"changeReason"`
	Remark       string               `json:"remark"`
	Items        []OrderChangeItemReq `json:"items"`
}

// ==================== 出参 ====================

type OrderChangeView struct {
	ID               uuid.UUID        `json:"id"`
	BillNo           string           `json:"billNo"`
	BillDate         string           `json:"billDate"`
	OrderID          uuid.UUID        `json:"orderId"`
	OrderBillNo      string           `json:"orderBillNo"`
	CustomerID       uuid.UUID        `json:"customerId"`
	CustomerName     string           `json:"customerName,omitempty"`
	ChangeSeq        int              `json:"changeSeq"`
	ChangeReason     string           `json:"changeReason"`
	DocStatus        string           `json:"docStatus"`
	Status           string           `json:"status"`
	StatusLabel      string           `json:"statusLabel"`
	StatusTag        string           `json:"statusTag"`
	OldTotalQty      decimal.Decimal  `json:"oldTotalQty"`
	NewTotalQty      decimal.Decimal  `json:"newTotalQty"`
	OldAmountWithTax *decimal.Decimal `json:"oldAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewAmountWithTax *decimal.Decimal `json:"newAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	Remark           string           `json:"remark,omitempty"`
	ApprovedAt       *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt        time.Time        `json:"createdAt"`
}

type OrderChangeItemView struct {
	ID              uuid.UUID        `json:"id"`
	LineNo          int              `json:"lineNo"`
	ChangeType      string           `json:"changeType"`
	OrderItemID     *uuid.UUID       `json:"orderItemId,omitempty"`
	ItemID          uuid.UUID        `json:"itemId"`
	ItemCode        string           `json:"itemCode,omitempty"`
	ItemName        string           `json:"itemName,omitempty"`
	Spec            string           `json:"spec,omitempty"`
	UnitID          uuid.UUID        `json:"unitId"`
	UnitName        string           `json:"unitName,omitempty"`
	OldQty          decimal.Decimal  `json:"oldQty"`
	NewQty          decimal.Decimal  `json:"newQty"`
	ExecutedQty     decimal.Decimal  `json:"executedQty"`
	OldPrice        *decimal.Decimal `json:"oldPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewPrice        *decimal.Decimal `json:"newPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldPriceWithTax *decimal.Decimal `json:"oldPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NewPriceWithTax *decimal.Decimal `json:"newPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OldTaxRate      decimal.Decimal  `json:"oldTaxRate"`
	NewTaxRate      decimal.Decimal  `json:"newTaxRate"`
	OldExpectedDate string           `json:"oldExpectedDate,omitempty"`
	NewExpectedDate string           `json:"newExpectedDate,omitempty"`
	OldClosed       bool             `json:"oldClosed"`
	NewClosed       bool             `json:"newClosed"`
	Remark          string           `json:"remark"`
}

type OrderChangeDetailResp struct {
	OrderChangeView
	auditmeta.Names
	UpdatedAt time.Time             `json:"updatedAt"`
	Items     []OrderChangeItemView `json:"items"`
}
