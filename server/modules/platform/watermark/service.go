package watermark

import (
	"context"
	"errors"
	"strings"

	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"gorm.io/gorm"
)

// Service 管理全局水印配置。
type Service struct{}

func newService() *Service {
	return &Service{}
}

// GetConfig 查询当前租户的水印配置；尚未配置时返回默认关闭配置。
func (s *Service) GetConfig(ctx context.Context) (*WatermarkConfig, error) {
	var cfg WatermarkConfig
	err := pgdb.DB(ctx).Where("config_key = ?", defaultConfigKey).First(&cfg).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return defaultWatermarkConfig(), nil
		}
		return nil, err
	}
	if cfg.ExcludePaths == nil {
		cfg.ExcludePaths = StringSlice{}
	}
	if cfg.IncludePaths == nil {
		cfg.IncludePaths = StringSlice{}
	}
	return &cfg, nil
}

// GetEffective 返回登录态水印渲染所需的精简只读配置。
func (s *Service) GetEffective(ctx context.Context) (*EffectiveWatermarkResp, error) {
	cfg, err := s.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	return &EffectiveWatermarkResp{
		Enabled:      cfg.Enabled,
		ContentTpl:   cfg.ContentTpl,
		FontSize:     cfg.FontSize,
		FontColor:    cfg.FontColor,
		Rotate:       cfg.Rotate,
		GapX:         cfg.GapX,
		GapY:         cfg.GapY,
		ZIndex:       cfg.ZIndex,
		Scope:        cfg.Scope,
		ExcludePaths: []string(cfg.ExcludePaths),
		IncludePaths: []string(cfg.IncludePaths),
	}, nil
}

// SaveConfig 校验并保存当前租户的全局水印配置（不存在则创建，存在则更新）。
func (s *Service) SaveConfig(ctx context.Context, req SaveConfigReq) (*WatermarkConfig, error) {
	normalized, err := validateAndNormalize(req)
	if err != nil {
		return nil, err
	}

	var existing WatermarkConfig
	err = pgdb.DB(ctx).Where("config_key = ?", defaultConfigKey).First(&existing).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	updates := map[string]any{
		"enabled":       normalized.Enabled,
		"content_tpl":   normalized.ContentTpl,
		"font_size":     normalized.FontSize,
		"font_color":    normalized.FontColor,
		"rotate":        normalized.Rotate,
		"gap_x":         normalized.GapX,
		"gap_y":         normalized.GapY,
		"z_index":       normalized.ZIndex,
		"scope":         normalized.Scope,
		"exclude_paths": StringSlice(normalized.ExcludePaths),
		"include_paths": StringSlice(normalized.IncludePaths),
		"remark":        normalized.Remark,
	}

	if errors.Is(err, gorm.ErrRecordNotFound) {
		rec := &WatermarkConfig{
			ConfigKey:    defaultConfigKey,
			Enabled:      normalized.Enabled,
			ContentTpl:   normalized.ContentTpl,
			FontSize:     normalized.FontSize,
			FontColor:    normalized.FontColor,
			Rotate:       normalized.Rotate,
			GapX:         normalized.GapX,
			GapY:         normalized.GapY,
			ZIndex:       normalized.ZIndex,
			Scope:        normalized.Scope,
			ExcludePaths: StringSlice(normalized.ExcludePaths),
			IncludePaths: StringSlice(normalized.IncludePaths),
			Remark:       normalized.Remark,
		}
		if createErr := pgdb.DB(ctx).Create(rec).Error; createErr != nil {
			// 并发首次保存命中唯一约束时，回查已创建记录并转为更新（保持租户无感）
			if lookupErr := pgdb.DB(ctx).Where("config_key = ?", defaultConfigKey).First(&existing).Error; lookupErr == nil {
				if err := pgdb.DB(ctx).Model(&WatermarkConfig{}).Where("id = ?", existing.ID).Updates(updates).Error; err != nil {
					return nil, err
				}
				return s.GetConfig(ctx)
			}
			return nil, createErr
		}
		return rec, nil
	}

	if err := pgdb.DB(ctx).Model(&WatermarkConfig{}).Where("id = ?", existing.ID).Updates(updates).Error; err != nil {
		return nil, err
	}
	return s.GetConfig(ctx)
}

func validateAndNormalize(req SaveConfigReq) (SaveConfigReq, error) {
	out := req
	out.ContentTpl = strings.TrimSpace(out.ContentTpl)
	out.FontColor = strings.TrimSpace(out.FontColor)
	out.Remark = strings.TrimSpace(out.Remark)
	out.Scope = strings.TrimSpace(out.Scope)
	if out.Scope == "" {
		out.Scope = ScopeAll
	}
	if out.FontColor == "" {
		out.FontColor = "rgba(100, 116, 139, 0.14)"
	}

	switch out.Scope {
	case ScopeAll, ScopeInclude, ScopeExclude:
	default:
		return out, httpx.BadRequestKey("watermark.invalid_scope")
	}

	if out.Enabled && out.ContentTpl == "" {
		return out, httpx.BadRequestKey("watermark.content_required")
	}
	if out.FontSize < 10 || out.FontSize > 40 {
		return out, httpx.BadRequestKey("watermark.invalid_font_size")
	}
	if out.Rotate < -90 || out.Rotate > 90 {
		return out, httpx.BadRequestKey("watermark.invalid_rotate")
	}
	if out.GapX < 40 || out.GapX > 400 || out.GapY < 40 || out.GapY > 400 {
		return out, httpx.BadRequestKey("watermark.invalid_gap")
	}
	if out.ZIndex < 1 || out.ZIndex > 9999 {
		return out, httpx.BadRequestKey("watermark.invalid_z_index")
	}

	out.ExcludePaths = cleanPathList(out.ExcludePaths)
	out.IncludePaths = cleanPathList(out.IncludePaths)
	return out, nil
}

func cleanPathList(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if !strings.HasPrefix(p, "/") {
			p = "/" + p
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out
}
