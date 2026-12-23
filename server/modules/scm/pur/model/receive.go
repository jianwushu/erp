package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// PurReceive 采购收料单主表（pur_receive）。
// 位于采购订单与采购入库单之间（默认可选），用于：
// 1. 区分入库物料（need_stock=true，审核后可下推入库单）与非入库物料（need_stock=false，审核即完结）；
// 2. 作为零散采购（purchase_mode=sporadic）的统一发起入口。
type PurReceive struct {
	pgdb.BaseModel
	BillNo             string          `gorm:"column:bill_no;size:40;not null" json:"billNo"`
	BillDate           time.Time       `gorm:"column:bill_date;type:date;not null" json:"billDate"`
	SupplierID         *uuid.UUID      `gorm:"column:supplier_id;type:uuid" json:"supplierId,omitempty"`
	OrderID            *uuid.UUID      `gorm:"column:order_id;type:uuid" json:"orderId,omitempty"`
	WarehouseID        *uuid.UUID      `gorm:"column:warehouse_id;type:uuid" json:"warehouseId,omitempty"`
	ReceiveDeptID      *uuid.UUID      `gorm:"column:receive_dept_id;type:uuid" json:"receiveDeptId,omitempty"`
	ReceiverID         *uuid.UUID      `gorm:"column:receiver_id;type:uuid" json:"receiverId,omitempty"`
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
	TotalQty           decimal.Decimal `gorm:"column:total_qty;type:numeric(20,6);not null;default:0" json:"totalQty"`
	StockQty           decimal.Decimal `gorm:"column:stock_qty;type:numeric(20,6);not null;default:0" json:"stockQty"`
	NonStockQty        decimal.Decimal `gorm:"column:non_stock_qty;type:numeric(20,6);not null;default:0" json:"nonStockQty"`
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

func (PurReceive) TableName() string { return "pur_receive" }

// PurReceiveItem 采购收料单明细表（pur_receive_item，无软删除）。
type PurReceiveItem struct {
	ID                uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	ReceiveID         uuid.UUID       `gorm:"column:receive_id;type:uuid;not null" json:"receiveId"`
	LineNo            int             `gorm:"column:line_no;not null" json:"lineNo"`
	PoID              *uuid.UUID      `gorm:"column:po_id;type:uuid" json:"poId,omitempty"`
	PoItemID          *uuid.UUID      `gorm:"column:po_item_id;type:uuid" json:"poItemId,omitempty"`
	ItemID            uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	UnitID            uuid.UUID       `gorm:"column:unit_id;type:uuid;not null" json:"unitId"`
	NeedStock         bool            `gorm:"column:need_stock;not null;default:true" json:"needStock"`
	Qty               decimal.Decimal `gorm:"column:qty;type:numeric(20,6);not null;default:0" json:"qty"`
	BaseQty           decimal.Decimal `gorm:"column:base_qty;type:numeric(20,6);not null;default:0" json:"baseQty"`
	LinkedQty         decimal.Decimal `gorm:"column:linked_qty;type:numeric(20,6);not null;default:0" json:"linkedQty"`
	StockedQty        decimal.Decimal `gorm:"column:stocked_qty;type:numeric(20,6);not null;default:0" json:"stockedQty"`
	WarehouseID       *uuid.UUID      `gorm:"column:warehouse_id;type:uuid" json:"warehouseId,omitempty"`
	ReceiveDeptID     *uuid.UUID      `gorm:"column:receive_dept_id;type:uuid" json:"receiveDeptId,omitempty"`
	ReceiverID        *uuid.UUID      `gorm:"column:receiver_id;type:uuid" json:"receiverId,omitempty"`
	Price             decimal.Decimal `gorm:"column:price;type:numeric(20,6);not null;default:0" json:"price" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate           decimal.Decimal `gorm:"column:tax_rate;type:numeric(10,4);not null;default:0" json:"taxRate"`
	PriceWithTax      decimal.Decimal `gorm:"column:price_with_tax;type:numeric(20,6);not null;default:0" json:"priceWithTax" mask:"erp:field:pur_price" sens:"S2"`
	Amount            decimal.Decimal `gorm:"column:amount;type:numeric(20,2);not null;default:0" json:"amount" mask:"erp:field:pur_price" sens:"S2"`
	TaxAmount         decimal.Decimal `gorm:"column:tax_amount;type:numeric(20,2);not null;default:0" json:"taxAmount" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax     decimal.Decimal `gorm:"column:amount_with_tax;type:numeric(20,2);not null;default:0" json:"amountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmount        decimal.Decimal `gorm:"column:base_amount;type:numeric(20,2);not null;default:0" json:"baseAmount" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmountWithTax decimal.Decimal `gorm:"column:base_amount_with_tax;type:numeric(20,2);not null;default:0" json:"baseAmountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	OnTime            *bool           `gorm:"column:on_time" json:"onTime,omitempty"`
	ProductURL        string          `gorm:"column:product_url;size:500;not null;default:''" json:"productUrl"`
	Remark            string          `gorm:"column:remark;size:500;not null;default:''" json:"remark"`
}

func (PurReceiveItem) TableName() string { return "pur_receive_item" }
