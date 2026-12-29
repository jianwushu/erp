package service

import (
	"context"
	"sort"
	"strings"
	"time"

	"base-admin/modules/erp/bill/api"
	"base-admin/modules/erp/bill/internal/types"
	"base-admin/modules/erp/bill/model"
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

// GetDashboard 聚合各已注册业务模块的驾驶舱指标与单据中台状态。
func (s *Service) GetDashboard(ctx context.Context) (*types.DashboardSummary, error) {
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

	summary := &types.DashboardSummary{
		GeneratedAt: time.Now(),
		Modules:     make(map[string]any, len(providers)),
		RecentLogs:  []types.DocLogListItem{},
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

	// bill 自身指标：最新对账报告、AI 草稿箱待确认数、最近 10 条单据动作
	var pendingAIDrafts int64
	_ = pgdb.DB(ctx).Model(&model.BillAIDraft{}).Where("status = ?", model.AIDraftPending).Count(&pendingAIDrafts).Error
	if pendingAIDrafts > summary.TotalAIDrafts {
		summary.TotalAIDrafts = pendingAIDrafts
	}
	if latest, err := s.LatestReconcileSummary(ctx); err == nil {
		summary.LatestReconcil = latest
	}
	var recentRows []model.BillDocLog
	if err := pgdb.DB(ctx).Model(&model.BillDocLog{}).Order("created_at DESC").Limit(10).Find(&recentRows).Error; err == nil {
		summary.RecentLogs = toDocLogListItems(recentRows)
	}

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
