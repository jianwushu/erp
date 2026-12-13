package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// 询价单业务状态常量（对齐 docs/20-业务模块/23-采购管理.md）。
const (
	RFQStatusDraft  = "draft"
	RFQStatusSent   = "sent"
	RFQStatusClosed = "closed"
)

// PurRFQ 询价单主表（pur_rfq）。
type PurRFQ struct {
	pgdb.BaseModel
	BillNo     string     `gorm:"column:bill_no;size:40;not null" json:"billNo"`
	BillDate   time.Time  `gorm:"column:bill_date;type:date;not null" json:"billDate"`
	Title      string     `gorm:"column:title;size:200;not null" json:"title"`
	Deadline   *time.Time `gorm:"column:deadline" json:"deadline,omitempty"`
	RfqStatus  string     `gorm:"column:rfq_status;size:16;not null" json:"rfqStatus"`
	SourcePrID *uuid.UUID `gorm:"column:source_pr_id;type:uuid" json:"sourcePrId,omitempty"`
	Remark     string     `gorm:"column:remark;size:500;not null" json:"remark"`
	Version    int        `gorm:"column:version;not null;default:1" json:"version"`
}

func (PurRFQ) TableName() string { return "pur_rfq" }

// PurRFQItem 询价单明细表（pur_rfq_item，无软删除）。
type PurRFQItem struct {
	ID           uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	RfqID        uuid.UUID       `gorm:"column:rfq_id;type:uuid;not null" json:"rfqId"`
	LineNo       int             `gorm:"column:line_no;not null" json:"lineNo"`
	ItemID       uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	UnitID       uuid.UUID       `gorm:"column:unit_id;type:uuid;not null" json:"unitId"`
	Qty          decimal.Decimal `gorm:"column:qty;type:numeric(20,6);not null" json:"qty"`
	RequiredDate *time.Time      `gorm:"column:required_date;type:date" json:"requiredDate,omitempty"`
	SrcPrLineID  *uuid.UUID      `gorm:"column:src_pr_line_id;type:uuid" json:"srcPrLineId,omitempty"`
	Remark       string          `gorm:"column:remark;size:500;not null" json:"remark"`
}

func (PurRFQItem) TableName() string { return "pur_rfq_item" }

// PurRFQSupplier 询价单邀请供应商关联表（pur_rfq_supplier，无软删除）。
type PurRFQSupplier struct {
	ID         uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	RfqID      uuid.UUID  `gorm:"column:rfq_id;type:uuid;not null" json:"rfqId"`
	SupplierID uuid.UUID  `gorm:"column:supplier_id;type:uuid;not null" json:"supplierId"`
	InvitedAt  *time.Time `gorm:"column:invited_at" json:"invitedAt,omitempty"`
	Quoted     bool       `gorm:"column:quoted;not null;default:false" json:"quoted"`
	QuoteID    *uuid.UUID `gorm:"column:quote_id;type:uuid" json:"quoteId,omitempty"`
	Remark     string     `gorm:"column:remark;size:500;not null" json:"remark"`
}

func (PurRFQSupplier) TableName() string { return "pur_rfq_supplier" }
