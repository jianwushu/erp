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

// CreateOrderDraftReq 跨模块生成生产订单草稿入参（供销售一键下达生产 / 子件补产 / MCP 调用）。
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
	TraceOnly     bool            `json:"traceOnly,omitempty"`
	AutoAudit     bool            `json:"autoAudit,omitempty"`
	Remark        string          `json:"remark,omitempty"`
}

// CreateOrderDraftResp 跨模块生成生产订单结果。
type CreateOrderDraftResp struct {
	OrderID    uuid.UUID        `json:"orderId"`
	BillNo     string           `json:"billNo"`
	DocStatus  string           `json:"docStatus"`
	MfgStatus  string           `json:"mfgStatus"`
	StockLines []OrderStockLine `json:"stockLines,omitempty"`
}

// OrderStockLine 生产订单用料行的实时库存快照（缺料由前台按需求 − 可用 − 本单已预扣计算）。
type OrderStockLine struct {
	OrderBomID   uuid.UUID       `json:"orderBomId"`
	ItemID       uuid.UUID       `json:"itemId"`
	NeedQty      decimal.Decimal `json:"needQty"`
	AvailableQty decimal.Decimal `json:"availableQty"`
	ReservedQty  decimal.Decimal `json:"reservedQty"`
}

// Service mfg 生产管理对外契约。
type Service interface {
	CreateOrderDraft(ctx context.Context, req CreateOrderDraftReq) (*CreateOrderDraftResp, error)
}
