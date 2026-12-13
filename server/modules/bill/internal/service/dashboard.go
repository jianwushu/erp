package service

import (
	"context"
	"sort"
	"strings"
	"time"

	"base-admin/modules/bill/api"
	"base-admin/modules/bill/model"
	"base-admin/pkg/appkit/pgdb"
)

// RegisterDashboardProvider 注册业务模块驾驶舱指标提供者。
func (s *Service) RegisterDashboardProvider(name string, provider api.DashboardProvider) {
	if strings.TrimSpace(name) == "" || provider == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dashProviders == nil {
		s.dashProviders = make(map[string]api.DashboardProvider)
	}
	s.dashProviders[name] = provider
}

// DashboardSummary 供应链驾驶舱聚合响应。
type DashboardSummary struct {
	GeneratedAt    time.Time              `json:"generatedAt"`
	Modules        map[string]any         `json:"modules"`
	TotalAIDrafts  int64                  `json:"totalAiDrafts"`
	TotalPending   int64                  `json:"totalPending"`
	DeadOutbox     int64                  `json:"deadOutbox"`
	LatestReconcil *api.ReconcileReport   `json:"latestReconcile,omitempty"`
	RecentLogs     []model.BillDocLog     `json:"recentLogs"`
}

// GetDashboard 聚合各已注册业务模块的驾驶舱指标与单据中台状态。
func (s *Service) GetDashboard(ctx context.Context) (*DashboardSummary, error) {
	s.mu.RLock()
	names := make([]string, 0, len(s.dashProviders))
	for name := range s.dashProviders {
		names = append(names, name)
	}
	sort.Strings(names)
	providers := make([]struct {
		name string
		fn   api.DashboardProvider
	}, 0, len(names))
	for _, name := range names {
		providers = append(providers, struct {
			name string
			fn   api.DashboardProvider
		}{name: name, fn: s.dashProviders[name]})
	}
	s.mu.RUnlock()

	summary := &DashboardSummary{
		GeneratedAt: time.Now(),
		Modules:     make(map[string]any, len(providers)),
		RecentLogs:  []model.BillDocLog{},
	}

	for _, p := range providers {
		data, err := p.fn(ctx)
		if err != nil {
			summary.Modules[p.name] = map[string]any{"error": err.Error()}
			continue
		}
		if data == nil {
			data = map[string]any{}
		}
		summary.Modules[p.name] = data
		if v, ok := extractInt64(data["aiDraftCount"]); ok {
			summary.TotalAIDrafts += v
		}
		if v, ok := extractInt64(data["pendingCount"]); ok {
			summary.TotalPending += v
		}
	}

	// bill 自身指标：死信事件、最新对账报告、AI 草稿箱待确认数、最近 10 条单据动作
	_ = pgdb.DB(ctx).Model(&model.BillOutbox{}).Where("status = ?", model.OutboxDead).Count(&summary.DeadOutbox).Error
	var pendingAIDrafts int64
	_ = pgdb.DB(ctx).Model(&model.BillAIDraft{}).Where("status = ?", model.AIDraftPending).Count(&pendingAIDrafts).Error
	if pendingAIDrafts > summary.TotalAIDrafts {
		summary.TotalAIDrafts = pendingAIDrafts
	}
	if latest, err := s.LatestReconcile(ctx); err == nil {
		summary.LatestReconcil = latest
	}
	_ = pgdb.DB(ctx).Model(&model.BillDocLog{}).Order("created_at DESC").Limit(10).Find(&summary.RecentLogs).Error

	return summary, nil
}

func extractInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int32:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		return int64(n), true
	default:
		return 0, false
	}
}
