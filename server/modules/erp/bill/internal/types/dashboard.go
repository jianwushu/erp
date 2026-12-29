package types

import "time"

// ==================== 出参 ====================

// DashboardSummary 供应链驾驶舱聚合响应。
type DashboardSummary struct {
	GeneratedAt    time.Time             `json:"generatedAt"`
	Modules        map[string]any        `json:"modules"`
	TotalAIDrafts  int64                 `json:"totalAiDrafts"`
	TotalPending   int64                 `json:"totalPending"`
	DeadOutbox     int64                 `json:"deadOutbox"`
	LatestReconcil *ReconcileLogListItem `json:"latestReconcile,omitempty"`
	RecentLogs     []DocLogListItem      `json:"recentLogs"`
}
