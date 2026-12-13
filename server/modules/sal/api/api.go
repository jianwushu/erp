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

// CreditCheckResp 客户信用检查结果。
type CreditCheckResp struct {
	CustomerID       uuid.UUID       `json:"customerId"`
	CustomerName     string          `json:"customerName,omitempty"`
	ControlMode      string          `json:"controlMode"` // off | warn | approve | block
	CreditLimit      decimal.Decimal `json:"creditLimit"`
	OpenSOAmount     decimal.Decimal `json:"openSoAmount"`
	ArBalance        decimal.Decimal `json:"arBalance"`
	UsedCredit       decimal.Decimal `json:"usedCredit"`
	AddAmount        decimal.Decimal `json:"addAmount"`
	ProjectedUsed    decimal.Decimal `json:"projectedUsed"`
	AvailableCredit  decimal.Decimal `json:"availableCredit"`
	Exceeded         bool            `json:"exceeded"`
	ExceededAmount   decimal.Decimal `json:"exceededAmount"`
	Message          string          `json:"message,omitempty"`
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

// PreviewReq 销售任务动态预览入参（POST /api/v1/sal/preview，纯读无落库）。
type PreviewReq struct {
	CustomerID   *uuid.UUID       `json:"customerId,omitempty"`
	WarehouseID  *uuid.UUID       `json:"warehouseId,omitempty"`
	BillDate     *time.Time       `json:"billDate,omitempty"`
	CurrencyCode string           `json:"currencyCode,omitempty"`
	ExchangeRate decimal.Decimal  `json:"exchangeRate"`
	TaxIncluded  bool             `json:"taxIncluded"`
	CostBasis    string           `json:"costBasis,omitempty"` // avg | bom_rollup | price_list | latest_pur | standard
	ExcludeSOID  *uuid.UUID       `json:"excludeSoId,omitempty"`
	Lines        []PreviewLineReq `json:"lines"`
}

// PreviewAlert 预览诊断预警条目（与前端 TaskPreviewPanel 对齐）。
type PreviewAlert struct {
	Level   string `json:"level"` // info | warning | error
	Message string `json:"message"`
}

// PreviewLineResp 单行销售预览诊断明细。
type PreviewLineResp struct {
	LineNo          int              `json:"lineNo"`
	ItemID          uuid.UUID        `json:"itemId"`
	ItemCode        string           `json:"itemCode,omitempty"`
	ItemName        string           `json:"itemName,omitempty"`
	Spec            string           `json:"spec,omitempty"`
	UnitName        string           `json:"unitName,omitempty"`
	Qty             decimal.Decimal  `json:"qty"`
	BaseQty         decimal.Decimal  `json:"baseQty"`
	Price           *decimal.Decimal `json:"price,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxRate         decimal.Decimal  `json:"taxRate"`
	PriceWithTax    *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	Revenue         *decimal.Decimal `json:"revenue,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxAmount       *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	RevenueWithTax  *decimal.Decimal `json:"revenueWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	FloorPrice      *decimal.Decimal `json:"floorPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	BelowFloor      bool             `json:"belowFloor"`
	UnitCost        *decimal.Decimal `json:"unitCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstCost         *decimal.Decimal `json:"estCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	CostSource      string           `json:"costSource"`
	CostMissing     bool             `json:"costMissing"`
	EstGrossProfit  *decimal.Decimal `json:"estGrossProfit,omitempty" mask:"erp:field:margin" sens:"S2"`
	EstGrossMargin  *decimal.Decimal `json:"estGrossMargin,omitempty" mask:"erp:field:margin" sens:"S2"`
	AvailableQty    decimal.Decimal  `json:"availableQty"`
	ShortageQty     decimal.Decimal  `json:"shortageQty"`
	StockStatus     string           `json:"stockStatus"` // sufficient | partial | shortage
}

// PreviewResp 销售任务动态预览响应（赚多少钱、成本口径、库存缺口、信用影响、脱敏）。
type PreviewResp struct {
	CostBasis       string            `json:"costBasis"`
	Revenue         *decimal.Decimal  `json:"revenue,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxAmount       *decimal.Decimal  `json:"taxAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	RevenueWithTax  *decimal.Decimal  `json:"revenueWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	EstCost         *decimal.Decimal  `json:"estCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstGrossProfit  *decimal.Decimal  `json:"estGrossProfit,omitempty" mask:"erp:field:margin" sens:"S2"`
	EstGrossMargin  *decimal.Decimal  `json:"estGrossMargin,omitempty" mask:"erp:field:margin" sens:"S2"`
	MinMarginRate   decimal.Decimal   `json:"minMarginRate"`
	BelowFloorPrice bool              `json:"belowFloorPrice"`
	LowMargin       bool              `json:"lowMargin"`
	CostMissingCnt  int               `json:"costMissingCount"`
	ShortageLineCnt int               `json:"shortageLineCount"`
	Credit          *CreditCheckResp  `json:"credit,omitempty"`
	Lines           []PreviewLineResp `json:"lines"`
	Alerts          []PreviewAlert    `json:"alerts"`
}

// DemandSourceLine 销售侧供计划模块拉取的单条需求行（SO / 销售计划 / 高概率商机）。
type DemandSourceLine struct {
	LineID       uuid.UUID       `json:"lineId"`
	LineNo       int             `json:"lineNo"`
	ItemID       uuid.UUID       `json:"itemId"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty"`
	BaseQty      decimal.Decimal `json:"baseQty"`
	DeliveredQty decimal.Decimal `json:"deliveredQty"`
	ExpectedDate *time.Time      `json:"expectedDate,omitempty"`
	WarehouseID  *uuid.UUID      `json:"warehouseId,omitempty"`
	Remark       string          `json:"remark,omitempty"`
}

// DemandSourceDoc 销售侧单据需求摘要（供 plan 需求池同步与销售一键下达生产）。
type DemandSourceDoc struct {
	SourceType  string             `json:"sourceType"` // sal_order | sal_forecast | sal_opportunity
	SourceID    uuid.UUID          `json:"sourceId"`
	BillNo      string             `json:"billNo"`
	BillDate    time.Time          `json:"billDate"`
	CustomerID  *uuid.UUID         `json:"customerId,omitempty"`
	PlanTrackNo string             `json:"planTrackNo,omitempty"`
	WinProb     decimal.Decimal    `json:"winProb"`
	Lines       []DemandSourceLine `json:"lines"`
}

// Service sal 销售管理对外契约（供 plan/mfg/fin/mcp 等跨模块调用）。
type Service interface {
	Preview(ctx context.Context, req PreviewReq) (*PreviewResp, error)
	LookupPrice(ctx context.Context, req PriceLookupReq) (*PriceLookupResp, error)
	CheckCredit(ctx context.Context, customerID uuid.UUID, addAmountWithTax decimal.Decimal, excludeSOID *uuid.UUID) (*CreditCheckResp, error)
	CustomerHistoryPrices(ctx context.Context, customerID, itemID uuid.UUID, limit int) ([]HistoryPriceItem, error)
	ListDemandSources(ctx context.Context, sourceType string) ([]DemandSourceDoc, error)
	GetDemandSource(ctx context.Context, sourceType string, sourceID uuid.UUID) (*DemandSourceDoc, error)
}
