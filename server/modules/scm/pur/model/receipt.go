package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// 采购入库模式常量。
const (
	PurchaseModeFormal   = "formal"   // 正式采购
	PurchaseModeSporadic = "sporadic" // 零散采购（电商/实体店等非正式采购）
)

// IsValidPurchaseMode 校验采购入库模式是否合法。
func IsValidPurchaseMode(mode string) bool {
	return mode == PurchaseModeFormal || mode == PurchaseModeSporadic
}

// PurReceipt 采购入库单主表（pur_receipt）。
type PurReceipt struct {
	pgdb.BaseModel
	BillNo             string          `gorm:"column:bill_no;size:40;not null" json:"billNo"`
	BillDate           time.Time       `gorm:"column:bill_date;type:date;not null" json:"billDate"`
	SupplierID         *uuid.UUID      `gorm:"column:supplier_id;type:uuid" json:"supplierId,omitempty"`
	WarehouseID        uuid.UUID       `gorm:"column:warehouse_id;type:uuid;not null" json:"warehouseId"`
	OrderID            *uuid.UUID      `gorm:"column:order_id;type:uuid" json:"orderId,omitempty"`
	ReceiveID          *uuid.UUID      `gorm:"column:receive_id;type:uuid" json:"receiveId,omitempty"`
	PurchaseMode       string          `gorm:"column:purchase_mode;size:16;not null;default:'formal'" json:"purchaseMode"`
	PlatformType       string          `gorm:"column:platform_type;size:32;not null;default:''" json:"platformType"`
	ShopName           string          `gorm:"column:shop_name;size:128;not null;default:''" json:"shopName"`
	ExtOrderNo         string          `gorm:"column:ext_order_no;size:100;not null;default:''" json:"extOrderNo"`
	TrackingNo         string          `gorm:"column:tracking_no;size:100;not null;default:''" json:"trackingNo"`
	BuyerID            *uuid.UUID      `gorm:"column:buyer_id;type:uuid" json:"buyerId,omitempty"`
	PayerID            *uuid.UUID      `gorm:"column:payer_id;type:uuid" json:"payerId,omitempty"`
	PayMethod          string          `gorm:"column:pay_method;size:24;not null;default:''" json:"payMethod"`
	ReimburseNo        string          `gorm:"column:reimburse_no;size:64;not null;default:''" json:"reimburseNo"`
	CurrencyCode       string          `gorm:"column:currency_code;size:10;not null;default:'CNY'" json:"currencyCode"`
	ExchangeRate       decimal.Decimal `gorm:"column:exchange_rate;type:numeric(18,8);not null;default:1" json:"exchangeRate"`
	TaxIncluded        bool            `gorm:"column:tax_included;not null;default:true" json:"taxIncluded"`
	SourceChannel      string          `gorm:"column:source_channel;size:16;not null;default:'manual'" json:"sourceChannel"`
	DocStatus          string          `gorm:"column:doc_status;size:16;not null;default:'draft'" json:"docStatus"`
	ExecStatus         string          `gorm:"column:exec_status;size:16;not null;default:'none'" json:"execStatus"`
	PostSeq            int             `gorm:"column:post_seq;not null;default:0" json:"postSeq"`
	TotalQty           decimal.Decimal `gorm:"column:total_qty;type:numeric(20,6);not null;default:0" json:"totalQty"`
	TotalAmount        decimal.Decimal `gorm:"column:total_amount;type:numeric(20,2);not null;default:0" json:"totalAmount" mask:"erp:field:pur_price" sens:"S2"`
	TotalTaxAmount     decimal.Decimal `gorm:"column:total_tax_amount;type:numeric(20,2);not null;default:0" json:"totalTaxAmount" mask:"erp:field:pur_price" sens:"S2"`
	TotalAmountWithTax decimal.Decimal `gorm:"column:total_amount_with_tax;type:numeric(20,2);not null;default:0" json:"totalAmountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmount         decimal.Decimal `gorm:"column:base_amount;type:numeric(20,2);not null;default:0" json:"baseAmount" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmountWithTax  decimal.Decimal `gorm:"column:base_amount_with_tax;type:numeric(20,2);not null;default:0" json:"baseAmountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	OnTimeDelivery     *bool           `gorm:"column:on_time_delivery" json:"onTimeDelivery,omitempty"`
	Remark             string          `gorm:"column:remark;size:500;not null;default:''" json:"remark"`
	Version            int             `gorm:"column:version;not null;default:1" json:"version"`
	ApprovedBy         *uuid.UUID      `gorm:"column:approved_by;type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt         *time.Time      `gorm:"column:approved_at" json:"approvedAt,omitempty"`
	WfInstanceID       *uuid.UUID      `gorm:"column:wf_instance_id;type:uuid" json:"wfInstanceId,omitempty"`
}

func (PurReceipt) TableName() string { return "pur_receipt" }

// PurReceiptItem 采购入库单明细表（pur_receipt_item，无软删除）。
type PurReceiptItem struct {
	ID                uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	ReceiptID         uuid.UUID       `gorm:"column:receipt_id;type:uuid;not null" json:"receiptId"`
	LineNo            int             `gorm:"column:line_no;not null" json:"lineNo"`
	PoID              *uuid.UUID      `gorm:"column:po_id;type:uuid" json:"poId,omitempty"`
	PoItemID          *uuid.UUID      `gorm:"column:po_item_id;type:uuid" json:"poItemId,omitempty"`
	ReceiveID         *uuid.UUID      `gorm:"column:receive_id;type:uuid" json:"receiveId,omitempty"`
	ReceiveItemID     *uuid.UUID      `gorm:"column:receive_item_id;type:uuid" json:"receiveItemId,omitempty"`
	ItemID            uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	UnitID            uuid.UUID       `gorm:"column:unit_id;type:uuid;not null" json:"unitId"`
	Qty               decimal.Decimal `gorm:"column:qty;type:numeric(20,6);not null;default:0" json:"qty"`
	BaseQty           decimal.Decimal `gorm:"column:base_qty;type:numeric(20,6);not null;default:0" json:"baseQty"`
	LinkedQty         decimal.Decimal `gorm:"column:linked_qty;type:numeric(20,6);not null;default:0" json:"linkedQty"`
	ReturnedQty       decimal.Decimal `gorm:"column:returned_qty;type:numeric(20,6);not null;default:0" json:"returnedQty"`
	WarehouseID       uuid.UUID       `gorm:"column:warehouse_id;type:uuid;not null" json:"warehouseId"`
	LocationID        uuid.UUID       `gorm:"column:location_id;type:uuid;not null" json:"locationId"`
	BatchNo           string          `gorm:"column:batch_no;size:64;not null;default:''" json:"batchNo"`
	ProdDate          *time.Time      `gorm:"column:prod_date;type:date" json:"prodDate,omitempty"`
	ExpiryDate        *time.Time      `gorm:"column:expiry_date;type:date" json:"expiryDate,omitempty"`
	SerialNos         []string        `gorm:"column:serial_nos;type:jsonb;serializer:json" json:"serialNos,omitempty"`
	SerialPoolID      *uuid.UUID      `gorm:"column:serial_pool_id;type:uuid" json:"serialPoolId,omitempty"`
	SerialCount       int             `gorm:"column:serial_count;not null;default:0" json:"serialCount"`
	Price             decimal.Decimal `gorm:"column:price;type:numeric(20,6);not null;default:0" json:"price" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate           decimal.Decimal `gorm:"column:tax_rate;type:numeric(10,4);not null;default:0" json:"taxRate"`
	PriceWithTax      decimal.Decimal `gorm:"column:price_with_tax;type:numeric(20,6);not null;default:0" json:"priceWithTax" mask:"erp:field:pur_price" sens:"S2"`
	Amount            decimal.Decimal `gorm:"column:amount;type:numeric(20,2);not null;default:0" json:"amount" mask:"erp:field:pur_price" sens:"S2"`
	TaxAmount         decimal.Decimal `gorm:"column:tax_amount;type:numeric(20,2);not null;default:0" json:"taxAmount" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax     decimal.Decimal `gorm:"column:amount_with_tax;type:numeric(20,2);not null;default:0" json:"amountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmount        decimal.Decimal `gorm:"column:base_amount;type:numeric(20,2);not null;default:0" json:"baseAmount" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmountWithTax decimal.Decimal `gorm:"column:base_amount_with_tax;type:numeric(20,2);not null;default:0" json:"baseAmountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	InvUnitCost       decimal.Decimal `gorm:"column:inv_unit_cost;type:numeric(20,6);not null;default:0" json:"invUnitCost" mask:"erp:field:inv_cost" sens:"S2"`
	InvAmount         decimal.Decimal `gorm:"column:inv_amount;type:numeric(20,2);not null;default:0" json:"invAmount" mask:"erp:field:inv_cost" sens:"S2"`
	OnTime            *bool           `gorm:"column:on_time" json:"onTime,omitempty"`
	ProductURL        string          `gorm:"column:product_url;size:500;not null;default:''" json:"productUrl"`
	Remark            string          `gorm:"column:remark;size:500;not null;default:''" json:"remark"`
}

func (PurReceiptItem) TableName() string { return "pur_receipt_item" }
