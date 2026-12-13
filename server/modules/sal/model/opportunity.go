package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// SalOpportunity 商机主表（阶段推进、加权预测、利润预览、赢单转化与下达生产衔接）。
type SalOpportunity struct {
	pgdb.BaseModel
	BillNo                string               `gorm:"type:varchar(64);not null" json:"billNo"`
	BillDate              time.Time            `gorm:"type:date;not null" json:"billDate"`
	Title                 string               `gorm:"type:varchar(200);not null" json:"title"`
	CustomerID            uuid.UUID            `gorm:"type:uuid;not null" json:"customerId"`
	OwnerID               *uuid.UUID           `gorm:"type:uuid" json:"ownerId,omitempty"`
	DeptID                *uuid.UUID           `gorm:"type:uuid" json:"deptId,omitempty"`
	Stage                 string               `gorm:"type:varchar(24);not null;default:'lead'" json:"stage"`
	WinProb               decimal.Decimal      `gorm:"type:numeric(7,4);not null;default:10" json:"winProb"`
	ExpectedCloseDate     *time.Time           `gorm:"type:date" json:"expectedCloseDate,omitempty"`
	CurrencyCode          string               `gorm:"type:varchar(16);not null;default:'CNY'" json:"currencyCode"`
	ExchangeRate          decimal.Decimal      `gorm:"type:numeric(18,8);not null;default:1" json:"exchangeRate"`
	TaxIncluded           bool                 `gorm:"not null;default:true" json:"taxIncluded"`
	PlanTrackNo           string               `gorm:"type:varchar(64);not null;default:''" json:"planTrackNo"`
	LossReason            string               `gorm:"type:text;not null;default:''" json:"lossReason"`
	TotalQty              decimal.Decimal      `gorm:"type:numeric(20,6);not null;default:0" json:"totalQty"`
	TotalAmount           decimal.Decimal      `gorm:"type:numeric(20,2);not null;default:0" json:"totalAmount"`
	TotalTaxAmount        decimal.Decimal      `gorm:"type:numeric(20,2);not null;default:0" json:"totalTaxAmount"`
	TotalAmountWithTax    decimal.Decimal      `gorm:"type:numeric(20,2);not null;default:0" json:"totalAmountWithTax"`
	WeightedAmount        decimal.Decimal      `gorm:"type:numeric(20,2);not null;default:0" json:"weightedAmount"`
	WeightedAmountWithTax decimal.Decimal      `gorm:"type:numeric(20,2);not null;default:0" json:"weightedAmountWithTax"`
	EstCost               decimal.Decimal      `gorm:"type:numeric(20,2);not null;default:0" json:"estCost"`
	EstProfit             decimal.Decimal      `gorm:"type:numeric(20,2);not null;default:0" json:"estProfit"`
	EstMarginRate         decimal.Decimal      `gorm:"type:numeric(7,4);not null;default:0" json:"estMarginRate"`
	ExecStatus            string               `gorm:"type:varchar(20);not null;default:'none'" json:"execStatus"`
	Closed                bool                 `gorm:"not null;default:false" json:"closed"`
	ClosedBy              *uuid.UUID           `gorm:"type:uuid" json:"closedBy,omitempty"`
	ClosedAt              *time.Time           `json:"closedAt,omitempty"`
	CloseReason           string               `gorm:"type:text;not null;default:''" json:"closeReason"`
	Remark                string               `gorm:"type:text;not null;default:''" json:"remark"`
	Version               int                  `gorm:"not null;default:1" json:"version"`
	Items                 []SalOpportunityItem `gorm:"foreignKey:OpportunityID;references:ID" json:"items,omitempty"`
}

func (SalOpportunity) TableName() string { return "sal_opportunity" }

// SalOpportunityItem 商机明细。
type SalOpportunityItem struct {
	ID               uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	OpportunityID    uuid.UUID       `gorm:"type:uuid;not null;index" json:"opportunityId"`
	LineNo           int             `gorm:"not null;default:1" json:"lineNo"`
	ItemID           uuid.UUID       `gorm:"type:uuid;not null;index" json:"itemId"`
	UnitID           uuid.UUID       `gorm:"type:uuid;not null" json:"unitId"`
	Qty              decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"qty"`
	BaseQty          decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"baseQty"`
	PlannedQty       decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"plannedQty"`
	LinkedQty        decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"linkedQty"`
	ExecutedQty      decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"executedQty"`
	EstPrice         decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"estPrice"`
	TaxRate          decimal.Decimal `gorm:"type:numeric(7,4);not null;default:13" json:"taxRate"`
	EstPriceWithTax  decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"estPriceWithTax"`
	EstAmount        decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"estAmount"`
	EstTaxAmount     decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"estTaxAmount"`
	EstAmountWithTax decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"estAmountWithTax"`
	ExpectedDate     *time.Time      `gorm:"type:date" json:"expectedDate,omitempty"`
	Closed           bool            `gorm:"not null;default:false" json:"closed"`
	Remark           string          `gorm:"type:text;not null;default:''" json:"remark"`
	CreatedAt        time.Time       `json:"createdAt"`
	UpdatedAt        time.Time       `json:"updatedAt"`
}

func (SalOpportunityItem) TableName() string { return "sal_opportunity_item" }

func (m *SalOpportunityItem) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = pgdb.NewID()
	}
	return nil
}
