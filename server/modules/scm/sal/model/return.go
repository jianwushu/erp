package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// SalReturn 销售退货单主表（区分良品入普通仓 / 不良品入不良品仓，按原出库成本冲回）。
type SalReturn struct {
	pgdb.BaseModel
	BillNo             string          `gorm:"type:varchar(64);not null" json:"billNo"`
	BillDate           time.Time       `gorm:"type:date;not null" json:"billDate"`
	CustomerID         uuid.UUID       `gorm:"type:uuid;not null" json:"customerId"`
	WarehouseID        uuid.UUID       `gorm:"type:uuid;not null" json:"warehouseId"`
	ReturnType         string          `gorm:"type:varchar(20);not null;default:'good'" json:"returnType"`
	OutboundID         *uuid.UUID      `gorm:"type:uuid" json:"outboundId,omitempty"`
	OrderID            *uuid.UUID      `gorm:"type:uuid" json:"orderId,omitempty"`
	CurrencyCode       string          `gorm:"type:varchar(16);not null;default:'CNY'" json:"currencyCode"`
	ExchangeRate       decimal.Decimal `gorm:"type:numeric(18,8);not null;default:1" json:"exchangeRate"`
	TaxIncluded        bool            `gorm:"not null;default:true" json:"taxIncluded"`
	ReturnReason       string          `gorm:"type:text;not null;default:''" json:"returnReason"`
	IsQualityIssue     bool            `gorm:"not null;default:false" json:"isQualityIssue"`
	SourceChannel      string          `gorm:"type:varchar(20);not null;default:'manual'" json:"sourceChannel"`
	DocStatus          string          `gorm:"type:varchar(20);not null;default:'draft'" json:"docStatus"`
	PostSeq            int             `gorm:"not null;default:0" json:"postSeq"`
	TotalQty           decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"totalQty"`
	TotalAmount        decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"totalAmount"`
	TotalTaxAmount     decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"totalTaxAmount"`
	TotalAmountWithTax decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"totalAmountWithTax"`
	BaseAmount         decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"baseAmount"`
	BaseAmountWithTax  decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"baseAmountWithTax"`
	TotalCostAmount    decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"totalCostAmount"`
	Remark             string          `gorm:"type:text;not null;default:''" json:"remark"`
	Version            int             `gorm:"not null;default:1" json:"version"`
	WfInstanceID       *uuid.UUID      `gorm:"type:uuid" json:"wfInstanceId,omitempty"`
	ApprovedBy         *uuid.UUID      `gorm:"type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt         *time.Time      `json:"approvedAt,omitempty"`
	Items              []SalReturnItem `gorm:"foreignKey:ReturnID;references:ID" json:"items,omitempty"`
}

func (SalReturn) TableName() string { return "sal_return" }

// SalReturnItem 销售退货单明细。
type SalReturnItem struct {
	ID                uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	ReturnID          uuid.UUID       `gorm:"type:uuid;not null;index" json:"returnId"`
	LineNo            int             `gorm:"not null;default:1" json:"lineNo"`
	OutboundID        *uuid.UUID      `gorm:"type:uuid" json:"outboundId,omitempty"`
	OutboundItemID    *uuid.UUID      `gorm:"type:uuid;index" json:"outboundItemId,omitempty"`
	SOID              *uuid.UUID      `gorm:"column:so_id;type:uuid" json:"soId,omitempty"`
	SOItemID          *uuid.UUID      `gorm:"column:so_item_id;type:uuid" json:"soItemId,omitempty"`
	ItemID            uuid.UUID       `gorm:"type:uuid;not null" json:"itemId"`
	UnitID            uuid.UUID       `gorm:"type:uuid;not null" json:"unitId"`
	Qty               decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"qty"`
	BaseQty           decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"baseQty"`
	WarehouseID       uuid.UUID       `gorm:"type:uuid;not null" json:"warehouseId"`
	LocationID        *uuid.UUID      `gorm:"type:uuid" json:"locationId,omitempty"`
	BatchNo           string          `gorm:"type:varchar(64);not null;default:''" json:"batchNo"`
	SerialNos         string          `gorm:"type:text;not null;default:''" json:"serialNos"`
	SerialPoolID      *uuid.UUID      `gorm:"type:uuid" json:"serialPoolId,omitempty"`
	SerialCount       int             `gorm:"not null;default:0" json:"serialCount"`
	Price             decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"price"`
	TaxRate           decimal.Decimal `gorm:"type:numeric(7,4);not null;default:13" json:"taxRate"`
	PriceWithTax      decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"priceWithTax"`
	Amount            decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"amount"`
	TaxAmount         decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"taxAmount"`
	AmountWithTax     decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"amountWithTax"`
	BaseAmount        decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"baseAmount"`
	BaseAmountWithTax decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"baseAmountWithTax"`
	CostUnitPrice     decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"costUnitPrice"`
	CostAmount        decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"costAmount"`
	Remark            string          `gorm:"type:text;not null;default:''" json:"remark"`
	CreatedAt         time.Time       `json:"createdAt"`
	UpdatedAt         time.Time       `json:"updatedAt"`
}

func (SalReturnItem) TableName() string { return "sal_return_item" }

func (m *SalReturnItem) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = pgdb.NewID()
	}
	return nil
}
