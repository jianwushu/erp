package service

import (
	"context"
	"strconv"
	"strings"

	"base-admin/modules/core/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

// SiteConfig 系统外观与品牌配置（来源于 sys_config 的 sys.site.* 键，空值由前端回退默认配置）。
type SiteConfig struct {
	Title        string `json:"title"`
	Subtitle     string `json:"subtitle"`
	Logo         string `json:"logo"`
	PrimaryColor string `json:"primaryColor"`
	SidebarTheme string `json:"sidebarTheme"`
}

var siteConfigKeys = []string{
	"sys.site.title",
	"sys.site.subtitle",
	"sys.site.logo",
	"sys.site.primaryColor",
	"sys.site.sidebarTheme",
}

// GetSiteConfig 批量读取当前租户（或单体）的站点品牌与默认主题配置；无租户上下文或查询失败时静默返回空值。
func (s *Service) GetSiteConfig(ctx context.Context) SiteConfig {
	var rows []model.SysConfig
	if err := pgdb.DB(ctx).Select("key, value").Where("key IN ?", siteConfigKeys).Find(&rows).Error; err != nil {
		return SiteConfig{}
	}
	var cfg SiteConfig
	for _, r := range rows {
		val := strings.TrimSpace(r.Value)
		switch r.Key {
		case "sys.site.title":
			cfg.Title = val
		case "sys.site.subtitle":
			cfg.Subtitle = val
		case "sys.site.logo":
			cfg.Logo = val
		case "sys.site.primaryColor":
			cfg.PrimaryColor = val
		case "sys.site.sidebarTheme":
			cfg.SidebarTheme = val
		}
	}
	return cfg
}

func (s *Service) GetConfigValue(ctx context.Context, key, fallback string) string {
	var c model.SysConfig
	if err := pgdb.DB(ctx).Select("value").Where("key = ?", key).First(&c).Error; err != nil {
		return fallback
	}
	return c.Value
}

func (s *Service) GetConfigBool(ctx context.Context, key string, fallback bool) bool {
	v := strings.ToLower(strings.TrimSpace(s.GetConfigValue(ctx, key, "")))
	if v == "" {
		return fallback
	}
	return v == "true" || v == "1" || v == "yes"
}

func (s *Service) GetConfigInt(ctx context.Context, key string, fallback int) int {
	v := strings.TrimSpace(s.GetConfigValue(ctx, key, ""))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func (s *Service) ListConfigs(ctx context.Context, keyword string) ([]model.SysConfig, error) {
	db := pgdb.DB(ctx).Model(&model.SysConfig{})
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("(name ILIKE ? OR key ILIKE ?)", like, like)
	}
	var list []model.SysConfig
	if err := db.Order("created_at ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	fillAuditNames(ctx, list,
		func(c *model.SysConfig) (*uuid.UUID, *uuid.UUID) { return c.CreatedBy, c.UpdatedBy },
		func(c *model.SysConfig, created, updated string) {
			c.CreatedByName = created
			c.UpdatedByName = updated
		})
	return list, nil
}

func (s *Service) CreateConfig(ctx context.Context, cfg *model.SysConfig) error {
	cfg.Key = strings.TrimSpace(cfg.Key)
	return pgdb.DB(ctx).Create(cfg).Error
}

func (s *Service) UpdateConfig(ctx context.Context, id uuid.UUID, cfg *model.SysConfig) error {
	return pgdb.DB(ctx).Model(&model.SysConfig{}).Where("id = ?", id).Updates(map[string]any{
		"name":   cfg.Name,
		"value":  cfg.Value,
		"remark": cfg.Remark,
	}).Error
}

func (s *Service) DeleteConfig(ctx context.Context, id uuid.UUID) error {
	var old model.SysConfig
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&old).Error; err != nil {
		return err
	}
	if old.IsBuiltin {
		return httpx.BadRequestKey("core.config.builtin_undeletable")
	}
	return pgdb.DB(ctx).Where("id = ?", id).Delete(&model.SysConfig{}).Error
}
