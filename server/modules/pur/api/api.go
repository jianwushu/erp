package api

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// 采购取价来源常量（对齐 docs/90-附录/91-术语与编码字典.md §6）。
const (
	PriceSourcePriceList        = "price_list"
	PriceSourceGeneralPriceList = "general_price_list"
	PriceSourceQuote            = "quote"
	PriceSourceLastPO           = "last_po"
	PriceSourceRefPrice         = "ref_price"
	PriceSourceManual           = "manual"
)

// PriceCandidateLineReq 单个物料的候选价查询入参。
type PriceCandidateLineReq struct {
	ItemID   uuid.UUID       `json:"itemId"`
	Qty      decimal.Decimal `json:"qty"`
	BillDate *time.Time      `json:"billDate,omitempty"`
}

// PriceCandidatesReq 批量查询物料候选供应商价格（供 PR / 计划 / MRP 成本视图调用）。
type PriceCandidatesReq struct {
	Lines []PriceCandidateLineReq `json:"lines"`
}

// SupplierPriceCandidate 单个候选供应商报价条目。
type SupplierPriceCandidate struct {
	SupplierID     uuid.UUID        `json:"supplierId"`
	SupplierCode   string           `json:"supplierCode"`
	SupplierName   string           `json:"supplierName"`
	Grade          string           `json:"grade"`
	CreditScore    decimal.Decimal  `json:"creditScore"`
	PriceSource    string           `json:"priceSource"`
	SourceBillNo   string           `json:"sourceBillNo,omitempty"`
	Price          *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate        decimal.Decimal  `json:"taxRate"`
	PriceWithTax   *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Amount         *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxAmount      *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax  *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LeadTimeDays   int              `json:"leadTimeDays"`
	CurrencyCode   string           `json:"currencyCode"`
	QuoteDate      string           `json:"quoteDate,omitempty"`
	CompositeScore decimal.Decimal  `json:"compositeScore"`
	IsLowest       bool             `json:"isLowest"`
	IsRecommended  bool             `json:"isRecommended"`
}

// ItemPriceCandidates 单个物料的候选供应商与三套参考方案明细。
type ItemPriceCandidates struct {
	ItemID       uuid.UUID                `json:"itemId"`
	ItemCode     string                   `json:"itemCode"`
	ItemName     string                   `json:"itemName"`
	Spec         string                   `json:"spec"`
	UnitName     string                   `json:"unitName"`
	Qty          decimal.Decimal          `json:"qty"`
	RefPurPrice         *decimal.Decimal         `json:"refPurPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	RefAmount           *decimal.Decimal         `json:"refAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	RefAmountTax        *decimal.Decimal         `json:"refAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	GeneralBillNo       string                   `json:"generalBillNo,omitempty"`
	GeneralPrice        *decimal.Decimal         `json:"generalPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	GeneralPriceWithTax *decimal.Decimal         `json:"generalPriceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Candidates          []SupplierPriceCandidate `json:"candidates"`
	LowestIdx    int                      `json:"lowestIdx"`
	RecommendIdx int                      `json:"recommendIdx"`
}

// CostPlanTotals 单套成本方案的未税与含税汇总。
type CostPlanTotals struct {
	Amount        *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxAmount     *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	CoveredLines  int              `json:"coveredLines"`
}

// PriceCandidatesResp 批量候选供应商价格聚合响应（同时提供未税/含税三套汇总方案）。
type PriceCandidatesResp struct {
	Items            []ItemPriceCandidates `json:"items"`
	LowestPlan       CostPlanTotals        `json:"lowestPlan"`
	RecommendedPlan  CostPlanTotals        `json:"recommendedPlan"`
	ReferenceAvgPlan CostPlanTotals        `json:"referenceAvgPlan"`
}

// BestPriceResult 单条最优取价结果。
type BestPriceResult struct {
	PriceSource  string          `json:"priceSource"`
	PriceScope   string          `json:"priceScope,omitempty"`
	PriceType    string          `json:"priceType,omitempty"`
	SourceBillNo string          `json:"sourceBillNo,omitempty"`
	Price        decimal.Decimal `json:"price"`
	TaxRate      decimal.Decimal `json:"taxRate"`
	PriceWithTax decimal.Decimal `json:"priceWithTax"`
	LeadTimeDays int             `json:"leadTimeDays"`
	CurrencyCode string          `json:"currencyCode"`
}

// PreviewLineReq 采购任务动态预览单行入参。
type PreviewLineReq struct {
	ItemID       uuid.UUID       `json:"itemId"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty"`
	Price        decimal.Decimal `json:"price"`
	TaxRate      decimal.Decimal `json:"taxRate"`
	PriceWithTax decimal.Decimal `json:"priceWithTax"`
	DiscountRate decimal.Decimal `json:"discountRate"`
	PriceSource  string          `json:"priceSource,omitempty"`
	WarehouseID  *uuid.UUID      `json:"warehouseId,omitempty"`
}

// PreviewReq 采购任务动态预览入参（POST /api/v1/pur/preview，纯读无落库）。
type PreviewReq struct {
	SupplierID    *uuid.UUID       `json:"supplierId,omitempty"`
	WarehouseID   *uuid.UUID       `json:"warehouseId,omitempty"`
	BillDate      *time.Time       `json:"billDate,omitempty"`
	CurrencyCode  string           `json:"currencyCode,omitempty"`
	ExchangeRate  decimal.Decimal  `json:"exchangeRate"`
	TaxIncluded   bool             `json:"taxIncluded"`
	ExtraFee      decimal.Decimal  `json:"extraFee"`
	PaymentTermID *uuid.UUID       `json:"paymentTermId,omitempty"`
	HasCompare    bool             `json:"hasCompare"`
	Lines         []PreviewLineReq `json:"lines"`
}

// PreviewAlert 预览诊断预警条目（与前端 TaskPreviewPanel 对齐）。
type PreviewAlert struct {
	Level   string `json:"level"` // info | warning | error
	Message string `json:"message"`
}

// PaymentScheduleItem 预计付款计划条目。
type PaymentScheduleItem struct {
	Stage   string           `json:"stage"`
	DueDate string           `json:"dueDate"`
	Ratio   decimal.Decimal  `json:"ratio"`
	Amount  *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
}

// PreviewLineResp 单行采购预览诊断明细。
type PreviewLineResp struct {
	LineNo           int              `json:"lineNo"`
	ItemID           uuid.UUID        `json:"itemId"`
	ItemCode         string           `json:"itemCode,omitempty"`
	ItemName         string           `json:"itemName,omitempty"`
	Spec             string           `json:"spec,omitempty"`
	UnitName         string           `json:"unitName,omitempty"`
	Qty              decimal.Decimal  `json:"qty"`
	BaseQty          decimal.Decimal  `json:"baseQty"`
	Price            *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate          decimal.Decimal  `json:"taxRate"`
	PriceWithTax     *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Amount           *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxAmount        *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax    *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmount       *decimal.Decimal `json:"baseAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaseAmountTax    *decimal.Decimal `json:"baseAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	PriceSource      string           `json:"priceSource"`
	AvgPrice90d      *decimal.Decimal `json:"avgPrice90d,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LowestQuotePrice *decimal.Decimal `json:"lowestQuotePrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	PriceDiffPct     *decimal.Decimal `json:"priceDiffPct,omitempty"`
	CurrentAvailable decimal.Decimal  `json:"currentAvailable"`
	InTransitQty     decimal.Decimal  `json:"inTransitQty"`
	ProjectedStock   decimal.Decimal  `json:"projectedStock"`
	MaxStock         decimal.Decimal  `json:"maxStock"`
	OverStock        bool             `json:"overStock"`
}

// PreviewResp 采购任务动态预览响应（与 docs/15 §2.1 及 TaskPreviewPanel.vue 字段对齐）。
type PreviewResp struct {
	TotalAmount     *decimal.Decimal      `json:"totalAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalTax        *decimal.Decimal      `json:"totalTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalWithTax    *decimal.Decimal      `json:"totalWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ExtraFee        *decimal.Decimal      `json:"extraFee,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	SavingVsAvg     *decimal.Decimal      `json:"savingVsAvg,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	GapVsLowest     *decimal.Decimal      `json:"gapVsLowest,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Lines           []PreviewLineResp     `json:"lines"`
	PaymentSchedule []PaymentScheduleItem `json:"paymentSchedule,omitempty"`
	Alerts          []PreviewAlert        `json:"alerts,omitempty"`
}

// DraftRequisitionLineReq 跨模块创建采购申请草稿的单行入参。
type DraftRequisitionLineReq struct {
	ItemID              uuid.UUID       `json:"itemId"`
	UnitID              uuid.UUID       `json:"unitId"`
	Qty                 decimal.Decimal `json:"qty"`
	SuggestedSupplierID *uuid.UUID      `json:"suggestedSupplierId,omitempty"`
	EstPrice            decimal.Decimal `json:"estPrice"`
	TaxRate             decimal.Decimal `json:"taxRate"`
	EstPriceWithTax     decimal.Decimal `json:"estPriceWithTax"`
	RequiredDate        *time.Time      `json:"requiredDate,omitempty"`
	SrcType             string          `json:"srcType,omitempty"`
	SrcID               uuid.UUID       `json:"srcId,omitempty"`
	SrcLineID           uuid.UUID       `json:"srcLineId,omitempty"`
	RuleCode            string          `json:"ruleCode,omitempty"`
	TraceOnly           bool            `json:"traceOnly,omitempty"`
	Remark              string          `json:"remark,omitempty"`
}

// CreateRequisitionDraftReq 跨模块创建采购申请草稿（供 plan 投放 / mfg 缺料补采调用）。
type CreateRequisitionDraftReq struct {
	BillDate      time.Time                 `json:"billDate"`
	DeptID        *uuid.UUID                `json:"deptId,omitempty"`
	ApplicantID   *uuid.UUID                `json:"applicantId,omitempty"`
	RequiredDate  *time.Time                `json:"requiredDate,omitempty"`
	SourceChannel string                    `json:"sourceChannel,omitempty"`
	PlanTrackNo   string                    `json:"planTrackNo,omitempty"`
	AutoSubmit    bool                      `json:"autoSubmit,omitempty"`
	Remark        string                    `json:"remark,omitempty"`
	Lines         []DraftRequisitionLineReq `json:"lines"`
}

// DraftRfqLineReq 跨模块创建询价单草稿的单行入参。
type DraftRfqLineReq struct {
	ItemID       uuid.UUID       `json:"itemId"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty"`
	RequiredDate *time.Time      `json:"requiredDate,omitempty"`
	Remark       string          `json:"remark,omitempty"`
}

// CreateRfqDraftReq 跨模块创建询价单草稿（供 plan 计划订单/齐套缺料投放调用）。
type CreateRfqDraftReq struct {
	BillDate    time.Time         `json:"billDate"`
	Title       string            `json:"title"`
	Deadline    *time.Time        `json:"deadline,omitempty"`
	SupplierIDs []uuid.UUID       `json:"supplierIds,omitempty"`
	Remark      string            `json:"remark,omitempty"`
	Lines       []DraftRfqLineReq `json:"lines"`
}

// DraftBillResult 跨模块创建草稿单据结果。
type DraftBillResult struct {
	BillID    uuid.UUID `json:"billId"`
	BillNo    string    `json:"billNo"`
	DocStatus string    `json:"docStatus"`
}

// RequisitionBrief 采购申请单有效性摘要（供缺料补采判断关联单据是否已删除/作废/关闭）。
type RequisitionBrief struct {
	ID        uuid.UUID `json:"id"`
	BillNo    string    `json:"billNo"`
	DocStatus string    `json:"docStatus"`
	Closed    bool      `json:"closed"`
}

// Service pur 对外服务接口（取价与候选聚合 + 跨模块草稿生成）。
type Service interface {
	// PriceCandidates 批量查询一批 (item_id, qty) 的全部有效候选供应商价格及未税/含税汇总方案。
	PriceCandidates(ctx context.Context, req PriceCandidatesReq) (*PriceCandidatesResp, error)
	// LookupBestPrice 按优先级（有效供应商价目表 -> 有效通用价目表 -> 历史订单价）为指定供应商+物料取价（不从基础资料带入参考采购价）。
	LookupBestPrice(ctx context.Context, supplierID, itemID uuid.UUID, qty decimal.Decimal, billDate time.Time) (*BestPriceResult, error)
	// CreateRequisitionDraft 跨模块生成采购申请单草稿（支持写入 bill_link 及可选自动提交）。
	CreateRequisitionDraft(ctx context.Context, req CreateRequisitionDraftReq) (*DraftBillResult, error)
	// RequisitionBriefs 批量查询仍存在的采购申请单（软删除的不返回），供上游判断关联单据是否失效。
	RequisitionBriefs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]RequisitionBrief, error)
}
