package plan

import (
	billapi "base-admin/modules/bill/api"
	invapi "base-admin/modules/inv/api"
	mdmapi "base-admin/modules/mdm/api"
	mfgapi "base-admin/modules/mfg/api"
	planapi "base-admin/modules/plan/api"
	"base-admin/modules/plan/internal/handler"
	"base-admin/modules/plan/internal/service"
	"base-admin/modules/plan/locales"
	purapi "base-admin/modules/pur/api"
	salapi "base-admin/modules/sal/api"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
)

// Module ERP 计划管理与 MRP 模块（WP-15）。
type Module struct {
	svc     *service.Service
	h       *handler.Handler
	billSvc billapi.Service
}

// New 创建 plan 模块实例（全系统唯一同时依赖 sal/pur/mfg/inv/mdm 的编排中枢）。
func New(
	mdmSvc mdmapi.Service,
	billSvc billapi.Service,
	invSvc invapi.Service,
	purSvc purapi.Service,
	salSvc salapi.Service,
	mfgSvc mfgapi.Service,
) *Module {
	svc := service.New(mdmSvc, billSvc, invSvc, purSvc, salSvc, mfgSvc)
	return &Module{
		svc:     svc,
		h:       handler.New(svc),
		billSvc: billSvc,
	}
}

func (m *Module) Name() string { return "plan" }

func (m *Module) DependsOn() []string {
	return []string{"core", "bill", "mdm", "inv", "pur", "sal", "mfg"}
}

// API 返回供外部调用的 plan/api.Service。
func (m *Module) API() planapi.Service { return m.svc }

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}
	m.svc.BindKernel(k)
	m.registerMCPTools(k)
	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "plan",
		SchemaFile: "server/modules/plan/sql/schema.sql",
		SeedFile:   "server/modules/plan/sql/seed.sql",
		TenantFile: "server/modules/plan/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{Name: "plan_demand", Columns: []string{"id", "bill_no", "demand_type", "source_type", "source_id", "source_line_id", "source_bill_no", "customer_id", "item_id", "unit_id", "qty", "consumed_qty", "net_qty", "required_date", "plan_strategy", "plan_track_no", "priority", "status", "remark"}, Tenant: true},
			{Name: "plan_mrp_run", Columns: []string{"id", "run_no", "run_mode", "scope_desc", "params_json", "status", "demand_count", "order_count", "make_count", "buy_count", "duration_ms", "error_msg", "started_at", "finished_at"}, Tenant: true},
			{Name: "plan_mrp_detail", Columns: []string{"id", "run_id", "llc", "item_id", "plan_strategy", "plan_track_no", "supply_type", "gross_qty", "avail_stock_qty", "expected_in_qty", "reserved_qty", "safety_stock_qty", "net_qty", "planned_qty", "required_date", "source_demands"}, Tenant: true},
			{Name: "plan_order", Columns: []string{"id", "bill_no", "mrp_run_id", "supply_type", "item_id", "bom_id", "unit_id", "qty", "plan_start_date", "plan_end_date", "plan_strategy", "plan_track_no", "priority", "status", "target_bill_type", "target_bill_id", "target_bill_no", "source_demands", "remark"}, Tenant: true},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/plan")

	// 需求池
	g.GET("/demands", r.Perm(PermDemandList), m.h.ListDemands)
	g.POST("/demands", r.Perm(PermDemandAdd), r.OperLog("需求池", httpx.OpCreate), m.h.CreateDemand)
	g.PUT("/demands/:id", r.Perm(PermDemandEdit), r.OperLog("需求池", httpx.OpUpdate), m.h.UpdateDemand)
	g.DELETE("/demands/:id", r.Perm(PermDemandRemove), r.OperLog("需求池", httpx.OpDelete), m.h.DeleteDemand)
	g.POST("/demands/sync-sales", r.Perm(PermDemandSync), r.OperLog("同步销售需求", httpx.OpCreate), m.h.SyncSalesDemands)
	g.POST("/track-release", r.Perm(PermDemandEdit), r.OperLog("MTO跟踪号调剂", httpx.OpUpdate), m.h.ReleaseTrackNo)

	// MRP 运算与溯源
	g.GET("/mrp-runs", r.Perm(PermMrpList), m.h.ListMrpRuns)
	g.GET("/mrp-runs/:id", r.Perm(PermMrpList), m.h.GetMrpRun)
	g.POST("/mrp-runs", r.Perm(PermMrpRun), r.OperLog("执行MRP运算", httpx.OpCreate), m.h.RunMRP)

	// 计划订单与投放
	g.GET("/orders", r.Perm(PermOrderList), m.h.ListPlanOrders)
	g.PUT("/orders/:id", r.Perm(PermOrderEdit), r.OperLog("调整计划订单", httpx.OpUpdate), m.h.UpdatePlanOrder)
	g.POST("/orders/confirm", r.Perm(PermOrderEdit), r.OperLog("确认计划订单", httpx.OpUpdate), m.h.ConfirmPlanOrders)
	g.POST("/orders/cancel", r.Perm(PermOrderEdit), r.OperLog("取消计划订单", httpx.OpUpdate), m.h.CancelPlanOrders)
	g.POST("/orders/release", r.Perm(PermOrderRelease), r.OperLog("投放计划订单", httpx.OpCreate), m.h.ReleaseOrders)

	// 计划采购成本视图、齐套分析与销售一键下达生产
	g.POST("/cost-analysis", r.Perm(PermOrderCost), m.h.CostAnalysis)
	g.POST("/preview", r.Perm(PermOrderCost), m.h.CostAnalysis)
	g.POST("/kitting-check", r.Perm(PermKittingCheck), m.h.KittingCheck)
	g.POST("/kitting-to-pur", r.Perm(PermOrderRelease), r.OperLog("齐套缺料转采购", httpx.OpCreate), m.h.KittingShortageToPur)
	g.POST("/quick-from-sales", r.Perm(PermQuickPlan), r.OperLog("销售一键下达生产", httpx.OpCreate), m.h.QuickPlanFromSales)
}
