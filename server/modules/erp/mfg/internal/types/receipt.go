package types

import (
	"time"

	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type ReceiptQuery struct {
	BillNo    string
	OrderID   string
	DocStatus string
	Page      int
	PageSize  int
}

type ReceiptItemReq struct {
	GoodQty      decimal.Decimal `json:"goodQty" binding:"required"`
	ScrapQty     decimal.Decimal `json:"scrapQty"`
	WarehouseID  uuid.UUID       `json:"warehouseId" binding:"required"`
	LocationID   *uuid.UUID      `json:"locationId"`
	BatchNo      string          `json:"batchNo"`
	SerialNos    string          `json:"serialNos"`
	SerialPoolID *uuid.UUID      `json:"serialPoolId"`
	Remark       string          `json:"remark"`
}

type SaveReceiptReq struct {
	BillDate      time.Time        `json:"billDate"`
	OrderID       uuid.UUID        `json:"orderId" binding:"required"`
	WarehouseID   *uuid.UUID       `json:"warehouseId"`
	SourceChannel string           `json:"sourceChannel"`
	Remark        string           `json:"remark"`
	Items         []ReceiptItemReq `json:"items" binding:"required,min=1"`
}

// ==================== 出参 ====================

type ReceiptItemView struct {
	ID            uuid.UUID        `json:"id"`
	ReceiptID     uuid.UUID        `json:"receiptId"`
	LineNo        int              `json:"lineNo"`
	OrderID       uuid.UUID        `json:"orderId"`
	ItemID        uuid.UUID        `json:"itemId"`
	ItemCode      string           `json:"itemCode,omitempty"`
	ItemName      string           `json:"itemName,omitempty"`
	Spec          string           `json:"spec,omitempty"`
	TrackMode     string           `json:"trackMode,omitempty"`
	UnitID        uuid.UUID        `json:"unitId"`
	UnitName      string           `json:"unitName,omitempty"`
	GoodQty       decimal.Decimal  `json:"goodQty"`
	ScrapQty      decimal.Decimal  `json:"scrapQty"`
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

// ReceiptListItem 生产完工入库单列表轻量项。
type ReceiptListItem struct {
	ID                   uuid.UUID        `json:"id"`
	BillNo               string           `json:"billNo"`
	BillDate             time.Time        `json:"billDate"`
	OrderID              uuid.UUID        `json:"orderId"`
	OrderBillNo          string           `json:"orderBillNo"`
	DocStatus            string           `json:"docStatus"`
	TotalGoodQty         decimal.Decimal  `json:"totalGoodQty"`
	TotalScrapQty        decimal.Decimal  `json:"totalScrapQty"`
	TotalCostAmount      *decimal.Decimal `json:"totalCostAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark               string           `json:"remark"`
	CreatedAt            time.Time        `json:"createdAt"`
	CanUnaudit           bool             `json:"canUnaudit"`
	UnauditBlockedReason string           `json:"unauditBlockedReason,omitempty"`
}

type ReceiptView struct {
	ID                   uuid.UUID        `json:"id"`
	BillNo               string           `json:"billNo"`
	BillDate             time.Time        `json:"billDate"`
	OrderID              uuid.UUID        `json:"orderId"`
	OrderBillNo          string           `json:"orderBillNo"`
	WarehouseID          *uuid.UUID       `json:"warehouseId,omitempty"`
	WarehouseName        string           `json:"warehouseName,omitempty"`
	PlanTrackNo          string           `json:"planTrackNo"`
	DocStatus            string           `json:"docStatus"`
	PostSeq              int              `json:"postSeq"`
	TotalGoodQty         decimal.Decimal  `json:"totalGoodQty"`
	TotalScrapQty        decimal.Decimal  `json:"totalScrapQty"`
	TotalCostAmount      *decimal.Decimal `json:"totalCostAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark               string           `json:"remark"`
	ApprovedAt           *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt            time.Time        `json:"createdAt"`
	CanUnaudit           bool             `json:"canUnaudit"`
	UnauditBlockedReason string           `json:"unauditBlockedReason,omitempty"`
}

type ReceiptDetailResp struct {
	ReceiptView
	auditmeta.Names
	UpdatedAt time.Time         `json:"updatedAt"`
	Items     []ReceiptItemView `json:"items"`
}

// ReceiptMaterialMatchLine 生产入库单对应的单条子件领料匹配明细。
type ReceiptMaterialMatchLine struct {
	OrderBomID       uuid.UUID       `json:"orderBomId"`
	LineNo           int             `json:"lineNo"`
	ChildItemID      uuid.UUID       `json:"childItemId"`
	ItemCode         string          `json:"itemCode,omitempty"`
	ItemName         string          `json:"itemName,omitempty"`
	Spec             string          `json:"spec,omitempty"`
	UnitID           uuid.UUID       `json:"unitId"`
	UnitName         string          `json:"unitName,omitempty"`
	QtyPer           decimal.Decimal `json:"qtyPer"`
	RequiredQty      decimal.Decimal `json:"requiredQty"`
	IssuedQty        decimal.Decimal `json:"issuedQty"`
	ReturnedQty      decimal.Decimal `json:"returnedQty"`
	NetIssuedQty     decimal.Decimal `json:"netIssuedQty"`
	ConsumedQty      decimal.Decimal `json:"consumedQty"`
	AvailablePickQty decimal.Decimal `json:"availablePickQty"`
	NeedQty          decimal.Decimal `json:"needQty"`
	ShortageQty      decimal.Decimal `json:"shortageQty"`
	Satisfied        bool            `json:"satisfied"`
}

// ReceiptMaterialMatchResp 生产入库匹配领取物料检查结果。
type ReceiptMaterialMatchResp struct {
	OrderID          uuid.UUID                  `json:"orderId"`
	OrderBillNo      string                     `json:"orderBillNo"`
	PlanQty          decimal.Decimal            `json:"planQty"`
	CompletedQty     decimal.Decimal            `json:"completedQty"`
	PendingGoodQty   decimal.Decimal            `json:"pendingGoodQty"`
	IncomingGoodQty  decimal.Decimal            `json:"incomingGoodQty"`
	HasBom           bool                       `json:"hasBom"`
	MaxReceivableQty decimal.Decimal            `json:"maxReceivableQty"`
	Satisfied        bool                       `json:"satisfied"`
	Lines            []ReceiptMaterialMatchLine `json:"lines"`
}
