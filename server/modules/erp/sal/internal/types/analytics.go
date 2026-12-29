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
