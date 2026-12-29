package types

import (
	"time"

	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type ReturnQuery struct {
	BillNo    string
	OrderID   string
	DocStatus string
	Page      int
	PageSize  int
}

type ReturnItemReq struct {
	OrderBomID   *uuid.UUID      `json:"orderBomId"`
	ItemID       uuid.UUID       `json:"itemId" binding:"required"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty" binding:"required"`
	WarehouseID  uuid.UUID       `json:"warehouseId" binding:"required"`
	LocationID   *uuid.UUID      `json:"locationId"`
	BatchNo      string          `json:"batchNo"`
	SerialNos    []string        `json:"serialNos"`
	SerialPoolID *uuid.UUID      `json:"serialPoolId"`
	Remark       string          `json:"remark"`
}

type SaveReturnReq struct {
	BillDate      time.Time       `json:"billDate"`
	OrderID       uuid.UUID       `json:"orderId" binding:"required"`
	WarehouseID   *uuid.UUID      `json:"warehouseId"`
	ReturnType    string          `json:"returnType"` // surplus | defect
	ReturnReason  string          `json:"returnReason"`
	SourceChannel string          `json:"sourceChannel"`
	Remark        string          `json:"remark"`
	Items         []ReturnItemReq `json:"items" binding:"required,min=1"`
}

// ==================== 出参 ====================

type ReturnItemView struct {
	ID            uuid.UUID        `json:"id"`
	ReturnID      uuid.UUID        `json:"returnId"`
	LineNo        int              `json:"lineNo"`
	OrderID       uuid.UUID        `json:"orderId"`
	OrderBomID    *uuid.UUID       `json:"orderBomId,omitempty"`
	ItemID        uuid.UUID        `json:"itemId"`
	ItemCode      string           `json:"itemCode,omitempty"`
	ItemName      string           `json:"itemName,omitempty"`
	Spec          string           `json:"spec,omitempty"`
	TrackMode     string           `json:"trackMode,omitempty"`
	UnitID        uuid.UUID        `json:"unitId"`
	UnitName      string           `json:"unitName,omitempty"`
	Qty           decimal.Decimal  `json:"qty"`
	BaseQty       decimal.Decimal  `json:"baseQty"`
	WarehouseID   uuid.UUID        `json:"warehouseId"`
	WarehouseName string           `json:"warehouseName,omitempty"`
	LocationID    *uuid.UUID       `json:"locationId,omitempty"`
	LocationName  string           `json:"locationName,omitempty"`
	BatchNo       string           `json:"batchNo"`
	SerialNos     []string         `json:"serialNos,omitempty"`
	SerialPoolID  *uuid.UUID       `json:"serialPoolId,omitempty"`
	SerialCount   int              `json:"serialCount"`
	SerialPreview []string         `json:"serialPreview,omitempty"`
	CostUnitPrice *decimal.Decimal `json:"costUnitPrice,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	CostAmount    *decimal.Decimal `json:"costAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark        string           `json:"remark"`
}

// ReturnListItem 生产退料单列表轻量项。
type ReturnListItem struct {
	ID                   uuid.UUID        `json:"id"`
	BillNo               string           `json:"billNo"`
	BillDate             time.Time        `json:"billDate"`
	OrderID              uuid.UUID        `json:"orderId"`
	OrderBillNo          string           `json:"orderBillNo"`
	ReturnType           string           `json:"returnType"`
	ReturnReason         string           `json:"returnReason"`
	DocStatus            string           `json:"docStatus"`
	TotalQty             decimal.Decimal  `json:"totalQty"`
	TotalCostAmount      *decimal.Decimal `json:"totalCostAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark               string           `json:"remark"`
	CreatedAt            time.Time        `json:"createdAt"`
	CanUnaudit           bool             `json:"canUnaudit"`
	UnauditBlockedReason string           `json:"unauditBlockedReason,omitempty"`
}

type ReturnView struct {
	ID                   uuid.UUID        `json:"id"`
	BillNo               string           `json:"billNo"`
	BillDate             time.Time        `json:"billDate"`
	OrderID              uuid.UUID        `json:"orderId"`
	OrderBillNo          string           `json:"orderBillNo"`
	WarehouseID          *uuid.UUID       `json:"warehouseId,omitempty"`
	WarehouseName        string           `json:"warehouseName,omitempty"`
	ReturnType           string           `json:"returnType"`
	ReturnReason         string           `json:"returnReason"`
	PlanTrackNo          string           `json:"planTrackNo"`
	DocStatus            string           `json:"docStatus"`
	PostSeq              int              `json:"postSeq"`
	TotalQty             decimal.Decimal  `json:"totalQty"`
	TotalCostAmount      *decimal.Decimal `json:"totalCostAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark               string           `json:"remark"`
	ApprovedAt           *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt            time.Time        `json:"createdAt"`
	CanUnaudit           bool             `json:"canUnaudit"`
	UnauditBlockedReason string           `json:"unauditBlockedReason,omitempty"`
}

type ReturnDetailResp struct {
	ReturnView
	auditmeta.Names
	UpdatedAt time.Time        `json:"updatedAt"`
	Items     []ReturnItemView `json:"items"`
}
