package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ============================================================================
// WP-18 供应商 360：月度信誉评分快照、考评单、异常事件记录
// ============================================================================

// PurSupplierScore 供应商月度信誉度评分快照（客观 70% + 主观 30% - 异常扣分）。
type PurSupplierScore struct {
	ID               uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	SupplierID       uuid.UUID       `gorm:"type:uuid;not null" json:"supplierId"`
	PeriodMonth      string          `gorm:"size:7;not null" json:"periodMonth"` // YYYY-MM
	OnTimeRate       decimal.Decimal `gorm:"type:numeric(7,2);not null;default:100" json:"onTimeRate"`
	OnTimeScore      decimal.Decimal `gorm:"type:numeric(7,2);not null;default:30" json:"onTimeScore"`
	QualityRate      decimal.Decimal `gorm:"type:numeric(7,2);not null;default:100" json:"qualityRate"`
	QualityScore     decimal.Decimal `gorm:"type:numeric(7,2);not null;default:25" json:"qualityScore"`
	PriceWinRate     decimal.Decimal `gorm:"type:numeric(7,2);not null;default:80" json:"priceWinRate"`
	PriceScore       decimal.Decimal `gorm:"type:numeric(7,2);not null;default:12" json:"priceScore"`
	EvalScore        decimal.Decimal `gorm:"type:numeric(7,2);not null;default:24" json:"evalScore"`
	EvalRawAvg       decimal.Decimal `gorm:"type:numeric(7,2);not null;default:80" json:"evalRawAvg"`
	IncidentDeduct   decimal.Decimal `gorm:"type:numeric(7,2);not null;default:0" json:"incidentDeduct"`
	TotalScore       decimal.Decimal `gorm:"type:numeric(6,2);not null;default:80" json:"totalScore"`
	Grade            string          `gorm:"size:8;not null;default:'B'" json:"grade"`
	ReceiptLines     int             `gorm:"not null;default:0" json:"receiptLines"`
	OnTimeLines      int             `gorm:"not null;default:0" json:"onTimeLines"`
	ReceiptQty       decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"receiptQty"`
	QualityReturnQty decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"qualityReturnQty"`
	QuoteCount       int             `gorm:"not null;default:0" json:"quoteCount"`
	WinCount         int             `gorm:"not null;default:0" json:"winCount"`
	EvalCount        int             `gorm:"not null;default:0" json:"evalCount"`
	IncidentCount    int             `gorm:"not null;default:0" json:"incidentCount"`
	CalculatedAt     time.Time       `gorm:"not null" json:"calculatedAt"`
	CreatedAt        time.Time       `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt        time.Time       `gorm:"autoUpdateTime" json:"updatedAt"`
}

func (PurSupplierScore) TableName() string { return "pur_supplier_score" }

// PurSupplierEval 供应商考评单（支持按单即评与周期考评，bill_type = pur_supplier_eval）。
type PurSupplierEval struct {
	pgdb.BaseModel
	BillNo           string          `gorm:"size:64;not null" json:"billNo"`
	BillDate         time.Time       `gorm:"type:date;not null" json:"billDate"`
	SupplierID       uuid.UUID       `gorm:"type:uuid;not null" json:"supplierId"`
	EvalMode         string          `gorm:"size:16;not null;default:'order'" json:"evalMode"` // order / periodic
	EvalPeriod       string          `gorm:"size:32;not null;default:''" json:"evalPeriod"`
	SourceBillType   string          `gorm:"size:32;not null;default:''" json:"sourceBillType"`
	SourceBillID     *uuid.UUID      `gorm:"type:uuid" json:"sourceBillId,omitempty"`
	SourceBillNo     string          `gorm:"size:64;not null;default:''" json:"sourceBillNo"`
	StarRating       int             `gorm:"not null;default:5" json:"starRating"` // 1~5
	ResponseScore    decimal.Decimal `gorm:"type:numeric(6,2);not null;default:80" json:"responseScore"`
	CooperationScore decimal.Decimal `gorm:"type:numeric(6,2);not null;default:80" json:"cooperationScore"`
	ServiceScore     decimal.Decimal `gorm:"type:numeric(6,2);not null;default:80" json:"serviceScore"`
	PaymentTermScore decimal.Decimal `gorm:"type:numeric(6,2);not null;default:80" json:"paymentTermScore"`
	TotalScore       decimal.Decimal `gorm:"type:numeric(6,2);not null;default:80" json:"totalScore"`
	Tags             string          `gorm:"size:255;not null;default:''" json:"tags"`
	Comment          string          `gorm:"size:1000;not null;default:''" json:"comment"`
	DocStatus        string          `gorm:"size:16;not null;default:'draft'" json:"docStatus"`
	EvaluatorID      *uuid.UUID      `gorm:"type:uuid" json:"evaluatorId,omitempty"`
	ApprovedBy       *uuid.UUID      `gorm:"type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt       *time.Time      `json:"approvedAt,omitempty"`
	Version          int             `gorm:"not null;default:1" json:"version"`
}

func (PurSupplierEval) TableName() string { return "pur_supplier_eval" }

// PurSupplierIncident 供应商异常事件记录（支持证据附件与直接扣分）。
type PurSupplierIncident struct {
	pgdb.BaseModel
	SupplierID     uuid.UUID       `gorm:"type:uuid;not null" json:"supplierId"`
	IncidentDate   time.Time       `gorm:"type:date;not null" json:"incidentDate"`
	IncidentType   string          `gorm:"size:32;not null;default:'quality'" json:"incidentType"` // delay / quality / breach / other
	Severity       string          `gorm:"size:16;not null;default:'medium'" json:"severity"`      // low / medium / high / critical
	Title          string          `gorm:"size:200;not null" json:"title"`
	Description    string          `gorm:"size:2000;not null;default:''" json:"description"`
	DeductScore    decimal.Decimal `gorm:"type:numeric(6,2);not null;default:5" json:"deductScore"`
	SourceBillType string          `gorm:"size:32;not null;default:''" json:"sourceBillType"`
	SourceBillID   *uuid.UUID      `gorm:"type:uuid" json:"sourceBillId,omitempty"`
	SourceBillNo   string          `gorm:"size:64;not null;default:''" json:"sourceBillNo"`
	AttachmentIDs  string          `gorm:"type:jsonb;not null;default:'[]'" json:"attachmentIds"`
	Status         string          `gorm:"size:16;not null;default:'open'" json:"status"` // open / resolved / closed
	RecordedBy     *uuid.UUID      `gorm:"type:uuid" json:"recordedBy,omitempty"`
	ResolvedAt     *time.Time      `json:"resolvedAt,omitempty"`
	ResolutionNote string          `gorm:"size:500;not null;default:''" json:"resolutionNote"`
}

func (PurSupplierIncident) TableName() string { return "pur_supplier_incident" }
