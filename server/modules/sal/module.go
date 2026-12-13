package sal

import (
	"context"

	billapi "base-admin/modules/bill/api"
	impexpapi "base-admin/modules/impexp/api"
	invapi "base-admin/modules/inv/api"
	mdmapi "base-admin/modules/mdm/api"
	purapi "base-admin/modules/pur/api"
	salapi "base-admin/modules/sal/api"
	"base-admin/modules/sal/internal/handler"
	salimpexp "base-admin/modules/sal/internal/impexp"
	"base-admin/modules/sal/internal/service"
	"base-admin/modules/sal/locales"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
)

// Module ERP 销售管理模块（商机、销售计划、价目表、报价、订单/信用/锁库、出库、发运、退货、任务动态预览）。
type Module struct {
	svc       *service.Service
	h         *handler.Handler
	billSvc   billapi.Service
	impexpReg impexpapi.Registry
}

// New 创建 sal 模块实例，依赖 mdm/bill/inv/pur 对外契约，可选注册 impexp 导入导出。
func New(mdmSvc mdmapi.Service, billSvc billapi.Service, invSvc invapi.Service, purSvc purapi.Service, impexpReg ...impexpapi.Registry) *Module {
	var reg impexpapi.Registry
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

func (m *Module) Name() string { return "sal" }

func (m *Module) DependsOn() []string { return []string{"core", "bill", "mdm", "inv", "pur"} }

// API 返回供业务模块（plan/mfg/fin/mcp 等）调用的 sal/api.Service。
func (m *Module) API() salapi.Service { return m.svc }

// SetFinArProvider 注入财务应收与回款准时率提供者（由 registry.go 在启用 fin 模块时调用）。
func (m *Module) SetFinArProvider(p service.FinArProvider) {
	m.svc.SetFinArProvider(p)
}

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}
	m.svc.BindKernel(k)
	salimpexp.Register(m.impexpReg, m.svc, salimpexp.Perms{
		PriceListImport: PermPriceListImport,
		PriceListExport: PermPriceListExport,
		OrderImport:     PermOrderImport,
		OrderExport:     PermOrderExport,
	})
	k.Ext.JobRegistry.Add(m.Name(), ext.Job{
		Key:         "sal.customer_score.monthly",
		Name:        "客户月度信誉度评分重算",
		DefaultCron: "0 3 1 * *",
		Run: func(ctx context.Context) error {
			return m.svc.RecalcAllCustomerScoresAllTenants(ctx)
		},
	})
	m.registerMCPTools(k)
	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "sal",
		SchemaFile: "server/modules/sal/sql/schema.sql",
		SeedFile:   "server/modules/sal/sql/seed.sql",
		TenantFile: "server/modules/sal/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{Name: "sal_price_list", Columns: []string{"id", "bill_no", "name", "customer_id", "price_level", "currency_code", "tax_included", "effective_from", "effective_to", "doc_status", "remark", "version", "approved_by", "approved_at"}, Tenant: true},
			{Name: "sal_price_list_item", Columns: []string{"id", "price_list_id", "line_no", "item_id", "unit_id", "min_qty", "price", "tax_rate", "price_with_tax", "floor_price", "floor_price_with_tax", "remark"}, Tenant: true},
			{Name: "sal_opportunity", Columns: []string{"id", "bill_no", "bill_date", "title", "customer_id", "owner_id", "dept_id", "stage", "win_prob", "expected_close_date", "currency_code", "exchange_rate", "tax_included", "plan_track_no", "loss_reason", "total_qty", "total_amount", "total_tax_amount", "total_amount_with_tax", "weighted_amount", "weighted_amount_with_tax", "est_cost", "est_profit", "est_margin_rate", "exec_status", "closed", "remark", "version"}, Tenant: true},
			{Name: "sal_opportunity_item", Columns: []string{"id", "opportunity_id", "line_no", "item_id", "unit_id", "qty", "base_qty", "planned_qty", "linked_qty", "executed_qty", "est_price", "tax_rate", "est_price_with_tax", "est_amount", "est_tax_amount", "est_amount_with_tax", "expected_date", "closed", "remark"}, Tenant: true},
			{Name: "sal_forecast", Columns: []string{"id", "bill_no", "bill_date", "title", "period_type", "period_start", "period_end", "customer_id", "owner_id", "dept_id", "currency_code", "exchange_rate", "tax_included", "doc_status", "exec_status", "closed", "source_channel", "total_qty", "total_amount", "total_tax_amount", "total_amount_with_tax", "remark", "version", "approved_by", "approved_at"}, Tenant: true},
			{Name: "sal_forecast_item", Columns: []string{"id", "forecast_id", "line_no", "customer_id", "item_id", "unit_id", "qty", "base_qty", "consumed_qty", "planned_qty", "linked_qty", "executed_qty", "target_price", "tax_rate", "target_price_with_tax", "est_amount", "est_tax_amount", "est_amount_with_tax", "expected_date", "closed", "remark"}, Tenant: true},
			{Name: "sal_quotation", Columns: []string{"id", "bill_no", "bill_date", "customer_id", "owner_id", "dept_id", "source_opp_id", "quote_version", "valid_from", "valid_to", "currency_code", "exchange_rate", "tax_included", "payment_term_id", "below_floor_price", "low_margin", "source_channel", "doc_status", "exec_status", "closed", "total_qty", "total_amount", "total_tax_amount", "total_amount_with_tax", "base_amount", "base_amount_with_tax", "est_cost", "est_profit", "est_margin_rate", "remark", "version", "approved_by", "approved_at"}, Tenant: true},
			{Name: "sal_quotation_item", Columns: []string{"id", "quotation_id", "line_no", "item_id", "unit_id", "qty", "base_qty", "linked_qty", "executed_qty", "price", "tax_rate", "price_with_tax", "discount_rate", "amount", "tax_amount", "amount_with_tax", "base_amount", "base_amount_with_tax", "price_source", "floor_price", "below_floor", "delivery_date", "src_type", "src_id", "src_line_id", "closed", "remark"}, Tenant: true},
			{Name: "sal_order", Columns: []string{"id", "bill_no", "bill_date", "customer_id", "owner_id", "dept_id", "warehouse_id", "currency_code", "exchange_rate", "tax_included", "payment_term_id", "expected_date", "source_quote_id", "source_opp_id", "plan_track_no", "credit_exceeded", "credit_warning", "below_floor_price", "low_margin", "reserved", "source_channel", "doc_status", "exec_status", "closed", "total_qty", "total_amount", "total_tax_amount", "total_amount_with_tax", "base_amount", "base_amount_with_tax", "est_revenue", "est_cost", "est_profit", "est_margin_rate", "actual_out_revenue", "actual_out_revenue_with_tax", "actual_out_cost", "actual_return_revenue", "actual_return_revenue_with_tax", "actual_return_cost", "remark", "version", "approved_by", "approved_at"}, Tenant: true},
			{Name: "sal_order_item", Columns: []string{"id", "order_id", "line_no", "item_id", "unit_id", "qty", "base_qty", "planned_qty", "linked_qty", "executed_qty", "returned_qty", "reserved_qty", "price", "tax_rate", "price_with_tax", "discount_rate", "amount", "tax_amount", "amount_with_tax", "base_amount", "base_amount_with_tax", "price_source", "floor_price", "below_floor", "expected_date", "warehouse_id", "src_type", "src_id", "src_line_id", "closed", "remark"}, Tenant: true},
			{Name: "sal_outbound", Columns: []string{"id", "bill_no", "bill_date", "customer_id", "warehouse_id", "order_id", "currency_code", "exchange_rate", "tax_included", "source_channel", "doc_status", "exec_status", "post_seq", "total_qty", "total_amount", "total_tax_amount", "total_amount_with_tax", "base_amount", "base_amount_with_tax", "total_cost_amount", "actual_profit", "actual_margin_rate", "on_time_delivery", "remark", "version", "approved_by", "approved_at"}, Tenant: true},
			{Name: "sal_outbound_item", Columns: []string{"id", "outbound_id", "line_no", "so_id", "so_item_id", "item_id", "unit_id", "qty", "base_qty", "linked_qty", "returned_qty", "warehouse_id", "location_id", "batch_no", "serial_nos", "price", "tax_rate", "price_with_tax", "amount", "tax_amount", "amount_with_tax", "base_amount", "base_amount_with_tax", "cost_unit_price", "cost_amount", "line_profit", "on_time", "remark"}, Tenant: true},
			{Name: "sal_shipment", Columns: []string{"id", "shipment_no", "customer_id", "outbound_ids", "outbound_nos", "carrier", "tracking_no", "ship_status", "shipped_at", "delivered_at", "receiver_name", "receiver_phone", "shipping_address", "freight_amount", "receipt_note", "remark", "version"}, Tenant: true},
			{Name: "sal_return", Columns: []string{"id", "bill_no", "bill_date", "customer_id", "warehouse_id", "return_type", "outbound_id", "order_id", "currency_code", "exchange_rate", "tax_included", "return_reason", "is_quality_issue", "source_channel", "doc_status", "post_seq", "total_qty", "total_amount", "total_tax_amount", "total_amount_with_tax", "base_amount", "base_amount_with_tax", "total_cost_amount", "remark", "version", "approved_by", "approved_at"}, Tenant: true},
			{Name: "sal_return_item", Columns: []string{"id", "return_id", "line_no", "outbound_id", "outbound_item_id", "so_id", "so_item_id", "item_id", "unit_id", "qty", "base_qty", "warehouse_id", "location_id", "batch_no", "serial_nos", "price", "tax_rate", "price_with_tax", "amount", "tax_amount", "amount_with_tax", "base_amount", "base_amount_with_tax", "cost_unit_price", "cost_amount", "remark"}, Tenant: true},
			{Name: "sal_customer_score", Columns: []string{"id", "customer_id", "period_month", "payment_on_time_rate", "payment_score", "return_rate", "return_score", "fulfill_rate", "fulfill_score", "eval_raw_avg", "eval_score", "incident_deduct", "total_score", "grade", "outbound_qty", "non_quality_return_qty", "order_count", "cancelled_count", "eval_count", "incident_count", "has_fin_data", "calculated_at"}, Tenant: true},
			{Name: "sal_customer_eval", Columns: []string{"id", "bill_no", "bill_date", "customer_id", "eval_mode", "eval_period", "source_bill_type", "source_bill_id", "source_bill_no", "star_rating", "communication_score", "payment_willingness_score", "potential_score", "cooperation_score", "total_score", "tags", "comment", "doc_status", "evaluator_id", "approved_by", "approved_at", "version"}, Tenant: true},
			{Name: "sal_customer_incident", Columns: []string{"id", "customer_id", "incident_date", "incident_type", "severity", "title", "description", "deduct_score", "source_bill_type", "source_bill_id", "source_bill_no", "attachment_ids", "status", "recorded_by", "resolved_at", "resolution_note"}, Tenant: true},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/sal")

	// 销售任务动态预览、取价、历史售价与信用检查
	g.POST("/preview", r.Perm(PermOrderList), m.h.Preview)
	g.POST("/price-lookup", r.Perm(PermPriceListList), m.h.LookupPrice)
	g.GET("/history-prices", r.Perm(PermOrderList), m.h.HistoryPrices)
	g.GET("/credit-check", r.Perm(PermOrderList), m.h.CheckCredit)

	// 商机管理
	g.GET("/opportunities", r.Perm(PermOpportunityList), m.h.ListOpportunities)
	g.POST("/opportunities", r.Perm(PermOpportunityAdd), r.OperLog("商机管理", httpx.OpCreate), m.h.CreateOpportunity)
	g.GET("/opportunities/:id", r.Perm(PermOpportunityList), m.h.GetOpportunity)
	g.PUT("/opportunities/:id", r.Perm(PermOpportunityEdit), r.OperLog("商机管理", httpx.OpUpdate), m.h.UpdateOpportunity)
	g.DELETE("/opportunities/:id", r.Perm(PermOpportunityRemove), r.OperLog("商机管理", httpx.OpDelete), m.h.DeleteOpportunity)
	g.POST("/opportunities/:id/stage", r.Perm(PermOpportunityStage), r.OperLog("商机阶段推进", httpx.OpUpdate), m.h.AdvanceOpportunityStage)
	g.POST("/opportunities/:id/push-quotation", r.Perm(PermOpportunityPush), r.OperLog("商机转化报价", httpx.OpCreate), m.h.PushOpportunityToQuotation)
	g.POST("/opportunities/:id/push-order", r.Perm(PermOpportunityPush), r.OperLog("商机赢单转订单", httpx.OpCreate), m.h.PushOpportunityToOrder)

	// 销售计划
	g.GET("/forecasts", r.Perm(PermForecastList), m.h.ListForecasts)
	g.POST("/forecasts", r.Perm(PermForecastAdd), r.OperLog("销售计划", httpx.OpCreate), m.h.CreateForecast)
	g.GET("/forecasts/:id", r.Perm(PermForecastList), m.h.GetForecast)
	g.PUT("/forecasts/:id", r.Perm(PermForecastEdit), r.OperLog("销售计划", httpx.OpUpdate), m.h.UpdateForecast)
	g.DELETE("/forecasts/:id", r.Perm(PermForecastRemove), r.OperLog("销售计划", httpx.OpDelete), m.h.DeleteForecast)
	g.POST("/forecasts/:id/audit", r.Perm(PermForecastAudit), r.OperLog("销售计划审核", httpx.OpUpdate), m.h.AuditForecast)
	g.POST("/forecasts/:id/unaudit", r.Perm(PermForecastUnaudit), r.OperLog("销售计划反审核", httpx.OpUpdate), m.h.UnauditForecast)
	g.POST("/forecasts/:id/close", r.Perm(PermForecastClose), r.OperLog("销售计划关闭", httpx.OpUpdate), m.h.CloseForecast)

	// 销售价目表
	g.GET("/price-lists", r.Perm(PermPriceListList), m.h.ListPriceLists)
	g.POST("/price-lists", r.Perm(PermPriceListAdd), r.OperLog("销售价目表", httpx.OpCreate), m.h.CreatePriceList)
	g.GET("/price-lists/:id", r.Perm(PermPriceListList), m.h.GetPriceList)
	g.PUT("/price-lists/:id", r.Perm(PermPriceListEdit), r.OperLog("销售价目表", httpx.OpUpdate), m.h.UpdatePriceList)
	g.DELETE("/price-lists/:id", r.Perm(PermPriceListRemove), r.OperLog("销售价目表", httpx.OpDelete), m.h.DeletePriceList)
	g.POST("/price-lists/:id/audit", r.Perm(PermPriceListAudit), r.OperLog("销售价目表审核", httpx.OpUpdate), m.h.AuditPriceList)
	g.POST("/price-lists/:id/unaudit", r.Perm(PermPriceListUnaudit), r.OperLog("销售价目表反审核", httpx.OpUpdate), m.h.UnauditPriceList)

	// 销售报价单
	g.GET("/quotations", r.Perm(PermQuotationList), m.h.ListQuotations)
	g.POST("/quotations", r.Perm(PermQuotationAdd), r.OperLog("销售报价单", httpx.OpCreate), m.h.CreateQuotation)
	g.GET("/quotations/:id", r.Perm(PermQuotationList), m.h.GetQuotation)
	g.PUT("/quotations/:id", r.Perm(PermQuotationEdit), r.OperLog("销售报价单", httpx.OpUpdate), m.h.UpdateQuotation)
	g.DELETE("/quotations/:id", r.Perm(PermQuotationRemove), r.OperLog("销售报价单", httpx.OpDelete), m.h.DeleteQuotation)
	g.POST("/quotations/:id/audit", r.Perm(PermQuotationAudit), r.OperLog("销售报价审核", httpx.OpUpdate), m.h.AuditQuotation)
	g.POST("/quotations/:id/unaudit", r.Perm(PermQuotationUnaudit), r.OperLog("销售报价反审核", httpx.OpUpdate), m.h.UnauditQuotation)
	g.POST("/quotations/:id/close", r.Perm(PermQuotationClose), r.OperLog("销售报价关闭", httpx.OpUpdate), m.h.CloseQuotation)
	g.POST("/quotations/:id/push-order", r.Perm(PermQuotationPush), r.OperLog("报价下推订单", httpx.OpCreate), m.h.PushQuotationToOrder)

	// 销售订单
	g.GET("/orders", r.Perm(PermOrderList), m.h.ListOrders)
	g.POST("/orders", r.Perm(PermOrderAdd), r.OperLog("销售订单", httpx.OpCreate), m.h.CreateOrder)
	g.GET("/orders/:id", r.Perm(PermOrderList), m.h.GetOrder)
	g.PUT("/orders/:id", r.Perm(PermOrderEdit), r.OperLog("销售订单", httpx.OpUpdate), m.h.UpdateOrder)
	g.DELETE("/orders/:id", r.Perm(PermOrderRemove), r.OperLog("销售订单", httpx.OpDelete), m.h.DeleteOrder)
	g.POST("/orders/:id/audit", r.Perm(PermOrderAudit), r.OperLog("销售订单审核", httpx.OpUpdate), m.h.AuditOrder)
	g.POST("/orders/:id/unaudit", r.Perm(PermOrderUnaudit), r.OperLog("销售订单反审核", httpx.OpUpdate), m.h.UnauditOrder)
	g.POST("/orders/:id/close", r.Perm(PermOrderClose), r.OperLog("销售订单关闭", httpx.OpUpdate), m.h.CloseOrder)
	g.POST("/orders/:id/reopen", r.Perm(PermOrderClose), r.OperLog("销售订单反关闭", httpx.OpUpdate), m.h.ReopenOrder)
	g.POST("/orders/:id/push-outbound", r.Perm(PermOrderPush), r.OperLog("销售订单下推出库", httpx.OpCreate), m.h.PushOrderToOutbound)

	// 销售出库单
	g.GET("/outbounds", r.Perm(PermOutboundList), m.h.ListOutbounds)
	g.POST("/outbounds", r.Perm(PermOutboundAdd), r.OperLog("销售出库单", httpx.OpCreate), m.h.CreateOutbound)
	g.GET("/outbounds/:id", r.Perm(PermOutboundList), m.h.GetOutbound)
	g.PUT("/outbounds/:id", r.Perm(PermOutboundEdit), r.OperLog("销售出库单", httpx.OpUpdate), m.h.UpdateOutbound)
	g.DELETE("/outbounds/:id", r.Perm(PermOutboundRemove), r.OperLog("销售出库单", httpx.OpDelete), m.h.DeleteOutbound)
	g.POST("/outbounds/:id/audit", r.Perm(PermOutboundAudit), r.OperLog("销售出库审核过账", httpx.OpUpdate), m.h.AuditOutbound)
	g.POST("/outbounds/:id/unaudit", r.Perm(PermOutboundUnaudit), r.OperLog("销售出库反审核冲销", httpx.OpUpdate), m.h.UnauditOutbound)
	g.POST("/outbounds/:id/push-return", r.Perm(PermOutboundPush), r.OperLog("销售出库下推退货", httpx.OpCreate), m.h.PushOutboundToReturn)

	// 发运管理
	g.GET("/shipments", r.Perm(PermShipmentList), m.h.ListShipments)
	g.POST("/shipments", r.Perm(PermShipmentAdd), r.OperLog("发运管理", httpx.OpCreate), m.h.CreateShipment)
	g.GET("/shipments/:id", r.Perm(PermShipmentList), m.h.GetShipment)
	g.PUT("/shipments/:id", r.Perm(PermShipmentEdit), r.OperLog("发运管理", httpx.OpUpdate), m.h.UpdateShipment)
	g.DELETE("/shipments/:id", r.Perm(PermShipmentRemove), r.OperLog("发运管理", httpx.OpDelete), m.h.DeleteShipment)
	g.POST("/shipments/:id/dispatch", r.Perm(PermShipmentDeliver), r.OperLog("发运发货", httpx.OpUpdate), m.h.DispatchShipment)
	g.POST("/shipments/:id/deliver", r.Perm(PermShipmentDeliver), r.OperLog("发运签收", httpx.OpUpdate), m.h.DeliverShipment)

	// 销售退货单
	g.GET("/returns", r.Perm(PermReturnList), m.h.ListReturns)
	g.POST("/returns", r.Perm(PermReturnAdd), r.OperLog("销售退货单", httpx.OpCreate), m.h.CreateReturn)
	g.GET("/returns/:id", r.Perm(PermReturnList), m.h.GetReturn)
	g.PUT("/returns/:id", r.Perm(PermReturnEdit), r.OperLog("销售退货单", httpx.OpUpdate), m.h.UpdateReturn)
	g.DELETE("/returns/:id", r.Perm(PermReturnRemove), r.OperLog("销售退货单", httpx.OpDelete), m.h.DeleteReturn)
	g.POST("/returns/:id/audit", r.Perm(PermReturnAudit), r.OperLog("销售退货审核过账", httpx.OpUpdate), m.h.AuditReturn)
	g.POST("/returns/:id/unaudit", r.Perm(PermReturnUnaudit), r.OperLog("销售退货反审核冲销", httpx.OpUpdate), m.h.UnauditReturn)

	// WP-18 客户 360：历史售价、信誉度评分、评价单、异常事件
	g.GET("/customers/:customerId/price-history", r.Perm(PermCustomer360View), m.h.CustomerPriceHistory)
	g.GET("/customers/:customerId/score", r.Perm(PermCustomer360View), m.h.GetCustomerScore)
	g.POST("/customers/:customerId/score/recalc", r.Perm(PermCustomerScoreRecalc), r.OperLog("客户信誉重算", httpx.OpUpdate), m.h.RecalcCustomerScore)
	g.GET("/customers/:customerId/360", r.Perm(PermCustomer360View), m.h.GetCustomer360Summary)

	g.GET("/customer-evals", r.Perm(PermCustomerEvalList), m.h.ListCustomerEvals)
	g.POST("/customer-evals", r.Perm(PermCustomerEvalAdd), r.OperLog("客户评价单", httpx.OpCreate), m.h.CreateCustomerEval)
	g.PUT("/customer-evals/:id", r.Perm(PermCustomerEvalEdit), r.OperLog("客户评价单", httpx.OpUpdate), m.h.UpdateCustomerEval)
	g.DELETE("/customer-evals/:id", r.Perm(PermCustomerEvalRemove), r.OperLog("客户评价单", httpx.OpDelete), m.h.DeleteCustomerEval)
	g.POST("/customer-evals/:id/audit", r.Perm(PermCustomerEvalAudit), r.OperLog("客户评价审核", httpx.OpUpdate), m.h.AuditCustomerEval)

	g.GET("/customer-incidents", r.Perm(PermCustomerIncidentList), m.h.ListCustomerIncidents)
	g.POST("/customer-incidents", r.Perm(PermCustomerIncidentAdd), r.OperLog("客户异常事件", httpx.OpCreate), m.h.CreateCustomerIncident)
	g.PUT("/customer-incidents/:id", r.Perm(PermCustomerIncidentEdit), r.OperLog("客户异常事件", httpx.OpUpdate), m.h.UpdateCustomerIncident)
	g.DELETE("/customer-incidents/:id", r.Perm(PermCustomerIncidentRemove), r.OperLog("客户异常事件", httpx.OpDelete), m.h.DeleteCustomerIncident)
}
