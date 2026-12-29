package types

import (
	"time"

	"github.com/google/uuid"
)

// ==================== 入参 ====================

// ListReconcileLogsQuery 分页查询历史对账记录入参。
type ListReconcileLogsQuery struct {
	Status      string `form:"status"`
	TriggerType string `form:"triggerType"`
	Page        int    `form:"page"`
	PageSize    int    `form:"pageSize"`
}

// ==================== 出参 ====================

// ReconcileLogListItem 对账历史列表轻量视图（不含明细大字段 items，详情通过单条查询按需加载）。
type ReconcileLogListItem struct {
	ID           uuid.UUID  `json:"id"`
	RunNo        string     `json:"runNo"`
	TriggerType  string     `json:"triggerType"`
	Status       string     `json:"status"`
	TotalChecks  int        `json:"totalChecks"`
	PassedChecks int        `json:"passedChecks"`
	DiffCount    int        `json:"diffCount"`
	DurationMs   int64      `json:"durationMs"`
	TriggeredBy  *uuid.UUID `json:"triggeredBy,omitempty"`
	StartedAt    time.Time  `json:"startedAt"`
	FinishedAt   time.Time  `json:"finishedAt"`
}
