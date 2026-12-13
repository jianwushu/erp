package api

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// QuickPlanFromSalesReq 销售一键“下达生产”快捷通道入参（docs/25 §5）。
type QuickPlanFromSalesReq struct {
	SourceType         string     `json:"sourceType" binding:"required"` // sal_order | sal_forecast | sal_opportunity
	SourceID           uuid.UUID  `json:"sourceId" binding:"required"`
	PlanStrategy       string     `json:"planStrategy"` // mto | mts，默认 mto
	DryRun             bool       `json:"dryRun"`       // true=仅预览不落库，false=落地并投放 MO/PR
	AutoCreateShortPR  bool       `json:"autoCreateShortPr"`
	AutoAuditMO        bool       `json:"autoAuditMo"`
	TargetWhID         *uuid.UUID `json:"targetWhId,omitempty"`
}

// QuickPlanOrderSummary 快捷通道生成的生产/采购单据摘要。
type QuickPlanOrderSummary struct {
	BillType  string          `json:"billType"`
	BillID    uuid.UUID       `json:"billId"`
	BillNo    string          `json:"billNo"`
	ItemID    uuid.UUID       `json:"itemId,omitempty"`
	ItemName  string          `json:"itemName,omitempty"`
	Qty       decimal.Decimal `json:"qty"`
	DocStatus string          `json:"docStatus"`
}

// QuickPlanFromSalesResp 销售一键“下达生产”结果（预览或落地）。
type QuickPlanFromSalesResp struct {
	DryRun          bool                    `json:"dryRun"`
	SourceType      string                  `json:"sourceType"`
	SourceID        uuid.UUID               `json:"sourceId"`
	SourceBillNo    string                  `json:"sourceBillNo"`
	PlanTrackNo     string                  `json:"planTrackNo"`
	MrpRunID        *uuid.UUID              `json:"mrpRunId,omitempty"`
	MakePlanCount   int                     `json:"makePlanCount"`
	BuyPlanCount    int                     `json:"buyPlanCount"`
	EstPurExclTax   *decimal.Decimal        `json:"estPurExclTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	EstPurInclTax   *decimal.Decimal        `json:"estPurInclTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	GeneratedOrders []QuickPlanOrderSummary `json:"generatedOrders,omitempty"`
}

// Service plan 计划管理对外契约。
type Service interface {
	QuickPlanFromSales(ctx context.Context, req QuickPlanFromSalesReq) (*QuickPlanFromSalesResp, error)
}
