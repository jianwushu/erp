package types

import (
	"time"

	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type PickQuery struct {
	BillNo    string
	OrderID   string
	DocStatus string
	Page      int
	PageSize  int
}

type PickItemReq struct {
	OrderBomID   *uuid.UUID      `json:"orderBomId"`
	ItemID       uuid.UUID       `json:"itemId" binding:"required"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty" binding:"required"`
	WarehouseID  uuid.UUID       `json:"warehouseId" binding:"required"`
	LocationID   *uuid.UUID      `json:"locationId"`
	BatchNo      string          `json:"batchNo"`
	SerialNos    string          `json:"serialNos"`
	SerialPoolID *uuid.UUID      `json:"serialPoolId"`
	Remark       string          `json:"remark"`
}

type SavePickReq struct {
	BillDate      time.Time       `json:"billDate"`
	OrderID       uuid.UUID       `json:"orderId" binding:"required"`
	WarehouseID   *uuid.UUID      `json:"warehouseId"`
	PickType      string          `json:"pickType"` // kit | line | over
	KitQty        decimal.Decimal `json:"kitQty"`
	OverReason    string          `json:"overReason"`
	SourceChannel string          `json:"sourceChannel"`
	Remark        string          `json:"remark"`
	Items         []PickItemReq   `json:"items" binding:"required,min=1"`
}

// ==================== 出参 ====================

type KitPickSuggestion struct {
	OrderBomID   uuid.UUID       `json:"orderBomId"`
	ItemID       uuid.UUID       `json:"itemId"`
	ItemCode     string          `json:"itemCode"`
	ItemName     string          `json:"itemName"`
	Spec         string          `json:"spec"`
	TrackMode    string          `json:"trackMode"`
	UnitID       uuid.UUID       `json:"unitId"`
	UnitName     string          `json:"unitName"`
	WarehouseID  *uuid.UUID      `json:"warehouseId,omitempty"`
	RequiredQty  decimal.Decimal `json:"requiredQty"`
	IssuedQty    decimal.Decimal `json:"issuedQty"`
	RemainingQty decimal.Decimal `json:"remainingQty"`
	SuggestQty   decimal.Decimal `json:"suggestQty"`
}

type PickItemView struct {
	ID            uuid.UUID        `json:"id"`
	PickID        uuid.UUID        `json:"pickId"`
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
	OverQty       decimal.Decimal  `json:"overQty"`
	WarehouseID   uuid.UUID        `json:"warehouseId"`
	WarehouseName string           `json:"warehouseName,omitempty"`
	LocationID    *uuid.UUID       `json:"locationId,omitempty"`
	LocationName  string           `json:"locationName,omitempty"`
	BatchNo       string           `json:"batchNo"`
	SerialNos     string           `json:"serialNos"`
	SerialPoolID  *uuid.UUID       `json:"serialPoolId,omitempty"`
	SerialCount   int              `json:"serialCount"`
	SerialPreview []string         `json:"serialPreview,omitempty"`
	CostUnitPrice *decimal.Decimal `json:"costUnitPrice,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	CostAmount    *decimal.Decimal `json:"costAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark        string           `json:"remark"`
}

// PickListItem 生产领料单列表轻量项。
type PickListItem struct {
	ID                   uuid.UUID        `json:"id"`
	BillNo               string           `json:"billNo"`
	BillDate             time.Time        `json:"billDate"`
	OrderID              uuid.UUID        `json:"orderId"`
	OrderBillNo          string           `json:"orderBillNo"`
	PickType             string           `json:"pickType"`
	IsOverPick           bool             `json:"isOverPick"`
	OverReason           string           `json:"overReason"`
	DocStatus            string           `json:"docStatus"`
	TotalQty             decimal.Decimal  `json:"totalQty"`
	TotalCostAmount      *decimal.Decimal `json:"totalCostAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	RemainReturnQty      decimal.Decimal  `json:"remainReturnQty"`
	RemainReceiptQty     decimal.Decimal  `json:"remainReceiptQty"`
	Remark               string           `json:"remark"`
	CreatedAt            time.Time        `json:"createdAt"`
	CanUnaudit           bool             `json:"canUnaudit"`
	UnauditBlockedReason string           `json:"unauditBlockedReason,omitempty"`
}

type PickView struct {
	ID                   uuid.UUID        `json:"id"`
	BillNo               string           `json:"billNo"`
	BillDate             time.Time        `json:"billDate"`
	OrderID              uuid.UUID        `json:"orderId"`
	OrderBillNo          string           `json:"orderBillNo"`
	WarehouseID          *uuid.UUID       `json:"warehouseId,omitempty"`
	WarehouseName        string           `json:"warehouseName,omitempty"`
	PickType             string           `json:"pickType"`
	KitQty               decimal.Decimal  `json:"kitQty"`
	IsOverPick           bool             `json:"isOverPick"`
	OverReason           string           `json:"overReason"`
	PlanTrackNo          string           `json:"planTrackNo"`
	DocStatus            string           `json:"docStatus"`
	PostSeq              int              `json:"postSeq"`
	TotalQty             decimal.Decimal  `json:"totalQty"`
	TotalCostAmount      *decimal.Decimal `json:"totalCostAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	RemainReturnQty      decimal.Decimal  `json:"remainReturnQty"`
	RemainReceiptQty     decimal.Decimal  `json:"remainReceiptQty"`
	Remark               string           `json:"remark"`
	ApprovedAt           *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt            time.Time        `json:"createdAt"`
	CanUnaudit           bool             `json:"canUnaudit"`
	UnauditBlockedReason string           `json:"unauditBlockedReason,omitempty"`
}

type PickDetailResp struct {
	PickView
	auditmeta.Names
	UpdatedAt time.Time      `json:"updatedAt"`
	Items     []PickItemView `json:"items"`
}
