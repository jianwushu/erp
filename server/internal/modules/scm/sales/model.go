package sales

import (
	"encoding/json"
	"time"

	"github.com/erp-base/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Order struct {
	pgdb.TenantModel
	OrderNo         string          `json:"orderNo" gorm:"type:varchar(64);not null"`
	CustomerID      uuid.UUID       `json:"customerId" gorm:"type:uuid;not null"`
	WarehouseID     *uuid.UUID      `json:"warehouseId" gorm:"type:uuid"`
	SalesmanID      *uuid.UUID      `json:"salesmanId" gorm:"type:uuid"`
	DeptID          *uuid.UUID      `json:"deptId" gorm:"type:uuid"`
	OrderDate       time.Time       `json:"orderDate" gorm:"type:date;not null"`
	DeliveryDate    *time.Time      `json:"deliveryDate" gorm:"type:date"`
	ShippingAddress json.RawMessage `json:"shippingAddress" gorm:"type:jsonb;not null;default:'{}'"`
	CurrencyCode    string          `json:"currencyCode" gorm:"type:varchar(8);not null;default:'CNY'"`
	ExchangeRate    decimal.Decimal `json:"exchangeRate" gorm:"type:numeric(12,6);not null;default:1"`
	AmountExclTax   decimal.Decimal `json:"amountExclTax" gorm:"type:numeric(18,2);not null;default:0"`
	TaxAmount       decimal.Decimal `json:"taxAmount" gorm:"type:numeric(18,2);not null;default:0"`
	AmountInclTax   decimal.Decimal `json:"amountInclTax" gorm:"type:numeric(18,2);not null;default:0"`
	LockStock       bool            `json:"lockStock" gorm:"not null;default:true"`
	Status          string          `json:"status" gorm:"type:varchar(24);not null;default:'draft'"`
	WfInstanceID    *uuid.UUID      `json:"wfInstanceId" gorm:"type:uuid"`
	SubmittedAt     *time.Time      `json:"submittedAt" gorm:"type:timestamptz"`
	ApprovedAt      *time.Time      `json:"approvedAt" gorm:"type:timestamptz"`
	ApprovedBy      string          `json:"approvedBy" gorm:"type:varchar(64);not null;default:''"`
	Remark          string          `json:"remark" gorm:"type:varchar(500);not null;default:''"`
	Version         int             `json:"version" gorm:"not null;default:1"`
	Items           []OrderItem     `json:"items" gorm:"-"`
}

func (Order) TableName() string { return "sal_order" }

type OrderItem struct {
	ID             uuid.UUID       `json:"id" gorm:"type:uuid;primaryKey"`
	TenantID       uuid.UUID       `json:"tenantId" gorm:"type:uuid;not null"`
	OrderID        uuid.UUID       `json:"orderId" gorm:"type:uuid;not null"`
	WarehouseID    uuid.UUID       `json:"warehouseId" gorm:"type:uuid;not null"`
	ItemID         uuid.UUID       `json:"itemId" gorm:"type:uuid;not null"`
	UnitID         uuid.UUID       `json:"unitId" gorm:"type:uuid;not null"`
	Qty            decimal.Decimal `json:"qty" gorm:"type:numeric(18,4);not null"`
	ConversionRate decimal.Decimal `json:"conversionRate" gorm:"type:numeric(18,6);not null;default:1"`
	BaseQty        decimal.Decimal `json:"baseQty" gorm:"type:numeric(18,4);not null"`
	ShippedQty     decimal.Decimal `json:"shippedQty" gorm:"type:numeric(18,4);not null;default:0"`
	ReturnedQty    decimal.Decimal `json:"returnedQty" gorm:"type:numeric(18,4);not null;default:0"`
	PriceExclTax   decimal.Decimal `json:"priceExclTax" gorm:"type:numeric(18,6);not null;default:0"`
	DiscountRate   decimal.Decimal `json:"discountRate" gorm:"type:numeric(5,2);not null;default:0"`
	TaxRate        decimal.Decimal `json:"taxRate" gorm:"type:numeric(5,2);not null;default:13"`
	PriceInclTax   decimal.Decimal `json:"priceInclTax" gorm:"type:numeric(18,6);not null;default:0"`
	AmountExclTax  decimal.Decimal `json:"amountExclTax" gorm:"type:numeric(18,2);not null;default:0"`
	TaxAmount      decimal.Decimal `json:"taxAmount" gorm:"type:numeric(18,2);not null;default:0"`
	AmountInclTax  decimal.Decimal `json:"amountInclTax" gorm:"type:numeric(18,2);not null;default:0"`
	Remark         string          `json:"remark" gorm:"type:varchar(255);not null;default:''"`
	CreatedAt      time.Time       `json:"createdAt" gorm:"type:timestamptz;not null"`
}

func (OrderItem) TableName() string  { return "sal_order_item" }
func (OrderItem) TenantScoped() bool { return true }

type Delivery struct {
	pgdb.TenantModel
	DeliveryNo      string          `json:"deliveryNo" gorm:"type:varchar(64);not null"`
	SourceOrderID   uuid.UUID       `json:"sourceOrderId" gorm:"type:uuid;not null"`
	SourceOrderNo   string          `json:"sourceOrderNo" gorm:"type:varchar(64);not null;default:''"`
	CustomerID      uuid.UUID       `json:"customerId" gorm:"type:uuid;not null"`
	WarehouseID     uuid.UUID       `json:"warehouseId" gorm:"type:uuid;not null"`
	DeliveryDate    time.Time       `json:"deliveryDate" gorm:"type:date;not null"`
	ShippingAddress json.RawMessage `json:"shippingAddress" gorm:"type:jsonb;not null;default:'{}'"`
	AmountExclTax   decimal.Decimal `json:"amountExclTax" gorm:"type:numeric(18,2);not null;default:0"`
	TaxAmount       decimal.Decimal `json:"taxAmount" gorm:"type:numeric(18,2);not null;default:0"`
	AmountInclTax   decimal.Decimal `json:"amountInclTax" gorm:"type:numeric(18,2);not null;default:0"`
	TotalCost       decimal.Decimal `json:"totalCost" gorm:"type:numeric(18,2);not null;default:0"`
	Status          string          `json:"status" gorm:"type:varchar(24);not null;default:'draft'"`
	PostedAt        *time.Time      `json:"postedAt" gorm:"type:timestamptz"`
	PostedBy        string          `json:"postedBy" gorm:"type:varchar(64);not null;default:''"`
	Remark          string          `json:"remark" gorm:"type:varchar(500);not null;default:''"`
	Version         int             `json:"version" gorm:"not null;default:1"`
	Items           []DeliveryItem  `json:"items" gorm:"-"`
}

func (Delivery) TableName() string { return "sal_delivery" }

type DeliveryItem struct {
	ID                uuid.UUID       `json:"id" gorm:"type:uuid;primaryKey"`
	TenantID          uuid.UUID       `json:"tenantId" gorm:"type:uuid;not null"`
	DeliveryID        uuid.UUID       `json:"deliveryId" gorm:"type:uuid;not null"`
	SourceOrderItemID uuid.UUID       `json:"sourceOrderItemId" gorm:"type:uuid;not null"`
	ItemID            uuid.UUID       `json:"itemId" gorm:"type:uuid;not null"`
	WarehouseID       uuid.UUID       `json:"warehouseId" gorm:"type:uuid;not null"`
	LocationID        uuid.UUID       `json:"locationId" gorm:"type:uuid;not null"`
	BatchID           uuid.UUID       `json:"batchId" gorm:"type:uuid;not null"`
	UnitID            uuid.UUID       `json:"unitId" gorm:"type:uuid;not null"`
	Qty               decimal.Decimal `json:"qty" gorm:"type:numeric(18,4);not null"`
	ConversionRate    decimal.Decimal `json:"conversionRate" gorm:"type:numeric(18,6);not null;default:1"`
	BaseQty           decimal.Decimal `json:"baseQty" gorm:"type:numeric(18,4);not null"`
	SalePriceExclTax  decimal.Decimal `json:"salePriceExclTax" gorm:"type:numeric(18,6);not null;default:0"`
	TaxRate           decimal.Decimal `json:"taxRate" gorm:"type:numeric(5,2);not null;default:13"`
	AmountExclTax     decimal.Decimal `json:"amountExclTax" gorm:"type:numeric(18,2);not null;default:0"`
	TaxAmount         decimal.Decimal `json:"taxAmount" gorm:"type:numeric(18,2);not null;default:0"`
	AmountInclTax     decimal.Decimal `json:"amountInclTax" gorm:"type:numeric(18,2);not null;default:0"`
	CostUnitPrice     decimal.Decimal `json:"costUnitPrice" gorm:"type:numeric(18,6);not null;default:0"`
	CostTotal         decimal.Decimal `json:"costTotal" gorm:"type:numeric(18,2);not null;default:0"`
	Remark            string          `json:"remark" gorm:"type:varchar(255);not null;default:''"`
	CreatedAt         time.Time       `json:"createdAt" gorm:"type:timestamptz;not null"`
}

func (DeliveryItem) TableName() string  { return "sal_delivery_item" }
func (DeliveryItem) TenantScoped() bool { return true }

type Shipment struct {
	pgdb.TenantModel
	ShipmentNo   string     `json:"shipmentNo" gorm:"type:varchar(64);not null"`
	DeliveryID   uuid.UUID  `json:"deliveryId" gorm:"type:uuid;not null"`
	DeliveryNo   string     `json:"deliveryNo" gorm:"type:varchar(64);not null;default:''"`
	CustomerID   uuid.UUID  `json:"customerId" gorm:"type:uuid;not null"`
	CarrierName  string     `json:"carrierName" gorm:"type:varchar(100);not null;default:''"`
	TrackingNo   string     `json:"trackingNo" gorm:"type:varchar(100);not null;default:''"`
	PackageCount int        `json:"packageCount" gorm:"not null;default:1"`
	ShippedAt    time.Time  `json:"shippedAt" gorm:"type:timestamptz;not null"`
	SignedAt     *time.Time `json:"signedAt" gorm:"type:timestamptz"`
	SignedBy     string     `json:"signedBy" gorm:"type:varchar(64);not null;default:''"`
	Status       string     `json:"status" gorm:"type:varchar(16);not null;default:'shipped'"`
	Remark       string     `json:"remark" gorm:"type:varchar(500);not null;default:''"`
}

func (Shipment) TableName() string { return "sal_shipment" }
