package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// PurOrderChange 采购订单变更单主表（针对已审核执行中的采购订单发起变更留痕与审批生效）。
type PurOrderChange struct {
	pgdb.BaseModel
	BillNo        string               `gorm:"column:bill_no;type:varchar(40);not null" json:"billNo"`
	BillDate      time.Time            `gorm:"column:bill_date;type:date;not null" json:"billDate"`
	OrderID       uuid.UUID            `gorm:"column:order_id;type:uuid;not null" json:"orderId"`
	OrderBillNo   string               `gorm:"column:order_bill_no;type:varchar(40);not null;default:''" json:"orderBillNo"`
	SupplierID    uuid.UUID            `gorm:"column:supplier_id;type:uuid;not null" json:"supplierId"`
	ChangeSeq     int                  `gorm:"column:change_seq;not null;default:1" json:"changeSeq"`
	ChangeReason  string               `gorm:"column:change_reason;type:varchar(500);not null;default:''" json:"changeReason"`
	DocStatus     string               `gorm:"column:doc_status;type:varchar(16);not null;default:'draft'" json:"docStatus"`
	OldTotalQty   decimal.Decimal      `gorm:"column:old_total_qty;type:numeric(20,6);not null;default:0" json:"oldTotalQty"`
	NewTotalQty   decimal.Decimal      `gorm:"column:new_total_qty;type:numeric(20,6);not null;default:0" json:"newTotalQty"`
	OldAmountTax  decimal.Decimal      `gorm:"column:old_amount_with_tax;type:numeric(20,2);not null;default:0" json:"oldAmountWithTax"`
	NewAmountTax  decimal.Decimal      `gorm:"column:new_amount_with_tax;type:numeric(20,2);not null;default:0" json:"newAmountWithTax"`
	Remark        string               `gorm:"column:remark;type:varchar(500);not null;default:''" json:"remark"`
	Version       int                  `gorm:"column:version;not null;default:1" json:"version"`
	ApprovedBy    *uuid.UUID           `gorm:"column:approved_by;type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt    *time.Time           `gorm:"column:approved_at;type:timestamptz" json:"approvedAt,omitempty"`
	WfInstanceID  *uuid.UUID           `gorm:"column:wf_instance_id;type:uuid" json:"wfInstanceId,omitempty"`
	Items         []PurOrderChangeItem `gorm:"foreignKey:ChangeID" json:"items,omitempty"`
}

func (PurOrderChange) TableName() string { return "pur_order_change" }

// PurOrderChangeItem 采购订单变更单明细行。
type PurOrderChangeItem struct {
	ID              uuid.UUID       `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	ChangeID        uuid.UUID       `gorm:"column:change_id;type:uuid;not null" json:"changeId"`
	LineNo          int             `gorm:"column:line_no;not null" json:"lineNo"`
	ChangeType      string          `gorm:"column:change_type;type:varchar(16);not null;default:'modify'" json:"changeType"` // modify | add
	OrderItemID     *uuid.UUID      `gorm:"column:order_item_id;type:uuid" json:"orderItemId,omitempty"`
	ItemID          uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	UnitID          uuid.UUID       `gorm:"column:unit_id;type:uuid;not null" json:"unitId"`
	OldQty          decimal.Decimal `gorm:"column:old_qty;type:numeric(20,6);not null;default:0" json:"oldQty"`
	NewQty          decimal.Decimal `gorm:"column:new_qty;type:numeric(20,6);not null;default:0" json:"newQty"`
	ExecutedQty     decimal.Decimal `gorm:"column:executed_qty;type:numeric(20,6);not null;default:0" json:"executedQty"`
	OldPrice        decimal.Decimal `gorm:"column:old_price;type:numeric(20,6);not null;default:0" json:"oldPrice"`
	NewPrice        decimal.Decimal `gorm:"column:new_price;type:numeric(20,6);not null;default:0" json:"newPrice"`
	OldPriceWithTax decimal.Decimal `gorm:"column:old_price_with_tax;type:numeric(20,6);not null;default:0" json:"oldPriceWithTax"`
	NewPriceWithTax decimal.Decimal `gorm:"column:new_price_with_tax;type:numeric(20,6);not null;default:0" json:"newPriceWithTax"`
	OldTaxRate      decimal.Decimal `gorm:"column:old_tax_rate;type:numeric(7,4);not null;default:0" json:"oldTaxRate"`
	NewTaxRate      decimal.Decimal `gorm:"column:new_tax_rate;type:numeric(7,4);not null;default:0" json:"newTaxRate"`
	OldExpectedDate *time.Time      `gorm:"column:old_expected_date;type:date" json:"oldExpectedDate,omitempty"`
	NewExpectedDate *time.Time      `gorm:"column:new_expected_date;type:date" json:"newExpectedDate,omitempty"`
	OldClosed       bool            `gorm:"column:old_closed;not null;default:false" json:"oldClosed"`
	NewClosed       bool            `gorm:"column:new_closed;not null;default:false" json:"newClosed"`
	Remark          string          `gorm:"column:remark;type:varchar(255);not null;default:''" json:"remark"`
}

func (PurOrderChangeItem) TableName() string { return "pur_order_change_item" }
