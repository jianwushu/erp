package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// PurRFQ 采购询价单主表（pur_rfq）。
type PurRFQ struct {
	pgdb.BaseModel
	BillNo       string     `gorm:"column:bill_no;size:40;not null" json:"billNo"`
	Title        string     `gorm:"column:title;size:128;not null;default:''" json:"title"`
	BillDate     time.Time  `gorm:"column:bill_date;type:date;not null" json:"billDate"`
	DeadlineAt   *time.Time `gorm:"column:deadline_at" json:"deadlineAt,omitempty"`
	BuyerID      *uuid.UUID `gorm:"column:buyer_id;type:uuid" json:"buyerId,omitempty"`
	DeptID       *uuid.UUID `gorm:"column:dept_id;type:uuid" json:"deptId,omitempty"`
	CurrencyCode string     `gorm:"column:currency_code;size:10;not null;default:'CNY'" json:"currencyCode"`
	TaxIncluded  bool       `gorm:"column:tax_included;not null;default:true" json:"taxIncluded"`
	SourcePRID   *uuid.UUID `gorm:"column:source_pr_id;type:uuid" json:"sourcePrId,omitempty"`
	DocStatus    string     `gorm:"column:doc_status;size:16;not null;default:'draft'" json:"docStatus"`
	RFQStatus         string     `gorm:"column:rfq_status;size:16;not null;default:'draft'" json:"rfqStatus"` // draft | inquiring | evaluating | awarded（关闭使用 closed 标志，不覆盖本字段）
	AwardStatus       string     `gorm:"column:award_status;size:16;not null;default:''" json:"awardStatus"`  // '' | draft | pending | rejected | approved（定标审批流状态）
	AwardWfInstanceID *uuid.UUID `gorm:"column:award_wf_instance_id;type:uuid" json:"awardWfInstanceId,omitempty"`
	AwardedAt         *time.Time `gorm:"column:awarded_at" json:"awardedAt,omitempty"`
	AwardReason  string     `gorm:"column:award_reason;size:500;not null;default:''" json:"awardReason"`
	Closed       bool       `gorm:"column:closed;not null;default:false" json:"closed"`
	ClosedBy     *uuid.UUID `gorm:"column:closed_by;type:uuid" json:"closedBy,omitempty"`
	ClosedAt     *time.Time `gorm:"column:closed_at" json:"closedAt,omitempty"`
	CloseReason  string     `gorm:"column:close_reason;size:500;not null;default:''" json:"closeReason"`
	Remark       string     `gorm:"column:remark;size:500;not null;default:''" json:"remark"`
	Version      int        `gorm:"column:version;not null;default:1" json:"version"`
	ApprovedBy   *uuid.UUID `gorm:"column:approved_by;type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt   *time.Time `gorm:"column:approved_at" json:"approvedAt,omitempty"`
	WfInstanceID *uuid.UUID `gorm:"column:wf_instance_id;type:uuid" json:"wfInstanceId,omitempty"`
}

func (PurRFQ) TableName() string { return "pur_rfq" }

// PurRFQItem 采购询价单明细行（pur_rfq_item）。
type PurRFQItem struct {
	ID                 uuid.UUID        `gorm:"type:uuid;primaryKey" json:"id"`
	RFQID              uuid.UUID        `gorm:"column:rfq_id;type:uuid;not null" json:"rfqId"`
	LineNo             int              `gorm:"column:line_no;not null" json:"lineNo"`
	ItemID             uuid.UUID        `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	UnitID             uuid.UUID        `gorm:"column:unit_id;type:uuid;not null" json:"unitId"`
	Qty                decimal.Decimal  `gorm:"column:qty;type:numeric(20,6);not null;default:0" json:"qty"`
	RequiredDate       *time.Time       `gorm:"column:required_date;type:date" json:"requiredDate,omitempty"`
	TargetPrice        decimal.Decimal  `gorm:"column:target_price;type:numeric(20,6);not null;default:0" json:"targetPrice" mask:"erp:field:pur_price" sens:"S2"`
	SrcType            string           `gorm:"column:src_type;size:40;not null;default:''" json:"srcType"`
	SrcID              *uuid.UUID       `gorm:"column:src_id;type:uuid" json:"srcId,omitempty"`
	SrcLineID          *uuid.UUID       `gorm:"column:src_line_id;type:uuid" json:"srcLineId,omitempty"`
	AwardedQuoteItemID *uuid.UUID       `gorm:"column:awarded_quote_item_id;type:uuid" json:"awardedQuoteItemId,omitempty"`
	AwardedSupplierID  *uuid.UUID       `gorm:"column:awarded_supplier_id;type:uuid" json:"awardedSupplierId,omitempty"`
	AwardedPrice       *decimal.Decimal `gorm:"column:awarded_price;type:numeric(20,6)" json:"awardedPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Remark             string           `gorm:"column:remark;size:500;not null;default:''" json:"remark"`
}

func (PurRFQItem) TableName() string { return "pur_rfq_item" }

// PurRFQSupplier 采购询价单受邀供应商（pur_rfq_supplier）。
type PurRFQSupplier struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	RFQID        uuid.UUID  `gorm:"column:rfq_id;type:uuid;not null" json:"rfqId"`
	SupplierID   uuid.UUID  `gorm:"column:supplier_id;type:uuid;not null" json:"supplierId"`
	InviteStatus string     `gorm:"column:invite_status;size:16;not null;default:'invited'" json:"inviteStatus"` // invited | quoted | declined
	QuoteID      *uuid.UUID `gorm:"column:quote_id;type:uuid" json:"quoteId,omitempty"`
	QuotedAt     *time.Time `gorm:"column:quoted_at" json:"quotedAt,omitempty"`
	ContactName  string     `gorm:"column:contact_name;size:64;not null;default:''" json:"contactName"`
	ContactPhone string     `gorm:"column:contact_phone;size:64;not null;default:''" json:"contactPhone" mask:"erp:field:partner_contact" sens:"S2"`
	Remark       string     `gorm:"column:remark;size:255;not null;default:''" json:"remark"`
}

func (PurRFQSupplier) TableName() string { return "pur_rfq_supplier" }
