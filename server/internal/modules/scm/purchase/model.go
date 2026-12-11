package purchase

import (
	"time"

	"github.com/erp-base/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Order struct {
	pgdb.TenantModel
	OrderNo       string          `json:"orderNo" gorm:"type:varchar(64);not null"`
	SupplierID    uuid.UUID       `json:"supplierId" gorm:"type:uuid;not null"`
	WarehouseID   *uuid.UUID      `json:"warehouseId" gorm:"type:uuid"`
	BuyerID       *uuid.UUID      `json:"buyerId" gorm:"type:uuid"`
	DeptID        *uuid.UUID      `json:"deptId" gorm:"type:uuid"`
	OrderDate     time.Time       `json:"orderDate" gorm:"type:date;not null"`
	ExpectedDate  *time.Time      `json:"expectedDate" gorm:"type:date"`
	CurrencyCode  string          `json:"currencyCode" gorm:"type:varchar(8);not null;default:'CNY'"`
	ExchangeRate  decimal.Decimal `json:"exchangeRate" gorm:"type:numeric(12,6);not null;default:1"`
	AmountExclTax decimal.Decimal `json:"amountExclTax" gorm:"type:numeric(18,2);not null;default:0"`
	TaxAmount     decimal.Decimal `json:"taxAmount" gorm:"type:numeric(18,2);not null;default:0"`
	AmountInclTax decimal.Decimal `json:"amountInclTax" gorm:"type:numeric(18,2);not null;default:0"`
	Status        string          `json:"status" gorm:"type:varchar(24);not null;default:'draft'"`
	WfInstanceID  *uuid.UUID      `json:"wfInstanceId" gorm:"type:uuid"`
	SubmittedAt   *time.Time      `json:"submittedAt" gorm:"type:timestamptz"`
	ApprovedAt    *time.Time      `json:"approvedAt" gorm:"type:timestamptz"`
	ApprovedBy    string          `json:"approvedBy" gorm:"type:varchar(64);not null;default:''"`
	Remark        string          `json:"remark" gorm:"type:varchar(500);not null;default:''"`
	Version       int             `json:"version" gorm:"not null;default:1"`
	Items         []OrderItem     `json:"items" gorm:"-"`
}

func (Order) TableName() string { return "pur_order" }

type OrderItem struct {
	ID              uuid.UUID       `json:"id" gorm:"type:uuid;primaryKey"`
	TenantID        uuid.UUID       `json:"tenantId" gorm:"type:uuid;not null"`
	OrderID         uuid.UUID       `json:"orderId" gorm:"type:uuid;not null"`
	SourceReqItemID *uuid.UUID      `json:"sourceReqItemId" gorm:"type:uuid"`
	ItemID          uuid.UUID       `json:"itemId" gorm:"type:uuid;not null"`
	WarehouseID     *uuid.UUID      `json:"warehouseId" gorm:"type:uuid"`
	UnitID          uuid.UUID       `json:"unitId" gorm:"type:uuid;not null"`
	Qty             decimal.Decimal `json:"qty" gorm:"type:numeric(18,4);not null"`
	ConversionRate  decimal.Decimal `json:"conversionRate" gorm:"type:numeric(18,6);not null;default:1"`
	BaseQty         decimal.Decimal `json:"baseQty" gorm:"type:numeric(18,4);not null"`
	ReceivedQty     decimal.Decimal `json:"receivedQty" gorm:"type:numeric(18,4);not null;default:0"`
	ReturnedQty     decimal.Decimal `json:"returnedQty" gorm:"type:numeric(18,4);not null;default:0"`
	PriceExclTax    decimal.Decimal `json:"priceExclTax" gorm:"type:numeric(18,6);not null;default:0"`
	TaxRate         decimal.Decimal `json:"taxRate" gorm:"type:numeric(5,2);not null;default:13"`
	PriceInclTax    decimal.Decimal `json:"priceInclTax" gorm:"type:numeric(18,6);not null;default:0"`
	AmountExclTax   decimal.Decimal `json:"amountExclTax" gorm:"type:numeric(18,2);not null;default:0"`
	TaxAmount       decimal.Decimal `json:"taxAmount" gorm:"type:numeric(18,2);not null;default:0"`
	AmountInclTax   decimal.Decimal `json:"amountInclTax" gorm:"type:numeric(18,2);not null;default:0"`
	Remark          string          `json:"remark" gorm:"type:varchar(255);not null;default:''"`
	CreatedAt       time.Time       `json:"createdAt" gorm:"type:timestamptz;not null"`
}

func (OrderItem) TableName() string  { return "pur_order_item" }
func (OrderItem) TenantScoped() bool { return true }

type Receipt struct {
	pgdb.TenantModel
	ReceiptNo     string          `json:"receiptNo" gorm:"type:varchar(64);not null"`
	SourceOrderID *uuid.UUID      `json:"sourceOrderId" gorm:"type:uuid"`
	SourceOrderNo string          `json:"sourceOrderNo" gorm:"type:varchar(64);not null;default:''"`
	SupplierID    uuid.UUID       `json:"supplierId" gorm:"type:uuid;not null"`
	WarehouseID   uuid.UUID       `json:"warehouseId" gorm:"type:uuid;not null"`
	ReceiptDate   time.Time       `json:"receiptDate" gorm:"type:date;not null"`
	CurrencyCode  string          `json:"currencyCode" gorm:"type:varchar(8);not null;default:'CNY'"`
	ExchangeRate  decimal.Decimal `json:"exchangeRate" gorm:"type:numeric(12,6);not null;default:1"`
	AmountExclTax decimal.Decimal `json:"amountExclTax" gorm:"type:numeric(18,2);not null;default:0"`
	TaxAmount     decimal.Decimal `json:"taxAmount" gorm:"type:numeric(18,2);not null;default:0"`
	AmountInclTax decimal.Decimal `json:"amountInclTax" gorm:"type:numeric(18,2);not null;default:0"`
	Status        string          `json:"status" gorm:"type:varchar(24);not null;default:'draft'"`
	PostedAt      *time.Time      `json:"postedAt" gorm:"type:timestamptz"`
	PostedBy      string          `json:"postedBy" gorm:"type:varchar(64);not null;default:''"`
	Remark        string          `json:"remark" gorm:"type:varchar(500);not null;default:''"`
	Version       int             `json:"version" gorm:"not null;default:1"`
	Items         []ReceiptItem   `json:"items" gorm:"-"`
}

func (Receipt) TableName() string { return "pur_receipt" }

type ReceiptItem struct {
	ID                uuid.UUID       `json:"id" gorm:"type:uuid;primaryKey"`
	TenantID          uuid.UUID       `json:"tenantId" gorm:"type:uuid;not null"`
	ReceiptID         uuid.UUID       `json:"receiptId" gorm:"type:uuid;not null"`
	SourceOrderItemID *uuid.UUID      `json:"sourceOrderItemId" gorm:"type:uuid"`
	ItemID            uuid.UUID       `json:"itemId" gorm:"type:uuid;not null"`
	WarehouseID       uuid.UUID       `json:"warehouseId" gorm:"type:uuid;not null"`
	LocationID        uuid.UUID       `json:"locationId" gorm:"type:uuid;not null"`
	BatchNo           string          `json:"batchNo" gorm:"type:varchar(64);not null;default:''"`
	ProdDate          *time.Time      `json:"prodDate" gorm:"type:date"`
	ExpiryDate        *time.Time      `json:"expiryDate" gorm:"type:date"`
	UnitID            uuid.UUID       `json:"unitId" gorm:"type:uuid;not null"`
	Qty               decimal.Decimal `json:"qty" gorm:"type:numeric(18,4);not null"`
	ConversionRate    decimal.Decimal `json:"conversionRate" gorm:"type:numeric(18,6);not null;default:1"`
	BaseQty           decimal.Decimal `json:"baseQty" gorm:"type:numeric(18,4);not null"`
	UnitCostExclTax   decimal.Decimal `json:"unitCostExclTax" gorm:"type:numeric(18,6);not null;default:0"`
	TaxRate           decimal.Decimal `json:"taxRate" gorm:"type:numeric(5,2);not null;default:13"`
	PriceInclTax      decimal.Decimal `json:"priceInclTax" gorm:"type:numeric(18,6);not null;default:0"`
	AmountExclTax     decimal.Decimal `json:"amountExclTax" gorm:"type:numeric(18,2);not null;default:0"`
	TaxAmount         decimal.Decimal `json:"taxAmount" gorm:"type:numeric(18,2);not null;default:0"`
	AmountInclTax     decimal.Decimal `json:"amountInclTax" gorm:"type:numeric(18,2);not null;default:0"`
	Remark            string          `json:"remark" gorm:"type:varchar(255);not null;default:''"`
	CreatedAt         time.Time       `json:"createdAt" gorm:"type:timestamptz;not null"`
}

func (ReceiptItem) TableName() string  { return "pur_receipt_item" }
func (ReceiptItem) TenantScoped() bool { return true }
