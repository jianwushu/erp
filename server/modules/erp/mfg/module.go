package mfg

import (
	billapi "base-admin/modules/erp/bill/api"
	mdmapi "base-admin/modules/erp/mdm/api"
	invapi "base-admin/modules/erp/inv/api"
	mfgapi "base-admin/modules/erp/mfg/api"
	"base-admin/modules/erp/mfg/internal/handler"
	mfgimpexp "base-admin/modules/erp/mfg/internal/impexp"
	mfgprint "base-admin/modules/erp/mfg/internal/print"
	"base-admin/modules/erp/mfg/internal/service"
	"base-admin/modules/erp/mfg/locales"
	purapi "base-admin/modules/erp/pur/api"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
	erpimpexp "base-admin/pkg/appkit/impexp"
)

// Module ERP 生产管理模块（WP-16 + WP-17：生产订单、预扣与缺料联动、领料/退料/完工入库与工单成本核算）。
type Module struct {
	svc       *service.Service
	h         *handler.Handler
	billSvc   billapi.Service
	impexpReg erpimpexp.Registry
}

// New 创建 mfg 模块实例，可选传入 impexpRegistry 注册生产订单导入导出。
func New(
	mdmSvc mdmapi.Service,
	billSvc billapi.Service,
	invSvc invapi.Service,
	purSvc purapi.Service,
	impexpReg ...erpimpexp.Registry,
) *Module {
	var reg erpimpexp.Registry
	if len(impexpReg) > 0 {
		reg = impexpReg[0]
	}
	svc := service.New(mdmSvc, billSvc, invSvc, purSvc)
	return &Module{
		svc:       svc,
		h:         handler.New(svc),
		billSvc:   billSvc,
		impexpReg: reg,
	}
}

func (m *Module) Name() string { return "mfg" }

func (m *Module) DependsOn() []string {
	return []string{"core", "bill", "mdm", "inv", "pur", "platform"}
}

// API 返回供 sal/mcp 等跨模块调用的 mfg/api.Service。
func (m *Module) API() mfgapi.Service { return m.svc }

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}
	m.svc.BindKernel(k)
	mfgimpexp.Register(m.impexpReg, m.svc, mfgimpexp.Perms{
		OrderImport: PermOrderImport,
		OrderExport: PermOrderExport,
	})
	mfgprint.Register(k.Ext.PrintGateway.Get(), m.svc, mfgprint.Perms{
		Order:       PermOrderList.Code,
		OrderChange: PermOrderChangeList.Code,
		Pick:        PermPickList.Code,
		Receipt:     PermReceiptList.Code,
		Return:      PermReturnList.Code,
	})
	m.registerMCPTools(k)
	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "mfg",
		SchemaFile: "server/modules/erp/mfg/sql/schema.sql",
		SeedFile:   "server/modules/erp/mfg/sql/seed.sql",
		TenantFile: "server/modules/erp/mfg/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{Name: "mfg_order", Columns: []string{"id", "bill_no", "bill_date", "item_id", "bom_id", "bom_version", "bom_cover_file_id", "unit_id", "plan_qty", "completed_qty", "scrap_qty", "plan_start_date", "plan_end_date", "plan_track_no", "target_wh_id", "owner_id", "dept_id", "priority", "doc_status", "mfg_status", "exec_status", "closed", "source_channel", "src_type", "src_id", "src_line_id", "kitting_rate", "shortage_count", "est_material_cost", "est_labor_cost", "est_overhead_cost", "est_total_cost", "est_unit_cost", "actual_material_cost", "actual_labor_cost", "actual_overhead_cost", "actual_total_cost", "actual_receipt_cost", "remark", "version", "wf_instance_id", "approved_by", "approved_at", "released_by", "released_at"}, Tenant: true},
			{Name: "mfg_order_bom", Columns: []string{"id", "order_id", "line_no", "bom_item_id", "child_item_id", "unit_id", "qty_per", "scrap_rate", "required_qty", "reserved_qty", "issued_qty", "returned_qty", "shortage_qty", "pr_qty", "issue_wh_id", "is_key", "is_substituted", "orig_item_id", "remark"}, Tenant: true},
			{Name: "mfg_order_change", Columns: []string{"id", "bill_no", "bill_date", "order_id", "order_bill_no", "item_id", "change_seq", "change_reason", "doc_status", "old_plan_qty", "new_plan_qty", "completed_qty", "old_plan_start_date", "new_plan_start_date", "old_plan_end_date", "new_plan_end_date", "remark", "version", "approved_by", "approved_at"}, Tenant: true},
			{Name: "mfg_order_change_item", Columns: []string{"id", "change_id", "line_no", "change_type", "order_bom_id", "child_item_id", "unit_id", "old_required_qty", "new_required_qty", "issued_qty", "old_issue_wh_id", "new_issue_wh_id", "remark"}, Tenant: true},
			{Name: "mfg_shortage_log", Columns: []string{"id", "order_id", "order_bom_id", "order_bill_no", "item_id", "warehouse_id", "plan_track_no", "required_qty", "available_qty", "in_transit_qty", "shortage_qty", "pr_qty", "action_taken", "pr_id", "pr_bill_no", "est_amount", "est_amount_with_tax", "notified", "resolved", "resolved_at", "remark"}, Tenant: true},
			{Name: "mfg_pick", Columns: []string{"id", "bill_no", "bill_date", "order_id", "order_bill_no", "warehouse_id", "pick_type", "kit_qty", "is_over_pick", "over_reason", "plan_track_no", "source_channel", "doc_status", "post_seq", "total_qty", "total_cost_amount", "remark", "version", "approved_by", "approved_at"}, Tenant: true},
			{Name: "mfg_pick_item", Columns: []string{"id", "pick_id", "line_no", "order_id", "order_bom_id", "item_id", "unit_id", "qty", "base_qty", "over_qty", "warehouse_id", "location_id", "batch_no", "serial_pool_id", "serial_count", "cost_unit_price", "cost_amount", "remark"}, Tenant: true},
			{Name: "mfg_return", Columns: []string{"id", "bill_no", "bill_date", "order_id", "order_bill_no", "warehouse_id", "return_type", "return_reason", "plan_track_no", "source_channel", "doc_status", "post_seq", "total_qty", "total_cost_amount", "remark", "version", "approved_by", "approved_at"}, Tenant: true},
			{Name: "mfg_return_item", Columns: []string{"id", "return_id", "line_no", "order_id", "order_bom_id", "item_id", "unit_id", "qty", "base_qty", "warehouse_id", "location_id", "batch_no", "serial_pool_id", "serial_count", "cost_unit_price", "cost_amount", "remark"}, Tenant: true},
			{Name: "mfg_receipt", Columns: []string{"id", "bill_no", "bill_date", "order_id", "order_bill_no", "warehouse_id", "plan_track_no", "source_channel", "doc_status", "post_seq", "total_good_qty", "total_scrap_qty", "total_cost_amount", "remark", "version", "approved_by", "approved_at"}, Tenant: true},
			{Name: "mfg_receipt_item", Columns: []string{"id", "receipt_id", "line_no", "order_id", "item_id", "unit_id", "good_qty", "scrap_qty", "warehouse_id", "location_id", "batch_no", "serial_pool_id", "serial_count", "cost_unit_price", "cost_amount", "remark"}, Tenant: true},
			{Name: "mfg_mes_config", Columns: []string{"id", "name", "endpoint_url", "http_method", "auth_type", "auth_header", "auth_token", "auth_username", "custom_headers", "timeout_seconds", "enabled", "remark"}, Tenant: true},
			{Name: "mfg_mes_push_log", Columns: []string{"id", "order_id", "order_bill_no", "item_id", "item_code", "item_name", "plan_qty", "endpoint_url", "http_method", "request_payload", "response_status", "response_body", "status", "error_message", "duration_ms", "pushed_by", "pushed_at"}, Tenant: true},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/mfg")

	// 生产单据公用组织人员、BOM 与源工单精简下拉
	g.GET("/org-options", m.h.ListOrgOptions)
	g.GET("/options/items", m.h.PageItemOptions)
	g.GET("/bom-options/:itemId", m.h.ListBomOptionsByParent)
	g.GET("/order-options", m.h.ListOrderOptions)

	// 生产订单（MO）
	g.GET("/orders", r.Perm(PermOrderList), m.h.ListOrders)
	g.POST("/orders", r.Perm(PermOrderAdd), r.OperLog("生产订单", httpx.OpCreate), m.h.CreateOrder)
	g.GET("/orders/:id", r.Perm(PermOrderList), m.h.GetOrder)
	g.PUT("/orders/:id", r.Perm(PermOrderEdit), r.OperLog("生产订单", httpx.OpUpdate), m.h.UpdateOrder)
	g.DELETE("/orders/:id", r.Perm(PermOrderRemove), r.OperLog("生产订单", httpx.OpDelete), m.h.DeleteOrder)
	g.POST("/orders/:id/submit", r.Perm(PermOrderSubmit), r.OperLog("生产订单提交审批", httpx.OpUpdate), m.h.SubmitOrder)
	g.POST("/orders/:id/audit", r.Perm(PermOrderAudit), r.OperLog("生产订单审核", httpx.OpUpdate), m.h.AuditOrder)
	g.POST("/orders/:id/unaudit", r.Perm(PermOrderUnaudit), r.OperLog("生产订单反审核", httpx.OpUpdate), m.h.UnauditOrder)
	g.POST("/orders/:id/release", r.Perm(PermOrderRelease), r.OperLog("生产订单下达预扣", httpx.OpUpdate), m.h.ReleaseOrder)
	g.POST("/orders/:id/unrelease", r.Perm(PermOrderRelease), r.OperLog("生产订单反下达", httpx.OpUpdate), m.h.UnreleaseOrder)
	g.POST("/orders/:id/re-reserve", r.Perm(PermOrderReserve), r.OperLog("生产订单缺料再预扣", httpx.OpUpdate), m.h.ReReserveOrder)
	g.GET("/orders/:id/substitutes", r.Perm(PermOrderList), m.h.ListSubstitutes)
	g.POST("/orders/:id/substitute", r.Perm(PermOrderSubstitute), r.OperLog("生产订单替代料替换", httpx.OpUpdate), m.h.ApplySubstitute)
	g.POST("/orders/:id/close", r.Perm(PermOrderClose), r.OperLog("生产订单结案核算", httpx.OpUpdate), m.h.CloseOrder)
	g.GET("/orders/:id/kit-pick-suggest", r.Perm(PermPickList), m.h.SuggestKitPick)
	g.POST("/orders/:id/batch-push-pick", r.Perm(PermPickAdd), r.OperLog("生产订单手动拆单下推领料", httpx.OpCreate), m.h.BatchPushOrderToPicks)
	g.POST("/orders/:id/push-pick", r.Perm(PermPickAdd), r.OperLog("生产订单下推领料", httpx.OpCreate), m.h.PushPickFromOrder)

	// 生产订单变更单（MOC）
	g.GET("/order-changes", r.Perm(PermOrderChangeList), m.h.ListOrderChanges)
	g.POST("/order-changes", r.Perm(PermOrderChangeAdd), r.OperLog("生产订单变更单", httpx.OpCreate), m.h.CreateOrderChange)
	g.GET("/order-changes/:id", r.Perm(PermOrderChangeList), m.h.GetOrderChange)
	g.DELETE("/order-changes/:id", r.Perm(PermOrderChangeRemove), r.OperLog("生产订单变更单", httpx.OpDelete), m.h.DeleteOrderChange)
	// 变更单审核后即生效，不支持反审核；恢复变更请新增一张反向变更单
	g.POST("/order-changes/:id/audit", r.Perm(PermOrderChangeAudit), r.OperLog("生产订单变更审核生效", httpx.OpUpdate), m.h.AuditOrderChange)

	// 缺料处理：外购件按用料行人工触发采购申请，自制件按用料行生成下级生产订单
	g.POST("/orders/:id/trigger-shortage-pr", r.Perm(PermShortageTrigger), r.OperLog("缺料触发采购申请", httpx.OpCreate), m.h.TriggerShortagePR)
	g.POST("/orders/:id/shortage-mo", r.Perm(PermShortageSubMO), r.OperLog("缺料自制补产", httpx.OpCreate), m.h.CreateSubOrderFromShortage)

	// 生产领料（MPK）
	g.GET("/picks", r.Perm(PermPickList), m.h.ListPicks)
	g.POST("/picks", r.Perm(PermPickAdd), r.OperLog("生产领料", httpx.OpCreate), m.h.CreatePick)
	g.GET("/picks/:id", r.Perm(PermPickList), m.h.GetPick)
	g.PUT("/picks/:id", r.Perm(PermPickEdit), r.OperLog("生产领料", httpx.OpUpdate), m.h.UpdatePick)
	g.DELETE("/picks/:id", r.Perm(PermPickRemove), r.OperLog("生产领料", httpx.OpDelete), m.h.DeletePick)
	g.POST("/picks/:id/audit", r.Perm(PermPickAudit), r.OperLog("生产领料过账", httpx.OpUpdate), m.h.AuditPick)
	g.POST("/picks/:id/unaudit", r.Perm(PermPickUnaudit), r.OperLog("生产领料冲销", httpx.OpUpdate), m.h.UnauditPick)
	g.POST("/picks/:id/push-return", r.Perm(PermReturnAdd), r.OperLog("生产领料下推退料", httpx.OpCreate), m.h.PushReturnFromPick)
	g.POST("/picks/:id/push-receipt", r.Perm(PermReceiptAdd), r.OperLog("生产领料下推入库", httpx.OpCreate), m.h.PushReceiptFromPick)

	// 生产退料（MRT）
	g.GET("/returns", r.Perm(PermReturnList), m.h.ListReturns)
	g.POST("/returns", r.Perm(PermReturnAdd), r.OperLog("生产退料", httpx.OpCreate), m.h.CreateReturn)
	g.GET("/returns/:id", r.Perm(PermReturnList), m.h.GetReturn)
	g.PUT("/returns/:id", r.Perm(PermReturnEdit), r.OperLog("生产退料", httpx.OpUpdate), m.h.UpdateReturn)
	g.DELETE("/returns/:id", r.Perm(PermReturnRemove), r.OperLog("生产退料", httpx.OpDelete), m.h.DeleteReturn)
	g.POST("/returns/:id/audit", r.Perm(PermReturnAudit), r.OperLog("生产退料过账", httpx.OpUpdate), m.h.AuditReturn)
	g.POST("/returns/:id/unaudit", r.Perm(PermReturnUnaudit), r.OperLog("生产退料冲销", httpx.OpUpdate), m.h.UnauditReturn)

	// 生产入库（MRC）
	g.GET("/receipts", r.Perm(PermReceiptList), m.h.ListReceipts)
	g.GET("/receipts/material-match", r.Perm(PermReceiptList), m.h.GetReceiptMaterialMatch)
	g.POST("/receipts", r.Perm(PermReceiptAdd), r.OperLog("生产入库", httpx.OpCreate), m.h.CreateReceipt)
	g.GET("/receipts/:id", r.Perm(PermReceiptList), m.h.GetReceipt)
	g.PUT("/receipts/:id", r.Perm(PermReceiptEdit), r.OperLog("生产入库", httpx.OpUpdate), m.h.UpdateReceipt)
	g.DELETE("/receipts/:id", r.Perm(PermReceiptRemove), r.OperLog("生产入库", httpx.OpDelete), m.h.DeleteReceipt)
	g.POST("/receipts/:id/audit", r.Perm(PermReceiptAudit), r.OperLog("生产入库过账", httpx.OpUpdate), m.h.AuditReceipt)
	g.POST("/receipts/:id/unaudit", r.Perm(PermReceiptUnaudit), r.OperLog("生产入库冲销", httpx.OpUpdate), m.h.UnauditReceipt)

	// 下推工单（MES 接口配置、已下达工单推送与调用日志）
	g.GET("/mes-push/config", r.Perm(PermMesPushList), m.h.GetMesConfig)
	g.PUT("/mes-push/config", r.Perm(PermMesPushConfig), r.OperLog("MES接口配置", httpx.OpUpdate), m.h.SaveMesConfig)
	g.GET("/mes-push/orders", r.Perm(PermMesPushList), m.h.ListMesPushOrders)
	g.POST("/mes-push/orders/batch-push", r.Perm(PermMesPushExecute), r.OperLog("批量推送工单至MES", httpx.OpUpdate), m.h.BatchPushOrdersToMes)
	g.POST("/mes-push/orders/:id/push", r.Perm(PermMesPushExecute), r.OperLog("推送工单至MES", httpx.OpUpdate), m.h.PushOrderToMes)
	g.GET("/mes-push/logs", r.Perm(PermMesPushList), m.h.ListMesPushLogs)
}
