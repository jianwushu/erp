package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// SalOrder 销售订单主表（含信用控制、底价/毛利红线、审核锁库、预估 vs 实际毛利闭环）。
type SalOrder struct {
	pgdb.BaseModel
	BillNo                      string          `gorm:"type:varchar(64);not null" json:"billNo"`
	BillDate                    time.Time       `gorm:"type:date;not null" json:"billDate"`
	CustomerID                  uuid.UUID       `gorm:"type:uuid;not null" json:"customerId"`
	OwnerID                     *uuid.UUID      `gorm:"type:uuid" json:"ownerId,omitempty"`
	DeptID                      *uuid.UUID      `gorm:"type:uuid" json:"deptId,omitempty"`
	WarehouseID                 *uuid.UUID      `gorm:"type:uuid" json:"warehouseId,omitempty"`
	CurrencyCode                string          `gorm:"type:varchar(16);not null;default:'CNY'" json:"currencyCode"`
	ExchangeRate                decimal.Decimal `gorm:"type:numeric(18,8);not null;default:1" json:"exchangeRate"`
	TaxIncluded                 bool            `gorm:"not null;default:true" json:"taxIncluded"`
	PaymentTermID               *uuid.UUID      `gorm:"type:uuid" json:"paymentTermId,omitempty"`
	ExpectedDate                *time.Time      `gorm:"type:date" json:"expectedDate,omitempty"`
	SourceQuoteID               *uuid.UUID      `gorm:"type:uuid" json:"sourceQuoteId,omitempty"`
	SourceOppID                 *uuid.UUID      `gorm:"type:uuid" json:"sourceOppId,omitempty"`
	PlanTrackNo                 string          `gorm:"type:varchar(64);not null;default:''" json:"planTrackNo"`
	CreditExceeded              bool            `gorm:"not null;default:false" json:"creditExceeded"`
	CreditWarning               string          `gorm:"type:text;not null;default:''" json:"creditWarning"`
	BelowFloorPrice             bool            `gorm:"not null;default:false" json:"belowFloorPrice"`
	LowMargin                   bool            `gorm:"not null;default:false" json:"lowMargin"`
	Reserved                    bool            `gorm:"not null;default:false" json:"reserved"`
	SourceChannel               string          `gorm:"type:varchar(20);not null;default:'manual'" json:"sourceChannel"`
	DocStatus                   string          `gorm:"type:varchar(20);not null;default:'draft'" json:"docStatus"`
	ExecStatus                  string          `gorm:"type:varchar(20);not null;default:'none'" json:"execStatus"`
	Closed                      bool            `gorm:"not null;default:false" json:"closed"`
	ClosedBy                    *uuid.UUID      `gorm:"type:uuid" json:"closedBy,omitempty"`
	ClosedAt                    *time.Time      `json:"closedAt,omitempty"`
	CloseReason                 string          `gorm:"type:text;not null;default:''" json:"closeReason"`
	TotalQty                    decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"totalQty"`
	TotalAmount                 decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"totalAmount"`
	TotalTaxAmount              decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"totalTaxAmount"`
	TotalAmountWithTax          decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"totalAmountWithTax"`
	BaseAmount                  decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"baseAmount"`
	BaseAmountWithTax           decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"baseAmountWithTax"`
	EstRevenue                  decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"estRevenue"`
	EstCost                     decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"estCost"`
	EstProfit                   decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"estProfit"`
	EstMarginRate               decimal.Decimal `gorm:"type:numeric(7,4);not null;default:0" json:"estMarginRate"`
	ActualOutRevenue            decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"actualOutRevenue"`
	ActualOutRevenueWithTax     decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"actualOutRevenueWithTax"`
	ActualOutCost               decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"actualOutCost"`
	ActualReturnRevenue         decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"actualReturnRevenue"`
	ActualReturnRevenueWithTax  decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"actualReturnRevenueWithTax"`
	ActualReturnCost            decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"actualReturnCost"`
	Remark                      string          `gorm:"type:text;not null;default:''" json:"remark"`
	Version                     int             `gorm:"not null;default:1" json:"version"`
	WfInstanceID                *uuid.UUID      `gorm:"type:uuid" json:"wfInstanceId,omitempty"`
	ApprovedBy                  *uuid.UUID      `gorm:"type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt                  *time.Time      `json:"approvedAt,omitempty"`
	Items                       []SalOrderItem  `gorm:"foreignKey:OrderID;references:ID" json:"items,omitempty"`
}

func (SalOrder) TableName() string { return "sal_order" }

// SalOrderItem 销售订单明细。
type SalOrderItem struct {
	ID                uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	OrderID           uuid.UUID       `gorm:"type:uuid;not null;index" json:"orderId"`
	LineNo            int             `gorm:"not null;default:1" json:"lineNo"`
	ItemID            uuid.UUID       `gorm:"type:uuid;not null;index" json:"itemId"`
	UnitID            uuid.UUID       `gorm:"type:uuid;not null" json:"unitId"`
	Qty               decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"qty"`
	BaseQty           decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"baseQty"`
	PlannedQty        decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"plannedQty"`
	LinkedQty         decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"linkedQty"`
	ExecutedQty       decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"executedQty"`
	ReturnedQty       decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"returnedQty"`
	ReservedQty       decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"reservedQty"`
	Price             decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"price"`
	TaxRate           decimal.Decimal `gorm:"type:numeric(7,4);not null;default:13" json:"taxRate"`
	PriceWithTax      decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"priceWithTax"`
	DiscountRate      decimal.Decimal `gorm:"type:numeric(7,4);not null;default:0" json:"discountRate"`
	Amount            decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"amount"`
	TaxAmount         decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"taxAmount"`
	AmountWithTax     decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"amountWithTax"`
	BaseAmount        decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"baseAmount"`
	BaseAmountWithTax decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"baseAmountWithTax"`
	PriceSource       string          `gorm:"type:varchar(32);not null;default:'manual'" json:"priceSource"`
	FloorPrice        decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"floorPrice"`
	BelowFloor        bool            `gorm:"not null;default:false" json:"belowFloor"`
	ExpectedDate      *time.Time      `gorm:"type:date" json:"expectedDate,omitempty"`
	WarehouseID       *uuid.UUID      `gorm:"type:uuid" json:"warehouseId,omitempty"`
	SrcType           string          `gorm:"type:varchar(40);not null;default:''" json:"srcType"`
	SrcID             *uuid.UUID      `gorm:"type:uuid" json:"srcId,omitempty"`
	SrcLineID         *uuid.UUID      `gorm:"type:uuid" json:"srcLineId,omitempty"`
	Closed            bool            `gorm:"not null;default:false" json:"closed"`
	Remark            string          `gorm:"type:text;not null;default:''" json:"remark"`
	CreatedAt         time.Time       `json:"createdAt"`
	UpdatedAt         time.Time       `json:"updatedAt"`
}

func (SalOrderItem) TableName() string { return "sal_order_item" }

func (m *SalOrderItem) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = pgdb.NewID()
	}
	return nil
}
