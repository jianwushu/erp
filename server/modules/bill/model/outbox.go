package model

import (
	"time"

	"github.com/google/uuid"
)

// Outbox 状态常量。
const (
	OutboxPending = "pending"
	OutboxSent    = "sent"
	OutboxDead    = "dead"
)

// BillOutbox 可靠事件发件箱（bill_outbox）。
type BillOutbox struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	Topic       string    `gorm:"column:topic;size:64;not null" json:"topic"`
	Payload     JSONMap   `gorm:"column:payload;type:jsonb;not null" json:"payload"`
	Status      string    `gorm:"column:status;size:16;not null" json:"status"`
	RetryCount  int       `gorm:"column:retry_count;not null" json:"retryCount"`
	NextRetryAt time.Time `gorm:"column:next_retry_at;not null" json:"nextRetryAt"`
	LastError   string    `gorm:"column:last_error;type:text;not null" json:"lastError"`
	CreatedAt   time.Time `gorm:"column:created_at;not null" json:"createdAt"`
	UpdatedAt   time.Time `gorm:"column:updated_at;not null" json:"updatedAt"`
}

func (BillOutbox) TableName() string { return "bill_outbox" }

// BillOutboxConsumed Outbox 幂等消费记录（bill_outbox_consumed）。
type BillOutboxConsumed struct {
	ID         uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	EventID    uuid.UUID `gorm:"column:event_id;type:uuid;not null" json:"eventId"`
	Consumer   string    `gorm:"column:consumer;size:64;not null" json:"consumer"`
	ConsumedAt time.Time `gorm:"column:consumed_at;not null" json:"consumedAt"`
}

func (BillOutboxConsumed) TableName() string { return "bill_outbox_consumed" }
