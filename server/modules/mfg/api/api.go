package api

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Outbox 事件主题常量（对齐 docs/90-附录/91-术语与编码字典.md §8）。
const (
	TopicOrderShortage = "mfg.order.shortage"
)

// CreateOrderDraftReq 跨模块生成生产订单草稿入参（供 plan 计划投放 / 销售一键下达生产调用）。
type CreateOrderDraftReq struct {
	BillDate      time.Time       `json:"billDate"`
	ItemID        uuid.UUID       `json:"itemId"`
	BomID         *uuid.UUID      `json:"bomId,omitempty"`
	UnitID        uuid.UUID       `json:"unitId"`
	PlanQty       decimal.Decimal `json:"planQty"`
	PlanStartDate *time.Time      `json:"planStartDate,omitempty"`
	PlanEndDate   *time.Time      `json:"planEndDate,omitempty"`
	TargetWhID    *uuid.UUID      `json:"targetWhId,omitempty"`
	PlanTrackNo   string          `json:"planTrackNo,omitempty"`
	Priority      int             `json:"priority,omitempty"`
	SourceChannel string          `json:"sourceChannel,omitempty"`
	SrcType       string          `json:"srcType,omitempty"`
	SrcID         *uuid.UUID      `json:"srcId,omitempty"`
	SrcLineID     *uuid.UUID      `json:"srcLineId,omitempty"`
	RuleCode      string          `json:"ruleCode,omitempty"`
	AutoAudit     bool            `json:"autoAudit,omitempty"`
	Remark        string          `json:"remark,omitempty"`
}

// CreateOrderDraftResp 跨模块生成生产订单结果。
type CreateOrderDraftResp struct {
	OrderID       uuid.UUID       `json:"orderId"`
	BillNo        string          `json:"billNo"`
	DocStatus     string          `json:"docStatus"`
	MfgStatus     string          `json:"mfgStatus"`
	KittingRate   decimal.Decimal `json:"kittingRate"`
	ShortageCount int             `json:"shortageCount"`
}

// PreviewReq 生产任务动态预览入参（POST /api/v1/mfg/preview，纯读无落库）。
type PreviewReq struct {
	ItemID        uuid.UUID       `json:"itemId" binding:"required"`
	BomID         *uuid.UUID      `json:"bomId,omitempty"`
	PlanQty       decimal.Decimal `json:"planQty" binding:"required"`
	PlanStartDate *time.Time      `json:"planStartDate,omitempty"`
	PlanEndDate   *time.Time      `json:"planEndDate,omitempty"`
	PlanTrackNo   string          `json:"planTrackNo,omitempty"`
}

// PreviewMaterialLine 生产预览单行物料齐套与成本明细。
type PreviewMaterialLine struct {
	BomItemID            uuid.UUID        `json:"bomItemId"`
	ChildItemID          uuid.UUID        `json:"childItemId"`
	ItemCode             string           `json:"itemCode"`
	ItemName             string           `json:"itemName"`
	Spec                 string           `json:"spec"`
	UnitName             string           `json:"unitName"`
	SupplyType           string           `json:"supplyType"`
	CoverFileID          *uuid.UUID       `json:"coverFileId,omitempty"`
	IsKey                bool             `json:"isKey"`
	RequiredQty          decimal.Decimal  `json:"requiredQty"`
	AvailableQty         decimal.Decimal  `json:"availableQty"`
	ExpectedInQty        decimal.Decimal  `json:"expectedInQty"`
	ShortageQty          decimal.Decimal  `json:"shortageQty"`
	StockUnitCost        *decimal.Decimal `json:"stockUnitCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	PurUnitPrice         *decimal.Decimal `json:"purUnitPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate              decimal.Decimal  `json:"taxRate"`
	PurUnitPriceWithTax  *decimal.Decimal `json:"purUnitPriceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LineCostExclTax      *decimal.Decimal `json:"lineCostExclTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	LineCostInclTax      *decimal.Decimal `json:"lineCostInclTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ShortagePurExclTax   *decimal.Decimal `json:"shortagePurExclTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ShortagePurInclTax   *decimal.Decimal `json:"shortagePurInclTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LeadTimeDays         int              `json:"leadTimeDays"`
}

// PreviewCostPlan 缺口采购三套成本方案（最低价 / 推荐供应商 / 历史均价）。
type PreviewCostPlan struct {
	Amount        *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxAmount     *decimal.Decimal `json:"taxAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	AmountWithTax *decimal.Decimal `json:"amountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
}

// PreviewAlert 预览诊断预警条目。
type PreviewAlert struct {
	Level   string `json:"level"` // info | warning | error
	Message string `json:"message"`
}

// PreviewResp 生产任务动态预览响应（对齐 docs/15 §2.3）。
type PreviewResp struct {
	ItemID              uuid.UUID             `json:"itemId"`
	ItemCode            string                `json:"itemCode"`
	ItemName            string                `json:"itemName"`
	BomID               *uuid.UUID            `json:"bomId,omitempty"`
	BomCode             string                `json:"bomCode,omitempty"`
	BomVersion          string                `json:"bomVersion,omitempty"`
	BomCoverFileID      *uuid.UUID            `json:"bomCoverFileId,omitempty"`
	PlanQty             decimal.Decimal       `json:"planQty"`
	TotalMaterialCount  int                   `json:"totalMaterialCount"`
	ReadyMaterialCount  int                   `json:"readyMaterialCount"`
	ShortageCount       int                   `json:"shortageCount"`
	KittingRate         decimal.Decimal       `json:"kittingRate"`
	MaxBuildableQty     decimal.Decimal       `json:"maxBuildableQty"`
	MaterialCostExclTax *decimal.Decimal      `json:"materialCostExclTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	MaterialCostInclTax *decimal.Decimal      `json:"materialCostInclTax,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstLaborCost        *decimal.Decimal      `json:"estLaborCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstOverheadCost     *decimal.Decimal      `json:"estOverheadCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstTotalCost        *decimal.Decimal      `json:"estTotalCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstUnitCost         *decimal.Decimal      `json:"estUnitCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	LowestPurPlan       PreviewCostPlan       `json:"lowestPurPlan"`
	RecommendedPurPlan  PreviewCostPlan       `json:"recommendedPurPlan"`
	ReferencePurPlan    PreviewCostPlan       `json:"referencePurPlan"`
	EstDeliveryDate     string                `json:"estDeliveryDate"`
	MaxPurLeadDays      int                   `json:"maxPurLeadDays"`
	ProdLeadDays        int                   `json:"prodLeadDays"`
	Lines               []PreviewMaterialLine `json:"lines"`
	Alerts              []PreviewAlert        `json:"alerts"`
}

// Service mfg 生产管理对外契约（供 plan/fin/mcp 跨模块调用）。
type Service interface {
	CreateOrderDraft(ctx context.Context, req CreateOrderDraftReq) (*CreateOrderDraftResp, error)
	Preview(ctx context.Context, req PreviewReq) (*PreviewResp, error)
}
