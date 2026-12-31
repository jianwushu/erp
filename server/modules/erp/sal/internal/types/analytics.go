package types

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type SalPriceTrendQuery struct {
	ItemID      uuid.UUID
	CustomerIDs []uuid.UUID
	DateFrom    time.Time
	DateTo      time.Time
	Granularity string // month | week
	TaxIncluded bool
}

type SalPriceCompareQuery struct {
	ItemID      *uuid.UUID
	CustomerID  *uuid.UUID
	DateFrom    time.Time
	DateTo      time.Time
	TaxIncluded bool
}

type SalMarginAnalysisQuery struct {
	DateFrom    time.Time
	DateTo      time.Time
	Basis       string // outbound_net | order
	GroupBy     string // customer | item
	TaxIncluded bool
}

type SalCustomerOrdersQuery struct {
	CustomerID  uuid.UUID
	DateFrom    time.Time
	DateTo      time.Time
	DocType     string // all | order | return
	DocStatus   string // "" | draft | pending | rejected | approved | voided
	TaxIncluded bool
}

type SalStatementQuery struct {
	CustomerID  uuid.UUID
	DateFrom    time.Time
	DateTo      time.Time
	TaxIncluded bool
	Source      string      // ""(默认已审核出库+退货) | "customerOrders"(仅打印指定查询出的订单与退货单明细)
	OrderIDs    []uuid.UUID // Source=="customerOrders" 时限定打印的销售订单 ID
	ReturnIDs   []uuid.UUID // Source=="customerOrders" 时限定打印的销售退货单 ID
	Remark      string      // 打印时由用户手工输入的备注（覆盖明细备注，不带入订单备注）
}

// ==================== 出参 ====================

type SalPriceTrendPoint struct {
	Period      string           `json:"period"`
	AvgPrice    *decimal.Decimal `json:"avgPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	MinPrice    *decimal.Decimal `json:"minPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	MaxPrice    *decimal.Decimal `json:"maxPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalQty    decimal.Decimal  `json:"totalQty"`
	TotalAmount *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OrderCount  int64            `json:"orderCount"`
}

type SalPriceTrendResp struct {
	ItemID      uuid.UUID            `json:"itemId"`
	ItemCode    string               `json:"itemCode,omitempty"`
	ItemName    string               `json:"itemName,omitempty"`
	TaxIncluded bool                 `json:"taxIncluded"`
	Granularity string               `json:"granularity"`
	Points      []SalPriceTrendPoint `json:"points"`
}

type SalPriceCompareRow struct {
	ItemID       uuid.UUID        `json:"itemId"`
	ItemCode     string           `json:"itemCode,omitempty"`
	ItemName     string           `json:"itemName,omitempty"`
	Spec         string           `json:"spec,omitempty"`
	CustomerID   uuid.UUID        `json:"customerId"`
	CustomerCode string           `json:"customerCode,omitempty"`
	CustomerName string           `json:"customerName,omitempty"`
	OrderCount   int64            `json:"orderCount"`
	TotalQty     decimal.Decimal  `json:"totalQty"`
	TotalAmount  *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	AvgPrice     *decimal.Decimal `json:"avgPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	MinPrice     *decimal.Decimal `json:"minPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	MaxPrice     *decimal.Decimal `json:"maxPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	LastPrice    *decimal.Decimal `json:"lastPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	LastBillDate string           `json:"lastBillDate,omitempty"`
}

type SalMarginAnalysisRow struct {
	KeyID      uuid.UUID        `json:"keyId"`
	KeyCode    string           `json:"keyCode,omitempty"`
	KeyName    string           `json:"keyName,omitempty"`
	DocCount   int64            `json:"docCount"`
	TotalQty   decimal.Decimal  `json:"totalQty"`
	Revenue    *decimal.Decimal `json:"revenue,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	Cost       *decimal.Decimal `json:"cost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Profit     *decimal.Decimal `json:"profit,omitempty" mask:"erp:field:margin" sens:"S2"`
	MarginRate *decimal.Decimal `json:"marginRate,omitempty" mask:"erp:field:margin" sens:"S2"`
	SharePct   decimal.Decimal  `json:"sharePct"`
}

type SalMarginAnalysisResp struct {
	Basis        string                 `json:"basis"`
	GroupBy      string                 `json:"groupBy"`
	TaxIncluded  bool                   `json:"taxIncluded"`
	TotalRevenue *decimal.Decimal       `json:"totalRevenue,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalCost    *decimal.Decimal       `json:"totalCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	TotalProfit  *decimal.Decimal       `json:"totalProfit,omitempty" mask:"erp:field:margin" sens:"S2"`
	MarginRate   *decimal.Decimal       `json:"marginRate,omitempty" mask:"erp:field:margin" sens:"S2"`
	Rows         []SalMarginAnalysisRow `json:"rows"`
}

type SalCustomerOrderRow struct {
	ID                 uuid.UUID        `json:"id"`
	DocType            string           `json:"docType"` // order | return
	BillNo             string           `json:"billNo"`
	BillDate           string           `json:"billDate"`
	DocStatus          string           `json:"docStatus"`
	Status             string           `json:"status"`
	StatusLabel        string           `json:"statusLabel,omitempty"`
	StatusTag          string           `json:"statusTag,omitempty"`
	ExecStatus         string           `json:"execStatus,omitempty"`
	Closed             bool             `json:"closed,omitempty"`
	ReturnType         string           `json:"returnType,omitempty"`
	SourceBillNo       string           `json:"sourceBillNo,omitempty"`
	CurrencyCode       string           `json:"currencyCode"`
	ExchangeRate       decimal.Decimal  `json:"exchangeRate"`
	TotalQty           decimal.Decimal  `json:"totalQty"`
	SignedQty          decimal.Decimal  `json:"signedQty"`
	TotalAmount        *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalAmountWithTax *decimal.Decimal `json:"totalAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmount         *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BaseAmountWithTax  *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	SignedBaseAmount   *decimal.Decimal `json:"signedBaseAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	WarehouseName      string           `json:"warehouseName,omitempty"`
	OwnerName          string           `json:"ownerName,omitempty"`
	Remark             string           `json:"remark,omitempty"`
	CreatedAt          time.Time        `json:"createdAt"`
}

type SalCustomerOrdersResp struct {
	CustomerID   uuid.UUID             `json:"customerId"`
	CustomerCode string                `json:"customerCode,omitempty"`
	CustomerName string                `json:"customerName,omitempty"`
	TaxIncluded  bool                  `json:"taxIncluded"`
	OrderCount   int64                 `json:"orderCount"`
	ReturnCount  int64                 `json:"returnCount"`
	OrderQty     decimal.Decimal       `json:"orderQty"`
	ReturnQty    decimal.Decimal       `json:"returnQty"`
	NetQty       decimal.Decimal       `json:"netQty"`
	OrderAmount  *decimal.Decimal      `json:"orderAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	ReturnAmount *decimal.Decimal      `json:"returnAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	NetAmount    *decimal.Decimal      `json:"netAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	Rows         []SalCustomerOrderRow `json:"rows"`
}

type SalStatementItemDTO struct {
	LineNo         int              `json:"lineNo"`
	DocType        string           `json:"docType"` // outbound | return
	BillDate       string           `json:"billDate"`
	OrderBillNo    string           `json:"orderBillNo,omitempty"`
	ItemCode       string           `json:"itemCode,omitempty"`
	ItemName       string           `json:"itemName,omitempty"`
	Spec           string           `json:"spec,omitempty"`
	UnitName       string           `json:"unitName,omitempty"`
	Qty            decimal.Decimal  `json:"qty"`
	Price          *decimal.Decimal `json:"price,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxRate        decimal.Decimal  `json:"taxRate"`
	PriceWithTax   *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	Amount         *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	AmountWithTax  *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	DeliveryBillNo string           `json:"deliveryBillNo,omitempty"`
	Remark         string           `json:"remark,omitempty"`
}

type SalStatementDTO struct {
	CustomerID            uuid.UUID             `json:"customerId"`
	CustomerCode          string                `json:"customerCode,omitempty"`
	CustomerName          string                `json:"customerName,omitempty"`
	CurrencyCode          string                `json:"currencyCode"`
	TaxIncluded           bool                  `json:"taxIncluded"`
	TaxRate               decimal.Decimal       `json:"taxRate"`
	PaymentTermName       string                `json:"paymentTermName,omitempty"`
	TotalQty              decimal.Decimal       `json:"totalQty"`
	TotalAmount           *decimal.Decimal      `json:"totalAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalAmountWithTax    *decimal.Decimal      `json:"totalAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	ShipmentAmountWithTax *decimal.Decimal      `json:"shipmentAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	ReturnAmountWithTax   *decimal.Decimal      `json:"returnAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	ConfirmAmountWithTax  *decimal.Decimal      `json:"confirmAmountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	PayableAmount         *decimal.Decimal      `json:"payableAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	Items                 []SalStatementItemDTO `json:"items"`
}
