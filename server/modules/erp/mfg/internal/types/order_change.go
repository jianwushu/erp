package types

import (
	"time"

	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type OrderChangeQuery struct {
	OrderID     *uuid.UUID
	OrderBillNo string
	DocStatus   string
	Page        int
	PageSize    int
}

type OrderChangeItemReq struct {
	ChangeType     string          `json:"changeType"` // modify | add
	OrderBomID     *uuid.UUID      `json:"orderBomId"`
	ChildItemID    uuid.UUID       `json:"childItemId"`
	UnitID         uuid.UUID       `json:"unitId"`
	NewRequiredQty decimal.Decimal `json:"newRequiredQty"`
	NewIssueWhID   *uuid.UUID      `json:"newIssueWhId"`
	Remark         string          `json:"remark"`
}

type SaveOrderChangeReq struct {
	OrderID          uuid.UUID            `json:"orderId"`
	BillDate         *time.Time           `json:"billDate"`
	ChangeReason     string               `json:"changeReason"`
	NewPlanQty       decimal.Decimal      `json:"newPlanQty"`
	NewPlanStartDate *time.Time           `json:"newPlanStartDate"`
	NewPlanEndDate   *time.Time           `json:"newPlanEndDate"`
	Remark           string               `json:"remark"`
	Items            []OrderChangeItemReq `json:"items"`
}

// ==================== 出参 ====================

// OrderChangeListItem 生产订单变更单列表轻量项。
type OrderChangeListItem struct {
	ID           uuid.UUID       `json:"id"`
	BillNo       string          `json:"billNo"`
	BillDate     string          `json:"billDate"`
	OrderID      uuid.UUID       `json:"orderId"`
	OrderBillNo  string          `json:"orderBillNo"`
	ItemID       uuid.UUID       `json:"itemId"`
	ItemCode     string          `json:"itemCode,omitempty"`
	ItemName     string          `json:"itemName,omitempty"`
	ChangeSeq    int             `json:"changeSeq"`
	ChangeReason string          `json:"changeReason"`
	DocStatus    string          `json:"docStatus"`
	OldPlanQty   decimal.Decimal `json:"oldPlanQty"`
	NewPlanQty   decimal.Decimal `json:"newPlanQty"`
	CompletedQty decimal.Decimal `json:"completedQty"`
	ApprovedAt   *time.Time      `json:"approvedAt,omitempty"`
	CreatedAt    time.Time       `json:"createdAt"`
}

type OrderChangeView struct {
	ID               uuid.UUID       `json:"id"`
	BillNo           string          `json:"billNo"`
	BillDate         string          `json:"billDate"`
	OrderID          uuid.UUID       `json:"orderId"`
	OrderBillNo      string          `json:"orderBillNo"`
	ItemID           uuid.UUID       `json:"itemId"`
	ItemCode         string          `json:"itemCode,omitempty"`
	ItemName         string          `json:"itemName,omitempty"`
	ChangeSeq        int             `json:"changeSeq"`
	ChangeReason     string          `json:"changeReason"`
	DocStatus        string          `json:"docStatus"`
	OldPlanQty       decimal.Decimal `json:"oldPlanQty"`
	NewPlanQty       decimal.Decimal `json:"newPlanQty"`
	CompletedQty     decimal.Decimal `json:"completedQty"`
	OldPlanStartDate string          `json:"oldPlanStartDate,omitempty"`
	NewPlanStartDate string          `json:"newPlanStartDate,omitempty"`
	OldPlanEndDate   string          `json:"oldPlanEndDate,omitempty"`
	NewPlanEndDate   string          `json:"newPlanEndDate,omitempty"`
	Remark           string          `json:"remark"`
	ApprovedAt       *time.Time      `json:"approvedAt,omitempty"`
	CreatedAt        time.Time       `json:"createdAt"`
}

type OrderChangeItemView struct {
	ID             uuid.UUID       `json:"id"`
	LineNo         int             `json:"lineNo"`
	ChangeType     string          `json:"changeType"`
	OrderBomID     *uuid.UUID      `json:"orderBomId,omitempty"`
	ChildItemID    uuid.UUID       `json:"childItemId"`
	ChildItemCode  string          `json:"childItemCode,omitempty"`
	ChildItemName  string          `json:"childItemName,omitempty"`
	Spec           string          `json:"spec,omitempty"`
	UnitID         uuid.UUID       `json:"unitId"`
	UnitName       string          `json:"unitName,omitempty"`
	OldRequiredQty decimal.Decimal `json:"oldRequiredQty"`
	NewRequiredQty decimal.Decimal `json:"newRequiredQty"`
	IssuedQty      decimal.Decimal `json:"issuedQty"`
	OldIssueWhID   *uuid.UUID      `json:"oldIssueWhId,omitempty"`
	OldIssueWhName string          `json:"oldIssueWhName,omitempty"`
	NewIssueWhID   *uuid.UUID      `json:"newIssueWhId,omitempty"`
	NewIssueWhName string          `json:"newIssueWhName,omitempty"`
	Remark         string          `json:"remark"`
}

type OrderChangeDetailResp struct {
	OrderChangeView
	auditmeta.Names
	UpdatedAt time.Time             `json:"updatedAt"`
	Items     []OrderChangeItemView `json:"items"`
}
