package types

import (
	"time"

	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type RequisitionQuery struct {
	BillNo           string
	DeptID           *uuid.UUID
	ApplicantID      *uuid.UUID
	ApplicantKeyword string
	WarehouseID      *uuid.UUID
	PurposeCode      string
	DocStatus        string
	ExecStatus       string
	Status           string
	Closed           *bool
	DateFrom         *time.Time
	DateTo           *time.Time
	Page             int
	PageSize         int
}

type RequisitionItemReq struct {
	ItemID       uuid.UUID       `json:"itemId" binding:"required"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty"`
	RequiredDate *time.Time      `json:"requiredDate"`
	Remark       string          `json:"remark"`
}

type SaveRequisitionReq struct {
	BillDate      time.Time            `json:"billDate"`
	DeptID        *uuid.UUID           `json:"deptId"`
	ApplicantID   *uuid.UUID           `json:"applicantId"`
	WarehouseID   *uuid.UUID           `json:"warehouseId"`
	PurposeCode   string               `json:"purposeCode"`
	RequiredDate  *time.Time           `json:"requiredDate"`
	SourceChannel string               `json:"sourceChannel"`
	Remark        string               `json:"remark"`
	Items         []RequisitionItemReq `json:"items" binding:"required,min=1"`
}

type SubmitRequisitionReq struct {
	Comment string `json:"comment"`
}

type CloseRequisitionReq struct {
	Reason string `json:"reason"`
}

type PushRequisitionLineReq struct {
	SrcLineID uuid.UUID       `json:"srcLineId" binding:"required"`
	Qty       decimal.Decimal `json:"qty"`
}

type PushRequisitionToOtherOutReq struct {
	WarehouseID uuid.UUID                `json:"warehouseId" binding:"required"`
	BillDate    *time.Time               `json:"billDate"`
	HandlerID   *uuid.UUID               `json:"handlerId"`
	Remark      string                   `json:"remark"`
	Lines       []PushRequisitionLineReq `json:"lines"`
}

// ==================== 出参 ====================

type RequisitionItemView struct {
	ID            uuid.UUID        `json:"id"`
	RequisitionID uuid.UUID        `json:"requisitionId"`
	LineNo        int              `json:"lineNo"`
	ItemID        uuid.UUID        `json:"itemId"`
	ItemCode      string           `json:"itemCode,omitempty"`
	ItemName      string           `json:"itemName,omitempty"`
	Spec          string           `json:"spec,omitempty"`
	UnitID        uuid.UUID        `json:"unitId"`
	UnitName      string           `json:"unitName,omitempty"`
	Qty           decimal.Decimal  `json:"qty"`
	LinkedQty     decimal.Decimal  `json:"linkedQty"`
	ExecutedQty   decimal.Decimal  `json:"executedQty"`
	RemainQty     decimal.Decimal  `json:"remainQty"`
	EstUnitCost   *decimal.Decimal `json:"estUnitCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	EstAmount     *decimal.Decimal `json:"estAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	RequiredDate  *time.Time       `json:"requiredDate,omitempty"`
	Closed        bool             `json:"closed"`
	Remark        string           `json:"remark"`
}

type RequisitionDownstreamDoc struct {
	TgtType   string          `json:"tgtType"`
	TgtID     uuid.UUID       `json:"tgtId"`
	TgtBillNo string          `json:"tgtBillNo"`
	TgtStatus string          `json:"tgtStatus"`
	Qty       decimal.Decimal `json:"qty"`
}

type RequisitionView struct {
	ID            uuid.UUID        `json:"id"`
	BillNo        string           `json:"billNo"`
	BillDate      time.Time        `json:"billDate"`
	DeptID        *uuid.UUID       `json:"deptId,omitempty"`
	DeptName      string           `json:"deptName,omitempty"`
	ApplicantID   *uuid.UUID       `json:"applicantId,omitempty"`
	ApplicantName string           `json:"applicantName,omitempty"`
	WarehouseID   *uuid.UUID       `json:"warehouseId,omitempty"`
	WhName        string           `json:"whName,omitempty"`
	PurposeCode   string           `json:"purposeCode"`
	RequiredDate  *time.Time       `json:"requiredDate,omitempty"`
	DocStatus     string           `json:"docStatus"`
	ExecStatus    string           `json:"execStatus"`
	Status        string           `json:"status"`
	StatusLabel   string           `json:"statusLabel"`
	StatusTag     string           `json:"statusTag"`
	Closed        bool             `json:"closed"`
	CloseReason   string           `json:"closeReason,omitempty"`
	SourceChannel string           `json:"sourceChannel"`
	TotalQty      decimal.Decimal  `json:"totalQty"`
	LinkedQty     decimal.Decimal  `json:"linkedQty"`
	ExecutedQty   decimal.Decimal  `json:"executedQty"`
	RemainQty     decimal.Decimal  `json:"remainQty"`
	EstAmount     *decimal.Decimal `json:"estAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Remark        string           `json:"remark"`
	Version       int              `json:"version"`
	WfInstanceID  *uuid.UUID       `json:"wfInstanceId,omitempty"`
	ApprovedAt    *time.Time       `json:"approvedAt,omitempty"`
	CreatedAt     time.Time        `json:"createdAt"`
	UpdatedAt     time.Time        `json:"updatedAt"`
}

type RequisitionDetailResp struct {
	RequisitionView
	CreatedByName  string                     `json:"createdByName,omitempty"`
	UpdatedByName  string                     `json:"updatedByName,omitempty"`
	ApprovedByName string                     `json:"approvedByName,omitempty"`
	Items          []RequisitionItemView      `json:"items"`
	DownstreamDocs []RequisitionDownstreamDoc `json:"downstreamDocs,omitempty"`
}

// RequisitionOptionsResp 领用申请专属下拉选项（聚合部门/人员/全部启用仓库/启用物料，供无仓权的普通员工提报申请）。
type RequisitionOptionsResp struct {
	Depts      []auditmeta.DeptOption `json:"depts"`
	Users      []auditmeta.UserOption `json:"users"`
	Warehouses []mdmapi.WarehouseInfo `json:"warehouses"`
	Items      []mdmapi.ItemOption    `json:"items"`
}

// RequisitionStockSummary 单据行实时库存摘要（仅数量、不含任何成本敏感字段）。
type RequisitionStockSummary struct {
	AvailableQty          decimal.Decimal `json:"availableQty"`
	OnHandQty             decimal.Decimal `json:"onHandQty"`
	ReservedQty           decimal.Decimal `json:"reservedQty"`
	InTransitQty          decimal.Decimal `json:"inTransitQty"`
	ExpectedInQty         decimal.Decimal `json:"expectedInQty"`
	ProjectedAvailableQty decimal.Decimal `json:"projectedAvailableQty"`
}
