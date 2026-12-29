package model

import (
	"time"

	"github.com/google/uuid"
)

// BillDocLog 单据动作日志（bill_doc_log）。
type BillDocLog struct {
	ID            uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	BillType      string     `gorm:"column:bill_type;size:40;not null" json:"billType"`
	BillID        uuid.UUID  `gorm:"column:bill_id;type:uuid;not null" json:"billId"`
	BillNo        string     `gorm:"column:bill_no;size:40;not null" json:"billNo"`
	Action        string     `gorm:"column:action;size:24;not null" json:"action"`
	FromStatus    string     `gorm:"column:from_status;size:16;not null" json:"fromStatus"`
	ToStatus      string     `gorm:"column:to_status;size:16;not null" json:"toStatus"`
	SourceChannel string     `gorm:"column:source_channel;size:16;not null" json:"sourceChannel"`
	OperatorID    *uuid.UUID `gorm:"column:operator_id;type:uuid" json:"operatorId,omitempty"`
	OperatorName  string     `gorm:"column:operator_name;size:64;not null" json:"operatorName"`
	Comment       string     `gorm:"column:comment;size:500;not null" json:"comment"`
	CreatedAt     time.Time  `gorm:"column:created_at;not null" json:"createdAt"`
}

func (BillDocLog) TableName() string { return "bill_doc_log" }
