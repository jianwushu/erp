package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// SalOutbound 销售出库单主表（审核即调 inv.Post(out) 核销锁库并回写实际出库成本与毛利）。
type SalOutbound struct {
	pgdb.BaseModel
	BillNo             string            `gorm:"type:varchar(64);not null" json:"billNo"`
	BillDate           time.Time         `gorm:"type:date;not null" json:"billDate"`
	CustomerID         uuid.UUID         `gorm:"type:uuid;not null" json:"customerId"`
	WarehouseID        uuid.UUID         `gorm:"type:uuid;not null" json:"warehouseId"`
	OrderID            *uuid.UUID        `gorm:"type:uuid" json:"orderId,omitempty"`
	CurrencyCode       string            `gorm:"type:varchar(16);not null;default:'CNY'" json:"currencyCode"`
	ExchangeRate       decimal.Decimal   `gorm:"type:numeric(18,8);not null;default:1" json:"exchangeRate"`
	TaxIncluded        bool              `gorm:"not null;default:true" json:"taxIncluded"`
	SourceChannel      string            `gorm:"type:varchar(20);not null;default:'manual'" json:"sourceChannel"`
	DocStatus          string            `gorm:"type:varchar(20);not null;default:'draft'" json:"docStatus"`
	ExecStatus         string            `gorm:"type:varchar(20);not null;default:'none'" json:"execStatus"`
	PostSeq            int               `gorm:"not null;default:0" json:"postSeq"`
	TotalQty           decimal.Decimal   `gorm:"type:numeric(20,6);not null;default:0" json:"totalQty"`
	TotalAmount        decimal.Decimal   `gorm:"type:numeric(20,2);not null;default:0" json:"totalAmount"`
	TotalTaxAmount     decimal.Decimal   `gorm:"type:numeric(20,2);not null;default:0" json:"totalTaxAmount"`
	TotalAmountWithTax decimal.Decimal   `gorm:"type:numeric(20,2);not null;default:0" json:"totalAmountWithTax"`
	BaseAmount         decimal.Decimal   `gorm:"type:numeric(20,2);not null;default:0" json:"baseAmount"`
	BaseAmountWithTax  decimal.Decimal   `gorm:"type:numeric(20,2);not null;default:0" json:"baseAmountWithTax"`
	TotalCostAmount    decimal.Decimal   `gorm:"type:numeric(20,2);not null;default:0" json:"totalCostAmount"`
	ActualProfit       decimal.Decimal   `gorm:"type:numeric(20,2);not null;default:0" json:"actualProfit"`
	ActualMarginRate   decimal.Decimal   `gorm:"type:numeric(7,4);not null;default:0" json:"actualMarginRate"`
	OnTimeDelivery     *bool             `json:"onTimeDelivery,omitempty"`
	Remark             string            `gorm:"type:text;not null;default:''" json:"remark"`
	Version            int               `gorm:"not null;default:1" json:"version"`
	WfInstanceID       *uuid.UUID        `gorm:"type:uuid" json:"wfInstanceId,omitempty"`
	ApprovedBy         *uuid.UUID        `gorm:"type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt         *time.Time        `json:"approvedAt,omitempty"`
	Items              []SalOutboundItem `gorm:"foreignKey:OutboundID;references:ID" json:"items,omitempty"`
}

func (SalOutbound) TableName() string { return "sal_outbound" }

// SalOutboundItem 销售出库单明细。
type SalOutboundItem struct {
	ID                uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	OutboundID        uuid.UUID       `gorm:"type:uuid;not null;index" json:"outboundId"`
	LineNo            int             `gorm:"not null;default:1" json:"lineNo"`
	SOID              *uuid.UUID      `gorm:"column:so_id;type:uuid" json:"soId,omitempty"`
	SOItemID          *uuid.UUID      `gorm:"column:so_item_id;type:uuid;index" json:"soItemId,omitempty"`
	ItemID            uuid.UUID       `gorm:"type:uuid;not null" json:"itemId"`
	UnitID            uuid.UUID       `gorm:"type:uuid;not null" json:"unitId"`
	Qty               decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"qty"`
	BaseQty           decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"baseQty"`
	LinkedQty         decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"linkedQty"`
	ReturnedQty       decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"returnedQty"`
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
	LineProfit        decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"lineProfit"`
	OnTime            *bool           `json:"onTime,omitempty"`
	Remark            string          `gorm:"type:text;not null;default:''" json:"remark"`
	CreatedAt         time.Time       `json:"createdAt"`
	UpdatedAt         time.Time       `json:"updatedAt"`
}

func (SalOutboundItem) TableName() string { return "sal_outbound_item" }

func (m *SalOutboundItem) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = pgdb.NewID()
	}
	return nil
}
