package qms

import (
	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/qms/internal/handler"
	"base-admin/modules/erp/qms/internal/service"
	"base-admin/modules/erp/qms/locales"
	purapi "base-admin/modules/erp/pur/api"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
)

// Module QMS 质量管理模块（IQC 来料抽样检验与检验项模板）。
type Module struct {
	svc *service.Service
	h   *handler.Handler
}

func New(mdmSvc mdmapi.Service, purSvc purapi.Service) *Module {
	svc := service.New(mdmSvc, purSvc)
	return &Module{
		svc: svc,
		h:   handler.New(svc),
	}
}

func (m *Module) Name() string { return "qms" }

func (m *Module) DependsOn() []string { return []string{"core", "mdm", "pur"} }

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}
	m.svc.BindKernel(k)
	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "qms",
		SchemaFile: "server/modules/erp/qms/sql/schema.sql",
		SeedFile:   "server/modules/erp/qms/sql/seed.sql",
		TenantFile: "server/modules/erp/qms/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{
				Name:    "qms_iqc_inspection_template",
				Columns: []string{"id", "item_code", "items", "update_emp"},
				Tenant:  true,
			},
			{
				Name:    "qms_iqc_rule",
				Columns: []string{"id", "supplier_id", "item_id", "inspection_level", "aql_value", "current_stage", "consecutive_pass", "consecutive_fail", "recent_results", "exempt_enabled", "exempt_threshold", "tightened_reject_limit", "remark", "create_emp", "update_emp"},
				Tenant:  true,
			},
			{
				Name:    "qms_iqc_order",
				Columns: []string{"id", "order_no", "receipt_id", "receipt_no", "supplier_id", "item_id", "lot_no", "lot_qty", "inspection_level", "aql_value", "strictness", "sample_code_letter", "sample_size", "ac_qty", "re_qty", "inspected_qty", "defect_qty", "status", "result", "defect_details", "sample_serial_nos", "switching_log", "inspector", "inspect_time", "remark", "create_emp", "update_emp"},
				Tenant:  true,
			},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/qms/iqc")

	// 聚合只读选项（供 IQC 页面下拉，避免直接访问 mdm/pur 受权限保护列表）
	g.GET("/options", m.h.GetOptions)
	g.GET("/options/suppliers", m.h.PageSupplierOptions)
	g.GET("/options/items", m.h.PageItemOptions)
	g.GET("/receipt-options/:id", m.h.GetReceiptOption)

	// GB/T 2828.1 AQL 抽样计算器与标准表
	g.GET("/aql/calc", r.Perm(PermIQCList), m.h.CalculateAQL)
	g.POST("/aql/calc", r.Perm(PermIQCList), m.h.CalculateAQL)
	g.GET("/aql/tables", r.Perm(PermIQCList), m.h.ReferenceTables)

	// IQC 检验项模板
	g.GET("/templates", r.Perm(PermIQCTemplateList), m.h.ListTemplates)
	g.GET("/templates/by-code", r.Perm(PermIQCTemplateList), m.h.GetTemplate)
	g.GET("/template", r.Perm(PermIQCList), m.h.GetTemplate)
	g.PUT("/template", r.Perm(PermIQCTemplateSave), r.OperLog("IQC检验项模板", httpx.OpUpdate), m.h.SaveTemplate)
	g.DELETE("/template", r.Perm(PermIQCTemplateRemove), r.OperLog("IQC检验项模板", httpx.OpDelete), m.h.DeleteTemplate)
	g.POST("/template/import-template", r.Perm(PermIQCTemplateImport), m.h.DownloadTemplateImportFile)
	g.POST("/template/import", r.Perm(PermIQCTemplateImport), r.OperLog("导入IQC检验项模板", httpx.OpCreate), m.h.ImportTemplates)

	// IQC 抽样转移策略
	g.GET("/rules", r.Perm(PermIQCRuleList), m.h.ListRules)
	g.POST("/rules", r.Perm(PermIQCRuleSave), r.OperLog("IQC转移策略", httpx.OpCreate), m.h.SaveRule)
	g.PUT("/rules", r.Perm(PermIQCRuleSave), r.OperLog("IQC转移策略", httpx.OpUpdate), m.h.SaveRule)
	g.DELETE("/rules/:id", r.Perm(PermIQCRuleRemove), r.OperLog("IQC转移策略", httpx.OpDelete), m.h.DeleteRule)

	// IQC 来料检验单
	g.GET("/orders", r.Perm(PermIQCList), m.h.ListOrders)
	g.GET("/orders/:id", r.Perm(PermIQCList), m.h.GetOrder)
	g.POST("/orders", r.Perm(PermIQCAdd), r.OperLog("新建IQC检验单", httpx.OpCreate), m.h.CreateOrder)
	g.POST("/orders/inspect", r.Perm(PermIQCInspect), r.OperLog("提交IQC检验结果", httpx.OpUpdate), m.h.SubmitInspection)
	g.POST("/orders/inspect/excel/template", r.Perm(PermIQCInspect), m.h.DownloadInspectionResultsTemplate)
	g.POST("/orders/inspect/excel/import", r.Perm(PermIQCInspect), m.h.ImportInspectionResults)
	g.DELETE("/orders/:id", r.Perm(PermIQCRemove), r.OperLog("删除IQC检验单", httpx.OpDelete), m.h.DeleteOrder)
	g.POST("/orders/export", r.Perm(PermIQCExport), m.h.ExportOrders)
}
