package printmod

import (
	platapi "base-admin/modules/platform/api"
	printapi "base-admin/modules/print/api"
	"base-admin/modules/print/internal/handler"
	"base-admin/modules/print/internal/service"
	"base-admin/modules/print/locales"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
)

// Module 通用打印中心模块（可视化模板设计、套打底图与偏移校准、热敏标签/条码/二维码、普通单据模板、打印审计日志）。
type Module struct {
	files platapi.Service
	reg   printapi.Registry
	svc   *service.Service
	h     *handler.Handler
}

// New 创建打印模块实例（files 可为 nil，未启用 platform/file 时仅关闭套打底图读取）。
func New(files platapi.Service) *Module {
	return &Module{
		files: files,
		reg:   printapi.NewRegistry(),
	}
}

func (m *Module) Name() string { return "print" }

func (m *Module) DependsOn() []string { return []string{"core"} }

func (m *Module) Perms() []authz.Perm { return modulePerms() }

// Registry 暴露打印数据源注册中心，供业务模块（如 erp）在 Setup 中注册 Provider。
func (m *Module) Registry() printapi.Registry { return m.reg }

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}
	if err := k.Ext.PrintGateway.Replace(m.Name(), m.reg); err != nil {
		return err
	}
	k.Ext.Capability.Add(m.Name(), func() map[string]any {
		return map[string]any{
			"print": map[string]any{
				"enabled": true,
			},
		}
	})
	m.svc = service.New(k.Tx, m.reg, m.files)
	m.h = handler.New(m.svc)
	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     m.Name(),
		SchemaFile: "server/modules/print/sql/schema.sql",
		SeedFile:   "server/modules/print/sql/seed.sql",
		TenantFile: "server/modules/print/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{
				Name: "print_template",
				Columns: []string{
					"id", "code", "name", "biz_type", "template_type", "engine",
					"paper_width_mm", "paper_height_mm", "orientation",
					"bg_file_id", "bg_opacity", "offset_x_mm", "offset_y_mm",
					"label_config", "schema_json", "is_default", "is_system",
					"status", "version", "remark",
				},
				Tenant: true,
			},
			{
				Name: "print_log",
				Columns: []string{
					"id", "template_id", "template_name", "template_version",
					"biz_type", "biz_id", "biz_no", "copies",
					"print_mode", "printer_name", "operator_id", "operator_name", "printed_at",
				},
				Tenant: true,
			},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/print")

	// 业务元信息与字段树（登录态可读，供业务打印弹窗与设计器使用）
	g.GET("/biz-types", m.h.ListBizTypes)
	g.GET("/biz-types/:bizType/schema", m.h.GetBizSchema)

	// 精简只读模板选项、渲染数据、打印次数统计与打印日志写入（业务员无需模板管理权限）
	g.GET("/options", m.h.ListOptions)
	g.POST("/render-data", m.h.RenderData)
	g.GET("/stats", m.h.QueryBizStats)
	g.POST("/logs", m.h.RecordLogs)
	g.GET("/bg-files/:fileId", m.h.GetBgFile)

	// 模板管理（需 print:template:* 权限）
	tpls := g.Group("/templates")
	tpls.GET("", r.Perm(PermTemplateList), m.h.ListTemplates)
	tpls.GET("/:id", r.Perm(PermTemplateList), m.h.GetTemplate)
	tpls.POST("", r.Perm(PermTemplateAdd), r.OperLog("新增打印模板", httpx.OpCreate), m.h.CreateTemplate)
	tpls.PUT("/:id", r.Perm(PermTemplateEdit), r.OperLog("更新打印模板", httpx.OpUpdate), m.h.UpdateTemplate)
	tpls.PUT("/:id/design", r.Perm(PermTemplateEdit), r.OperLog("保存打印模板设计", httpx.OpUpdate), m.h.SaveDesign)
	tpls.DELETE("/:id", r.Perm(PermTemplateRemove), r.OperLog("删除打印模板", httpx.OpDelete), m.h.DeleteTemplate)
	tpls.POST("/:id/copy", r.Perm(PermTemplateAdd), r.OperLog("复制打印模板", httpx.OpCreate), m.h.CopyTemplate)
	tpls.PUT("/:id/default", r.Perm(PermTemplateEdit), r.OperLog("设置默认打印模板", httpx.OpUpdate), m.h.SetDefaultTemplate)
	tpls.GET("/:id/export", r.Perm(PermTemplateIO), m.h.ExportTemplate)
	tpls.POST("/import", r.Perm(PermTemplateIO), r.OperLog("导入打印模板", httpx.OpCreate), m.h.ImportTemplate)

	// 全局打印日志查询
	g.GET("/logs", r.Perm(PermLogList), m.h.ListLogs)
}
