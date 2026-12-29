package types

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type PriceTrendQuery struct {
	ItemID      uuid.UUID
	SupplierIDs []uuid.UUID
	DateFrom    time.Time
	DateTo      time.Time
	Granularity string // day | week | month
	TaxIncluded bool
	Sources     []string // price_list | order | quote
}

type PriceCompareQuery struct {
	ItemID      *uuid.UUID
	SupplierID  *uuid.UUID
	DateFrom    time.Time
	DateTo      time.Time
	TaxIncluded bool
}

type CostAnalysisQuery struct {
	DateFrom    time.Time
	DateTo      time.Time
	Basis       string // receipt_net (default) | order
	GroupBy     string // supplier (default) | item
	TaxIncluded bool
}

// ==================== 出参 ====================

type PriceTrendPoint struct {
	Date     string           `json:"date"`
	Price    *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BillNo   string           `json:"billNo,omitempty"`
	BillType string           `json:"billType,omitempty"`
	BillID   string           `json:"billId,omitempty"`
}

type PriceTrendSeries struct {
	Key          string            `json:"key"`
	SupplierID   string            `json:"supplierId"`
	SupplierName string            `json:"supplierName"`
	Source       string            `json:"source"`
	SourceLabel  string            `json:"sourceLabel"`
	Points       []PriceTrendPoint `json:"points"`
}

type PriceTrendRecord struct {
	Date         string           `json:"date"`
	SupplierID   string           `json:"supplierId"`
	SupplierName string           `json:"supplierName"`
	Source       string           `json:"source"`
	SourceLabel  string           `json:"sourceLabel"`
	BillNo       string           `json:"billNo"`
	BillType     string           `json:"billType"`
	BillID       string           `json:"billId"`
	Price        *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	MomPct       string           `json:"momPct,omitempty"`
}

type PriceTrendSummary struct {
	LatestPrice *decimal.Decimal `json:"latestPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	AvgPrice    *decimal.Decimal `json:"avgPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	MinPrice    *decimal.Decimal `json:"minPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	MaxPrice    *decimal.Decimal `json:"maxPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ChangePct   string           `json:"changePct"`
	SampleCount int              `json:"sampleCount"`
}

type PriceTrendResp struct {
	ItemID   string             `json:"itemId"`
	ItemCode string             `json:"itemCode"`
	ItemName string             `json:"itemName"`
	Spec     string             `json:"spec"`
	UnitName string             `json:"unitName"`
	Dates    []string           `json:"dates"`
	Summary  PriceTrendSummary  `json:"summary"`
	Series   []PriceTrendSeries `json:"series"`
	Records  []PriceTrendRecord `json:"records"`
}

type PriceCompareRow struct {
	ItemID               string           `json:"itemId"`
	ItemCode             string           `json:"itemCode"`
	ItemName             string           `json:"itemName"`
	Spec                 string           `json:"spec"`
	UnitName             string           `json:"unitName"`
	SupplierID           string           `json:"supplierId"`
	SupplierCode         string           `json:"supplierCode"`
	SupplierName         string           `json:"supplierName"`
	CurrentListPrice     *decimal.Decimal `json:"currentListPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LastPoPrice          *decimal.Decimal `json:"lastPoPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LastPoDate           string           `json:"lastPoDate,omitempty"`
	LastPoBillNo         string           `json:"lastPoBillNo,omitempty"`
	WeightedAvgPrice     *decimal.Decimal `json:"weightedAvgPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	MinPoPrice           *decimal.Decimal `json:"minPoPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	MaxPoPrice           *decimal.Decimal `json:"maxPoPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LatestQuotePrice     *decimal.Decimal `json:"latestQuotePrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	PoCount              int              `json:"poCount"`
	TotalQty             decimal.Decimal  `json:"totalQty"`
	BenchmarkLowestPrice *decimal.Decimal `json:"benchmarkLowestPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	DiffAmount           *decimal.Decimal `json:"diffAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	DiffPct              string           `json:"diffPct,omitempty"`
	IsHighWarning        bool             `json:"isHighWarning"`
}

type CostKPI struct {
	TotalCost     *decimal.Decimal `json:"totalCost,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	GrossAmount   *decimal.Decimal `json:"grossAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ReturnAmount  *decimal.Decimal `json:"returnAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	PrevTotalCost *decimal.Decimal `json:"prevTotalCost,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	MomPct        string           `json:"momPct"`
	YoyTotalCost  *decimal.Decimal `json:"yoyTotalCost,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	YoyPct        string           `json:"yoyPct"`
	TotalPPV      *decimal.Decimal `json:"totalPpv,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	DocCount      int              `json:"docCount"`
}

type CostMonthlyPoint struct {
	Month        string           `json:"month"`
	GrossAmount  *decimal.Decimal `json:"grossAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ReturnAmount *decimal.Decimal `json:"returnAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	NetAmount    *decimal.Decimal `json:"netAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	MomPct       string           `json:"momPct,omitempty"`
}

type CostBreakdownRow struct {
	ID          string           `json:"id"`
	Code        string           `json:"code"`
	Name        string           `json:"name"`
	Amount      *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	SharePct    string           `json:"sharePct"`
	CumSharePct string           `json:"cumSharePct"`
	ABCClass    string           `json:"abcClass"`
}

type CostPPVRow struct {
	ItemID          string           `json:"itemId"`
	ItemCode        string           `json:"itemCode"`
	ItemName        string           `json:"itemName"`
	Spec            string           `json:"spec"`
	UnitName        string           `json:"unitName"`
	Qty             decimal.Decimal  `json:"qty"`
	CurrentAvgPrice *decimal.Decimal `json:"currentAvgPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaselinePrice   *decimal.Decimal `json:"baselinePrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaselineSource  string           `json:"baselineSource"` // price_list | prev_period
	PriceDiff       *decimal.Decimal `json:"priceDiff,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	CostImpact      *decimal.Decimal `json:"costImpact,omitempty" mask:"erp:field:pur_price" sens:"S2"`
}

type CostAnalysisResp struct {
	Basis        string             `json:"basis"`
	GroupBy      string             `json:"groupBy"`
	TaxIncluded  bool               `json:"taxIncluded"`
	DateFrom     string             `json:"dateFrom"`
	DateTo       string             `json:"dateTo"`
	KPI          CostKPI            `json:"kpi"`
	MonthlyTrend []CostMonthlyPoint `json:"monthlyTrend"`
	Breakdown    []CostBreakdownRow `json:"breakdown"`
	PPVItems     []CostPPVRow       `json:"ppvItems"`
}
