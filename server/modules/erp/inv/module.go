package inv

import (
	"context"
	"time"

	billapi "base-admin/modules/erp/bill/api"
	mdmapi "base-admin/modules/erp/mdm/api"
	msgapi "base-admin/modules/platform/api"
	invapi "base-admin/modules/erp/inv/api"
	"base-admin/modules/erp/inv/internal/handler"
	invimpexp "base-admin/modules/erp/inv/internal/impexp"
	invprint "base-admin/modules/erp/inv/internal/print"
	"base-admin/modules/erp/inv/internal/service"
	"base-admin/modules/erp/inv/locales"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	erpimpexp "base-admin/pkg/appkit/impexp"
	"base-admin/pkg/appkit/schema"
)

// Module ERP 库存管理模块（唯一写库存入口 + 库内单据 + 盘点 + 预警 + 供需推演）。
type Module struct {
	svc       *service.Service
	h         *handler.Handler
	mdmSvc    mdmapi.Service
	billSvc   billapi.Service
	impexpReg erpimpexp.Registry
	msg       msgapi.Sender
}

// New 创建 inv 模块实例，依赖 mdm 与 bill 对外服务接口；可选传入 impexp.Registry 注册期初导入导出。
func New(mdmSvc mdmapi.Service, billSvc billapi.Service, impexpReg ...erpimpexp.Registry) *Module {
	var reg erpimpexp.Registry
	if len(impexpReg) > 0 {
		reg = impexpReg[0]
	}
	msg := msgapi.OrNoop(nil)
	svc := service.New(mdmSvc, billSvc, msg)
	return &Module{
		svc:       svc,
		h:         handler.New(svc),
		mdmSvc:    mdmSvc,
		billSvc:   billSvc,
		impexpReg: reg,
		msg:       msg,
	}
}

// WithMessageSender 注入消息中心 Sender（可选：用于库存预警场景注册与推送；拆卸消息子域时自动退化为 NoopSender）。
func (m *Module) WithMessageSender(sender msgapi.Sender) *Module {
	m.msg = msgapi.OrNoop(sender)
	m.svc.SetMessageSender(m.msg)
	return m
}

func (m *Module) Name() string { return "inv" }

func (m *Module) DependsOn() []string { return []string{"core", "bill", "mdm"} }

// API 返回供业务模块（pur/sal/mfg）调用的库存核心服务。
func (m *Module) API() invapi.Service { return m.svc }

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}
	m.svc.BindKernel(k)

	// 注册期初库存单导入导出 Provider
	invimpexp.Register(m.impexpReg, m.svc, invimpexp.Perms{
		InitImport: PermInitImport,
		InitExport: PermInitExport,
	})
	invprint.Register(k.Ext.PrintGateway.Get(), m.svc, invprint.Perms{
		Init:        PermInitList.Code,
		OtherIn:     PermOtherInList.Code,
		OtherOut:    PermOtherOutList.Code,
		Transfer:    PermTransferList.Code,
		Requisition: PermRequisitionList.Code,
	})

	// 注册库存预警消息场景（供消息中心前台「推送渠道 → 场景路由」配置；拆卸消息子域时为空操作）
	m.msg.RegisterScene(msgapi.SceneMeta{
		Code:         service.AlertSceneDigest,
		Module:       m.Name(),
		Name:         "库存预警巡检汇总",
		Category:     msgapi.CategoryAlert,
		DefaultLevel: msgapi.LevelWarn,
		Description:  "每日定时巡检或出库触发常规库存预警（低于安全库存/超储/临期/呆滞）时聚合推送",
		DefaultInbox: msgapi.BoolPtr(true),
		AudienceHint: "拥有库存预警查询权限（inv:alert:list）的仓管、计划或采购人员",
		IsBroadcast:  true,
		VarHints: []msgapi.VarHint{
			{Key: "totalCount", Label: "活跃预警总数"},
			{Key: "newCount", Label: "本次新增数量"},
			{Key: "urgentCount", Label: "紧急预警数量"},
			{Key: "summary", Label: "预警明细摘要"},
			{Key: "scanTime", Label: "巡检时间"},
			{Key: "actionUrl", Label: "预警中心链接"},
		},
	})
	m.msg.RegisterScene(msgapi.SceneMeta{
		Code:         service.AlertSceneUrgent,
		Module:       m.Name(),
		Name:         "紧急库存预警",
		Category:     msgapi.CategoryShortage,
		DefaultLevel: msgapi.LevelUrgent,
		Description:  "物料低于最低库存/断货或批次已过期时立即推送，支持独立配置紧急渠道与 @人 策略",
		DefaultInbox: msgapi.BoolPtr(true),
		AudienceHint: "拥有库存预警查询权限（inv:alert:list）的仓管、计划或采购人员",
		VarHints: []msgapi.VarHint{
			{Key: "totalCount", Label: "紧急预警数"},
			{Key: "summary", Label: "紧急预警明细"},
			{Key: "billNo", Label: "触发单据号（实时触发时有值）"},
			{Key: "scanTime", Label: "触发时间"},
			{Key: "actionUrl", Label: "预警中心链接"},
		},
	})

	// 订阅过账提交事件，执行轻量异步增量预警检测（仅数量类，零阻塞过账主链路）
	if k.Events != nil {
		k.Events.Subscribe(service.AlertStockChangedTopic, m.svc.HandleStockChanged)
	}

	// 注册租户级库存预警每日巡检任务
	k.Ext.JobRegistry.Add(m.Name(), ext.Job{
		Key:         "inv.alert.scan",
		Name:        "库存预警每日巡检",
		Description: "按租户配置的预警规则扫描安全库存、最低/最高库存、临期、过期与呆滞库存，自动解除已恢复项并推送摘要",
		DefaultCron: "0 8 * * *",
		Timeout:     10 * time.Minute,
		Scope:       ext.JobScopeTenant,
		Run: func(ctx context.Context, _ map[string]any) error {
			_, err := m.svc.ScanAlerts(ctx)
			return err
		},
	})

	// WP-21 注册不变式对账检查器、驾驶舱指标提供者与每日凌晨对账任务 inv.reconcile.daily
	if m.billSvc != nil {
		m.svc.RegisterRequisitionLifecycle()
		m.billSvc.RegisterReconcileChecker(m.Name(), m.svc)
		m.billSvc.RegisterDashboardProvider(m.Name(), m.svc.DashboardMetrics)
		k.Ext.JobRegistry.Add(m.Name(), ext.Job{
			Key:         "inv.reconcile.daily",
			Name:        "供应链不变式每日全量对账（I1~I10）",
			Description: "全量对账检查供应链不变式 I1~I10（平台级任务，一次覆盖全部租户）",
			DefaultCron: "0 2 * * *",
			Timeout:     30 * time.Minute,
			Scope:       ext.JobScopePlatform,
			Run: func(ctx context.Context, _ map[string]any) error {
				return m.billSvc.RunReconcileAllTenants(ctx)
			},
		})
	}
	m.registerMCPTools(k)
	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "inv",
		SchemaFile: "server/modules/erp/inv/sql/schema.sql",
		SeedFile:   "server/modules/erp/inv/sql/seed.sql",
		TenantFile: "server/modules/erp/inv/sql/tenant.sql",
		Tables: []schema.TableSpec{
			// WP-09 核心 8 表
			{
				Name:    "inv_stock",
				Columns: []string{"id", "warehouse_id", "location_id", "item_id", "batch_id", "stock_status", "on_hand_qty", "reserved_qty", "in_transit_qty", "version", "updated_at"},
				Tenant:  true,
			},
			{
				Name:    "inv_cost",
				Columns: []string{"id", "scope_id", "item_id", "qty", "amount", "last_unit_cost", "version", "updated_at"},
				Tenant:  true,
			},
			{
				Name:    "inv_ledger",
				Columns: []string{"id", "ledger_no", "warehouse_id", "location_id", "item_id", "batch_id", "stock_status", "bill_type", "bill_id", "bill_no", "bill_line_id", "post_seq", "direction", "qty", "before_qty", "after_qty", "unit_cost", "amount", "cost_method", "cost_scope_id", "reversal_of", "reserve_meta", "posted_at"},
				Tenant:  true,
			},
			{
				Name:    "inv_reserve",
				Columns: []string{"id", "reserve_type", "bill_type", "bill_id", "bill_no", "bill_line_id", "plan_track_no", "warehouse_id", "location_id", "item_id", "batch_id", "stock_status", "qty", "consumed_qty", "released_qty", "status"},
				Tenant:  true,
			},
			{
				Name:    "inv_batch",
				Columns: []string{"id", "item_id", "batch_no", "prod_date", "expiry_date", "supplier_id", "status"},
				Tenant:  true,
			},
			{
				Name:    "inv_serial",
				Columns: []string{"id", "serial_no", "item_id", "batch_id", "warehouse_id", "location_id", "status", "last_bill_type", "last_bill_id", "last_bill_no"},
				Tenant:  true,
			},
			{
				Name:    "inv_serial_trace",
				Columns: []string{"id", "serial_id", "serial_no", "item_id", "warehouse_id", "location_id", "bill_type", "bill_id", "bill_no", "action", "occurred_at"},
				Tenant:  true,
			},
			{
				Name:    "inv_bill_serial",
				Columns: []string{"id", "pool_id", "seq_no", "serial_no", "created_at"},
				Tenant:  true,
			},
			{
				Name:    "inv_freeze",
				Columns: []string{"id", "plan_id", "warehouse_id", "location_id", "item_id"},
				Tenant:  true,
			},
			// WP-10 库内单据、盘点、预警与月结快照（16 表）
			{
				Name:    "inv_init",
				Columns: []string{"id", "bill_no", "bill_date", "warehouse_id", "doc_status", "source_channel", "post_seq", "total_qty", "total_amount"},
				Tenant:  true,
			},
			{
				Name:    "inv_init_item",
				Columns: []string{"id", "init_id", "line_no", "item_id", "location_id", "batch_no", "stock_status", "qty", "unit_cost", "amount"},
				Tenant:  true,
			},
			{
				Name:    "inv_other_in",
				Columns: []string{"id", "bill_no", "bill_date", "warehouse_id", "reason_code", "doc_status", "source_channel", "post_seq", "total_qty", "total_amount"},
				Tenant:  true,
			},
			{
				Name:    "inv_other_in_item",
				Columns: []string{"id", "other_in_id", "line_no", "item_id", "location_id", "batch_no", "stock_status", "qty", "unit_cost", "amount"},
				Tenant:  true,
			},
			{
				Name:    "inv_other_out",
				Columns: []string{"id", "bill_no", "bill_date", "warehouse_id", "reason_code", "doc_status", "source_channel", "post_seq", "total_qty", "total_amount"},
				Tenant:  true,
			},
			{
				Name:    "inv_other_out_item",
				Columns: []string{"id", "other_out_id", "line_no", "item_id", "location_id", "batch_id", "stock_status", "qty", "unit_cost", "amount"},
				Tenant:  true,
			},
			{
				Name:    "inv_transfer",
				Columns: []string{"id", "bill_no", "bill_date", "from_wh_id", "to_wh_id", "transfer_mode", "in_status", "doc_status", "source_channel", "post_seq", "total_qty", "total_amount"},
				Tenant:  true,
			},
			{
				Name:    "inv_transfer_item",
				Columns: []string{"id", "transfer_id", "line_no", "item_id", "from_location_id", "to_location_id", "batch_id", "stock_status", "qty", "unit_cost", "amount"},
				Tenant:  true,
			},
			{
				Name:    "inv_count_plan",
				Columns: []string{"id", "plan_no", "plan_name", "warehouse_id", "count_type", "blind_mode", "freeze_stock", "status", "snapshot_at"},
				Tenant:  true,
			},
			{
				Name:    "inv_count",
				Columns: []string{"id", "count_no", "plan_id", "warehouse_id", "blind_mode", "status", "snapshot_at"},
				Tenant:  true,
			},
			{
				Name:    "inv_count_item",
				Columns: []string{"id", "count_id", "line_no", "item_id", "location_id", "batch_id", "stock_status", "book_qty", "first_qty", "recount_qty", "final_qty", "diff_qty", "unit_cost", "diff_amount", "need_recount"},
				Tenant:  true,
			},
			{
				Name:    "inv_count_diff",
				Columns: []string{"id", "bill_no", "plan_id", "count_id", "warehouse_id", "bill_date", "doc_status", "post_seq", "profit_amount", "loss_amount"},
				Tenant:  true,
			},
			{
				Name:    "inv_count_diff_item",
				Columns: []string{"id", "diff_id", "line_no", "item_id", "location_id", "batch_id", "stock_status", "direction", "qty", "unit_cost", "amount"},
				Tenant:  true,
			},
			{
				Name:    "inv_alert_rule",
				Columns: []string{"id", "rule_name", "alert_type", "warehouse_id", "category_id", "item_id", "include_in_transit", "near_expiry_days", "slow_moving_days", "cooldown_hours", "enabled"},
				Tenant:  true,
			},
			{
				Name:    "inv_alert_log",
				Columns: []string{"id", "rule_id", "warehouse_id", "item_id", "batch_id", "alert_type", "level", "status", "current_qty", "threshold_qty", "suggest_qty", "message", "first_raised_at", "last_checked_at"},
				Tenant:  true,
			},
			{
				Name:    "inv_requisition",
				Columns: []string{"id", "bill_no", "bill_date", "dept_id", "applicant_id", "warehouse_id", "purpose_code", "required_date", "doc_status", "exec_status", "closed", "source_channel", "total_qty", "est_amount", "wf_instance_id"},
				Tenant:  true,
			},
			{
				Name:    "inv_requisition_item",
				Columns: []string{"id", "requisition_id", "line_no", "item_id", "unit_id", "qty", "linked_qty", "executed_qty", "est_unit_cost", "est_amount", "closed"},
				Tenant:  true,
			},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/inv")

	// 业务下拉精简聚合选项（经 mdm/api.Service 只读获取，受 L4 仓库数据权限过滤）
	g.GET("/options", m.h.GetInvOptions)
	g.GET("/options/items", m.h.PageItemOptions)
	g.GET("/options/batches", m.h.GetBatchOptions)
	g.GET("/options/serials", m.h.GetSerialOptions)
	g.GET("/options/available", m.h.QueryRequisitionAvailable)
	g.GET("/options/stock-pick", m.h.GetStockPickOptions)
	g.GET("/requisition-options", m.h.GetRequisitionOptions)

	// 领用申请单
	g.GET("/requisitions", r.Perm(PermRequisitionList), m.h.ListRequisitions)
	g.GET("/requisitions/:id", r.Perm(PermRequisitionList), m.h.GetRequisition)
	g.POST("/requisitions", r.Perm(PermRequisitionAdd), m.h.CreateRequisition)
	g.PUT("/requisitions/:id", r.Perm(PermRequisitionEdit), m.h.UpdateRequisition)
	g.DELETE("/requisitions/:id", r.Perm(PermRequisitionRemove), m.h.DeleteRequisition)
	g.POST("/requisitions/:id/submit", r.Perm(PermRequisitionSubmit), m.h.SubmitRequisition)
	g.POST("/requisitions/:id/unaudit", r.Perm(PermRequisitionUnaudit), m.h.UnauditRequisition)
	g.POST("/requisitions/:id/close", r.Perm(PermRequisitionClose), m.h.CloseRequisition)
	g.POST("/requisitions/:id/reopen", r.Perm(PermRequisitionReopen), m.h.ReopenRequisition)
	g.POST("/requisitions/:id/push-other-out", r.Perm(PermRequisitionPush), m.h.PushRequisitionToOtherOut)

	// 实时库存、流水、预留、批次与序列号
	g.GET("/stocks", r.Perm(PermStockList), m.h.ListStocks)
	g.GET("/stocks/detail", r.Perm(PermStockList), m.h.GetStockDetail)
	g.GET("/ledgers", r.Perm(PermLedgerList), m.h.ListLedgers)
	g.GET("/reserves", r.Perm(PermReserveList), m.h.ListReserves)
	g.GET("/batches", r.Perm(PermBatchList), m.h.ListBatches)
	g.GET("/serials", r.Perm(PermSerialList), m.h.ListSerials)
	g.GET("/serials/:serialNo/trace", r.Perm(PermSerialList), m.h.GetSerialTrace)

	// 单据序列号池（登录后可用，按租户与仓库范围权限隔离，供各业务单据大批量序列号录入与出库挑号）
	g.GET("/serial-pools/in-stock", m.h.ListInStockSerialOptions)
	g.GET("/serial-pools/:poolId", m.h.ListSerialPool)
	g.POST("/serial-pools/:poolId/append", m.h.AppendSerialPool)
	g.POST("/serial-pools/:poolId/import", m.h.ImportSerialPool)
	g.POST("/serial-pools/:poolId/pick-in-stock", m.h.PickInStockSerials)
	g.POST("/serial-pools/:poolId/validate", m.h.ValidateSerialPool)
	g.DELETE("/serial-pools/:poolId/items", m.h.RemoveSerialPoolItems)
	g.GET("/serial-pools/:poolId/export", m.h.ExportSerialPool)

	// 期初库存单
	g.GET("/init", r.Perm(PermInitList), m.h.ListInits)
	g.GET("/init/:id", r.Perm(PermInitList), m.h.GetInit)
	g.POST("/init", r.Perm(PermInitAdd), m.h.CreateInit)
	g.PUT("/init/:id", r.Perm(PermInitEdit), m.h.UpdateInit)
	g.DELETE("/init/:id", r.Perm(PermInitRemove), m.h.DeleteInit)
	g.POST("/init/:id/audit", r.Perm(PermInitAudit), m.h.AuditInit)
	g.POST("/init/:id/unaudit", r.Perm(PermInitUnaudit), m.h.UnauditInit)

	// 其他入库单
	g.GET("/other-in", r.Perm(PermOtherInList), m.h.ListOtherIns)
	g.GET("/other-in/:id", r.Perm(PermOtherInList), m.h.GetOtherIn)
	g.POST("/other-in", r.Perm(PermOtherInAdd), m.h.CreateOtherIn)
	g.PUT("/other-in/:id", r.Perm(PermOtherInEdit), m.h.UpdateOtherIn)
	g.DELETE("/other-in/:id", r.Perm(PermOtherInRemove), m.h.DeleteOtherIn)
	g.POST("/other-in/:id/audit", r.Perm(PermOtherInAudit), m.h.AuditOtherIn)
	g.POST("/other-in/:id/unaudit", r.Perm(PermOtherInUnaudit), m.h.UnauditOtherIn)

	// 其他出库单
	g.GET("/other-out", r.Perm(PermOtherOutList), m.h.ListOtherOuts)
	g.GET("/other-out/:id", r.Perm(PermOtherOutList), m.h.GetOtherOut)
	g.POST("/other-out", r.Perm(PermOtherOutAdd), m.h.CreateOtherOut)
	g.PUT("/other-out/:id", r.Perm(PermOtherOutEdit), m.h.UpdateOtherOut)
	g.DELETE("/other-out/:id", r.Perm(PermOtherOutRemove), m.h.DeleteOtherOut)
	g.POST("/other-out/:id/audit", r.Perm(PermOtherOutAudit), m.h.AuditOtherOut)
	g.POST("/other-out/:id/unaudit", r.Perm(PermOtherOutUnaudit), m.h.UnauditOtherOut)

	// 库存调拨单
	g.GET("/transfers", r.Perm(PermTransferList), m.h.ListTransfers)
	g.GET("/transfers/:id", r.Perm(PermTransferList), m.h.GetTransfer)
	g.POST("/transfers", r.Perm(PermTransferAdd), m.h.CreateTransfer)
	g.PUT("/transfers/:id", r.Perm(PermTransferEdit), m.h.UpdateTransfer)
	g.DELETE("/transfers/:id", r.Perm(PermTransferRemove), m.h.DeleteTransfer)
	g.POST("/transfers/:id/audit", r.Perm(PermTransferAudit), m.h.AuditTransfer)
	g.POST("/transfers/:id/receive", r.Perm(PermTransferReceive), m.h.ReceiveTransfer)
	g.POST("/transfers/:id/unaudit", r.Perm(PermTransferUnaudit), m.h.UnauditTransfer)

	// 盘点管理（盘点方案 -> 盘点单 -> 盘盈盘亏单）
	g.GET("/count-plans", r.Perm(PermCountList), m.h.ListCountPlans)
	g.GET("/count-plans/:id", r.Perm(PermCountList), m.h.GetCountPlan)
	g.POST("/count-plans", r.Perm(PermCountAdd), m.h.CreateCountPlan)
	g.POST("/count-plans/:id/start", r.Perm(PermCountFreeze), m.h.StartCountPlan)
	g.POST("/count-plans/:id/cancel", r.Perm(PermCountFreeze), m.h.CancelCountPlan)
	g.GET("/counts", r.Perm(PermCountList), m.h.ListCounts)
	g.GET("/counts/:id", r.Perm(PermCountList), m.h.GetCount)
	g.PUT("/counts/:id/items", r.Perm(PermCountEdit), m.h.UpdateCountItems)
	g.POST("/counts/:id/generate-diff", r.Perm(PermCountEdit), m.h.GenerateCountDiff)
	g.GET("/count-diffs", r.Perm(PermCountList), m.h.ListCountDiffs)
	g.GET("/count-diffs/:id", r.Perm(PermCountList), m.h.GetCountDiff)
	g.POST("/count-diffs/:id/audit", r.Perm(PermCountAudit), m.h.AuditCountDiff)

	// 收发存汇总
	g.GET("/summary", r.Perm(PermSummaryList), m.h.GetSummary)

	// 库存预警中心与规则配置
	g.GET("/alerts", r.Perm(PermAlertList), m.h.ListAlertLogs)
	g.POST("/alerts/scan", r.Perm(PermAlertScan), m.h.ScanAlerts)
	g.POST("/alerts/batch-resolve", r.Perm(PermAlertManage), m.h.BatchResolveAlertLogs)
	g.POST("/alerts/:id/resolve", r.Perm(PermAlertManage), m.h.ResolveAlertLog)
	g.GET("/alert-rules", r.Perm(PermAlertList), m.h.ListAlertRules)
	g.POST("/alert-rules", r.Perm(PermAlertManage), m.h.CreateAlertRule)
	g.PUT("/alert-rules/:id", r.Perm(PermAlertManage), m.h.UpdateAlertRule)
	g.PUT("/alert-rules/:id/toggle", r.Perm(PermAlertManage), m.h.ToggleAlertRule)
	g.DELETE("/alert-rules/:id", r.Perm(PermAlertManage), m.h.DeleteAlertRule)
}
