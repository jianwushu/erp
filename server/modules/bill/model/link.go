package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// BillLink 单据行级关系（bill_link）。
type BillLink struct {
	ID        uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	SrcType   string          `gorm:"column:src_type;size:40;not null" json:"srcType"`
	SrcID     uuid.UUID       `gorm:"column:src_id;type:uuid;not null" json:"srcId"`
	SrcLineID uuid.UUID       `gorm:"column:src_line_id;type:uuid;not null" json:"srcLineId"`
	TgtType   string          `gorm:"column:tgt_type;size:40;not null" json:"tgtType"`
	TgtID     uuid.UUID       `gorm:"column:tgt_id;type:uuid;not null" json:"tgtId"`
	TgtLineID uuid.UUID       `gorm:"column:tgt_line_id;type:uuid;not null" json:"tgtLineId"`
	Qty       decimal.Decimal `gorm:"column:qty;type:numeric(20,6);not null" json:"qty"`
	RuleCode  string          `gorm:"column:rule_code;size:64;not null" json:"ruleCode"`
	TgtStatus string          `gorm:"column:tgt_status;size:16;not null" json:"tgtStatus"`
	// CountQty 该关系是否计入上游行 linked_qty / executed_qty 并参与超额校验。
	// false 表示仅用于全链路追溯（如采购订单→采购订单变更单：变更不消耗订单数量）。
	// 注意：此处禁止声明 `default:true`，否则 GORM 插入时会把零值 false 替换成标签默认值 true，
	// 使 TraceOnly（仅追溯）关系被误算进上游行已关联数量，导致下推报“超出下推上限”。
	CountQty bool `gorm:"column:count_qty;not null" json:"countQty"`
	CreatedBy *uuid.UUID      `gorm:"column:created_by;type:uuid" json:"createdBy,omitempty"`
	CreatedAt time.Time       `gorm:"column:created_at;not null" json:"createdAt"`
	UpdatedAt time.Time       `gorm:"column:updated_at;not null" json:"updatedAt"`
}

func (BillLink) TableName() string { return "bill_link" }
