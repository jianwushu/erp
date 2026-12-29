package types

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type RequisitionQuery struct {
	BillNo           string
	DeptID           *uuid.UUID
	ApplicantID      *uuid.UUID
	ApplicantKeyword string
	DocStatus        string
	ExecStatus       string
	// ExecStage 按转单进度过滤（pending_order / partial_ordered / ordered）
	ExecStage string
	// Status 按统一状态过滤（见 erpkit/docstate.Status）
	Status   string
	Closed   *bool
	Page     int
	PageSize int
}

type RequisitionItemReq struct {
	ItemID              uuid.UUID       `json:"itemId" binding:"required"`
	UnitID              uuid.UUID       `json:"unitId"`
	Qty                 decimal.Decimal `json:"qty"`
	SuggestedSupplierID *uuid.UUID      `json:"suggestedSupplierId"`
	EstPrice            decimal.Decimal `json:"estPrice"`
	TaxRate             decimal.Decimal `json:"taxRate"`
	EstPriceWithTax     decimal.Decimal `json:"estPriceWithTax"`
	RequiredDate        *time.Time      `json:"requiredDate"`
	Remark              string          `json:"remark"`
}

type SaveRequisitionReq struct {
	BillDate      time.Time            `json:"billDate"`
	DeptID        *uuid.UUID           `json:"deptId"`
	ApplicantID   *uuid.UUID           `json:"applicantId"`
	RequiredDate  *time.Time           `json:"requiredDate"`
	TaxIncluded   bool                 `json:"taxIncluded"`
	SourceChannel string               `json:"sourceChannel"`
	Remark        string               `json:"remark"`
	Items         []RequisitionItemReq `json:"items" binding:"required,min=1"`
}

type CloseRequisitionReq struct {
	Reason string `json:"reason"`
}

// ==================== 出参 ====================

type RequisitionItemView struct {
	ID                    uuid.UUID        `json:"id"`
	RequisitionID         uuid.UUID        `json:"requisitionId"`
	LineNo                int              `json:"lineNo"`
	ItemID                uuid.UUID        `json:"itemId"`
	ItemCode              string           `json:"itemCode,omitempty"`
	ItemName              string           `json:"itemName,omitempty"`
	Spec                  string           `json:"spec,omitempty"`
	UnitID                uuid.UUID        `json:"unitId"`
	UnitName              string           `json:"unitName,omitempty"`
	Qty                   decimal.Decimal  `json:"qty"`
	LinkedQty             decimal.Decimal  `json:"linkedQty"`
	ExecutedQty           decimal.Decimal  `json:"executedQty"`
	SuggestedSupplierID   *uuid.UUID       `json:"suggestedSupplierId,omitempty"`
	SuggestedSupplierName string           `json:"suggestedSupplierName,omitempty"`
	EstPrice              *decimal.Decimal `json:"estPrice,omitempty" mask:"erp:field:pur_est_price" sens:"S2"`
	TaxRate               decimal.Decimal  `json:"taxRate"`
	EstPriceWithTax       *decimal.Decimal `json:"estPriceWithTax,omitempty" mask:"erp:field:pur_est_price" sens:"S2"`
	EstAmount             *decimal.Decimal `json:"estAmount,omitempty" mask:"erp:field:pur_est_price" sens:"S2"`
	EstAmountWithTax      *decimal.Decimal `json:"estAmountWithTax,omitempty" mask:"erp:field:pur_est_price" sens:"S2"`
	RequiredDate          *time.Time       `json:"requiredDate,omitempty"`
	Closed                bool             `json:"closed"`
	// ChangeStatus 变更状态：none 原始 / modify 变更 / cancel 取消（变更单新增行不反写申请单）。
	ChangeStatus string     `json:"changeStatus"`
	ChangeBillNo string     `json:"changeBillNo,omitempty"`
	ChangeSeq    int        `json:"changeSeq,omitempty"`
	ChangeAt     *time.Time `json:"changeAt,omitempty"`
	ChangeCount  int        `json:"changeCount"`
	Remark       string     `json:"remark"`
}

type RequisitionView struct {
	ID            uuid.UUID  `json:"id"`
	BillNo        string     `json:"billNo"`
	BillDate      time.Time  `json:"billDate"`
	DeptID        *uuid.UUID `json:"deptId,omitempty"`
	DeptName      string     `json:"deptName,omitempty"`
	ApplicantID   *uuid.UUID `json:"applicantId,omitempty"`
	ApplicantName string     `json:"applicantName,omitempty"`
	RequiredDate  *time.Time `json:"requiredDate,omitempty"`
	DocStatus     string     `json:"docStatus"`
	ExecStatus    string     `json:"execStatus"`
	// ExecStage 转单进度：pending_order(待下单) / partial_ordered(部分转单) / ordered(已转订单)
	ExecStage string `json:"execStage"`
	// Status 统一状态（只读投影）：draft/pending/rejected/approved/in_progress/done/closed/voided
	Status      string `json:"status"`
	StatusLabel string `json:"statusLabel"`
	StatusTag   string `json:"statusTag"`
	// LinkedQty 已转订单量（各行 linked_qty 之和，含草稿/审批中/已审核 PO）
	LinkedQty decimal.Decimal `json:"linkedQty"`
	// RemainQty 剩余可下推量（未关闭行 qty - linked_qty 之和）
	RemainQty decimal.Decimal `json:"remainQty"`
	// OrderedQty 已审核订单量（各行 executed_qty 之和，由 bill_link 在下游 PO 审核时反写）
	OrderedQty       decimal.Decimal  `json:"orderedQty"`
	Closed           bool             `json:"closed"`
	CloseReason      string           `json:"closeReason,omitempty"`
	SourceChannel    string           `json:"sourceChannel"`
	TotalQty         decimal.Decimal  `json:"totalQty"`
	EstAmount        *decimal.Decimal `json:"estAmount,omitempty" mask:"erp:field:pur_est_price" sens:"S2"`
	EstAmountWithTax *decimal.Decimal `json:"estAmountWithTax,omitempty" mask:"erp:field:pur_est_price" sens:"S2"`
	Remark           string           `json:"remark"`
	Version          int              `json:"version"`
	// Changed 该申请单是否被已审核的采购订单变更单反写过（列表标记）。
	Changed          bool       `json:"changed"`
	LastChangeBillNo string     `json:"lastChangeBillNo,omitempty"`
	LastChangeType   string     `json:"lastChangeType,omitempty"`
	ApprovedAt       *time.Time `json:"approvedAt,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
}

type RequisitionDetailResp struct {
	RequisitionView
	CreatedByName  string                `json:"createdByName,omitempty"`
	UpdatedByName  string                `json:"updatedByName,omitempty"`
	ApprovedByName string                `json:"approvedByName,omitempty"`
	Items          []RequisitionItemView `json:"items"`
}
