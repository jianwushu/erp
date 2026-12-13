package inv

import (
	"context"

	billapi "base-admin/modules/bill/api"
	impexpapi "base-admin/modules/impexp/api"
	invapi "base-admin/modules/inv/api"
	"base-admin/modules/inv/internal/handler"
	invimpexp "base-admin/modules/inv/internal/impexp"
	"base-admin/modules/inv/internal/service"
	"base-admin/modules/inv/locales"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/schema"
)

// Module ERP 库存管理模块（唯一写库存入口 + 库内单据 + 盘点 + 预警 + 供需推演）。
type Module struct {
	svc       *service.Service
	h         *handler.Handler
	billSvc   billapi.Service
	impexpReg impexpapi.Registry
}

// New 创建 inv 模块实例，依赖 mdm 与 bill 对外服务接口；可选传入 impexp.Registry 注册期初导入导出。
func New(mdmSvc mdmapi.Service, billSvc billapi.Service, impexpReg ...impexpapi.Registry) *Module {
	var reg impexpapi.Registry
	if len(impexpReg) > 0 {
		reg = impexpReg[0]
	}
	svc := service.New(mdmSvc, billSvc)
	return &Module{
		svc:       svc,
		h:         handler.New(svc),
		billSvc:   billSvc,
		impexpReg: reg,
	}
}

func (m *Module) Name() string { return "inv" }

func (m *Module) DependsOn() []string { return []string{"core", "bill", "mdm"} }

// API 返回供业务模块（pur/sal/mfg/plan/fin）调用的库存核心服务。
func (m *Module) API() invapi.Service { return m.svc }

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}
	m.svc.BindKernel(k)

	// 注册内置供需数据源（库内待审出入库单 + 两步调拨在途单）
	m.svc.RegisterSupplyDemand(service.NewDocsSupplyDemandProvider(m.svc))

	// 注册期初库存单导入导出 Provider
	invimpexp.Register(m.impexpReg, m.svc, invimpexp.Perms{
		InitImport: PermInitImport,
		InitExport: PermInitExport,
	})

	// 注册每日库存预警定时巡检任务
	k.Ext.JobRegistry.Add(m.Name(), ext.Job{
		Key:         "inv.alert.scan",
		Name:        "库存多维度预警每日巡检",
		DefaultCron: "0 2 * * *",
		Run: func(ctx context.Context) error {
			return m.svc.ScanAlertsAllTenants(ctx)
		},
	})

	// WP-21 注册不变式对账检查器、驾驶舱指标提供者与每日凌晨对账任务 inv.reconcile.daily
	if m.billSvc != nil {
		m.billSvc.RegisterReconcileChecker(m.Name(), m.svc)
		m.billSvc.RegisterDashboardProvider(m.Name(), m.svc.DashboardMetrics)
		k.Ext.JobRegistry.Add(m.Name(), ext.Job{
			Key:         "inv.reconcile.daily",
			Name:        "供应链不变式每日全量对账（I1~I10）",
			DefaultCron: "0 2 * * *",
			Run: func(ctx context.Context) error {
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
		SchemaFile: "server/modules/inv/sql/schema.sql",
		SeedFile:   "server/modules/inv/sql/seed.sql",
		TenantFile: "server/modules/inv/sql/tenant.sql",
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
				Columns: []string{"id", "rule_name", "alert_type", "warehouse_id", "item_id", "near_expiry_days", "slow_moving_days", "include_in_transit", "enabled"},
				Tenant:  true,
			},
			{
				Name:    "inv_alert_log",
				Columns: []string{"id", "alert_type", "warehouse_id", "item_id", "batch_id", "current_qty", "threshold_qty", "status", "message", "first_raised_at", "last_checked_at"},
				Tenant:  true,
			},
			{
				Name:    "inv_period_balance",
				Columns: []string{"id", "year", "month", "warehouse_id", "item_id", "begin_qty", "begin_amount", "in_qty", "in_amount", "out_qty", "out_amount", "end_qty", "end_amount", "avg_cost"},
				Tenant:  true,
			},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/inv")

	// 实时库存、供需推演、流水、预留、批次与序列号
	g.GET("/stocks", r.Perm(PermStockList), m.h.ListStocks)
	g.GET("/supply-demand", r.Perm(PermStockList), m.h.ListSupplyDemand)
	g.GET("/projection", r.Perm(PermProjectionList), m.h.GetProjection)
	g.GET("/ledgers", r.Perm(PermLedgerList), m.h.ListLedgers)
	g.GET("/reserves", r.Perm(PermReserveList), m.h.ListReserves)
	g.GET("/batches", r.Perm(PermBatchList), m.h.ListBatches)
	g.GET("/serials", r.Perm(PermSerialList), m.h.ListSerials)
	g.GET("/serials/:serialNo/trace", r.Perm(PermSerialList), m.h.GetSerialTrace)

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
	g.GET("/counts", r.Perm(PermCountList), m.h.ListCounts)
	g.GET("/counts/:id", r.Perm(PermCountList), m.h.GetCount)
	g.PUT("/counts/:id/items", r.Perm(PermCountEdit), m.h.UpdateCountItems)
	g.POST("/counts/:id/generate-diff", r.Perm(PermCountEdit), m.h.GenerateCountDiff)
	g.GET("/count-diffs", r.Perm(PermCountList), m.h.ListCountDiffs)
	g.GET("/count-diffs/:id", r.Perm(PermCountList), m.h.GetCountDiff)
	g.POST("/count-diffs/:id/audit", r.Perm(PermCountAudit), m.h.AuditCountDiff)

	// 库存预警
	g.GET("/alert-rules", r.Perm(PermAlertList), m.h.ListAlertRules)
	g.POST("/alert-rules", r.Perm(PermAlertEdit), m.h.CreateAlertRule)
	g.PUT("/alert-rules/:id", r.Perm(PermAlertEdit), m.h.UpdateAlertRule)
	g.DELETE("/alert-rules/:id", r.Perm(PermAlertEdit), m.h.DeleteAlertRule)
	g.GET("/alerts", r.Perm(PermAlertList), m.h.ListAlerts)
	g.POST("/alerts/scan", r.Perm(PermAlertScan), m.h.ScanAlerts)
	g.POST("/alerts/:id/resolve", r.Perm(PermAlertResolve), m.h.ResolveAlert)

	// 收发存汇总与库存月结关账
	g.GET("/summary", r.Perm(PermSummaryList), m.h.GetSummary)
	g.POST("/period-close", r.Perm(PermPeriodClose), m.h.ClosePeriod)
}
