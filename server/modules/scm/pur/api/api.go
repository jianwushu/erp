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

	// 采购发运状态常量（对齐 docstate 发运族）
	ShipStatusPending   = "pending"
	ShipStatusShipped   = "shipped"
	ShipStatusDelivered = "delivered"
	ShipStatusCancelled = "cancelled"

	// 运费承担方常量
	FreightPayerSupplier = "supplier"
	FreightPayerBuyer    = "buyer"
)

// PriceCandidateLineReq 单个物料的候选价查询入参。
type PriceCandidateLineReq struct {
	ItemID   uuid.UUID       `json:"itemId"`
	Qty      decimal.Decimal `json:"qty"`
	BillDate *time.Time      `json:"billDate,omitempty"`
}

// PriceCandidatesReq 批量查询物料候选供应商价格（供 PR 询比价与成本视图调用）。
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

// CreateRequisitionDraftReq 跨模块创建采购申请草稿（供 mfg 缺料补采 / MCP 调用）。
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

// ReceiptLineOption 采购入库单明细精简只读选项（供 QMS IQC 关联来料明细，不含价格等敏感列）。
type ReceiptLineOption struct {
	ID          uuid.UUID       `json:"id"`
	LineNo      int             `json:"lineNo"`
	ItemID      uuid.UUID       `json:"itemId"`
	ItemCode    string          `json:"itemCode"`
	ItemName    string          `json:"itemName"`
	UnitName    string          `json:"unitName,omitempty"`
	BatchNo     string          `json:"batchNo,omitempty"`
	Qty         decimal.Decimal `json:"qty"`
	NeedInspect bool            `json:"needInspect"`
}

// ReceiptInspectLine 采购入库单待检物料明细（供质量模块在入库审核前校验放行状态）。
type ReceiptInspectLine struct {
	LineNo   int
	ItemID   uuid.UUID
	ItemCode string
	ItemName string
	BatchNo  string
	Qty      decimal.Decimal
}

// ReceiptInspectGuard 采购入库单审核前的来料检验守卫（由 QMS 模块注册，避免 scm -> qms 循环依赖）。
type ReceiptInspectGuard func(ctx context.Context, receiptID uuid.UUID, receiptNo string, lines []ReceiptInspectLine) error

// ReceiptOption 采购入库单精简只读选项（供 QMS IQC 关联来料单，不含价格等敏感列）。
type ReceiptOption struct {
	ID           uuid.UUID           `json:"id"`
	BillNo       string              `json:"billNo"`
	SupplierID   uuid.UUID           `json:"supplierId"`
	SupplierCode string              `json:"supplierCode,omitempty"`
	SupplierName string              `json:"supplierName,omitempty"`
	DocStatus    string              `json:"docStatus"`
	Lines        []ReceiptLineOption `json:"lines,omitempty"`
}

// Service pur 对外服务接口（取价与候选聚合 + 跨模块草稿生成 + 精简只读选项）。
type Service interface {
	// PriceCandidates 批量查询一批 (item_id, qty) 的全部有效候选供应商价格及未税/含税汇总方案。
	PriceCandidates(ctx context.Context, req PriceCandidatesReq) (*PriceCandidatesResp, error)
	// LookupBestPrice 按优先级（有效供应商价目表 -> 有效通用价目表 -> 历史订单价）为指定供应商+物料取价（不从基础资料带入参考采购价）。
	LookupBestPrice(ctx context.Context, supplierID, itemID uuid.UUID, qty decimal.Decimal, billDate time.Time) (*BestPriceResult, error)
	// CreateRequisitionDraft 跨模块生成采购申请单草稿（支持写入 bill_link 及可选自动提交）。
	CreateRequisitionDraft(ctx context.Context, req CreateRequisitionDraftReq) (*DraftBillResult, error)
	// RequisitionBriefs 批量查询仍存在的采购申请单（软删除的不返回），供上游判断关联单据是否失效。
	RequisitionBriefs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]RequisitionBrief, error)
	// ListReceiptOptions 精简只读采购入库单列表（供 QMS IQC 等业务模块下拉选择，不含价格等敏感字段）。
	ListReceiptOptions(ctx context.Context, keyword string, limit int) ([]ReceiptOption, error)
	// GetReceiptOption 查询单张采购入库单及其明细的精简只读选项（供 QMS IQC 选单带出物料/批次/数量）。
	GetReceiptOption(ctx context.Context, id uuid.UUID) (*ReceiptOption, error)
	// RegisterReceiptInspectGuard 注册采购入库单审核前的来料检验守卫（供 QMS 模块装配时接入）。
	RegisterReceiptInspectGuard(guard ReceiptInspectGuard)
}
