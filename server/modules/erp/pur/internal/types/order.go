package types

import (
	"time"

	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type OrderQuery struct {
	BillNo           string
	SupplierID       *uuid.UUID
	RequesterID      *uuid.UUID
	RequesterDeptID  *uuid.UUID
	RequesterKeyword string
	BuyerID          *uuid.UUID
	DocStatus        string
	ExecStatus       string
	Closed           *bool
	// Status 按统一状态过滤（见 erpkit/docstate.Status）
	Status   string
	Page     int
	PageSize int
}

type OrderItemReq struct {
	ItemID       uuid.UUID       `json:"itemId" binding:"required"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty"`
	Price        decimal.Decimal `json:"price"`
	TaxRate      decimal.Decimal `json:"taxRate"`
	PriceWithTax decimal.Decimal `json:"priceWithTax"`
	DiscountRate decimal.Decimal `json:"discountRate"`
	PriceSource  string          `json:"priceSource"`
	ExpectedDate *time.Time      `json:"expectedDate"`
	WarehouseID  *uuid.UUID      `json:"warehouseId"`
	SrcType      string          `json:"srcType"`
	SrcID        *uuid.UUID      `json:"srcId"`
	SrcLineID    *uuid.UUID      `json:"srcLineId"`
	Remark       string          `json:"remark"`
}

type SaveOrderReq struct {
	BillDate        time.Time       `json:"billDate"`
	SupplierID      uuid.UUID       `json:"supplierId" binding:"required"`
	BuyerID         *uuid.UUID      `json:"buyerId"`
	DeptID          *uuid.UUID      `json:"deptId"`
	RequesterID     *uuid.UUID      `json:"requesterId"`
	RequesterDeptID *uuid.UUID      `json:"requesterDeptId"`
	WarehouseID     *uuid.UUID      `json:"warehouseId"`
	CurrencyCode    string          `json:"currencyCode"`
	ExchangeRate    decimal.Decimal `json:"exchangeRate"`
	TaxIncluded     *bool           `json:"taxIncluded"`
	ExpectedDate    *time.Time      `json:"expectedDate"`
	SourcePrID      *uuid.UUID      `json:"sourcePrId"`
	SourceChannel   string          `json:"sourceChannel"`
	ExtraFee        decimal.Decimal `json:"extraFee"`
	Remark          string          `json:"remark"`
	Items           []OrderItemReq  `json:"items" binding:"required,min=1"`
}

type CloseOrderReq struct {
	Reason string `json:"reason"`
}

type PushPRToOrderLineReq struct {
	PrLineID     uuid.UUID       `json:"prLineId" binding:"required"`
	Qty          decimal.Decimal `json:"qty"`
	Price        decimal.Decimal `json:"price"`
	TaxRate      decimal.Decimal `json:"taxRate"`
	PriceWithTax decimal.Decimal `json:"priceWithTax"`
}

type PushPRToOrderReq struct {
	SupplierID      uuid.UUID              `json:"supplierId" binding:"required"`
	WarehouseID     *uuid.UUID             `json:"warehouseId"`
	BuyerID         *uuid.UUID             `json:"buyerId"`
	DeptID          *uuid.UUID             `json:"deptId"`
	RequesterID     *uuid.UUID             `json:"requesterId"`
	RequesterDeptID *uuid.UUID             `json:"requesterDeptId"`
	CurrencyCode    string                 `json:"currencyCode"`
	ExchangeRate    decimal.Decimal        `json:"exchangeRate"`
	TaxIncluded     *bool                  `json:"taxIncluded"`
	ExpectedDate    *time.Time             `json:"expectedDate"`
	Remark          string                 `json:"remark"`
	Lines           []PushPRToOrderLineReq `json:"lines"`
}

// ==================== 出参 ====================

// OrderListItemView 采购订单列表轻量行模型：仅返回列表表格展示与行操作必需字段，详情字段由 GetOrder 按需加载。
type OrderListItemView struct {
	ID                    uuid.UUID        `json:"id"`
	BillNo                string           `json:"billNo"`
	BillDate              time.Time        `json:"billDate"`
	SupplierID            uuid.UUID        `json:"supplierId"`
	SupplierCode          string           `json:"supplierCode,omitempty"`
	SupplierName          string           `json:"supplierName,omitempty"`
	BuyerID               *uuid.UUID       `json:"buyerId,omitempty"`
	BuyerName             string           `json:"buyerName,omitempty"`
	DeptID                *uuid.UUID       `json:"deptId,omitempty"`
	RequesterID           *uuid.UUID       `json:"requesterId,omitempty"`
	RequesterName         string           `json:"requesterName,omitempty"`
	RequesterDeptID       *uuid.UUID       `json:"requesterDeptId,omitempty"`
	RequesterDeptName     string           `json:"requesterDeptName,omitempty"`
	WarehouseID           *uuid.UUID       `json:"warehouseId,omitempty"`
	WarehouseName         string           `json:"warehouseName,omitempty"`
	WarehouseNames        []string         `json:"warehouseNames,omitempty"`
	CurrencyCode          string           `json:"currencyCode"`
	SourcePrID            *uuid.UUID       `json:"sourcePrId,omitempty"`
	SourcePrBillNo        string           `json:"sourcePrBillNo,omitempty"`
	DocStatus             string           `json:"docStatus"`
	ExecStatus            string           `json:"execStatus"`
	Closed                bool             `json:"closed"`
	Status                string           `json:"status"`
	StatusLabel           string           `json:"statusLabel"`
	StatusTag             string           `json:"statusTag"`
	TotalQty              decimal.Decimal  `json:"totalQty"`
	TotalAmountWithTax    *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	EstAmountWithTax      *decimal.Decimal `json:"estAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ActualNetSpendWithTax *decimal.Decimal `json:"actualNetSpendWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Changed               bool             `json:"changed"`
	LastChangeBillNo      string           `json:"lastChangeBillNo,omitempty"`
	LastChangeType        string           `json:"lastChangeType,omitempty"`
	RemainQty             decimal.Decimal  `json:"remainQty"`
	RemainStockQty        decimal.Decimal  `json:"remainStockQty"`
	CreatedAt             time.Time        `json:"createdAt"`
}

type OrderItemView struct {
	ID                uuid.UUID        `json:"id"`
	OrderID           uuid.UUID        `json:"orderId"`
	LineNo            int              `json:"lineNo"`
	ItemID            uuid.UUID        `json:"itemId"`
	ItemCode          string           `json:"itemCode,omitempty"`
	ItemName          string           `json:"itemName,omitempty"`
	Spec              string           `json:"spec,omitempty"`
	UnitID            uuid.UUID        `json:"unitId"`
	UnitName          string           `json:"unitName,omitempty"`
	Qty               decimal.Decimal  `json:"qty"`
	BaseQty           decimal.Decimal  `json:"baseQty"`
	LinkedQty         decimal.Decimal  `json:"linkedQty"`
	ExecutedQty       decimal.Decimal  `json:"executedQty"`
	ReturnedQty       decimal.Decimal  `json:"returnedQty"`
	Price             *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate           decimal.Decimal  `json:"taxRate"`
	PriceWithTax      *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	DiscountRate      decimal.Decimal  `json:"discountRate"`
	Amount            *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxAmount         *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax     *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmount        *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmountWithTax *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	PriceSource       string           `json:"priceSource"`
	ExpectedDate      *time.Time       `json:"expectedDate,omitempty"`
	WarehouseID       *uuid.UUID       `json:"warehouseId,omitempty"`
	WarehouseName     string           `json:"warehouseName,omitempty"`
	SrcType           string           `json:"srcType,omitempty"`
	SrcID             *uuid.UUID       `json:"srcId,omitempty"`
	SrcLineID         *uuid.UUID       `json:"srcLineId,omitempty"`
	Closed            bool             `json:"closed"`
	// ChangeStatus 变更状态：none 原始 / add 新增 / modify 变更 / cancel 取消（取最新已审核变更单）。
	ChangeStatus string     `json:"changeStatus"`
	ChangeBillNo string     `json:"changeBillNo,omitempty"`
	ChangeSeq    int        `json:"changeSeq,omitempty"`
	ChangeAt     *time.Time `json:"changeAt,omitempty"`
	ChangeCount  int        `json:"changeCount"`
	Remark       string     `json:"remark"`
}

type OrderView struct {
	ID                uuid.UUID       `json:"id"`
	BillNo            string          `json:"billNo"`
	BillDate          time.Time       `json:"billDate"`
	SupplierID        uuid.UUID       `json:"supplierId"`
	SupplierCode      string          `json:"supplierCode,omitempty"`
	SupplierName      string          `json:"supplierName,omitempty"`
	BuyerID           *uuid.UUID      `json:"buyerId,omitempty"`
	BuyerName         string          `json:"buyerName,omitempty"`
	DeptID            *uuid.UUID      `json:"deptId,omitempty"`
	RequesterID       *uuid.UUID      `json:"requesterId,omitempty"`
	RequesterName     string          `json:"requesterName,omitempty"`
	RequesterDeptID   *uuid.UUID      `json:"requesterDeptId,omitempty"`
	RequesterDeptName string          `json:"requesterDeptName,omitempty"`
	WarehouseID       *uuid.UUID      `json:"warehouseId,omitempty"`
	WarehouseName     string          `json:"warehouseName,omitempty"`
	WarehouseNames    []string        `json:"warehouseNames,omitempty"`
	CurrencyCode      string          `json:"currencyCode"`
	ExchangeRate      decimal.Decimal `json:"exchangeRate"`
	TaxIncluded       bool            `json:"taxIncluded"`
	ExpectedDate      *time.Time      `json:"expectedDate,omitempty"`
	SourcePrID        *uuid.UUID      `json:"sourcePrId,omitempty"`
	SourcePrBillNo    string          `json:"sourcePrBillNo,omitempty"`
	SourceChannel     string          `json:"sourceChannel"`
	DocStatus         string          `json:"docStatus"`
	ExecStatus        string          `json:"execStatus"`
	Closed            bool            `json:"closed"`
	// Status 统一状态（只读投影）：draft/pending/rejected/approved/in_progress/done/closed/voided
	Status                     string           `json:"status"`
	StatusLabel                string           `json:"statusLabel"`
	StatusTag                  string           `json:"statusTag"`
	CloseReason                string           `json:"closeReason,omitempty"`
	TotalQty                   decimal.Decimal  `json:"totalQty"`
	TotalAmount                *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalTaxAmount             *decimal.Decimal `json:"totalTaxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalAmountWithTax         *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmount                 *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmountWithTax          *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ExtraFee                   *decimal.Decimal `json:"extraFee,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	EstAmountWithTax           *decimal.Decimal `json:"estAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ActualReceiptAmount        *decimal.Decimal `json:"actualReceiptAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ActualReceiptAmountWithTax *decimal.Decimal `json:"actualReceiptAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ActualReturnAmount         *decimal.Decimal `json:"actualReturnAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ActualReturnAmountWithTax  *decimal.Decimal `json:"actualReturnAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ActualNetSpendWithTax      *decimal.Decimal `json:"actualNetSpendWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Remark                     string           `json:"remark"`
	Version                    int              `json:"version"`
	// Changed 该订单是否被已审核的变更单反写过（列表标记）。
	Changed          bool            `json:"changed"`
	LastChangeBillNo string          `json:"lastChangeBillNo,omitempty"`
	LastChangeType   string          `json:"lastChangeType,omitempty"`
	RemainQty        decimal.Decimal `json:"remainQty"`
	RemainStockQty   decimal.Decimal `json:"remainStockQty"`
	ApprovedAt       *time.Time      `json:"approvedAt,omitempty"`
	CreatedAt        time.Time       `json:"createdAt"`
	UpdatedAt        time.Time       `json:"updatedAt"`
}

type OrderDetailResp struct {
	OrderView
	auditmeta.Names
	Items []OrderItemView `json:"items"`
}
