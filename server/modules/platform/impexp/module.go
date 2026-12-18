package impexp

import (
	fileapi "base-admin/modules/platform/api"
	"base-admin/modules/platform/impexp/locales"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
	erpimpexp "base-admin/pkg/appkit/impexp"
)

// Module 通用导入导出引擎模块。
type Module struct {
	svc *Service
	h   *handler
}

// New 创建 impexp 模块实例；可选传入 fileapi.Service 用于持久化上传原件、导出结果及错误回执。
func New(fileSvc ...fileapi.Service) *Module {
	var fs fileapi.Service
	if len(fileSvc) > 0 {
		fs = fileSvc[0]
	}
	svc := newService(fs)
	return &Module{
		svc: svc,
		h:   newHandler(svc),
	}
}

func (m *Module) Name() string { return "impexp" }

func (m *Module) DependsOn() []string { return []string{"core"} }

// RegisterProvider 供业务模块注册自己的导入导出 Provider。
func (m *Module) RegisterProvider(p erpimpexp.Provider) {
	m.svc.RegisterProvider(p)
}

// Registry 返回对外暴露的 erpimpexp.Registry 接口，供业务模块注入依赖。
func (m *Module) Registry() erpimpexp.Registry {
	return m.svc
}

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}
	m.registerMCPTools(k)
	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "impexp",
		SchemaFile: "server/modules/platform/sql/schema.sql",
		SeedFile:   "server/modules/platform/sql/seed.sql",
		TenantFile: "server/modules/platform/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{
				Name: "impexp_job",
				Columns: []string{
					"id", "job_type", "provider_key", "provider_name", "status",
					"file_id", "error_file_id", "total_rows", "success_rows", "failed_rows",
					"summary", "finished_at",
				},
				Tenant: true,
			},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/impexp")
	g.GET("/providers", m.h.listProviders)
	g.GET("/template/:provider", m.h.downloadTemplate)
	g.POST("/import/:provider/preview", m.h.previewImport)
	g.POST("/import/:provider/commit", r.OperLog("数据导入", httpx.OpCreate), m.h.commitImport)
	g.POST("/export/:provider", r.OperLog("数据导出", httpx.OpExport), m.h.exportData)
}
