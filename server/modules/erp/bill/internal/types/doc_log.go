package types

import (
	"time"

	"github.com/google/uuid"
)

// ==================== 入参 ====================

// ListDocLogsQuery 分页查询单据动作日志入参。
type ListDocLogsQuery struct {
	BillType string
	BillID   *uuid.UUID
	Page     int
	PageSize int
}

// ==================== 出参 ====================

// DocLogListItem 单据动作日志列表项。
type DocLogListItem struct {
	ID            uuid.UUID  `json:"id"`
	BillType      string     `json:"billType"`
	BillID        uuid.UUID  `json:"billId"`
	BillNo        string     `json:"billNo"`
	Action        string     `json:"action"`
	FromStatus    string     `json:"fromStatus"`
	ToStatus      string     `json:"toStatus"`
	SourceChannel string     `json:"sourceChannel"`
	OperatorID    *uuid.UUID `json:"operatorId,omitempty"`
	OperatorName  string     `json:"operatorName"`
	Comment       string     `json:"comment"`
	CreatedAt     time.Time  `json:"createdAt"`
}
