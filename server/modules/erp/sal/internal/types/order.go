package types

import (
	"time"

	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type OrderFilter struct {
	BillNo     string
	CustomerID *uuid.UUID
	OwnerID    *uuid.UUID
	DeptID     *uuid.UUID
	DocStatus  string
	ExecStatus string
	Closed     *bool
	// Status 按统一状态过滤（见 erpkit/docstate.Status）
	Status   string
	Page     int
	PageSize int
}

type OrderItemReq struct {
	ItemID       uuid.UUID       `json:"itemId"`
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
	BillDate      time.Time       `json:"billDate"`
	CustomerID    uuid.UUID       `json:"customerId"`
	OwnerID       *uuid.UUID      `json:"ownerId"`
	DeptID        *uuid.UUID      `json:"deptId"`
	WarehouseID   *uuid.UUID      `json:"warehouseId"`
	CurrencyCode  string          `json:"currencyCode"`
	ExchangeRate  decimal.Decimal `json:"exchangeRate"`
	TaxIncluded   bool            `json:"taxIncluded"`
	PaymentTermID *uuid.UUID      `json:"paymentTermId"`
	ExpectedDate  *time.Time      `json:"expectedDate"`
	SourceQuoteID *uuid.UUID      `json:"sourceQuoteId"`
	PlanTrackNo   string          `json:"planTrackNo"`
	SourceChannel string          `json:"sourceChannel"`
	Remark        string          `json:"remark"`
	Items         []OrderItemReq  `json:"items"`
}

// OrderStockQueryItem 批量库存查询入参项。
type OrderStockQueryItem struct {
	ItemID      uuid.UUID `json:"itemId"`
	WarehouseID uuid.UUID `json:"warehouseId"`
}

// BatchLookupOrderStockReq 销售订单批量可用量查询请求。
type BatchLookupOrderStockReq struct {
	Items []OrderStockQueryItem `json:"items"`
}

// ==================== 出参 ====================

type OrderItemDTO struct {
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
	ReservedQty       decimal.Decimal  `json:"reservedQty"`
	Price             *decimal.Decimal `json:"price,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxRate           decimal.Decimal  `json:"taxRate"`
	PriceWithTax      *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	DiscountRate      decimal.Decimal  `json:"discountRate"`
	Amount            *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxAmount         *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	AmountWithTax     *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmount        *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmountWithTax *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	PriceSource       string           `json:"priceSource"`
	FloorPrice        *decimal.Decimal `json:"floorPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BelowFloor        bool             `json:"belowFloor"`
	ExpectedDate      *time.Time       `json:"expectedDate,omitempty"`
	WarehouseID       *uuid.UUID       `json:"warehouseId,omitempty"`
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

// OrderListItemDTO 销售订单列表轻量行模型：仅返回列表表格展示与行操作必需字段，详情字段由 GetOrder 按需加载。
type OrderListItemDTO struct {
	ID                 uuid.UUID        `json:"id"`
	BillNo             string           `json:"billNo"`
	BillDate           time.Time        `json:"billDate"`
	CustomerID         uuid.UUID        `json:"customerId"`
	CustomerName       string           `json:"customerName,omitempty"`
	DeptID             *uuid.UUID       `json:"deptId,omitempty"`
	DeptName           string           `json:"deptName,omitempty"`
	WarehouseID        *uuid.UUID       `json:"warehouseId,omitempty"`
	WarehouseName      string           `json:"warehouseName,omitempty"`
	CurrencyCode       string           `json:"currencyCode"`
	TotalQty           decimal.Decimal  `json:"totalQty"`
	TotalAmountWithTax *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	EstProfit          *decimal.Decimal `json:"estProfit,omitempty" mask:"erp:field:margin" sens:"S2"`
	EstMarginRate      *decimal.Decimal `json:"estMarginRate,omitempty" mask:"erp:field:margin" sens:"S2"`
	ActualNetProfit    *decimal.Decimal `json:"actualNetProfit,omitempty" mask:"erp:field:margin" sens:"S2"`
	BelowFloorPrice    bool             `json:"belowFloorPrice"`
	LowMargin          bool             `json:"lowMargin"`
	DocStatus          string           `json:"docStatus"`
	ExecStatus         string           `json:"execStatus"`
	Closed             bool             `json:"closed"`
	Status             string           `json:"status"`
	StatusLabel        string           `json:"statusLabel"`
	StatusTag          string           `json:"statusTag"`
	Changed            bool             `json:"changed"`
	LastChangeBillNo   string           `json:"lastChangeBillNo,omitempty"`
	LastChangeType     string           `json:"lastChangeType,omitempty"`
	RemainQty          decimal.Decimal  `json:"remainQty"`
	CreatedAt          time.Time        `json:"createdAt"`
}

type OrderDTO struct {
	ID              uuid.UUID       `json:"id"`
	BillNo          string          `json:"billNo"`
	BillDate        time.Time       `json:"billDate"`
	CustomerID      uuid.UUID       `json:"customerId"`
	CustomerCode    string          `json:"customerCode,omitempty"`
	CustomerName    string          `json:"customerName,omitempty"`
	OwnerID         *uuid.UUID      `json:"ownerId,omitempty"`
	OwnerName       string          `json:"ownerName,omitempty"`
	OwnerDeptName   string          `json:"ownerDeptName,omitempty"`
	DeptID          *uuid.UUID      `json:"deptId,omitempty"`
	WarehouseID     *uuid.UUID      `json:"warehouseId,omitempty"`
	WarehouseName   string          `json:"warehouseName,omitempty"`
	CurrencyCode    string          `json:"currencyCode"`
	ExchangeRate    decimal.Decimal `json:"exchangeRate"`
	TaxIncluded     bool            `json:"taxIncluded"`
	PaymentTermID   *uuid.UUID      `json:"paymentTermId,omitempty"`
	PaymentTermCode string          `json:"paymentTermCode,omitempty"`
	PaymentTermName string          `json:"paymentTermName,omitempty"`
	ExpectedDate    *time.Time      `json:"expectedDate,omitempty"`
	SourceQuoteID   *uuid.UUID      `json:"sourceQuoteId,omitempty"`
	SourceQuoteNo   string          `json:"sourceQuoteNo,omitempty"`
	PlanTrackNo     string          `json:"planTrackNo"`
	BelowFloorPrice bool            `json:"belowFloorPrice"`
	LowMargin       bool            `json:"lowMargin"`
	Reserved        bool            `json:"reserved"`
	SourceChannel   string          `json:"sourceChannel"`
	DocStatus       string          `json:"docStatus"`
	ExecStatus      string          `json:"execStatus"`
	Closed          bool            `json:"closed"`
	// Status 统一状态（只读投影）：draft/pending/rejected/approved/in_progress/done/closed/voided
	Status                     string           `json:"status"`
	StatusLabel                string           `json:"statusLabel"`
	StatusTag                  string           `json:"statusTag"`
	CloseReason                string           `json:"closeReason,omitempty"`
	TotalQty                   decimal.Decimal  `json:"totalQty"`
	TotalAmount                *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalTaxAmount             *decimal.Decimal `json:"totalTaxAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalAmountWithTax         *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmount                 *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmountWithTax          *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	EstRevenue                 *decimal.Decimal `json:"estRevenue,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	EstCost                    *decimal.Decimal `json:"estCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstProfit                  *decimal.Decimal `json:"estProfit,omitempty" mask:"erp:field:margin" sens:"S2"`
	EstMarginRate              *decimal.Decimal `json:"estMarginRate,omitempty" mask:"erp:field:margin" sens:"S2"`
	ActualOutRevenue           *decimal.Decimal `json:"actualOutRevenue,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	ActualOutRevenueWithTax    *decimal.Decimal `json:"actualOutRevenueWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	ActualOutCost              *decimal.Decimal `json:"actualOutCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualReturnRevenue        *decimal.Decimal `json:"actualReturnRevenue,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	ActualReturnRevenueWithTax *decimal.Decimal `json:"actualReturnRevenueWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	ActualReturnCost           *decimal.Decimal `json:"actualReturnCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualNetRevenue           *decimal.Decimal `json:"actualNetRevenue,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	ActualNetCost              *decimal.Decimal `json:"actualNetCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualNetProfit            *decimal.Decimal `json:"actualNetProfit,omitempty" mask:"erp:field:margin" sens:"S2"`
	ProfitVariance             *decimal.Decimal `json:"profitVariance,omitempty" mask:"erp:field:margin" sens:"S2"`
	Remark                     string           `json:"remark"`
	Version                    int              `json:"version"`
	// Changed 该订单是否被已审核的变更单反写过（列表标记）。
	Changed          bool            `json:"changed"`
	LastChangeBillNo string          `json:"lastChangeBillNo,omitempty"`
	LastChangeType   string          `json:"lastChangeType,omitempty"`
	RemainQty        decimal.Decimal `json:"remainQty"`
	WfInstanceID     *uuid.UUID      `json:"wfInstanceId,omitempty"`
	ApprovedBy       *uuid.UUID      `json:"approvedBy,omitempty"`
	ApprovedAt       *time.Time      `json:"approvedAt,omitempty"`
	CreatedAt        time.Time       `json:"createdAt"`
	UpdatedAt        time.Time       `json:"updatedAt"`
	auditmeta.Names
	Items []OrderItemDTO `json:"items,omitempty"`
}

// OrderStockLookupResp 销售订单录单时的单行实时可用量（只读，来自 inv 库存核心）。
type OrderStockLookupResp struct {
	ItemID       uuid.UUID       `json:"itemId"`
	WarehouseID  uuid.UUID       `json:"warehouseId"`
	OnHandQty    decimal.Decimal `json:"onHandQty"`
	ReservedQty  decimal.Decimal `json:"reservedQty"`
	AvailableQty decimal.Decimal `json:"availableQty"`
	InTransitQty decimal.Decimal `json:"inTransitQty"`
}
