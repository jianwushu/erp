package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ============================================================================
// WP-18 客户 360：月度信誉评分快照、评价单、异常事件记录
// ============================================================================

// SalCustomerScore 客户月度信誉度评分快照（客观 70% + 主观 30% - 异常扣分）。
type SalCustomerScore struct {
	ID                  uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	CustomerID          uuid.UUID       `gorm:"type:uuid;not null" json:"customerId"`
	PeriodMonth         string          `gorm:"size:7;not null" json:"periodMonth"` // YYYY-MM
	PaymentOnTimeRate   decimal.Decimal `gorm:"type:numeric(7,2);not null;default:100" json:"paymentOnTimeRate"`
	PaymentScore        decimal.Decimal `gorm:"type:numeric(7,2);not null;default:35" json:"paymentScore"`
	ReturnRate          decimal.Decimal `gorm:"type:numeric(7,2);not null;default:100" json:"returnRate"` // 1 - 非质量原因退货率（越接近100越好）
	ReturnScore         decimal.Decimal `gorm:"type:numeric(7,2);not null;default:20" json:"returnScore"`
	FulfillRate         decimal.Decimal `gorm:"type:numeric(7,2);not null;default:80" json:"fulfillRate"`
	FulfillScore        decimal.Decimal `gorm:"type:numeric(7,2);not null;default:12" json:"fulfillScore"`
	EvalRawAvg          decimal.Decimal `gorm:"type:numeric(7,2);not null;default:80" json:"evalRawAvg"`
	EvalScore           decimal.Decimal `gorm:"type:numeric(7,2);not null;default:24" json:"evalScore"`
	IncidentDeduct      decimal.Decimal `gorm:"type:numeric(7,2);not null;default:0" json:"incidentDeduct"`
	TotalScore          decimal.Decimal `gorm:"type:numeric(6,2);not null;default:80" json:"totalScore"`
	Grade               string          `gorm:"size:8;not null;default:'B'" json:"grade"`
	OutboundQty         decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"outboundQty"`
	NonQualityReturnQty decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"nonQualityReturnQty"`
	OrderCount          int             `gorm:"not null;default:0" json:"orderCount"`
	CancelledCount      int             `gorm:"not null;default:0" json:"cancelledCount"`
	EvalCount           int             `gorm:"not null;default:0" json:"evalCount"`
	IncidentCount       int             `gorm:"not null;default:0" json:"incidentCount"`
	HasFinData          bool            `gorm:"not null;default:false" json:"hasFinData"`
	CalculatedAt        time.Time       `gorm:"not null" json:"calculatedAt"`
	CreatedAt           time.Time       `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt           time.Time       `gorm:"autoUpdateTime" json:"updatedAt"`
}

func (SalCustomerScore) TableName() string { return "sal_customer_score" }

// SalCustomerEval 客户评价单（支持按单即评与周期评价，bill_type = sal_customer_eval）。
type SalCustomerEval struct {
	pgdb.BaseModel
	BillNo                  string          `gorm:"size:64;not null" json:"billNo"`
	BillDate                time.Time       `gorm:"type:date;not null" json:"billDate"`
	CustomerID              uuid.UUID       `gorm:"type:uuid;not null" json:"customerId"`
	EvalMode                string          `gorm:"size:16;not null;default:'order'" json:"evalMode"` // order / periodic
	EvalPeriod              string          `gorm:"size:32;not null;default:''" json:"evalPeriod"`
	SourceBillType          string          `gorm:"size:32;not null;default:''" json:"sourceBillType"`
	SourceBillID            *uuid.UUID      `gorm:"type:uuid" json:"sourceBillId,omitempty"`
	SourceBillNo            string          `gorm:"size:64;not null;default:''" json:"sourceBillNo"`
	StarRating              int             `gorm:"not null;default:5" json:"starRating"` // 1~5
	CommunicationScore      decimal.Decimal `gorm:"type:numeric(6,2);not null;default:80" json:"communicationScore"`
	PaymentWillingnessScore decimal.Decimal `gorm:"type:numeric(6,2);not null;default:80" json:"paymentWillingnessScore"`
	PotentialScore          decimal.Decimal `gorm:"type:numeric(6,2);not null;default:80" json:"potentialScore"`
	CooperationScore        decimal.Decimal `gorm:"type:numeric(6,2);not null;default:80" json:"cooperationScore"`
	TotalScore              decimal.Decimal `gorm:"type:numeric(6,2);not null;default:80" json:"totalScore"`
	Tags                    string          `gorm:"size:255;not null;default:''" json:"tags"`
	Comment                 string          `gorm:"size:1000;not null;default:''" json:"comment"`
	DocStatus               string          `gorm:"size:16;not null;default:'draft'" json:"docStatus"`
	EvaluatorID             *uuid.UUID      `gorm:"type:uuid" json:"evaluatorId,omitempty"`
	ApprovedBy              *uuid.UUID      `gorm:"type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt              *time.Time      `json:"approvedAt,omitempty"`
	Version                 int             `gorm:"not null;default:1" json:"version"`
}

func (SalCustomerEval) TableName() string { return "sal_customer_eval" }

// SalCustomerIncident 客户异常事件记录（支持证据附件与直接扣分）。
type SalCustomerIncident struct {
	pgdb.BaseModel
	CustomerID     uuid.UUID       `gorm:"type:uuid;not null" json:"customerId"`
	IncidentDate   time.Time       `gorm:"type:date;not null" json:"incidentDate"`
	IncidentType   string          `gorm:"size:32;not null;default:'overdue'" json:"incidentType"` // overdue / reject / breach / other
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

func (SalCustomerIncident) TableName() string { return "sal_customer_incident" }
