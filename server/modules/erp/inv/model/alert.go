package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// InvAlertRule 库存预警规则配置表（inv_alert_rule）。
type InvAlertRule struct {
	pgdb.BaseModel
	RuleName         string     `gorm:"column:rule_name;size:120;not null" json:"ruleName"`
	AlertType        string     `gorm:"column:alert_type;size:24;not null" json:"alertType"`
	WarehouseID      *uuid.UUID `gorm:"column:warehouse_id;type:uuid" json:"warehouseId,omitempty"`
	CategoryID       *uuid.UUID `gorm:"column:category_id;type:uuid" json:"categoryId,omitempty"`
	ItemID           *uuid.UUID `gorm:"column:item_id;type:uuid" json:"itemId,omitempty"`
	IncludeInTransit bool       `gorm:"column:include_in_transit;not null;default:false" json:"includeInTransit"`
	NearExpiryDays   int        `gorm:"column:near_expiry_days;not null;default:30" json:"nearExpiryDays"`
	SlowMovingDays   int        `gorm:"column:slow_moving_days;not null;default:90" json:"slowMovingDays"`
	CooldownHours    int        `gorm:"column:cooldown_hours;not null;default:24" json:"cooldownHours"`
	Enabled          bool       `gorm:"column:enabled;not null;default:true" json:"enabled"`
	Remark           string     `gorm:"column:remark;size:255;not null" json:"remark"`
	Version          int        `gorm:"column:version;not null;default:1" json:"version"`
}

func (InvAlertRule) TableName() string { return "inv_alert_rule" }

// InvAlertLog 库存预警记录表（inv_alert_log，未解除前按 (warehouse_id, item_id, batch_id, alert_type) 去重）。
type InvAlertLog struct {
	ID            uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	RuleID        *uuid.UUID      `gorm:"column:rule_id;type:uuid" json:"ruleId,omitempty"`
	WarehouseID   uuid.UUID       `gorm:"column:warehouse_id;type:uuid;not null" json:"warehouseId"`
	ItemID        uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	BatchID       uuid.UUID       `gorm:"column:batch_id;type:uuid;not null" json:"batchId"`
	AlertType     string          `gorm:"column:alert_type;size:24;not null" json:"alertType"`
	Level         string          `gorm:"column:level;size:16;not null" json:"level"`
	Status        string          `gorm:"column:status;size:16;not null" json:"status"` // active | resolved
	CurrentQty    decimal.Decimal `gorm:"column:current_qty;type:numeric(20,6);not null" json:"currentQty"`
	ThresholdQty  decimal.Decimal `gorm:"column:threshold_qty;type:numeric(20,6);not null" json:"thresholdQty"`
	SuggestQty    decimal.Decimal `gorm:"column:suggest_qty;type:numeric(20,6);not null" json:"suggestQty"`
	Message       string          `gorm:"column:message;size:500;not null" json:"message"`
	FirstRaisedAt time.Time       `gorm:"column:first_raised_at;not null" json:"firstRaisedAt"`
	LastCheckedAt time.Time       `gorm:"column:last_checked_at;not null" json:"lastCheckedAt"`
	ResolvedAt    *time.Time      `gorm:"column:resolved_at" json:"resolvedAt,omitempty"`
	ResolvedBy    *uuid.UUID      `gorm:"column:resolved_by;type:uuid" json:"resolvedBy,omitempty"`
	ResolveRemark string          `gorm:"column:resolve_remark;size:255;not null" json:"resolveRemark"`
}

func (InvAlertLog) TableName() string { return "inv_alert_log" }
