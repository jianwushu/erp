package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// InvPeriodBalance 库存月结期末余额快照表（inv_period_balance）。
type InvPeriodBalance struct {
	ID          uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	Year        int             `gorm:"column:year;not null" json:"year"`
	Month       int             `gorm:"column:month;not null" json:"month"`
	WarehouseID uuid.UUID       `gorm:"column:warehouse_id;type:uuid;not null" json:"warehouseId"`
	ItemID      uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	BeginQty    decimal.Decimal `gorm:"column:begin_qty;type:numeric(20,6);not null" json:"beginQty"`
	BeginAmount decimal.Decimal `gorm:"column:begin_amount;type:numeric(20,2);not null" json:"beginAmount"`
	InQty       decimal.Decimal `gorm:"column:in_qty;type:numeric(20,6);not null" json:"inQty"`
	InAmount    decimal.Decimal `gorm:"column:in_amount;type:numeric(20,2);not null" json:"inAmount"`
	OutQty      decimal.Decimal `gorm:"column:out_qty;type:numeric(20,6);not null" json:"outQty"`
	OutAmount   decimal.Decimal `gorm:"column:out_amount;type:numeric(20,2);not null" json:"outAmount"`
	EndQty      decimal.Decimal `gorm:"column:end_qty;type:numeric(20,6);not null" json:"endQty"`
	EndAmount   decimal.Decimal `gorm:"column:end_amount;type:numeric(20,2);not null" json:"endAmount"`
	AvgCost     decimal.Decimal `gorm:"column:avg_cost;type:numeric(20,6);not null" json:"avgCost"`
	ClosedAt    time.Time       `gorm:"column:closed_at;not null" json:"closedAt"`
	ClosedBy    *uuid.UUID      `gorm:"column:closed_by;type:uuid" json:"closedBy,omitempty"`
}

func (InvPeriodBalance) TableName() string { return "inv_period_balance" }
