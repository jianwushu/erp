package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// PurRequisition 采购申请单主表（pur_requisition）。
type PurRequisition struct {
	pgdb.BaseModel
	BillNo           string          `gorm:"column:bill_no;size:40;not null" json:"billNo"`
	BillDate         time.Time       `gorm:"column:bill_date;type:date;not null" json:"billDate"`
	DeptID           *uuid.UUID      `gorm:"column:dept_id;type:uuid" json:"deptId,omitempty"`
	ApplicantID      *uuid.UUID      `gorm:"column:applicant_id;type:uuid" json:"applicantId,omitempty"`
	RequiredDate     *time.Time      `gorm:"column:required_date;type:date" json:"requiredDate,omitempty"`
	DocStatus        string          `gorm:"column:doc_status;size:16;not null" json:"docStatus"`
	ExecStatus       string          `gorm:"column:exec_status;size:16;not null" json:"execStatus"`
	Closed           bool            `gorm:"column:closed;not null;default:false" json:"closed"`
	ClosedBy         *uuid.UUID      `gorm:"column:closed_by;type:uuid" json:"closedBy,omitempty"`
	ClosedAt         *time.Time      `gorm:"column:closed_at" json:"closedAt,omitempty"`
	CloseReason      string          `gorm:"column:close_reason;size:500;not null" json:"closeReason"`
	SourceChannel    string          `gorm:"column:source_channel;size:16;not null" json:"sourceChannel"`
	TotalQty         decimal.Decimal `gorm:"column:total_qty;type:numeric(20,6);not null" json:"totalQty"`
	TaxIncluded      bool            `gorm:"column:tax_included;not null;default:true" json:"taxIncluded"`
	EstAmount        decimal.Decimal `gorm:"column:est_amount;type:numeric(20,2);not null" json:"estAmount" mask:"erp:field:pur_price" sens:"S2"`
	EstTaxAmount     decimal.Decimal `gorm:"column:est_tax_amount;type:numeric(20,2);not null" json:"estTaxAmount" mask:"erp:field:pur_price" sens:"S2"`
	EstAmountWithTax decimal.Decimal `gorm:"column:est_amount_with_tax;type:numeric(20,2);not null" json:"estAmountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	Remark           string          `gorm:"column:remark;size:500;not null" json:"remark"`
	Version          int             `gorm:"column:version;not null;default:1" json:"version"`
	ApprovedBy       *uuid.UUID      `gorm:"column:approved_by;type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt       *time.Time      `gorm:"column:approved_at" json:"approvedAt,omitempty"`
	WfInstanceID     *uuid.UUID      `gorm:"column:wf_instance_id;type:uuid" json:"wfInstanceId,omitempty"`
}

func (PurRequisition) TableName() string { return "pur_requisition" }

// PurRequisitionItem 采购申请单明细表（pur_requisition_item，无软删除）。
type PurRequisitionItem struct {
	ID                  uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	RequisitionID       uuid.UUID       `gorm:"column:requisition_id;type:uuid;not null" json:"requisitionId"`
	LineNo              int             `gorm:"column:line_no;not null" json:"lineNo"`
	ItemID              uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	UnitID              uuid.UUID       `gorm:"column:unit_id;type:uuid;not null" json:"unitId"`
	Qty                 decimal.Decimal `gorm:"column:qty;type:numeric(20,6);not null" json:"qty"`
	LinkedQty           decimal.Decimal `gorm:"column:linked_qty;type:numeric(20,6);not null" json:"linkedQty"`
	ExecutedQty         decimal.Decimal `gorm:"column:executed_qty;type:numeric(20,6);not null" json:"executedQty"`
	SuggestedSupplierID *uuid.UUID      `gorm:"column:suggested_supplier_id;type:uuid" json:"suggestedSupplierId,omitempty"`
	EstPrice            decimal.Decimal `gorm:"column:est_price;type:numeric(20,6);not null" json:"estPrice" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate             decimal.Decimal `gorm:"column:tax_rate;type:numeric(10,4);not null" json:"taxRate"`
	EstPriceWithTax     decimal.Decimal `gorm:"column:est_price_with_tax;type:numeric(20,6);not null" json:"estPriceWithTax" mask:"erp:field:pur_price" sens:"S2"`
	EstAmount           decimal.Decimal `gorm:"column:est_amount;type:numeric(20,2);not null" json:"estAmount" mask:"erp:field:pur_price" sens:"S2"`
	EstTaxAmount        decimal.Decimal `gorm:"column:est_tax_amount;type:numeric(20,2);not null" json:"estTaxAmount" mask:"erp:field:pur_price" sens:"S2"`
	EstAmountWithTax    decimal.Decimal `gorm:"column:est_amount_with_tax;type:numeric(20,2);not null" json:"estAmountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	RequiredDate        *time.Time      `gorm:"column:required_date;type:date" json:"requiredDate,omitempty"`
	Closed              bool            `gorm:"column:closed;not null;default:false" json:"closed"`
	Remark              string          `gorm:"column:remark;size:500;not null" json:"remark"`
}

func (PurRequisitionItem) TableName() string { return "pur_requisition_item" }
