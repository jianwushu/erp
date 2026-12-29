package types

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

// BatchPushPickSourceAlloc 领料行来源 BOM 分摊量。
type BatchPushPickSourceAlloc struct {
	SrcID     uuid.UUID       `json:"srcId" binding:"required"`
	SrcLineID uuid.UUID       `json:"srcLineId" binding:"required"`
	Qty       decimal.Decimal `json:"qty" binding:"required"`
}

// BatchPushPickLineReq 单条领料明细行。
type BatchPushPickLineReq struct {
	WarehouseID *uuid.UUID                 `json:"warehouseId"`
	Remark      string                     `json:"remark"`
	Sources     []BatchPushPickSourceAlloc `json:"sources" binding:"required,min=1"`
}

// BatchPushPickTargetReq 单张生产领料草稿。
type BatchPushPickTargetReq struct {
	WarehouseID *uuid.UUID             `json:"warehouseId"`
	BillDate    *time.Time             `json:"billDate"`
	Remark      string                 `json:"remark"`
	Items       []BatchPushPickLineReq `json:"items" binding:"required,min=1"`
}

// BatchPushPickReq 生产工单手动拆单下推领料请求（单事务生成 1~N 张领料草稿）。
type BatchPushPickReq struct {
	Targets []BatchPushPickTargetReq `json:"targets" binding:"required,min=1"`
}

// ==================== 出参 ====================

// BatchPushPickBillSummary 生成的领料草稿摘要。
type BatchPushPickBillSummary struct {
	ID        uuid.UUID       `json:"id"`
	BillNo    string          `json:"billNo"`
	DocStatus string          `json:"docStatus"`
	LineCount int             `json:"lineCount"`
	TotalQty  decimal.Decimal `json:"totalQty"`
}

// BatchPushPickResp 批量拆单领料响应。
type BatchPushPickResp struct {
	Bills []BatchPushPickBillSummary `json:"bills"`
}
