package api

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// 商机阶段常量（字典 sal_opp_stage）。
const (
	OppStageLead        = "lead"
	OppStageQualified   = "qualified"
	OppStageProposal    = "proposal"
	OppStageNegotiation = "negotiation"
	OppStageWon         = "won"
	OppStageLost        = "lost"
)

// 销售取价来源常量（字典 sal_price_source）。
const (
	PriceSourceCustomerList = "customer_price_list"
	PriceSourceLevelList    = "level_price_list"
	PriceSourceHistorySO    = "history_so"
	PriceSourceRefPrice     = "ref_price"
	PriceSourceManual       = "manual"
)

// 成本口径常量（对齐 docs/91 §6 erp_cost_basis）。
const (
	CostBasisAvg       = "avg"
	CostBasisBomRollup = "bom_rollup"
	CostBasisPriceList = "price_list"
	CostBasisLatestPur = "latest_pur"
	CostBasisStandard  = "standard"
)

// 发运状态与退货类型常量。
const (
	ShipStatusPending   = "pending"
	ShipStatusShipped   = "shipped"
	ShipStatusDelivered = "delivered"
	ShipStatusCancelled = "cancelled"

	ReturnTypeGood   = "good"
	ReturnTypeDefect = "defect"
)

// DefaultStageWinProb 返回各商机阶段的默认赢单概率（%）。
func DefaultStageWinProb(stage string) decimal.Decimal {
	switch stage {
	case OppStageLead:
		return decimal.NewFromInt(10)
	case OppStageQualified:
		return decimal.NewFromInt(30)
	case OppStageProposal:
		return decimal.NewFromInt(50)
	case OppStageNegotiation:
		return decimal.NewFromInt(75)
	case OppStageWon:
		return decimal.NewFromInt(100)
	case OppStageLost:
		return decimal.Zero
	default:
		return decimal.NewFromInt(10)
	}
}

// PriceLookupReq 销售取价查询入参（4 级优先级：客户专属价目表 → 客户等级价目表 → 历史订单价 → 物料参考售价）。
type PriceLookupReq struct {
	CustomerID uuid.UUID       `json:"customerId"`
	ItemID     uuid.UUID       `json:"itemId"`
	Qty        decimal.Decimal `json:"qty"`
	BillDate   *time.Time      `json:"billDate,omitempty"`
}

// PriceLookupResp 销售取价结果（含底价与来源）。
type PriceLookupResp struct {
	PriceSource       string           `json:"priceSource"`
	SourceBillNo      string           `json:"sourceBillNo,omitempty"`
	Price             *decimal.Decimal `json:"price,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxRate           decimal.Decimal  `json:"taxRate"`
	PriceWithTax      *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	FloorPrice        *decimal.Decimal `json:"floorPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	FloorPriceWithTax *decimal.Decimal `json:"floorPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	CurrencyCode      string           `json:"currencyCode"`
}

// HistoryPriceItem 客户历史售价条目（用于录单历史售价弹窗与 WP-18 客户 360）。
type HistoryPriceItem struct {
	BillNo        string           `json:"billNo"`
	BillDate      string           `json:"billDate"`
	Qty           decimal.Decimal  `json:"qty"`
	Price         *decimal.Decimal `json:"price,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxRate       decimal.Decimal  `json:"taxRate"`
	PriceWithTax  *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	AmountWithTax *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	CurrencyCode  string           `json:"currencyCode"`
}

// PreviewLineReq 销售任务动态预览单行入参。
type PreviewLineReq struct {
	ItemID       uuid.UUID       `json:"itemId"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty"`
	Price        decimal.Decimal `json:"price"`
	TaxRate      decimal.Decimal `json:"taxRate"`
	PriceWithTax decimal.Decimal `json:"priceWithTax"`
	DiscountRate decimal.Decimal `json:"discountRate"`
	WarehouseID  *uuid.UUID      `json:"warehouseId,omitempty"`
}

// Service sal 销售管理对外契约（供 mfg/mcp 等跨模块调用）。
type Service interface {
	LookupPrice(ctx context.Context, req PriceLookupReq) (*PriceLookupResp, error)
	CustomerHistoryPrices(ctx context.Context, customerID, itemID uuid.UUID, limit int) ([]HistoryPriceItem, error)
}
