package pur

import (
	billapi "base-admin/modules/erp/bill/api"
	mdmapi "base-admin/modules/erp/mdm/api"
	invapi "base-admin/modules/erp/inv/api"
	purapi "base-admin/modules/erp/pur/api"
	"base-admin/modules/erp/pur/internal/handler"
	purimpexp "base-admin/modules/erp/pur/internal/impexp"
	purprint "base-admin/modules/erp/pur/internal/print"
	"base-admin/modules/erp/pur/internal/service"
	"base-admin/modules/erp/pur/locales"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	erpimpexp "base-admin/pkg/appkit/impexp"
	"base-admin/pkg/appkit/schema"
)

// Module ERP 采购管理模块（价目表、申请、询比价、货比三家、采购订单/入库/退料、采购任务动态预览）。
type Module struct {
	svc       *service.Service
	h         *handler.Handler
	billSvc   billapi.Service
	impexpReg erpimpexp.Registry
}

// New 创建 pur 模块实例，依赖 mdm、bill、inv 对外服务接口，并可选注册 impexp 导入导出。
func New(mdmSvc mdmapi.Service, billSvc billapi.Service, invSvc invapi.Service, impexpReg ...erpimpexp.Registry) *Module {
	var reg erpimpexp.Registry
	if len(impexpReg) > 0 {
		reg = impexpReg[0]
	}
	svc := service.New(mdmSvc, billSvc, invSvc)
	return &Module{
		svc:       svc,
		h:         handler.New(svc),
		billSvc:   billSvc,
		impexpReg: reg,
	}
}

func (m *Module) Name() string { return "pur" }

func (m *Module) DependsOn() []string { return []string{"core", "bill", "mdm", "inv"} }

// API 返回供业务模块（mfg/sal/mcp 等）依赖的 pur/api.Service。
func (m *Module) API() purapi.Service { return m.svc }

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}
	m.svc.BindKernel(k)
	purimpexp.Register(m.impexpReg, m.svc, purimpexp.Perms{
		PriceListImport: PermPriceListImport,
		PriceListExport: PermPriceListExport,
		OrderImport:     PermOrderImport,
		OrderExport:     PermOrderExport,
	})
	purprint.Register(k.Ext.PrintGateway.Get(), m.svc, purprint.Perms{
		Requisition: PermRequisitionList.Code,
		PriceList:   PermPriceListList.Code,
		PriceChange: PermPriceChangeList.Code,
		RFQ:         PermRFQList.Code,
		Quote:       PermQuoteList.Code,
		Order:       PermOrderList.Code,
		OrderChange: PermOrderChangeList.Code,
		Receive:     PermReceiveList.Code,
		Receipt:     PermReceiptList.Code,
		Return:      PermReturnList.Code,
		Shipment:    PermShipmentList.Code,
	})
	m.registerMCPTools(k)
	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "pur",
		SchemaFile: "server/modules/erp/pur/sql/schema.sql",
		SeedFile:   "server/modules/erp/pur/sql/seed.sql",
		TenantFile: "server/modules/erp/pur/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{
				Name:    "pur_price_list",
				Columns: []string{"id", "bill_no", "name", "scope", "supplier_id", "price_type", "is_default", "currency_code", "tax_included", "effective_from", "effective_to", "doc_status", "closed", "closed_by", "closed_at", "close_reason", "replaced_from_id", "remark", "version", "wf_instance_id", "approved_by", "approved_at"},
				Tenant:  true,
			},
			{
				Name:    "pur_price_list_item",
				Columns: []string{"id", "price_list_id", "line_no", "item_id", "unit_id", "min_qty", "price", "tax_rate", "price_with_tax", "lead_time_days", "closed", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_price_change",
				Columns: []string{"id", "bill_no", "bill_date", "price_list_id", "price_list_bill_no", "scope", "supplier_id", "price_type", "currency_code", "tax_included", "change_seq", "change_reason", "doc_status", "remark", "version", "wf_instance_id", "approved_by", "approved_at"},
				Tenant:  true,
			},
			{
				Name:    "pur_price_change_item",
				Columns: []string{"id", "change_id", "line_no", "change_type", "price_list_item_id", "item_id", "unit_id", "min_qty", "old_price", "new_price", "old_tax_rate", "new_tax_rate", "old_price_with_tax", "new_price_with_tax", "old_lead_time_days", "new_lead_time_days", "old_closed", "new_closed", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_requisition",
				Columns: []string{"id", "bill_no", "bill_date", "dept_id", "applicant_id", "required_date", "doc_status", "exec_status", "closed", "closed_by", "closed_at", "close_reason", "source_channel", "total_qty", "tax_included", "est_amount", "est_tax_amount", "est_amount_with_tax", "remark", "version", "wf_instance_id", "approved_by", "approved_at"},
				Tenant:  true,
			},
			{
				Name:    "pur_requisition_item",
				Columns: []string{"id", "requisition_id", "line_no", "item_id", "unit_id", "qty", "linked_qty", "executed_qty", "suggested_supplier_id", "est_price", "tax_rate", "est_price_with_tax", "est_amount", "est_tax_amount", "est_amount_with_tax", "required_date", "closed", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_order",
				Columns: []string{"id", "bill_no", "bill_date", "supplier_id", "buyer_id", "dept_id", "requester_id", "requester_dept_id", "warehouse_id", "currency_code", "exchange_rate", "tax_included", "expected_date", "source_pr_id", "source_channel", "doc_status", "exec_status", "closed", "closed_by", "closed_at", "close_reason", "total_qty", "total_amount", "total_tax_amount", "total_amount_with_tax", "base_amount", "base_amount_with_tax", "extra_fee", "actual_receipt_amount", "actual_receipt_amount_with_tax", "actual_return_amount", "actual_return_amount_with_tax", "remark", "version", "wf_instance_id", "approved_by", "approved_at"},
				Tenant:  true,
			},
			{
				Name:    "pur_order_item",
				Columns: []string{"id", "order_id", "line_no", "item_id", "unit_id", "qty", "base_qty", "linked_qty", "executed_qty", "returned_qty", "price", "tax_rate", "price_with_tax", "discount_rate", "amount", "tax_amount", "amount_with_tax", "base_amount", "base_amount_with_tax", "price_source", "expected_date", "warehouse_id", "src_type", "src_id", "src_line_id", "closed", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_order_change",
				Columns: []string{"id", "bill_no", "bill_date", "order_id", "order_bill_no", "supplier_id", "change_seq", "change_reason", "doc_status", "old_total_qty", "new_total_qty", "old_amount_with_tax", "new_amount_with_tax", "remark", "version", "wf_instance_id", "approved_by", "approved_at"},
				Tenant:  true,
			},
			{
				Name:    "pur_order_change_item",
				Columns: []string{"id", "change_id", "line_no", "change_type", "order_item_id", "item_id", "unit_id", "old_qty", "new_qty", "executed_qty", "old_price", "new_price", "old_price_with_tax", "new_price_with_tax", "old_tax_rate", "new_tax_rate", "old_expected_date", "new_expected_date", "old_closed", "new_closed", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_receive",
				Columns: []string{"id", "bill_no", "bill_date", "supplier_id", "order_id", "warehouse_id", "receive_dept_id", "receiver_id", "purchase_mode", "platform_type", "shop_name", "ext_order_no", "tracking_no", "buyer_id", "currency_code", "exchange_rate", "tax_included", "source_channel", "doc_status", "exec_status", "total_qty", "stock_qty", "non_stock_qty", "total_amount", "total_tax_amount", "total_amount_with_tax", "base_amount", "base_amount_with_tax", "on_time_delivery", "remark", "version", "wf_instance_id", "approved_by", "approved_at"},
				Tenant:  true,
			},
			{
				Name:    "pur_receive_item",
				Columns: []string{"id", "receive_id", "line_no", "po_id", "po_item_id", "item_id", "unit_id", "need_stock", "qty", "base_qty", "linked_qty", "stocked_qty", "warehouse_id", "receive_dept_id", "receiver_id", "price", "tax_rate", "price_with_tax", "amount", "tax_amount", "amount_with_tax", "base_amount", "base_amount_with_tax", "on_time", "product_url", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_receipt",
				Columns: []string{"id", "bill_no", "bill_date", "supplier_id", "warehouse_id", "order_id", "receive_id", "purchase_mode", "platform_type", "shop_name", "ext_order_no", "tracking_no", "buyer_id", "currency_code", "exchange_rate", "tax_included", "source_channel", "doc_status", "exec_status", "post_seq", "total_qty", "total_amount", "total_tax_amount", "total_amount_with_tax", "base_amount", "base_amount_with_tax", "on_time_delivery", "remark", "version", "wf_instance_id", "approved_by", "approved_at"},
				Tenant:  true,
			},
			{
				Name:    "pur_receipt_item",
				Columns: []string{"id", "receipt_id", "line_no", "po_id", "po_item_id", "receive_id", "receive_item_id", "item_id", "unit_id", "qty", "base_qty", "linked_qty", "returned_qty", "warehouse_id", "location_id", "batch_no", "prod_date", "expiry_date", "serial_pool_id", "serial_count", "price", "tax_rate", "price_with_tax", "amount", "tax_amount", "amount_with_tax", "base_amount", "base_amount_with_tax", "inv_unit_cost", "inv_amount", "on_time", "product_url", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_return",
				Columns: []string{"id", "bill_no", "bill_date", "supplier_id", "warehouse_id", "receipt_id", "order_id", "currency_code", "exchange_rate", "tax_included", "return_reason", "is_quality_issue", "source_channel", "doc_status", "post_seq", "total_qty", "total_amount", "total_tax_amount", "total_amount_with_tax", "base_amount", "base_amount_with_tax", "remark", "version", "wf_instance_id", "approved_by", "approved_at"},
				Tenant:  true,
			},
			{
				Name:    "pur_return_item",
				Columns: []string{"id", "return_id", "line_no", "receipt_id", "receipt_item_id", "po_id", "po_item_id", "item_id", "unit_id", "qty", "base_qty", "warehouse_id", "location_id", "batch_no", "serial_pool_id", "serial_count", "price", "tax_rate", "price_with_tax", "amount", "tax_amount", "amount_with_tax", "base_amount", "base_amount_with_tax", "inv_unit_cost", "inv_amount", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_rfq",
				Columns: []string{"id", "bill_no", "title", "bill_date", "deadline_at", "buyer_id", "dept_id", "currency_code", "tax_included", "source_pr_id", "doc_status", "rfq_status", "award_status", "award_wf_instance_id", "awarded_at", "award_reason", "closed", "closed_by", "closed_at", "close_reason", "remark", "version", "wf_instance_id", "approved_by", "approved_at"},
				Tenant:  true,
			},
			{
				Name:    "pur_rfq_item",
				Columns: []string{"id", "rfq_id", "line_no", "item_id", "unit_id", "qty", "required_date", "target_price", "src_type", "src_id", "src_line_id", "awarded_quote_item_id", "awarded_supplier_id", "awarded_price", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_rfq_supplier",
				Columns: []string{"id", "rfq_id", "supplier_id", "invite_status", "quote_id", "quoted_at", "contact_name", "contact_phone", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_quote",
				Columns: []string{"id", "bill_no", "rfq_id", "rfq_bill_no", "supplier_id", "quote_date", "valid_from", "valid_to", "currency_code", "exchange_rate", "tax_included", "doc_status", "quote_status", "total_amount", "total_tax_amount", "total_amount_with_tax", "base_amount", "base_amount_with_tax", "remark", "version", "wf_instance_id", "approved_by", "approved_at"},
				Tenant:  true,
			},
			{
				Name:    "pur_quote_item",
				Columns: []string{"id", "quote_id", "rfq_item_id", "line_no", "item_id", "unit_id", "qty", "min_qty", "price", "tax_rate", "price_with_tax", "amount", "tax_amount", "amount_with_tax", "lead_time_days", "is_winner", "win_qty", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_shipment",
				Columns: []string{"id", "shipment_no", "supplier_id", "warehouse_id", "order_ids", "order_nos", "receipt_ids", "receipt_nos", "carrier", "tracking_no", "ship_status", "shipped_at", "expected_arrival_at", "delivered_at", "sender_name", "sender_phone", "shipping_address", "freight_amount", "freight_payer", "receipt_note", "remark", "version"},
				Tenant:  true,
			},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/pur")

	// 采购单据公用下拉（部门/人员 + 供应商/税率/币种/结算条件/物料/仓库/库位精简只读选项）、增量分页选项与实时最优取价
	g.GET("/org-options", m.h.ListOrgOptions)
	g.GET("/options/suppliers", m.h.PageSupplierOptions)
	g.GET("/options/items", m.h.PageItemOptions)
	g.GET("/best-price", m.h.LookupBestPrice)

	// 采购价目表（审核后不支持反审核，通过价目变更单局部调价或手动截止 + 新建下期价目表替换）
	g.GET("/price-lists", r.Perm(PermPriceListList), m.h.ListPriceLists)
	g.POST("/price-lists", r.Perm(PermPriceListAdd), r.OperLog("采购价目表", httpx.OpCreate), m.h.CreatePriceList)
	g.GET("/price-lists/line-changes", r.Perm(PermPriceListList), m.h.ListPriceLineChanges)
	g.GET("/price-lists/:id", r.Perm(PermPriceListList), m.h.GetPriceList)
	g.PUT("/price-lists/:id", r.Perm(PermPriceListEdit), r.OperLog("采购价目表", httpx.OpUpdate), m.h.UpdatePriceList)
	g.DELETE("/price-lists/:id", r.Perm(PermPriceListRemove), r.OperLog("采购价目表", httpx.OpDelete), m.h.DeletePriceList)
	g.POST("/price-lists/:id/submit", r.Perm(PermPriceListSubmit), r.OperLog("采购价目表提交审批", httpx.OpUpdate), m.h.SubmitPriceList)
	g.POST("/price-lists/:id/close", r.Perm(PermPriceListClose), r.OperLog("采购价目表截止", httpx.OpUpdate), m.h.ClosePriceList)

	// 采购价目变更单（审核后即生效，不支持反审核）
	g.GET("/price-changes", r.Perm(PermPriceChangeList), m.h.ListPriceChanges)
	g.POST("/price-changes", r.Perm(PermPriceChangeAdd), r.OperLog("采购价目变更单", httpx.OpCreate), m.h.CreatePriceChange)
	g.GET("/price-changes/:id", r.Perm(PermPriceChangeList), m.h.GetPriceChange)
	g.PUT("/price-changes/:id", r.Perm(PermPriceChangeEdit), r.OperLog("采购价目变更单", httpx.OpUpdate), m.h.UpdatePriceChange)
	g.DELETE("/price-changes/:id", r.Perm(PermPriceChangeRemove), r.OperLog("采购价目变更单", httpx.OpDelete), m.h.DeletePriceChange)
	g.POST("/price-changes/:id/submit", r.Perm(PermPriceChangeSubmit), r.OperLog("采购价目变更提交审批", httpx.OpUpdate), m.h.SubmitPriceChange)

	// 采购申请
	g.GET("/requisitions", r.Perm(PermRequisitionList), m.h.ListRequisitions)
	g.POST("/requisitions", r.Perm(PermRequisitionAdd), r.OperLog("采购申请", httpx.OpCreate), m.h.CreateRequisition)
	g.GET("/requisitions/:id", r.Perm(PermRequisitionList), m.h.GetRequisition)
	g.PUT("/requisitions/:id", r.Perm(PermRequisitionEdit), r.OperLog("采购申请", httpx.OpUpdate), m.h.UpdateRequisition)
	g.DELETE("/requisitions/:id", r.Perm(PermRequisitionRemove), r.OperLog("采购申请", httpx.OpDelete), m.h.DeleteRequisition)
	g.POST("/requisitions/:id/submit", r.Perm(PermRequisitionSubmit), r.OperLog("采购申请提交审批", httpx.OpUpdate), m.h.SubmitRequisition)
	g.POST("/requisitions/:id/unaudit", r.Perm(PermRequisitionUnaudit), r.OperLog("采购申请反审核", httpx.OpUpdate), m.h.UnauditRequisition)
	g.POST("/requisitions/:id/close", r.Perm(PermRequisitionClose), r.OperLog("采购申请关闭", httpx.OpUpdate), m.h.CloseRequisition)
	g.POST("/requisitions/:id/reopen", r.Perm(PermRequisitionReopen), r.OperLog("采购申请重新打开", httpx.OpUpdate), m.h.ReopenRequisition)
	g.POST("/requisitions/batch-push-po", r.Perm(PermRequisitionPush), r.OperLog("采购申请批量拆合单下推订单", httpx.OpCreate), m.h.BatchPushRequisitionsToOrders)
	g.POST("/requisitions/:id/push-po", r.Perm(PermRequisitionPush), r.OperLog("采购申请下推订单", httpx.OpCreate), m.h.PushRequisitionToOrder)
	g.POST("/requisitions/:id/push-rfq", r.Perm(PermRFQAdd), r.OperLog("采购申请下推询价", httpx.OpCreate), m.h.PushRequisitionToRFQ)

	// 采购询价单（含比价定标）
	g.GET("/rfqs", r.Perm(PermRFQList), m.h.ListRFQs)
	g.POST("/rfqs", r.Perm(PermRFQAdd), r.OperLog("采购询价单", httpx.OpCreate), m.h.CreateRFQ)
	g.GET("/rfqs/:id", r.Perm(PermRFQList), m.h.GetRFQ)
	g.PUT("/rfqs/:id", r.Perm(PermRFQEdit), r.OperLog("采购询价单", httpx.OpUpdate), m.h.UpdateRFQ)
	g.POST("/rfqs/:id/suppliers", r.Perm(PermRFQEdit), r.OperLog("采购询价增补供应商", httpx.OpUpdate), m.h.AddRFQSuppliers)
	g.DELETE("/rfqs/:id/suppliers/:supplierId", r.Perm(PermRFQEdit), r.OperLog("采购询价移出供应商", httpx.OpUpdate), m.h.RemoveRFQSupplier)
	g.DELETE("/rfqs/:id", r.Perm(PermRFQRemove), r.OperLog("采购询价单", httpx.OpDelete), m.h.DeleteRFQ)
	g.POST("/rfqs/:id/submit", r.Perm(PermRFQSubmit), r.OperLog("采购询价提交审批", httpx.OpUpdate), m.h.SubmitRFQ)
	g.POST("/rfqs/:id/close", r.Perm(PermRFQClose), r.OperLog("采购询价关闭", httpx.OpUpdate), m.h.CloseRFQ)
	g.POST("/rfqs/:id/reopen", r.Perm(PermRFQReopen), r.OperLog("采购询价重新打开", httpx.OpUpdate), m.h.ReopenRFQ)
	g.GET("/rfqs/:id/compare", r.Perm(PermRFQList), m.h.GetRFQCompareMatrix)
	g.POST("/rfqs/:id/award", r.Perm(PermRFQAward), r.OperLog("采购询价定标", httpx.OpUpdate), m.h.AwardRFQ)
	g.POST("/rfqs/:id/push-price-list", r.Perm(PermPriceListAdd), r.OperLog("询价定标沉淀价目表", httpx.OpCreate), m.h.PushRFQToPriceList)
	g.POST("/rfqs/:id/push-po", r.Perm(PermOrderAdd), r.OperLog("询价定标下推采购订单", httpx.OpCreate), m.h.PushRFQToOrder)

	// 供应商报价单
	g.GET("/quotes", r.Perm(PermQuoteList), m.h.ListQuotes)
	g.POST("/quotes", r.Perm(PermQuoteAdd), r.OperLog("供应商报价单", httpx.OpCreate), m.h.CreateQuote)
	g.GET("/quotes/:id", r.Perm(PermQuoteList), m.h.GetQuote)
	g.PUT("/quotes/:id", r.Perm(PermQuoteEdit), r.OperLog("供应商报价单", httpx.OpUpdate), m.h.UpdateQuote)
	g.DELETE("/quotes/:id", r.Perm(PermQuoteRemove), r.OperLog("供应商报价单", httpx.OpDelete), m.h.DeleteQuote)
	g.POST("/quotes/:id/confirm", r.Perm(PermQuoteConfirm), r.OperLog("供应商报价确认", httpx.OpUpdate), m.h.ConfirmQuote)
	g.POST("/quotes/:id/reject", r.Perm(PermQuoteConfirm), r.OperLog("供应商报价退回", httpx.OpUpdate), m.h.RejectQuote)

	// 采购订单
	g.GET("/orders", r.Perm(PermOrderList), m.h.ListOrders)
	g.POST("/orders", r.Perm(PermOrderAdd), r.OperLog("采购订单", httpx.OpCreate), m.h.CreateOrder)
	g.GET("/orders/:id", r.Perm(PermOrderList), m.h.GetOrder)
	g.GET("/orders/:id/contract", r.Perm(PermOrderList), m.h.DownloadOrderContract)
	g.PUT("/orders/:id", r.Perm(PermOrderEdit), r.OperLog("采购订单", httpx.OpUpdate), m.h.UpdateOrder)
	g.DELETE("/orders/:id", r.Perm(PermOrderRemove), r.OperLog("采购订单", httpx.OpDelete), m.h.DeleteOrder)
	g.POST("/orders/:id/submit", r.Perm(PermOrderSubmit), r.OperLog("采购订单提交审批", httpx.OpUpdate), m.h.SubmitOrder)
	g.POST("/orders/:id/unaudit", r.Perm(PermOrderUnaudit), r.OperLog("采购订单反审核", httpx.OpUpdate), m.h.UnauditOrder)
	g.POST("/orders/:id/close", r.Perm(PermOrderClose), r.OperLog("采购订单关闭", httpx.OpUpdate), m.h.CloseOrder)
	g.POST("/orders/:id/reopen", r.Perm(PermOrderReopen), r.OperLog("采购订单重新打开", httpx.OpUpdate), m.h.ReopenOrder)
	g.POST("/orders/batch-push-receive", r.Perm(PermOrderPush), r.OperLog("采购订单批量拆合单下推收料", httpx.OpCreate), m.h.BatchPushOrdersToReceives)
	g.POST("/orders/batch-push-receipt", r.Perm(PermOrderPush), r.OperLog("采购订单批量拆合单下推入库", httpx.OpCreate), m.h.BatchPushOrdersToReceipts)
	g.POST("/orders/:id/push-receive", r.Perm(PermOrderPush), r.OperLog("采购订单下推收料", httpx.OpCreate), m.h.PushOrderToReceive)
	g.POST("/orders/:id/push-receipt", r.Perm(PermOrderPush), r.OperLog("采购订单下推入库", httpx.OpCreate), m.h.PushOrderToReceipt)

	// 采购订单变更单
	g.GET("/order-changes", r.Perm(PermOrderChangeList), m.h.ListOrderChanges)
	g.POST("/order-changes", r.Perm(PermOrderChangeAdd), r.OperLog("采购订单变更单", httpx.OpCreate), m.h.CreateOrderChange)
	g.GET("/order-changes/:id", r.Perm(PermOrderChangeList), m.h.GetOrderChange)
	g.DELETE("/order-changes/:id", r.Perm(PermOrderChangeRemove), r.OperLog("采购订单变更单", httpx.OpDelete), m.h.DeleteOrderChange)
	g.POST("/order-changes/:id/submit", r.Perm(PermOrderChangeSubmit), r.OperLog("采购订单变更提交审批", httpx.OpUpdate), m.h.SubmitOrderChange)
	// 上游单据行变更明细下钻（采购订单行 / 采购申请行）
	g.GET("/line-changes", r.Perm(PermOrderChangeList), m.h.ListLineChanges)

	// 采购收料单（可选环节，区分入库/非入库物料 + 零散采购入口）
	g.GET("/receives", r.Perm(PermReceiveList), m.h.ListReceives)
	g.GET("/receives/check-ext-order", r.Perm(PermReceiveList), m.h.CheckReceiveExtOrderNo)
	g.POST("/receives", r.Perm(PermReceiveAdd), r.OperLog("采购收料单", httpx.OpCreate), m.h.CreateReceive)
	g.GET("/receives/:id", r.Perm(PermReceiveList), m.h.GetReceive)
	g.PUT("/receives/:id", r.Perm(PermReceiveEdit), r.OperLog("采购收料单", httpx.OpUpdate), m.h.UpdateReceive)
	g.DELETE("/receives/:id", r.Perm(PermReceiveRemove), r.OperLog("采购收料单", httpx.OpDelete), m.h.DeleteReceive)
	g.POST("/receives/:id/audit", r.Perm(PermReceiveAudit), r.OperLog("采购收料审核", httpx.OpUpdate), m.h.AuditReceive)
	g.POST("/receives/:id/unaudit", r.Perm(PermReceiveUnaudit), r.OperLog("采购收料反审核", httpx.OpUpdate), m.h.UnauditReceive)
	g.POST("/receives/batch-push-receipt", r.Perm(PermReceivePush), r.OperLog("采购收料批量拆合单下推入库", httpx.OpCreate), m.h.BatchPushReceivesToReceipts)
	g.POST("/receives/:id/push-receipt", r.Perm(PermReceivePush), r.OperLog("采购收料下推入库", httpx.OpCreate), m.h.PushReceiveToReceipt)

	// 采购入库单
	g.GET("/receipts", r.Perm(PermReceiptList), m.h.ListReceipts)
	g.GET("/receipts/check-ext-order", r.Perm(PermReceiptList), m.h.CheckReceiptExtOrderNo)
	g.POST("/receipts", r.Perm(PermReceiptAdd), r.OperLog("采购入库单", httpx.OpCreate), m.h.CreateReceipt)
	g.GET("/receipts/:id", r.Perm(PermReceiptList), m.h.GetReceipt)
	g.PUT("/receipts/:id", r.Perm(PermReceiptEdit), r.OperLog("采购入库单", httpx.OpUpdate), m.h.UpdateReceipt)
	g.DELETE("/receipts/:id", r.Perm(PermReceiptRemove), r.OperLog("采购入库单", httpx.OpDelete), m.h.DeleteReceipt)
	g.POST("/receipts/:id/audit", r.Perm(PermReceiptAudit), r.OperLog("采购入库审核过账", httpx.OpUpdate), m.h.AuditReceipt)
	g.POST("/receipts/:id/unaudit", r.Perm(PermReceiptUnaudit), r.OperLog("采购入库反审核冲销", httpx.OpUpdate), m.h.UnauditReceipt)
	g.POST("/receipts/:id/push-return", r.Perm(PermReceiptPush), r.OperLog("采购入库下推退料", httpx.OpCreate), m.h.PushReceiptToReturn)

	// 采购退料单
	g.GET("/returns", r.Perm(PermReturnList), m.h.ListReturns)
	g.POST("/returns", r.Perm(PermReturnAdd), r.OperLog("采购退料单", httpx.OpCreate), m.h.CreateReturn)
	g.GET("/returns/:id", r.Perm(PermReturnList), m.h.GetReturn)
	g.PUT("/returns/:id", r.Perm(PermReturnEdit), r.OperLog("采购退料单", httpx.OpUpdate), m.h.UpdateReturn)
	g.DELETE("/returns/:id", r.Perm(PermReturnRemove), r.OperLog("采购退料单", httpx.OpDelete), m.h.DeleteReturn)
	g.POST("/returns/:id/audit", r.Perm(PermReturnAudit), r.OperLog("采购退料审核过账", httpx.OpUpdate), m.h.AuditReturn)
	g.POST("/returns/:id/unaudit", r.Perm(PermReturnUnaudit), r.OperLog("采购退料反审核冲销", httpx.OpUpdate), m.h.UnauditReturn)

	// 采购发运管理
	g.GET("/shipments", r.Perm(PermShipmentList), m.h.ListShipments)
	g.POST("/shipments", r.Perm(PermShipmentAdd), r.OperLog("采购发运单", httpx.OpCreate), m.h.CreateShipment)
	g.GET("/shipments/:id", r.Perm(PermShipmentList), m.h.GetShipment)
	g.PUT("/shipments/:id", r.Perm(PermShipmentEdit), r.OperLog("采购发运单", httpx.OpUpdate), m.h.UpdateShipment)
	g.DELETE("/shipments/:id", r.Perm(PermShipmentRemove), r.OperLog("采购发运单", httpx.OpDelete), m.h.DeleteShipment)
	g.POST("/shipments/:id/dispatch", r.Perm(PermShipmentDispatch), r.OperLog("采购发运确认发货", httpx.OpUpdate), m.h.DispatchShipment)
	g.POST("/shipments/:id/deliver", r.Perm(PermShipmentDeliver), r.OperLog("采购发运确认签收", httpx.OpUpdate), m.h.DeliverShipment)

	// 采购价格趋势、历史采购价格对比与采购成本分析报表
	g.GET("/analytics/price-trend", r.Perm(PermAnalyticsView), m.h.GetPriceTrend)
	g.GET("/analytics/price-compare", r.Perm(PermAnalyticsView), m.h.GetPriceCompare)
	g.GET("/analytics/cost-analysis", r.Perm(PermAnalyticsView), m.h.GetCostAnalysis)
}
