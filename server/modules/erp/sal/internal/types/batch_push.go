package types

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

// BatchPushSourceAlloc 单条销售出库明细行对应的来源销售订单行分摊量（支持 N:1 合并行精确溯源与反审核撤销）。
type BatchPushSourceAlloc struct {
	SrcID     uuid.UUID       `json:"srcId" binding:"required"`
	SrcLineID uuid.UUID       `json:"srcLineId" binding:"required"`
	Qty       decimal.Decimal `json:"qty" binding:"required"`
}

// BatchPushOutboundLineReq 工作台提交的单条出库明细行。
type BatchPushOutboundLineReq struct {
	ItemID       uuid.UUID              `json:"itemId"`
	UnitID       uuid.UUID              `json:"unitId"`
	Qty          decimal.Decimal        `json:"qty"`
	Price        decimal.Decimal        `json:"price"`
	TaxRate      decimal.Decimal        `json:"taxRate"`
	PriceWithTax decimal.Decimal        `json:"priceWithTax"`
	WarehouseID  *uuid.UUID             `json:"warehouseId"`
	BatchNo      string                 `json:"batchNo"`
	Remark       string                 `json:"remark"`
	Sources      []BatchPushSourceAlloc `json:"sources" binding:"required,min=1"`
}

// BatchPushOutboundTargetReq 工作台提交的单张销售出库草稿。
type BatchPushOutboundTargetReq struct {
	WarehouseID *uuid.UUID                 `json:"warehouseId"`
	BillDate    *time.Time                 `json:"billDate"`
	Remark      string                     `json:"remark"`
	Items       []BatchPushOutboundLineReq `json:"items" binding:"required,min=1"`
}

// BatchPushOutboundReq 批量拆合单下推销售出库请求。
type BatchPushOutboundReq struct {
	Targets []BatchPushOutboundTargetReq `json:"targets" binding:"required,min=1"`
}

// ==================== 出参 ====================

// BatchPushBillSummary 单张生成的下游草稿摘要。
type BatchPushBillSummary struct {
	ID          uuid.UUID       `json:"id"`
	BillNo      string          `json:"billNo"`
	DocStatus   string          `json:"docStatus"`
	CustomerID  *uuid.UUID      `json:"customerId,omitempty"`
	WarehouseID *uuid.UUID      `json:"warehouseId,omitempty"`
	LineCount   int             `json:"lineCount"`
	TotalQty    decimal.Decimal `json:"totalQty"`
}

// BatchPushResp 批量拆合单响应。
type BatchPushResp struct {
	Bills []BatchPushBillSummary `json:"bills"`
}
