package model

import (
	"database/sql/driver"
	"encoding/json"
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// 需求来源类型常量（对齐 docs/91 §6 plan_demand_type）。
const (
	DemandTypeSalOrder       = "sal_order"
	DemandTypeSalForecast    = "sal_forecast"
	DemandTypeSalOpportunity = "sal_opportunity"
	DemandTypeMfgComponent   = "mfg_component"
	DemandTypeSafetyStock    = "safety_stock"
	DemandTypeManual         = "manual"
)

// 计划策略常量（对齐 docs/91 §6 plan_strategy）。
const (
	StrategyMTO = "mto"
	StrategyMTS = "mts"
)

// 批量规则常量（对齐 docs/91 §6 plan_lot_rule）。
const (
	LotRuleLFL     = "lfl"
	LotRuleFixed   = "fixed"
	LotRuleMinMult = "min_mult"
)

// 计划订单状态常量（对齐 docs/91 §6 plan_order_status）。
const (
	PlanOrderSuggested = "suggested"
	PlanOrderConfirmed = "confirmed"
	PlanOrderReleased  = "released"
	PlanOrderCancelled = "cancelled"
)

// SourceDemandRef 溯源来源需求条目（存入 JSONB）。
type SourceDemandRef struct {
	DemandID     uuid.UUID       `json:"demandId"`
	DemandNo     string          `json:"demandNo"`
	DemandType   string          `json:"demandType"`
	SourceBillNo string          `json:"sourceBillNo,omitempty"`
	Qty          decimal.Decimal `json:"qty"`
}

type SourceDemandList []SourceDemandRef

func (s SourceDemandList) Value() (driver.Value, error) {
	if s == nil {
		return "[]", nil
	}
	b, err := json.Marshal(s)
	return string(b), err
}

func (s *SourceDemandList) Scan(val any) error {
	if val == nil {
		*s = nil
		return nil
	}
	var bytes []byte
	switch v := val.(type) {
	case []byte:
		bytes = v
	case string:
		bytes = []byte(v)
	}
	if len(bytes) == 0 {
		*s = nil
		return nil
	}
	return json.Unmarshal(bytes, s)
}

// PlanDemand 需求池（plan_demand）。
type PlanDemand struct {
	pgdb.BaseModel
	BillNo       string          `gorm:"type:varchar(64);not null" json:"billNo"`
	DemandType   string          `gorm:"type:varchar(32);not null" json:"demandType"`
	SourceType   string          `gorm:"type:varchar(40);not null;default:''" json:"sourceType"`
	SourceID     *uuid.UUID      `gorm:"type:uuid" json:"sourceId,omitempty"`
	SourceLineID *uuid.UUID      `gorm:"type:uuid" json:"sourceLineId,omitempty"`
	SourceBillNo string          `gorm:"type:varchar(64);not null;default:''" json:"sourceBillNo"`
	CustomerID   *uuid.UUID      `gorm:"type:uuid" json:"customerId,omitempty"`
	ItemID       uuid.UUID       `gorm:"type:uuid;not null;index" json:"itemId"`
	UnitID       uuid.UUID       `gorm:"type:uuid;not null" json:"unitId"`
	Qty          decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"qty"`
	ConsumedQty  decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"consumedQty"`
	NetQty       decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"netQty"`
	RequiredDate time.Time       `gorm:"type:date;not null" json:"requiredDate"`
	PlanStrategy string          `gorm:"type:varchar(16);not null;default:'mts'" json:"planStrategy"`
	PlanTrackNo  string          `gorm:"type:varchar(64);not null;default:''" json:"planTrackNo"`
	Priority     int             `gorm:"not null;default:5" json:"priority"`
	Status       string          `gorm:"type:varchar(20);not null;default:'open'" json:"status"` // open | planned | closed
	Remark       string          `gorm:"type:text;not null;default:''" json:"remark"`
}

func (PlanDemand) TableName() string { return "plan_demand" }

// PlanMrpRun MRP 运算批次记录（plan_mrp_run）。
type PlanMrpRun struct {
	ID          uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	RunNo       string     `gorm:"type:varchar(64);not null" json:"runNo"`
	RunMode     string     `gorm:"type:varchar(16);not null;default:'mts'" json:"runMode"` // mto | mts
	ScopeDesc   string     `gorm:"type:varchar(255);not null;default:''" json:"scopeDesc"`
	ParamsJSON  string     `gorm:"type:jsonb;not null;default:'{}'" json:"paramsJson"`
	Status      string     `gorm:"type:varchar(20);not null;default:'done'" json:"status"` // running | done | failed
	DemandCount int        `gorm:"not null;default:0" json:"demandCount"`
	OrderCount  int        `gorm:"not null;default:0" json:"orderCount"`
	MakeCount   int        `gorm:"not null;default:0" json:"makeCount"`
	BuyCount    int        `gorm:"not null;default:0" json:"buyCount"`
	DurationMs  int64      `gorm:"not null;default:0" json:"durationMs"`
	ErrorMsg    string     `gorm:"type:text;not null;default:''" json:"errorMsg"`
	StartedAt   time.Time  `json:"startedAt"`
	FinishedAt  *time.Time `json:"finishedAt,omitempty"`
	CreatedBy   *uuid.UUID `gorm:"type:uuid" json:"createdBy,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
}

func (PlanMrpRun) TableName() string { return "plan_mrp_run" }

func (m *PlanMrpRun) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = pgdb.NewID()
	}
	return nil
}

// PlanMrpDetail MRP 供需平衡过程明细（plan_mrp_detail）。
type PlanMrpDetail struct {
	ID             uuid.UUID        `gorm:"type:uuid;primaryKey" json:"id"`
	RunID          uuid.UUID        `gorm:"type:uuid;not null;index" json:"runId"`
	LLC            int              `gorm:"not null;default:0" json:"llc"`
	ItemID         uuid.UUID        `gorm:"type:uuid;not null;index" json:"itemId"`
	PlanStrategy   string           `gorm:"type:varchar(16);not null;default:'mts'" json:"planStrategy"`
	PlanTrackNo    string           `gorm:"type:varchar(64);not null;default:''" json:"planTrackNo"`
	SupplyType     string           `gorm:"type:varchar(20);not null;default:'buy'" json:"supplyType"`
	GrossQty       decimal.Decimal  `gorm:"type:numeric(20,6);not null;default:0" json:"grossQty"`
	AvailStockQty  decimal.Decimal  `gorm:"type:numeric(20,6);not null;default:0" json:"availStockQty"`
	ExpectedInQty  decimal.Decimal  `gorm:"type:numeric(20,6);not null;default:0" json:"expectedInQty"`
	ReservedQty    decimal.Decimal  `gorm:"type:numeric(20,6);not null;default:0" json:"reservedQty"`
	SafetyStockQty decimal.Decimal  `gorm:"type:numeric(20,6);not null;default:0" json:"safetyStockQty"`
	NetQty         decimal.Decimal  `gorm:"type:numeric(20,6);not null;default:0" json:"netQty"`
	PlannedQty     decimal.Decimal  `gorm:"type:numeric(20,6);not null;default:0" json:"plannedQty"`
	RequiredDate   time.Time        `gorm:"type:date;not null" json:"requiredDate"`
	SourceDemands  SourceDemandList `gorm:"type:jsonb;not null;default:'[]'" json:"sourceDemands"`
	CreatedAt      time.Time        `json:"createdAt"`
}

func (PlanMrpDetail) TableName() string { return "plan_mrp_detail" }

func (m *PlanMrpDetail) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = pgdb.NewID()
	}
	return nil
}

// PlanOrder 计划订单（plan_order：自制 make / 外购 buy）。
type PlanOrder struct {
	pgdb.BaseModel
	BillNo         string           `gorm:"type:varchar(64);not null" json:"billNo"`
	MrpRunID       *uuid.UUID       `gorm:"type:uuid;index" json:"mrpRunId,omitempty"`
	SupplyType     string           `gorm:"type:varchar(20);not null" json:"supplyType"` // make | buy
	ItemID         uuid.UUID        `gorm:"type:uuid;not null;index" json:"itemId"`
	BomID          *uuid.UUID       `gorm:"type:uuid" json:"bomId,omitempty"`
	UnitID         uuid.UUID        `gorm:"type:uuid;not null" json:"unitId"`
	Qty            decimal.Decimal  `gorm:"type:numeric(20,6);not null;default:0" json:"qty"`
	PlanStartDate  time.Time        `gorm:"type:date;not null" json:"planStartDate"`
	PlanEndDate    time.Time        `gorm:"type:date;not null" json:"planEndDate"`
	PlanStrategy   string           `gorm:"type:varchar(16);not null;default:'mts'" json:"planStrategy"`
	PlanTrackNo    string           `gorm:"type:varchar(64);not null;default:''" json:"planTrackNo"`
	Priority       int              `gorm:"not null;default:5" json:"priority"`
	Status         string           `gorm:"type:varchar(20);not null;default:'suggested'" json:"status"`
	TargetBillType string           `gorm:"type:varchar(40);not null;default:''" json:"targetBillType"`
	TargetBillID   *uuid.UUID       `gorm:"type:uuid" json:"targetBillId,omitempty"`
	TargetBillNo   string           `gorm:"type:varchar(64);not null;default:''" json:"targetBillNo"`
	SourceDemands  SourceDemandList `gorm:"type:jsonb;not null;default:'[]'" json:"sourceDemands"`
	Remark         string           `gorm:"type:text;not null;default:''" json:"remark"`
}

func (PlanOrder) TableName() string { return "plan_order" }
