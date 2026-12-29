package types

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

// BatchPushSourceAlloc 单条下游明细行对应的一个源单行分摊量（支持 N:1 合并行精确溯源与反审核撤销）。
type BatchPushSourceAlloc struct {
	SrcID     uuid.UUID       `json:"srcId" binding:"required"`
	SrcLineID uuid.UUID       `json:"srcLineId" binding:"required"`
	Qty       decimal.Decimal `json:"qty" binding:"required"`
}

// BatchPushLineReq 手动拆合单工作台提交的单条目标单明细行。
type BatchPushLineReq struct {
	ItemID       uuid.UUID              `json:"itemId"`
	UnitID       uuid.UUID              `json:"unitId"`
	Qty          decimal.Decimal        `json:"qty"`
	Price        decimal.Decimal        `json:"price"`
	TaxRate      decimal.Decimal        `json:"taxRate"`
	PriceWithTax decimal.Decimal        `json:"priceWithTax"`
	WarehouseID  *uuid.UUID             `json:"warehouseId"`
	ExpectedDate *time.Time             `json:"expectedDate"`
	BatchNo      string                 `json:"batchNo"`
	Remark       string                 `json:"remark"`
	Sources      []BatchPushSourceAlloc `json:"sources" binding:"required,min=1"`
}

// BatchPushTargetReq 手动拆合单工作台提交的单张目标单草稿。
type BatchPushTargetReq struct {
	SupplierID   *uuid.UUID         `json:"supplierId"`
	WarehouseID  *uuid.UUID         `json:"warehouseId"`
	BillDate     *time.Time         `json:"billDate"`
	ExpectedDate *time.Time         `json:"expectedDate"`
	Remark       string             `json:"remark"`
	Items        []BatchPushLineReq `json:"items" binding:"required,min=1"`
}

// BatchPushReq 批量拆合单下推请求（支持 1 对 1、1 拆 N、N 合 1 及混合拆合单，单事务原子执行）。
type BatchPushReq struct {
	Targets []BatchPushTargetReq `json:"targets" binding:"required,min=1"`
}

// ==================== 出参 ====================

// BatchPushBillSummary 单张生成的下游草稿单摘要。
type BatchPushBillSummary struct {
	ID          uuid.UUID       `json:"id"`
	BillNo      string          `json:"billNo"`
	DocStatus   string          `json:"docStatus"`
	SupplierID  *uuid.UUID      `json:"supplierId,omitempty"`
	WarehouseID *uuid.UUID      `json:"warehouseId,omitempty"`
	LineCount   int             `json:"lineCount"`
	TotalQty    decimal.Decimal `json:"totalQty"`
}

// BatchPushResp 批量拆合单响应。
type BatchPushResp struct {
	Bills []BatchPushBillSummary `json:"bills"`
}
