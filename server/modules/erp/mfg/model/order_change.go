package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// MfgOrderChange 生产订单变更单主表（支持改计划产量、开完工日期与增改 BOM 用料，审核后联动预扣与齐套率）。
type MfgOrderChange struct {
	pgdb.BaseModel
	BillNo           string               `gorm:"column:bill_no;type:varchar(40);not null" json:"billNo"`
	BillDate         time.Time            `gorm:"column:bill_date;type:date;not null" json:"billDate"`
	OrderID          uuid.UUID            `gorm:"column:order_id;type:uuid;not null" json:"orderId"`
	OrderBillNo      string               `gorm:"column:order_bill_no;type:varchar(40);not null;default:''" json:"orderBillNo"`
	ItemID           uuid.UUID            `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	ChangeSeq        int                  `gorm:"column:change_seq;not null;default:1" json:"changeSeq"`
	ChangeReason     string               `gorm:"column:change_reason;type:varchar(500);not null;default:''" json:"changeReason"`
	DocStatus        string               `gorm:"column:doc_status;type:varchar(16);not null;default:'draft'" json:"docStatus"`
	OldPlanQty       decimal.Decimal      `gorm:"column:old_plan_qty;type:numeric(20,6);not null;default:0" json:"oldPlanQty"`
	NewPlanQty       decimal.Decimal      `gorm:"column:new_plan_qty;type:numeric(20,6);not null;default:0" json:"newPlanQty"`
	CompletedQty     decimal.Decimal      `gorm:"column:completed_qty;type:numeric(20,6);not null;default:0" json:"completedQty"`
	OldPlanStartDate *time.Time           `gorm:"column:old_plan_start_date;type:date" json:"oldPlanStartDate,omitempty"`
	NewPlanStartDate *time.Time           `gorm:"column:new_plan_start_date;type:date" json:"newPlanStartDate,omitempty"`
	OldPlanEndDate   *time.Time           `gorm:"column:old_plan_end_date;type:date" json:"oldPlanEndDate,omitempty"`
	NewPlanEndDate   *time.Time           `gorm:"column:new_plan_end_date;type:date" json:"newPlanEndDate,omitempty"`
	Remark           string               `gorm:"column:remark;type:varchar(500);not null;default:''" json:"remark"`
	Version          int                  `gorm:"column:version;not null;default:1" json:"version"`
	ApprovedBy       *uuid.UUID           `gorm:"column:approved_by;type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt       *time.Time           `gorm:"column:approved_at;type:timestamptz" json:"approvedAt,omitempty"`
	Items            []MfgOrderChangeItem `gorm:"foreignKey:ChangeID" json:"items,omitempty"`
}

func (MfgOrderChange) TableName() string { return "mfg_order_change" }

// MfgOrderChangeItem 生产订单变更单 BOM 用料明细行。
type MfgOrderChangeItem struct {
	ID             uuid.UUID       `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	ChangeID       uuid.UUID       `gorm:"column:change_id;type:uuid;not null" json:"changeId"`
	LineNo         int             `gorm:"column:line_no;not null" json:"lineNo"`
	ChangeType     string          `gorm:"column:change_type;type:varchar(16);not null;default:'modify'" json:"changeType"` // modify | add
	OrderBomID     *uuid.UUID      `gorm:"column:order_bom_id;type:uuid" json:"orderBomId,omitempty"`
	ChildItemID    uuid.UUID       `gorm:"column:child_item_id;type:uuid;not null" json:"childItemId"`
	UnitID         uuid.UUID       `gorm:"column:unit_id;type:uuid;not null" json:"unitId"`
	OldRequiredQty decimal.Decimal `gorm:"column:old_required_qty;type:numeric(20,6);not null;default:0" json:"oldRequiredQty"`
	NewRequiredQty decimal.Decimal `gorm:"column:new_required_qty;type:numeric(20,6);not null;default:0" json:"newRequiredQty"`
	IssuedQty      decimal.Decimal `gorm:"column:issued_qty;type:numeric(20,6);not null;default:0" json:"issuedQty"`
	OldIssueWhID   *uuid.UUID      `gorm:"column:old_issue_wh_id;type:uuid" json:"oldIssueWhId,omitempty"`
	NewIssueWhID   *uuid.UUID      `gorm:"column:new_issue_wh_id;type:uuid" json:"newIssueWhId,omitempty"`
	Remark         string          `gorm:"column:remark;type:varchar(255);not null;default:''" json:"remark"`
}

func (MfgOrderChangeItem) TableName() string { return "mfg_order_change_item" }
