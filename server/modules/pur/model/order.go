package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// PurOrder 采购订单主表（pur_order）。
type PurOrder struct {
	pgdb.BaseModel
	BillNo                    string          `gorm:"column:bill_no;size:40;not null" json:"billNo"`
	BillDate                  time.Time       `gorm:"column:bill_date;type:date;not null" json:"billDate"`
	SupplierID                uuid.UUID       `gorm:"column:supplier_id;type:uuid;not null" json:"supplierId"`
	BuyerID                   *uuid.UUID      `gorm:"column:buyer_id;type:uuid" json:"buyerId,omitempty"`
	DeptID                    *uuid.UUID      `gorm:"column:dept_id;type:uuid" json:"deptId,omitempty"`
	RequesterID               *uuid.UUID      `gorm:"column:requester_id;type:uuid" json:"requesterId,omitempty"`
	RequesterDeptID           *uuid.UUID      `gorm:"column:requester_dept_id;type:uuid" json:"requesterDeptId,omitempty"`
	WarehouseID               *uuid.UUID      `gorm:"column:warehouse_id;type:uuid" json:"warehouseId,omitempty"`
	CurrencyCode              string          `gorm:"column:currency_code;size:10;not null;default:'CNY'" json:"currencyCode"`
	ExchangeRate              decimal.Decimal `gorm:"column:exchange_rate;type:numeric(18,8);not null;default:1" json:"exchangeRate"`
	TaxIncluded               bool            `gorm:"column:tax_included;not null;default:true" json:"taxIncluded"`
	PaymentTermID             *uuid.UUID      `gorm:"column:payment_term_id;type:uuid" json:"paymentTermId,omitempty"`
	ExpectedDate              *time.Time      `gorm:"column:expected_date;type:date" json:"expectedDate,omitempty"`
	SourceCompareID           *uuid.UUID      `gorm:"column:source_compare_id;type:uuid" json:"sourceCompareId,omitempty"`
	SourcePrID                *uuid.UUID      `gorm:"column:source_pr_id;type:uuid" json:"sourcePrId,omitempty"`
	HasCompare                bool            `gorm:"column:has_compare;not null;default:false" json:"hasCompare"`
	SourceChannel             string          `gorm:"column:source_channel;size:16;not null;default:'manual'" json:"sourceChannel"`
	DocStatus                 string          `gorm:"column:doc_status;size:16;not null;default:'draft'" json:"docStatus"`
	ExecStatus                string          `gorm:"column:exec_status;size:16;not null;default:'none'" json:"execStatus"`
	Closed                    bool            `gorm:"column:closed;not null;default:false" json:"closed"`
	ClosedBy                  *uuid.UUID      `gorm:"column:closed_by;type:uuid" json:"closedBy,omitempty"`
	ClosedAt                  *time.Time      `gorm:"column:closed_at" json:"closedAt,omitempty"`
	CloseReason               string          `gorm:"column:close_reason;size:500;not null;default:''" json:"closeReason"`
	TotalQty                  decimal.Decimal `gorm:"column:total_qty;type:numeric(20,6);not null;default:0" json:"totalQty"`
	TotalAmount               decimal.Decimal `gorm:"column:total_amount;type:numeric(20,2);not null;default:0" json:"totalAmount" mask:"erp:field:pur_price" sens:"S2"`
	TotalTaxAmount            decimal.Decimal `gorm:"column:total_tax_amount;type:numeric(20,2);not null;default:0" json:"totalTaxAmount" mask:"erp:field:pur_price" sens:"S2"`
	TotalAmountWithTax        decimal.Decimal `gorm:"column:total_amount_with_tax;type:numeric(20,2);not null;default:0" json:"totalAmountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmount                decimal.Decimal `gorm:"column:base_amount;type:numeric(20,2);not null;default:0" json:"baseAmount" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmountWithTax         decimal.Decimal `gorm:"column:base_amount_with_tax;type:numeric(20,2);not null;default:0" json:"baseAmountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	ExtraFee                  decimal.Decimal `gorm:"column:extra_fee;type:numeric(20,2);not null;default:0" json:"extraFee" mask:"erp:field:pur_price" sens:"S2"`
	EstAmountWithTax          decimal.Decimal `gorm:"column:est_amount_with_tax;type:numeric(20,2);not null;default:0" json:"estAmountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	EstSaving                 decimal.Decimal `gorm:"column:est_saving;type:numeric(20,2);not null;default:0" json:"estSaving" mask:"erp:field:pur_price" sens:"S2"`
	ActualReceiptAmount       decimal.Decimal `gorm:"column:actual_receipt_amount;type:numeric(20,2);not null;default:0" json:"actualReceiptAmount" mask:"erp:field:pur_price" sens:"S2"`
	ActualReceiptAmountWithTx decimal.Decimal `gorm:"column:actual_receipt_amount_with_tax;type:numeric(20,2);not null;default:0" json:"actualReceiptAmountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	ActualReturnAmount        decimal.Decimal `gorm:"column:actual_return_amount;type:numeric(20,2);not null;default:0" json:"actualReturnAmount" mask:"erp:field:pur_price" sens:"S2"`
	ActualReturnAmountWithTx  decimal.Decimal `gorm:"column:actual_return_amount_with_tax;type:numeric(20,2);not null;default:0" json:"actualReturnAmountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	Remark                    string          `gorm:"column:remark;size:500;not null;default:''" json:"remark"`
	Version                   int             `gorm:"column:version;not null;default:1" json:"version"`
	ApprovedBy                *uuid.UUID      `gorm:"column:approved_by;type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt                *time.Time      `gorm:"column:approved_at" json:"approvedAt,omitempty"`
	WfInstanceID              *uuid.UUID      `gorm:"column:wf_instance_id;type:uuid" json:"wfInstanceId,omitempty"`
}

func (PurOrder) TableName() string { return "pur_order" }

// PurOrderItem 采购订单明细表（pur_order_item，无软删除）。
type PurOrderItem struct {
	ID                uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	OrderID           uuid.UUID       `gorm:"column:order_id;type:uuid;not null" json:"orderId"`
	LineNo            int             `gorm:"column:line_no;not null" json:"lineNo"`
	ItemID            uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	UnitID            uuid.UUID       `gorm:"column:unit_id;type:uuid;not null" json:"unitId"`
	Qty               decimal.Decimal `gorm:"column:qty;type:numeric(20,6);not null;default:0" json:"qty"`
	BaseQty           decimal.Decimal `gorm:"column:base_qty;type:numeric(20,6);not null;default:0" json:"baseQty"`
	LinkedQty         decimal.Decimal `gorm:"column:linked_qty;type:numeric(20,6);not null;default:0" json:"linkedQty"`
	ExecutedQty       decimal.Decimal `gorm:"column:executed_qty;type:numeric(20,6);not null;default:0" json:"executedQty"`
	ReturnedQty       decimal.Decimal `gorm:"column:returned_qty;type:numeric(20,6);not null;default:0" json:"returnedQty"`
	Price             decimal.Decimal `gorm:"column:price;type:numeric(20,6);not null;default:0" json:"price" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate           decimal.Decimal `gorm:"column:tax_rate;type:numeric(10,4);not null;default:0" json:"taxRate"`
	PriceWithTax      decimal.Decimal `gorm:"column:price_with_tax;type:numeric(20,6);not null;default:0" json:"priceWithTax" mask:"erp:field:pur_price" sens:"S2"`
	DiscountRate      decimal.Decimal `gorm:"column:discount_rate;type:numeric(10,4);not null;default:0" json:"discountRate"`
	Amount            decimal.Decimal `gorm:"column:amount;type:numeric(20,2);not null;default:0" json:"amount" mask:"erp:field:pur_price" sens:"S2"`
	TaxAmount         decimal.Decimal `gorm:"column:tax_amount;type:numeric(20,2);not null;default:0" json:"taxAmount" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax     decimal.Decimal `gorm:"column:amount_with_tax;type:numeric(20,2);not null;default:0" json:"amountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmount        decimal.Decimal `gorm:"column:base_amount;type:numeric(20,2);not null;default:0" json:"baseAmount" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmountWithTax decimal.Decimal `gorm:"column:base_amount_with_tax;type:numeric(20,2);not null;default:0" json:"baseAmountWithTax" mask:"erp:field:pur_price" sens:"S2"`
	PriceSource       string          `gorm:"column:price_source;size:20;not null;default:'manual'" json:"priceSource"`
	ExpectedDate      *time.Time      `gorm:"column:expected_date;type:date" json:"expectedDate,omitempty"`
	WarehouseID       *uuid.UUID      `gorm:"column:warehouse_id;type:uuid" json:"warehouseId,omitempty"`
	SrcType           string          `gorm:"column:src_type;size:40;not null;default:''" json:"srcType"`
	SrcID             *uuid.UUID      `gorm:"column:src_id;type:uuid" json:"srcId,omitempty"`
	SrcLineID         *uuid.UUID      `gorm:"column:src_line_id;type:uuid" json:"srcLineId,omitempty"`
	Closed            bool            `gorm:"column:closed;not null;default:false" json:"closed"`
	Remark            string          `gorm:"column:remark;size:500;not null;default:''" json:"remark"`
}

func (PurOrderItem) TableName() string { return "pur_order_item" }
