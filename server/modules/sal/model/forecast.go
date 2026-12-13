package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// SalForecast 销售计划主表（MTS 周期销售预测与备货计划）。
type SalForecast struct {
	pgdb.BaseModel
	BillNo             string            `gorm:"type:varchar(64);not null" json:"billNo"`
	BillDate           time.Time         `gorm:"type:date;not null" json:"billDate"`
	Title              string            `gorm:"type:varchar(200);not null;default:''" json:"title"`
	PeriodType         string            `gorm:"type:varchar(20);not null;default:'month'" json:"periodType"`
	PeriodStart        time.Time         `gorm:"type:date;not null" json:"periodStart"`
	PeriodEnd          time.Time         `gorm:"type:date;not null" json:"periodEnd"`
	CustomerID         *uuid.UUID        `gorm:"type:uuid" json:"customerId,omitempty"`
	OwnerID            *uuid.UUID        `gorm:"type:uuid" json:"ownerId,omitempty"`
	DeptID             *uuid.UUID        `gorm:"type:uuid" json:"deptId,omitempty"`
	CurrencyCode       string            `gorm:"type:varchar(16);not null;default:'CNY'" json:"currencyCode"`
	ExchangeRate       decimal.Decimal   `gorm:"type:numeric(18,8);not null;default:1" json:"exchangeRate"`
	TaxIncluded        bool              `gorm:"not null;default:true" json:"taxIncluded"`
	DocStatus          string            `gorm:"type:varchar(20);not null;default:'draft'" json:"docStatus"`
	ExecStatus         string            `gorm:"type:varchar(20);not null;default:'none'" json:"execStatus"`
	Closed             bool              `gorm:"not null;default:false" json:"closed"`
	ClosedBy           *uuid.UUID        `gorm:"type:uuid" json:"closedBy,omitempty"`
	ClosedAt           *time.Time        `json:"closedAt,omitempty"`
	CloseReason        string            `gorm:"type:text;not null;default:''" json:"closeReason"`
	SourceChannel      string            `gorm:"type:varchar(20);not null;default:'manual'" json:"sourceChannel"`
	TotalQty           decimal.Decimal   `gorm:"type:numeric(20,6);not null;default:0" json:"totalQty"`
	TotalAmount        decimal.Decimal   `gorm:"type:numeric(20,2);not null;default:0" json:"totalAmount"`
	TotalTaxAmount     decimal.Decimal   `gorm:"type:numeric(20,2);not null;default:0" json:"totalTaxAmount"`
	TotalAmountWithTax decimal.Decimal   `gorm:"type:numeric(20,2);not null;default:0" json:"totalAmountWithTax"`
	Remark             string            `gorm:"type:text;not null;default:''" json:"remark"`
	Version            int               `gorm:"not null;default:1" json:"version"`
	ApprovedBy         *uuid.UUID        `gorm:"type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt         *time.Time        `json:"approvedAt,omitempty"`
	Items              []SalForecastItem `gorm:"foreignKey:ForecastID;references:ID" json:"items,omitempty"`
}

func (SalForecast) TableName() string { return "sal_forecast" }

// SalForecastItem 销售计划明细。
type SalForecastItem struct {
	ID                 uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	ForecastID         uuid.UUID       `gorm:"type:uuid;not null;index" json:"forecastId"`
	LineNo             int             `gorm:"not null;default:1" json:"lineNo"`
	CustomerID         *uuid.UUID      `gorm:"type:uuid" json:"customerId,omitempty"`
	ItemID             uuid.UUID       `gorm:"type:uuid;not null;index" json:"itemId"`
	UnitID             uuid.UUID       `gorm:"type:uuid;not null" json:"unitId"`
	Qty                decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"qty"`
	BaseQty            decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"baseQty"`
	ConsumedQty        decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"consumedQty"`
	PlannedQty         decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"plannedQty"`
	LinkedQty          decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"linkedQty"`
	ExecutedQty        decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"executedQty"`
	TargetPrice        decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"targetPrice"`
	TaxRate            decimal.Decimal `gorm:"type:numeric(7,4);not null;default:13" json:"taxRate"`
	TargetPriceWithTax decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"targetPriceWithTax"`
	EstAmount          decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"estAmount"`
	EstTaxAmount       decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"estTaxAmount"`
	EstAmountWithTax   decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"estAmountWithTax"`
	ExpectedDate       *time.Time      `gorm:"type:date" json:"expectedDate,omitempty"`
	Closed             bool            `gorm:"not null;default:false" json:"closed"`
	Remark             string          `gorm:"type:text;not null;default:''" json:"remark"`
	CreatedAt          time.Time       `json:"createdAt"`
	UpdatedAt          time.Time       `json:"updatedAt"`
}

func (SalForecastItem) TableName() string { return "sal_forecast_item" }

func (m *SalForecastItem) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = pgdb.NewID()
	}
	return nil
}
