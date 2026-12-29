package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// MfgOrder 生产订单主表（mfg_order）。
type MfgOrder struct {
	pgdb.BaseModel
	BillNo             string          `gorm:"type:varchar(64);not null" json:"billNo"`
	BillDate           time.Time       `gorm:"type:date;not null" json:"billDate"`
	ItemID             uuid.UUID       `gorm:"type:uuid;not null;index" json:"itemId"`
	BomID              *uuid.UUID      `gorm:"type:uuid" json:"bomId,omitempty"`
	BomVersion         string          `gorm:"type:varchar(32);not null;default:''" json:"bomVersion"`
	BomCoverFileID     *uuid.UUID      `gorm:"type:uuid" json:"bomCoverFileId,omitempty"`
	UnitID             uuid.UUID       `gorm:"type:uuid;not null" json:"unitId"`
	PlanQty            decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"planQty"`
	CompletedQty       decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"completedQty"`
	ScrapQty           decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"scrapQty"`
	PlanStartDate      *time.Time      `gorm:"type:date" json:"planStartDate,omitempty"`
	PlanEndDate        *time.Time      `gorm:"type:date" json:"planEndDate,omitempty"`
	PlanTrackNo        string          `gorm:"type:varchar(64);not null;default:''" json:"planTrackNo"`
	TargetWhID         *uuid.UUID      `gorm:"type:uuid" json:"targetWhId,omitempty"`
	OwnerID            *uuid.UUID      `gorm:"type:uuid" json:"ownerId,omitempty"`
	DeptID             *uuid.UUID      `gorm:"type:uuid" json:"deptId,omitempty"`
	Priority           int             `gorm:"not null;default:5" json:"priority"`
	DocStatus          string          `gorm:"type:varchar(20);not null;default:'draft'" json:"docStatus"`
	MfgStatus          string          `gorm:"type:varchar(20);not null;default:'planned'" json:"mfgStatus"`
	ExecStatus         string          `gorm:"type:varchar(20);not null;default:'none'" json:"execStatus"`
	Closed             bool            `gorm:"not null;default:false" json:"closed"`
	ClosedBy           *uuid.UUID      `gorm:"type:uuid" json:"closedBy,omitempty"`
	ClosedAt           *time.Time      `json:"closedAt,omitempty"`
	CloseReason        string          `gorm:"type:text;not null;default:''" json:"closeReason"`
	SourceChannel      string          `gorm:"type:varchar(20);not null;default:'manual'" json:"sourceChannel"`
	SrcType            string          `gorm:"type:varchar(40);not null;default:''" json:"srcType"`
	SrcID              *uuid.UUID      `gorm:"type:uuid" json:"srcId,omitempty"`
	SrcLineID          *uuid.UUID      `gorm:"type:uuid" json:"srcLineId,omitempty"`
	// KittingRate / ShortageCount 为存量兼容列：已停止计算、写入与展示，准备状态由前台按实时库存推导。
	KittingRate        decimal.Decimal `gorm:"type:numeric(7,4);not null;default:0" json:"kittingRate,omitempty"`
	ShortageCount      int             `gorm:"not null;default:0" json:"shortageCount,omitempty"`
	EstMaterialCost    decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"estMaterialCost"`
	EstLaborCost       decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"estLaborCost"`
	EstOverheadCost    decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"estOverheadCost"`
	EstTotalCost       decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"estTotalCost"`
	EstUnitCost        decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"estUnitCost"`
	ActualMaterialCost decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"actualMaterialCost"`
	ActualLaborCost    decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"actualLaborCost"`
	ActualOverheadCost decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"actualOverheadCost"`
	ActualTotalCost    decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"actualTotalCost"`
	ActualReceiptCost  decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"actualReceiptCost"`
	Remark             string          `gorm:"type:text;not null;default:''" json:"remark"`
	Version            int             `gorm:"not null;default:1" json:"version"`
	WfInstanceID       *uuid.UUID      `gorm:"column:wf_instance_id;type:uuid" json:"wfInstanceId,omitempty"`
	ApprovedBy         *uuid.UUID      `gorm:"type:uuid" json:"approvedBy,omitempty"`
	ApprovedAt         *time.Time      `json:"approvedAt,omitempty"`
	ReleasedBy         *uuid.UUID      `gorm:"type:uuid" json:"releasedBy,omitempty"`
	ReleasedAt         *time.Time      `json:"releasedAt,omitempty"`
	Boms               []MfgOrderBom   `gorm:"foreignKey:OrderID;references:ID" json:"boms,omitempty"`
}

func (MfgOrder) TableName() string { return "mfg_order" }

// MfgOrderBom 生产订单用料明细表（mfg_order_bom）。
type MfgOrderBom struct {
	ID            uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	OrderID       uuid.UUID       `gorm:"type:uuid;not null;index" json:"orderId"`
	LineNo        int             `gorm:"not null;default:1" json:"lineNo"`
	BomItemID     *uuid.UUID      `gorm:"type:uuid" json:"bomItemId,omitempty"`
	ChildItemID   uuid.UUID       `gorm:"type:uuid;not null;index" json:"childItemId"`
	UnitID        uuid.UUID       `gorm:"type:uuid;not null" json:"unitId"`
	QtyPer        decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"qtyPer"`
	ScrapRate     decimal.Decimal `gorm:"type:numeric(7,4);not null;default:0" json:"scrapRate"`
	RequiredQty   decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"requiredQty"`
	ReservedQty   decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"reservedQty"`
	IssuedQty     decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"issuedQty"`
	ReturnedQty   decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"returnedQty"`
	ShortageQty   decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"shortageQty"`
	PrQty         decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"prQty"`
	IssueWhID     *uuid.UUID      `gorm:"type:uuid" json:"issueWhId,omitempty"`
	IsKey         bool            `gorm:"not null;default:false" json:"isKey"`
	IsSubstituted bool            `gorm:"not null;default:false" json:"isSubstituted"`
	OrigItemID    *uuid.UUID      `gorm:"type:uuid" json:"origItemId,omitempty"`
	Remark        string          `gorm:"type:text;not null;default:''" json:"remark"`
	CreatedAt     time.Time       `json:"createdAt"`
	UpdatedAt     time.Time       `json:"updatedAt"`
}

func (MfgOrderBom) TableName() string { return "mfg_order_bom" }

func (m *MfgOrderBom) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = pgdb.NewID()
	}
	return nil
}

// MfgShortageLog 生产缺料记录与补采跟踪表（mfg_shortage_log）。
type MfgShortageLog struct {
	ID               uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	OrderID          uuid.UUID       `gorm:"type:uuid;not null;index" json:"orderId"`
	OrderBomID       uuid.UUID       `gorm:"type:uuid;not null;index" json:"orderBomId"`
	OrderBillNo      string          `gorm:"type:varchar(64);not null;default:''" json:"orderBillNo"`
	ItemID           uuid.UUID       `gorm:"type:uuid;not null;index" json:"itemId"`
	WarehouseID      *uuid.UUID      `gorm:"type:uuid" json:"warehouseId,omitempty"`
	PlanTrackNo      string          `gorm:"type:varchar(64);not null;default:''" json:"planTrackNo"`
	RequiredQty      decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"requiredQty"`
	AvailableQty     decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"availableQty"`
	InTransitQty     decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"inTransitQty"`
	ShortageQty      decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"shortageQty"`
	PrQty            decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"prQty"`
	ActionTaken      string          `gorm:"type:varchar(24);not null;default:'notify'" json:"actionTaken"`
	PrID             *uuid.UUID      `gorm:"type:uuid" json:"prId,omitempty"`
	PrBillNo         string          `gorm:"type:varchar(64);not null;default:''" json:"prBillNo"`
	EstAmount        decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"estAmount"`
	EstAmountWithTax decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0" json:"estAmountWithTax"`
	Notified         bool            `gorm:"not null;default:false" json:"notified"`
	Resolved         bool            `gorm:"not null;default:false" json:"resolved"`
	ResolvedAt       *time.Time      `json:"resolvedAt,omitempty"`
	Remark           string          `gorm:"type:text;not null;default:''" json:"remark"`
	CreatedAt        time.Time       `json:"createdAt"`
	UpdatedAt        time.Time       `json:"updatedAt"`
}

func (MfgShortageLog) TableName() string { return "mfg_shortage_log" }

func (m *MfgShortageLog) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = pgdb.NewID()
	}
	return nil
}
