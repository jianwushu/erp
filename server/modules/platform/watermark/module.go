package watermark

import (
	"base-admin/modules/platform/watermark/locales"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
)

// Module 全局防泄密水印子域（归属于 platform 聚合模块）。
type Module struct {
	svc *Service
	h   *handler
}

func New() *Module {
	svc := newService()
	return &Module{
		svc: svc,
		h:   newHandler(svc),
	}
}

func (m *Module) Name() string { return "watermark" }

func (m *Module) DependsOn() []string { return []string{"core"} }

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}
	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "watermark",
		SchemaFile: "server/modules/platform/sql/schema.sql",
		SeedFile:   "server/modules/platform/sql/seed.sql",
		TenantFile: "server/modules/platform/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{
				Name: "sys_watermark_config",
				Columns: []string{
					"id", "config_key", "enabled", "content_tpl",
					"font_size", "font_color", "rotate", "gap_x", "gap_y", "z_index",
					"scope", "exclude_paths", "include_paths", "remark",
				},
				Tenant: true,
			},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/watermark")
	g.GET("/effective", m.h.getEffective)
	g.GET("/config", r.Perm(PermWatermarkView), m.h.getConfig)
	g.PUT("/config", r.Perm(PermWatermarkEdit), r.OperLog("修改水印配置", httpx.OpUpdate), m.h.saveConfig)
}
