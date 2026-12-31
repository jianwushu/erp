package sal

import (
	billapi "base-admin/modules/erp/bill/api"
	erpimpexp "base-admin/pkg/appkit/impexp"
	invapi "base-admin/modules/erp/inv/api"
	mdmapi "base-admin/modules/erp/mdm/api"
	purapi "base-admin/modules/erp/pur/api"
	salapi "base-admin/modules/erp/sal/api"
	"base-admin/modules/erp/sal/internal/handler"
	salimpexp "base-admin/modules/erp/sal/internal/impexp"
	salprint "base-admin/modules/erp/sal/internal/print"
	"base-admin/modules/erp/sal/internal/service"
	"base-admin/modules/erp/sal/locales"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
)

// Module ERP 销售管理模块（商机、价目表、报价、订单/信用/锁库、出库、发运、退货、任务动态预览）。
type Module struct {
	svc       *service.Service
	h         *handler.Handler
	billSvc   billapi.Service
	impexpReg erpimpexp.Registry
}

// New 创建 sal 模块实例，依赖 mdm/bill/inv/pur 对外契约，可选注册 impexp 导入导出。
func New(mdmSvc mdmapi.Service, billSvc billapi.Service, invSvc invapi.Service, purSvc purapi.Service, impexpReg ...erpimpexp.Registry) *Module {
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

func (m *Module) Name() string { return "sal" }

func (m *Module) DependsOn() []string { return []string{"core", "bill", "mdm", "inv", "pur"} }

// API 返回供业务模块（mfg/mcp 等）调用的 sal/api.Service。
func (m *Module) API() salapi.Service { return m.svc }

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
	salprint.Register(k.Ext.PrintGateway.Get(), m.svc, salprint.Perms{
		PriceList:   PermPriceListList.Code,
		PriceChange: PermPriceChangeList.Code,
		Quotation:   PermQuotationList.Code,
		Order:       PermOrderList.Code,
		OrderChange: PermOrderChangeList.Code,
		Outbound:    PermOutboundList.Code,
		Return:      PermReturnList.Code,
		Shipment:    PermShipmentList.Code,
		Analytics:   PermAnalyticsView.Code,
	})
	m.registerMCPTools(k)
	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "sal",
		SchemaFile: "server/modules/erp/sal/sql/schema.sql",
		SeedFile:   "server/modules/erp/sal/sql/seed.sql",
		TenantFile: "server/modules/erp/sal/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{Name: "sal_price_list", Columns: []string{"id", "bill_no", "name", "customer_id", "price_level", "currency_code", "tax_included", "effective_from", "effective_to", "doc_status", "closed", "closed_by", "closed_at", "close_reason", "replaced_from_id", "remark", "version", "wf_instance_id", "approved_by", "approved_at"}, Tenant: true},
			{Name: "sal_price_list_item", Columns: []string{"id", "price_list_id", "line_no", "item_id", "unit_id", "min_qty", "price", "tax_rate", "price_with_tax", "floor_price", "floor_price_with_tax", "closed", "remark"}, Tenant: true},
			{Name: "sal_price_change", Columns: []string{"id", "bill_no", "bill_date", "price_list_id", "price_list_bill_no", "customer_id", "price_level", "currency_code", "tax_included", "change_seq", "change_reason", "doc_status", "remark", "version", "wf_instance_id", "approved_by", "approved_at"}, Tenant: true},
			{Name: "sal_price_change_item", Columns: []string{"id", "change_id", "line_no", "change_type", "price_list_item_id", "item_id", "unit_id", "min_qty", "old_price", "new_price", "old_tax_rate", "new_tax_rate", "old_price_with_tax", "new_price_with_tax", "old_floor_price", "new_floor_price", "old_floor_price_with_tax", "new_floor_price_with_tax", "old_closed", "new_closed", "remark"}, Tenant: true},
			{Name: "sal_quotation", Columns: []string{"id", "bill_no", "bill_date", "customer_id", "owner_id", "dept_id", "quote_version", "valid_from", "valid_to", "currency_code", "exchange_rate", "tax_included", "payment_term_id", "below_floor_price", "low_margin", "source_channel", "doc_status", "exec_status", "closed", "total_qty", "total_amount", "total_tax_amount", "total_amount_with_tax", "base_amount", "base_amount_with_tax", "est_cost", "est_profit", "est_margin_rate", "remark", "version", "wf_instance_id", "approved_by", "approved_at"}, Tenant: true},
			{Name: "sal_quotation_item", Columns: []string{"id", "quotation_id", "line_no", "item_id", "unit_id", "qty", "base_qty", "linked_qty", "executed_qty", "price", "tax_rate", "price_with_tax", "discount_rate", "amount", "tax_amount", "amount_with_tax", "base_amount", "base_amount_with_tax", "price_source", "floor_price", "below_floor", "delivery_date", "src_type", "src_id", "src_line_id", "closed", "remark"}, Tenant: true},
			{Name: "sal_order", Columns: []string{"id", "bill_no", "bill_date", "customer_id", "owner_id", "dept_id", "warehouse_id", "currency_code", "exchange_rate", "tax_included", "payment_term_id", "expected_date", "source_quote_id", "plan_track_no", "below_floor_price", "low_margin", "reserved", "source_channel", "doc_status", "exec_status", "closed", "total_qty", "total_amount", "total_tax_amount", "total_amount_with_tax", "base_amount", "base_amount_with_tax", "est_cost", "est_profit", "est_margin_rate", "actual_out_revenue", "actual_out_revenue_with_tax", "actual_out_cost", "actual_return_revenue", "actual_return_revenue_with_tax", "actual_return_cost", "remark", "version", "wf_instance_id", "approved_by", "approved_at"}, Tenant: true},
			{Name: "sal_order_item", Columns: []string{"id", "order_id", "line_no", "item_id", "unit_id", "qty", "base_qty", "linked_qty", "executed_qty", "returned_qty", "reserved_qty", "price", "tax_rate", "price_with_tax", "discount_rate", "amount", "tax_amount", "amount_with_tax", "base_amount", "base_amount_with_tax", "price_source", "floor_price", "below_floor", "expected_date", "warehouse_id", "src_type", "src_id", "src_line_id", "closed", "remark"}, Tenant: true},
			{Name: "sal_order_change", Columns: []string{"id", "bill_no", "bill_date", "order_id", "order_bill_no", "customer_id", "change_seq", "change_reason", "doc_status", "old_total_qty", "new_total_qty", "old_amount_with_tax", "new_amount_with_tax", "remark", "version", "wf_instance_id", "approved_by", "approved_at"}, Tenant: true},
			{Name: "sal_order_change_item", Columns: []string{"id", "change_id", "line_no", "change_type", "order_item_id", "item_id", "unit_id", "old_qty", "new_qty", "executed_qty", "old_price", "new_price", "old_price_with_tax", "new_price_with_tax", "old_tax_rate", "new_tax_rate", "old_expected_date", "new_expected_date", "old_closed", "new_closed", "remark"}, Tenant: true},
			{Name: "sal_outbound", Columns: []string{"id", "bill_no", "bill_date", "customer_id", "warehouse_id", "order_id", "currency_code", "exchange_rate", "tax_included", "source_channel", "doc_status", "exec_status", "post_seq", "total_qty", "total_amount", "total_tax_amount", "total_amount_with_tax", "base_amount", "base_amount_with_tax", "total_cost_amount", "actual_profit", "actual_margin_rate", "on_time_delivery", "remark", "version", "wf_instance_id", "approved_by", "approved_at"}, Tenant: true},
			{Name: "sal_outbound_item", Columns: []string{"id", "outbound_id", "line_no", "so_id", "so_item_id", "item_id", "unit_id", "qty", "base_qty", "linked_qty", "returned_qty", "warehouse_id", "location_id", "batch_no", "serial_pool_id", "serial_count", "price", "tax_rate", "price_with_tax", "amount", "tax_amount", "amount_with_tax", "base_amount", "base_amount_with_tax", "cost_unit_price", "cost_amount", "line_profit", "on_time", "remark"}, Tenant: true},
			{Name: "sal_shipment", Columns: []string{"id", "shipment_no", "customer_id", "outbound_ids", "outbound_nos", "carrier", "tracking_no", "ship_status", "shipped_at", "delivered_at", "receiver_name", "receiver_phone", "shipping_address", "freight_amount", "receipt_note", "remark", "version"}, Tenant: true},
			{Name: "sal_return", Columns: []string{"id", "bill_no", "bill_date", "customer_id", "warehouse_id", "return_type", "outbound_id", "order_id", "currency_code", "exchange_rate", "tax_included", "return_reason", "is_quality_issue", "source_channel", "doc_status", "post_seq", "total_qty", "total_amount", "total_tax_amount", "total_amount_with_tax", "base_amount", "base_amount_with_tax", "total_cost_amount", "remark", "version", "wf_instance_id", "approved_by", "approved_at"}, Tenant: true},
			{Name: "sal_return_item", Columns: []string{"id", "return_id", "line_no", "outbound_id", "outbound_item_id", "so_id", "so_item_id", "item_id", "unit_id", "qty", "base_qty", "warehouse_id", "location_id", "batch_no", "serial_pool_id", "serial_count", "price", "tax_rate", "price_with_tax", "amount", "tax_amount", "amount_with_tax", "base_amount", "base_amount_with_tax", "cost_unit_price", "cost_amount", "remark"}, Tenant: true},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/sal")

	// 销售公用组织人员下拉与取价/历史售价（price-lookup 对齐采购 best-price，登录态可用且自动走 L5 脱敏）
	g.GET("/org-options", m.h.ListOrgOptions)
	g.GET("/options/customers", m.h.PageCustomerOptions)
	g.GET("/options/items", m.h.PageItemOptions)
	g.POST("/price-lookup", m.h.LookupPrice)
	g.GET("/history-prices", r.Perm(PermOrderList), m.h.HistoryPrices)

	// 销售价目表（统一走审批流，审核后不支持反审核）
	g.GET("/price-lists", r.Perm(PermPriceListList), m.h.ListPriceLists)
	g.POST("/price-lists", r.Perm(PermPriceListAdd), r.OperLog("销售价目表", httpx.OpCreate), m.h.CreatePriceList)
	g.GET("/price-lists/line-changes", r.Perm(PermPriceListList), m.h.ListPriceLineChanges)
	g.GET("/price-lists/:id", r.Perm(PermPriceListList), m.h.GetPriceList)
	g.PUT("/price-lists/:id", r.Perm(PermPriceListEdit), r.OperLog("销售价目表", httpx.OpUpdate), m.h.UpdatePriceList)
	g.DELETE("/price-lists/:id", r.Perm(PermPriceListRemove), r.OperLog("销售价目表", httpx.OpDelete), m.h.DeletePriceList)
	g.POST("/price-lists/:id/submit", r.Perm(PermPriceListSubmit), r.OperLog("销售价目表提交审批", httpx.OpUpdate), m.h.SubmitPriceList)
	g.POST("/price-lists/:id/close", r.Perm(PermPriceListClose), r.OperLog("销售价目表截止", httpx.OpUpdate), m.h.ClosePriceList)

	// 销售价目变更单（统一走审批流，审核后即生效，不支持反审核）
	g.GET("/price-changes", r.Perm(PermPriceChangeList), m.h.ListPriceChanges)
	g.POST("/price-changes", r.Perm(PermPriceChangeAdd), r.OperLog("销售价目变更单", httpx.OpCreate), m.h.CreatePriceChange)
	g.GET("/price-changes/:id", r.Perm(PermPriceChangeList), m.h.GetPriceChange)
	g.PUT("/price-changes/:id", r.Perm(PermPriceChangeEdit), r.OperLog("销售价目变更单", httpx.OpUpdate), m.h.UpdatePriceChange)
	g.DELETE("/price-changes/:id", r.Perm(PermPriceChangeRemove), r.OperLog("销售价目变更单", httpx.OpDelete), m.h.DeletePriceChange)
	g.POST("/price-changes/:id/submit", r.Perm(PermPriceChangeSubmit), r.OperLog("销售价目变更提交审批", httpx.OpUpdate), m.h.SubmitPriceChange)

	// 销售报价单（统一走审批流）
	g.GET("/quotations", r.Perm(PermQuotationList), m.h.ListQuotations)
	g.POST("/quotations", r.Perm(PermQuotationAdd), r.OperLog("销售报价单", httpx.OpCreate), m.h.CreateQuotation)
	g.GET("/quotations/:id", r.Perm(PermQuotationList), m.h.GetQuotation)
	g.PUT("/quotations/:id", r.Perm(PermQuotationEdit), r.OperLog("销售报价单", httpx.OpUpdate), m.h.UpdateQuotation)
	g.DELETE("/quotations/:id", r.Perm(PermQuotationRemove), r.OperLog("销售报价单", httpx.OpDelete), m.h.DeleteQuotation)
	g.POST("/quotations/:id/submit", r.Perm(PermQuotationSubmit), r.OperLog("销售报价提交审批", httpx.OpUpdate), m.h.SubmitQuotation)
	g.POST("/quotations/:id/unaudit", r.Perm(PermQuotationUnaudit), r.OperLog("销售报价反审核", httpx.OpUpdate), m.h.UnauditQuotation)
	g.POST("/quotations/:id/close", r.Perm(PermQuotationClose), r.OperLog("销售报价关闭", httpx.OpUpdate), m.h.CloseQuotation)
	g.POST("/quotations/:id/reopen", r.Perm(PermQuotationReopen), r.OperLog("销售报价重新打开", httpx.OpUpdate), m.h.ReopenQuotation)
	g.POST("/quotations/:id/push-order", r.Perm(PermQuotationPush), r.OperLog("报价下推订单", httpx.OpCreate), m.h.PushQuotationToOrder)

	// 销售订单（统一走审批流）
	g.GET("/order-stock", r.Perm(PermOrderList), m.h.LookupOrderStock)
	g.POST("/order-stock/batch", r.Perm(PermOrderList), m.h.LookupOrderStockBatch)
	g.GET("/order-stock/options", r.Perm(PermOrderList), m.h.ListOrderStockOptions)
	g.GET("/orders", r.Perm(PermOrderList), m.h.ListOrders)
	g.POST("/orders", r.Perm(PermOrderAdd), r.OperLog("销售订单", httpx.OpCreate), m.h.CreateOrder)
	g.GET("/orders/:id", r.Perm(PermOrderList), m.h.GetOrder)
	g.PUT("/orders/:id", r.Perm(PermOrderEdit), r.OperLog("销售订单", httpx.OpUpdate), m.h.UpdateOrder)
	g.DELETE("/orders/:id", r.Perm(PermOrderRemove), r.OperLog("销售订单", httpx.OpDelete), m.h.DeleteOrder)
	g.POST("/orders/:id/submit", r.Perm(PermOrderSubmit), r.OperLog("销售订单提交审批", httpx.OpUpdate), m.h.SubmitOrder)
	g.POST("/orders/:id/unaudit", r.Perm(PermOrderUnaudit), r.OperLog("销售订单反审核", httpx.OpUpdate), m.h.UnauditOrder)
	g.POST("/orders/:id/close", r.Perm(PermOrderClose), r.OperLog("销售订单关闭", httpx.OpUpdate), m.h.CloseOrder)
	g.POST("/orders/:id/reopen", r.Perm(PermOrderReopen), r.OperLog("销售订单重新打开", httpx.OpUpdate), m.h.ReopenOrder)
	g.POST("/orders/batch-push-outbound", r.Perm(PermOrderPush), r.OperLog("销售订单批量拆合单下推出库", httpx.OpCreate), m.h.BatchPushOrdersToOutbounds)
	g.POST("/orders/:id/push-outbound", r.Perm(PermOrderPush), r.OperLog("销售订单下推出库", httpx.OpCreate), m.h.PushOrderToOutbound)

	// 销售订单变更单（统一走审批流，审核后即生效，不支持反审核）
	g.GET("/order-changes", r.Perm(PermOrderChangeList), m.h.ListOrderChanges)
	g.POST("/order-changes", r.Perm(PermOrderChangeAdd), r.OperLog("销售订单变更单", httpx.OpCreate), m.h.CreateOrderChange)
	g.GET("/order-changes/:id", r.Perm(PermOrderChangeList), m.h.GetOrderChange)
	g.DELETE("/order-changes/:id", r.Perm(PermOrderChangeRemove), r.OperLog("销售订单变更单", httpx.OpDelete), m.h.DeleteOrderChange)
	g.POST("/order-changes/:id/submit", r.Perm(PermOrderChangeSubmit), r.OperLog("销售订单变更提交审批", httpx.OpUpdate), m.h.SubmitOrderChange)
	// 上游单据行变更明细下钻（销售订单行）
	g.GET("/line-changes", r.Perm(PermOrderChangeList), m.h.ListLineChanges)

	// 销售出库单
	g.GET("/outbounds", r.Perm(PermOutboundList), m.h.ListOutbounds)
	g.POST("/outbounds", r.Perm(PermOutboundAdd), r.OperLog("销售出库单", httpx.OpCreate), m.h.CreateOutbound)
	g.GET("/outbounds/:id", r.Perm(PermOutboundList), m.h.GetOutbound)
	g.PUT("/outbounds/:id", r.Perm(PermOutboundEdit), r.OperLog("销售出库单", httpx.OpUpdate), m.h.UpdateOutbound)
	g.DELETE("/outbounds/:id", r.Perm(PermOutboundRemove), r.OperLog("销售出库单", httpx.OpDelete), m.h.DeleteOutbound)
	g.POST("/outbounds/:id/audit", r.Perm(PermOutboundAudit), r.OperLog("销售出库审核过账", httpx.OpUpdate), m.h.AuditOutbound)
	g.POST("/outbounds/:id/unaudit", r.Perm(PermOutboundUnaudit), r.OperLog("销售出库反审核冲销", httpx.OpUpdate), m.h.UnauditOutbound)
	g.POST("/outbounds/:id/push-return", r.Perm(PermOutboundPush), r.OperLog("销售出库下推退货", httpx.OpCreate), m.h.PushOutboundToReturn)

	// 发运管理（独立物流单，关联销售出库单）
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

	// 销售分析报表（售价趋势、客户售价对比、销售毛利分析、客户订单/退单明细）
	g.GET("/analytics/price-trend", r.Perm(PermAnalyticsView), m.h.GetSalPriceTrend)
	g.GET("/analytics/price-compare", r.Perm(PermAnalyticsView), m.h.GetSalPriceCompare)
	g.GET("/analytics/margin-analysis", r.Perm(PermAnalyticsView), m.h.GetSalMarginAnalysis)
	g.GET("/analytics/customer-orders", r.Perm(PermAnalyticsView), m.h.GetSalCustomerOrders)
}
