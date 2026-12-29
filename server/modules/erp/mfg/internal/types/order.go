package types

import (
	"time"

	mfgapi "base-admin/modules/erp/mfg/api"
	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type OrderQuery struct {
	BillNo      string
	DocStatus   string
	MfgStatus   string
	PlanTrackNo string
	ItemID      string
	// Status 按统一状态过滤（见 erpkit/docstate.Status）
	Status   string
	Page     int
	PageSize int
}

type OrderBomInput struct {
	BomItemID   *uuid.UUID      `json:"bomItemId"`
	ChildItemID uuid.UUID       `json:"childItemId" binding:"required"`
	UnitID      uuid.UUID       `json:"unitId"`
	QtyPer      decimal.Decimal `json:"qtyPer"`
	ScrapRate   decimal.Decimal `json:"scrapRate"`
	RequiredQty decimal.Decimal `json:"requiredQty"`
	IssueWhID   *uuid.UUID      `json:"issueWhId"`
	IsKey       bool            `json:"isKey"`
	Remark      string          `json:"remark"`
}

type SaveOrderReq struct {
	BillDate      time.Time       `json:"billDate"`
	ItemID        uuid.UUID       `json:"itemId" binding:"required"`
	BomID         *uuid.UUID      `json:"bomId"`
	UnitID        uuid.UUID       `json:"unitId"`
	PlanQty       decimal.Decimal `json:"planQty" binding:"required"`
	PlanStartDate *time.Time      `json:"planStartDate"`
	PlanEndDate   *time.Time      `json:"planEndDate"`
	PlanTrackNo   string          `json:"planTrackNo"`
	TargetWhID    *uuid.UUID      `json:"targetWhId"`
	OwnerID       *uuid.UUID      `json:"ownerId"`
	DeptID        *uuid.UUID      `json:"deptId"`
	Priority      int             `json:"priority"`
	SourceChannel string          `json:"sourceChannel"`
	SrcType       string          `json:"srcType"`
	SrcID         *uuid.UUID      `json:"srcId"`
	SrcLineID     *uuid.UUID      `json:"srcLineId"`
	Remark        string          `json:"remark"`
	Boms          []OrderBomInput `json:"boms"`
}

type ApplySubstituteReq struct {
	OrderBomID uuid.UUID `json:"orderBomId" binding:"required"`
	SubItemID  uuid.UUID `json:"subItemId" binding:"required"`
}

// CloseOrderCostReq 工单结案与最终成本核算入参。
type CloseOrderCostReq struct {
	Reason             string           `json:"reason"`
	ActualLaborCost    *decimal.Decimal `json:"actualLaborCost,omitempty"`
	ActualOverheadCost *decimal.Decimal `json:"actualOverheadCost,omitempty"`
}

// ==================== 出参 ====================

// BomRelatedDoc 用料行缺口已生成的关联单据（采购申请 / 下级生产订单）。
type BomRelatedDoc struct {
	DocType   string          `json:"docType"` // pur_requisition | mfg_order
	DocID     uuid.UUID       `json:"docId"`
	BillNo    string          `json:"billNo"`
	DocStatus string          `json:"docStatus"`
	Qty       decimal.Decimal `json:"qty"`
	Active    bool            `json:"active"` // 未删除、未作废、未关闭
}

type OrderBomView struct {
	ID            uuid.UUID       `json:"id"`
	OrderID       uuid.UUID       `json:"orderId"`
	LineNo        int             `json:"lineNo"`
	BomItemID     *uuid.UUID      `json:"bomItemId,omitempty"`
	ChildItemID   uuid.UUID       `json:"childItemId"`
	UnitID        uuid.UUID       `json:"unitId"`
	QtyPer        decimal.Decimal `json:"qtyPer"`
	ScrapRate     decimal.Decimal `json:"scrapRate"`
	RequiredQty   decimal.Decimal `json:"requiredQty"`
	ReservedQty   decimal.Decimal `json:"reservedQty"`
	IssuedQty     decimal.Decimal `json:"issuedQty"`
	ReturnedQty   decimal.Decimal `json:"returnedQty"`
	ShortageQty   decimal.Decimal `json:"shortageQty"`
	PrQty         decimal.Decimal `json:"prQty"`
	IssueWhID     *uuid.UUID      `json:"issueWhId,omitempty"`
	IsKey         bool            `json:"isKey"`
	IsSubstituted bool            `json:"isSubstituted"`
	OrigItemID    *uuid.UUID      `json:"origItemId,omitempty"`
	Remark        string          `json:"remark"`
	CreatedAt     time.Time       `json:"createdAt"`
	UpdatedAt     time.Time       `json:"updatedAt"`
	ItemCode      string          `json:"itemCode,omitempty"`
	ItemName      string          `json:"itemName,omitempty"`
	Spec          string          `json:"spec,omitempty"`
	Model         string          `json:"model,omitempty"`
	UnitName      string          `json:"unitName,omitempty"`
	SupplyType    string          `json:"supplyType"`
	OnHandQty     decimal.Decimal `json:"onHandQty"`
	AvailableQty  decimal.Decimal `json:"availableQty"`
	InTransitQty  decimal.Decimal `json:"inTransitQty"`
	PendingQty    decimal.Decimal `json:"pendingQty"`
	RelatedDocs   []BomRelatedDoc `json:"relatedDocs"`
	CoverFileID   *uuid.UUID      `json:"coverFileId,omitempty"`
	IssueWhName   string          `json:"issueWhName,omitempty"`
}

// OrderListItem 生产订单列表轻量项（仅含列表展示与行操作判断所需字段）。
type OrderListItem struct {
	ID              uuid.UUID               `json:"id"`
	BillNo          string                  `json:"billNo"`
	BillDate        time.Time               `json:"billDate"`
	ItemID          uuid.UUID               `json:"itemId"`
	ItemCode        string                  `json:"itemCode,omitempty"`
	ItemName        string                  `json:"itemName,omitempty"`
	Spec            string                  `json:"spec,omitempty"`
	UnitName        string                  `json:"unitName,omitempty"`
	BomVersion      string                  `json:"bomVersion"`
	PlanQty         decimal.Decimal         `json:"planQty"`
	CompletedQty    decimal.Decimal         `json:"completedQty"`
	ScrapQty        decimal.Decimal         `json:"scrapQty"`
	PlanStartDate   *time.Time              `json:"planStartDate,omitempty"`
	PlanEndDate     *time.Time              `json:"planEndDate,omitempty"`
	PlanTrackNo     string                  `json:"planTrackNo"`
	TargetWhID      *uuid.UUID              `json:"targetWhId,omitempty"`
	TargetWhName    string                  `json:"targetWhName,omitempty"`
	Priority        int                     `json:"priority"`
	DocStatus       string                  `json:"docStatus"`
	MfgStatus       string                  `json:"mfgStatus"`
	ExecStatus      string                  `json:"execStatus"`
	Closed          bool                    `json:"closed"`
	Status          string                  `json:"status"`
	StatusLabel     string                  `json:"statusLabel"`
	StatusTag       string                  `json:"statusTag"`
	SourceChannel   string                  `json:"sourceChannel"`
	StockLines      []mfgapi.OrderStockLine `json:"stockLines,omitempty"`
	EstTotalCost    *decimal.Decimal        `json:"estTotalCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualTotalCost *decimal.Decimal        `json:"actualTotalCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	RemainPickQty   decimal.Decimal         `json:"remainPickQty"`
	CreatedAt       time.Time               `json:"createdAt"`
}

type OrderView struct {
	ID             uuid.UUID       `json:"id"`
	BillNo         string          `json:"billNo"`
	BillDate       time.Time       `json:"billDate"`
	ItemID         uuid.UUID       `json:"itemId"`
	ItemCode       string          `json:"itemCode,omitempty"`
	ItemName       string          `json:"itemName,omitempty"`
	Spec           string          `json:"spec,omitempty"`
	Model          string          `json:"model,omitempty"`
	UnitName       string          `json:"unitName,omitempty"`
	BomID          *uuid.UUID      `json:"bomId,omitempty"`
	BomVersion     string          `json:"bomVersion"`
	BomCoverFileID *uuid.UUID      `json:"bomCoverFileId,omitempty"`
	UnitID         uuid.UUID       `json:"unitId"`
	PlanQty        decimal.Decimal `json:"planQty"`
	CompletedQty   decimal.Decimal `json:"completedQty"`
	ScrapQty       decimal.Decimal `json:"scrapQty"`
	PlanStartDate  *time.Time      `json:"planStartDate,omitempty"`
	PlanEndDate    *time.Time      `json:"planEndDate,omitempty"`
	PlanTrackNo    string          `json:"planTrackNo"`
	TargetWhID     *uuid.UUID      `json:"targetWhId,omitempty"`
	TargetWhName   string          `json:"targetWhName,omitempty"`
	OwnerID        *uuid.UUID      `json:"ownerId,omitempty"`
	OwnerName      string          `json:"ownerName,omitempty"`
	DeptID         *uuid.UUID      `json:"deptId,omitempty"`
	Priority       int             `json:"priority"`
	DocStatus      string          `json:"docStatus"`
	MfgStatus      string          `json:"mfgStatus"`
	ExecStatus     string          `json:"execStatus"`
	Closed         bool            `json:"closed"`
	// Status 统一状态（只读投影）：draft/pending/rejected/approved/in_progress/done/closed/voided
	Status             string                  `json:"status"`
	StatusLabel        string                  `json:"statusLabel"`
	StatusTag          string                  `json:"statusTag"`
	CloseReason        string                  `json:"closeReason,omitempty"`
	SourceChannel      string                  `json:"sourceChannel"`
	StockLines         []mfgapi.OrderStockLine `json:"stockLines,omitempty"`
	EstMaterialCost    *decimal.Decimal        `json:"estMaterialCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstLaborCost       *decimal.Decimal        `json:"estLaborCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstOverheadCost    *decimal.Decimal        `json:"estOverheadCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstTotalCost       *decimal.Decimal        `json:"estTotalCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstUnitCost        *decimal.Decimal        `json:"estUnitCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualMaterialCost *decimal.Decimal        `json:"actualMaterialCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualLaborCost    *decimal.Decimal        `json:"actualLaborCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualOverheadCost *decimal.Decimal        `json:"actualOverheadCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualTotalCost    *decimal.Decimal        `json:"actualTotalCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	ActualReceiptCost  *decimal.Decimal        `json:"actualReceiptCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark             string                  `json:"remark"`
	Version            int                     `json:"version"`
	RemainPickQty      decimal.Decimal         `json:"remainPickQty"`
	ApprovedAt         *time.Time              `json:"approvedAt,omitempty"`
	ReleasedAt         *time.Time              `json:"releasedAt,omitempty"`
	CreatedAt          time.Time               `json:"createdAt"`
	UpdatedAt          time.Time               `json:"updatedAt"`
}

type OrderDetailResp struct {
	OrderView
	auditmeta.Names
	Boms      []OrderBomView    `json:"boms"`
	Shortages []ShortageLogView `json:"shortages"`
}

type ReleaseResult struct {
	OrderID       uuid.UUID         `json:"orderId"`
	BillNo        string            `json:"billNo"`
	MfgStatus     string            `json:"mfgStatus"`
	ReserveMode   string            `json:"reserveMode"`
	ActionTaken   string            `json:"actionTaken,omitempty"`
	GeneratedPrID *uuid.UUID        `json:"generatedPrId,omitempty"`
	GeneratedPrNo string            `json:"generatedPrNo,omitempty"`
	Shortages     []ShortageLogView `json:"shortages,omitempty"`
}

type ShortageLogView struct {
	ID               uuid.UUID        `json:"id"`
	OrderID          uuid.UUID        `json:"orderId"`
	OrderBomID       uuid.UUID        `json:"orderBomId"`
	OrderBillNo      string           `json:"orderBillNo"`
	ItemID           uuid.UUID        `json:"itemId"`
	ItemCode         string           `json:"itemCode,omitempty"`
	ItemName         string           `json:"itemName,omitempty"`
	Spec             string           `json:"spec,omitempty"`
	UnitName         string           `json:"unitName,omitempty"`
	WarehouseID      *uuid.UUID       `json:"warehouseId,omitempty"`
	PlanTrackNo      string           `json:"planTrackNo"`
	RequiredQty      decimal.Decimal  `json:"requiredQty"`
	AvailableQty     decimal.Decimal  `json:"availableQty"`
	InTransitQty     decimal.Decimal  `json:"inTransitQty"`
	ShortageQty      decimal.Decimal  `json:"shortageQty"`
	PrQty            decimal.Decimal  `json:"prQty"`
	ActionTaken      string           `json:"actionTaken"`
	PrID             *uuid.UUID       `json:"prId,omitempty"`
	PrBillNo         string           `json:"prBillNo"`
	EstAmount        *decimal.Decimal `json:"estAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	EstAmountWithTax *decimal.Decimal `json:"estAmountWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Notified         bool             `json:"notified"`
	Resolved         bool             `json:"resolved"`
	ResolvedAt       *time.Time       `json:"resolvedAt,omitempty"`
	Remark           string           `json:"remark"`
	CreatedAt        time.Time        `json:"createdAt"`
}

type SubstituteCandidate struct {
	OrderBomID     uuid.UUID       `json:"orderBomId"`
	MainItemID     uuid.UUID       `json:"mainItemId"`
	MainItemCode   string          `json:"mainItemCode"`
	MainItemName   string          `json:"mainItemName"`
	ShortageQty    decimal.Decimal `json:"shortageQty"`
	SubItemID      uuid.UUID       `json:"subItemId"`
	SubItemCode    string          `json:"subItemCode"`
	SubItemName    string          `json:"subItemName"`
	SubSpec        string          `json:"subSpec"`
	SubUnitName    string          `json:"subUnitName"`
	ConversionRate decimal.Decimal `json:"conversionRate"`
	SubRequiredQty decimal.Decimal `json:"subRequiredQty"`
	SubAvailable   decimal.Decimal `json:"subAvailable"`
	Priority       int             `json:"priority"`
}
