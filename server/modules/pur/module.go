package pur

import (
	"context"

	billapi "base-admin/modules/bill/api"
	impexpapi "base-admin/modules/impexp/api"
	invapi "base-admin/modules/inv/api"
	mdmapi "base-admin/modules/mdm/api"
	purapi "base-admin/modules/pur/api"
	"base-admin/modules/pur/internal/handler"
	purimpexp "base-admin/modules/pur/internal/impexp"
	"base-admin/modules/pur/internal/service"
	"base-admin/modules/pur/locales"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
)

// Module ERP 采购管理模块（价目表、申请、询比价、货比三家、采购订单/入库/退料、采购任务动态预览）。
type Module struct {
	svc       *service.Service
	h         *handler.Handler
	billSvc   billapi.Service
	impexpReg impexpapi.Registry
}

// New 创建 pur 模块实例，依赖 mdm、bill、inv 对外服务接口，并可选注册 impexp 导入导出。
func New(mdmSvc mdmapi.Service, billSvc billapi.Service, invSvc invapi.Service, impexpReg ...impexpapi.Registry) *Module {
	var reg impexpapi.Registry
	if len(impexpReg) > 0 {
		reg = impexpReg[0]
	}
	svc := service.New(mdmSvc, billSvc, invSvc, PermCompareOverrideLowest.Code)
	return &Module{
		svc:       svc,
		h:         handler.New(svc),
		billSvc:   billSvc,
		impexpReg: reg,
	}
}

func (m *Module) Name() string { return "pur" }

func (m *Module) DependsOn() []string { return []string{"core", "bill", "mdm", "inv"} }

// API 返回供业务模块（plan/mfg/sal/mcp 等）依赖的 pur/api.Service。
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
	k.Ext.JobRegistry.Add(m.Name(), ext.Job{
		Key:         "pur.supplier_score.monthly",
		Name:        "供应商月度信誉度评分重算",
		DefaultCron: "0 3 1 * *",
		Run: func(ctx context.Context) error {
			return m.svc.RecalcAllSupplierScoresAllTenants(ctx)
		},
	})
	m.registerMCPTools(k)
	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "pur",
		SchemaFile: "server/modules/pur/sql/schema.sql",
		SeedFile:   "server/modules/pur/sql/seed.sql",
		TenantFile: "server/modules/pur/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{
				Name:    "pur_price_list",
				Columns: []string{"id", "bill_no", "supplier_id", "currency_code", "tax_included", "effective_from", "effective_to", "doc_status", "remark", "version", "approved_by", "approved_at"},
				Tenant:  true,
			},
			{
				Name:    "pur_price_list_item",
				Columns: []string{"id", "price_list_id", "line_no", "item_id", "unit_id", "min_qty", "price", "tax_rate", "price_with_tax", "lead_time_days", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_requisition",
				Columns: []string{"id", "bill_no", "bill_date", "dept_id", "applicant_id", "required_date", "doc_status", "exec_status", "closed", "closed_by", "closed_at", "close_reason", "source_channel", "total_qty", "est_amount", "est_amount_with_tax", "remark", "version", "approved_by", "approved_at"},
				Tenant:  true,
			},
			{
				Name:    "pur_requisition_item",
				Columns: []string{"id", "requisition_id", "line_no", "item_id", "unit_id", "qty", "linked_qty", "executed_qty", "suggested_supplier_id", "est_price", "tax_rate", "est_price_with_tax", "est_amount", "est_amount_with_tax", "required_date", "closed", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_rfq",
				Columns: []string{"id", "bill_no", "bill_date", "title", "deadline", "rfq_status", "source_pr_id", "remark", "version"},
				Tenant:  true,
			},
			{
				Name:    "pur_rfq_item",
				Columns: []string{"id", "rfq_id", "line_no", "item_id", "unit_id", "qty", "required_date", "src_pr_line_id", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_rfq_supplier",
				Columns: []string{"id", "rfq_id", "supplier_id", "invited_at", "quoted", "quote_id", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_quote",
				Columns: []string{"id", "bill_no", "bill_date", "rfq_id", "supplier_id", "currency_code", "tax_included", "valid_from", "valid_to", "payment_term_id", "quote_status", "total_amount", "total_tax_amount", "total_amount_with_tax", "remark", "version"},
				Tenant:  true,
			},
			{
				Name:    "pur_quote_item",
				Columns: []string{"id", "quote_id", "line_no", "rfq_item_id", "item_id", "unit_id", "qty", "price", "tax_rate", "price_with_tax", "amount", "tax_amount", "amount_with_tax", "lead_time_days", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_compare",
				Columns: []string{"id", "bill_no", "bill_date", "rfq_id", "doc_status", "sync_to_price_list", "has_non_lowest", "override_reason", "total_amount", "total_tax_amount", "total_amount_with_tax", "remark", "version", "approved_by", "approved_at"},
				Tenant:  true,
			},
			{
				Name:    "pur_compare_item",
				Columns: []string{"id", "compare_id", "line_no", "rfq_item_id", "item_id", "unit_id", "demand_qty", "award_supplier_id", "quote_id", "quote_item_id", "award_qty", "price", "tax_rate", "price_with_tax", "amount", "tax_amount", "amount_with_tax", "lead_time_days", "is_lowest", "non_lowest_reason", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_order",
				Columns: []string{"id", "bill_no", "bill_date", "supplier_id", "buyer_id", "dept_id", "warehouse_id", "currency_code", "exchange_rate", "tax_included", "payment_term_id", "expected_date", "source_compare_id", "source_pr_id", "has_compare", "source_channel", "doc_status", "exec_status", "closed", "closed_by", "closed_at", "close_reason", "total_qty", "total_amount", "total_tax_amount", "total_amount_with_tax", "base_amount", "base_amount_with_tax", "extra_fee", "est_amount_with_tax", "est_saving", "actual_receipt_amount", "actual_receipt_amount_with_tax", "actual_return_amount", "actual_return_amount_with_tax", "remark", "version", "approved_by", "approved_at"},
				Tenant:  true,
			},
			{
				Name:    "pur_order_item",
				Columns: []string{"id", "order_id", "line_no", "item_id", "unit_id", "qty", "base_qty", "linked_qty", "executed_qty", "returned_qty", "price", "tax_rate", "price_with_tax", "discount_rate", "amount", "tax_amount", "amount_with_tax", "base_amount", "base_amount_with_tax", "price_source", "expected_date", "warehouse_id", "src_type", "src_id", "src_line_id", "closed", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_receipt",
				Columns: []string{"id", "bill_no", "bill_date", "supplier_id", "warehouse_id", "order_id", "currency_code", "exchange_rate", "tax_included", "source_channel", "doc_status", "exec_status", "post_seq", "total_qty", "total_amount", "total_tax_amount", "total_amount_with_tax", "base_amount", "base_amount_with_tax", "on_time_delivery", "remark", "version", "approved_by", "approved_at"},
				Tenant:  true,
			},
			{
				Name:    "pur_receipt_item",
				Columns: []string{"id", "receipt_id", "line_no", "po_id", "po_item_id", "item_id", "unit_id", "qty", "base_qty", "linked_qty", "returned_qty", "warehouse_id", "location_id", "batch_no", "prod_date", "expiry_date", "serial_nos", "price", "tax_rate", "price_with_tax", "amount", "tax_amount", "amount_with_tax", "base_amount", "base_amount_with_tax", "inv_unit_cost", "inv_amount", "on_time", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_return",
				Columns: []string{"id", "bill_no", "bill_date", "supplier_id", "warehouse_id", "receipt_id", "order_id", "currency_code", "exchange_rate", "tax_included", "return_reason", "is_quality_issue", "source_channel", "doc_status", "post_seq", "total_qty", "total_amount", "total_tax_amount", "total_amount_with_tax", "base_amount", "base_amount_with_tax", "remark", "version", "approved_by", "approved_at"},
				Tenant:  true,
			},
			{
				Name:    "pur_return_item",
				Columns: []string{"id", "return_id", "line_no", "receipt_id", "receipt_item_id", "po_id", "po_item_id", "item_id", "unit_id", "qty", "base_qty", "warehouse_id", "location_id", "batch_no", "serial_nos", "price", "tax_rate", "price_with_tax", "amount", "tax_amount", "amount_with_tax", "base_amount", "base_amount_with_tax", "inv_unit_cost", "inv_amount", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_supplier_score",
				Columns: []string{"id", "supplier_id", "period_month", "on_time_rate", "on_time_score", "quality_rate", "quality_score", "price_win_rate", "price_score", "eval_score", "eval_raw_avg", "incident_deduct", "total_score", "grade", "receipt_lines", "on_time_lines", "receipt_qty", "quality_return_qty", "quote_count", "win_count", "eval_count", "incident_count", "calculated_at"},
				Tenant:  true,
			},
			{
				Name:    "pur_supplier_eval",
				Columns: []string{"id", "bill_no", "bill_date", "supplier_id", "eval_mode", "eval_period", "source_bill_type", "source_bill_id", "source_bill_no", "star_rating", "response_score", "cooperation_score", "service_score", "payment_term_score", "total_score", "tags", "comment", "doc_status", "evaluator_id", "approved_by", "approved_at", "version"},
				Tenant:  true,
			},
			{
				Name:    "pur_supplier_incident",
				Columns: []string{"id", "supplier_id", "incident_date", "incident_type", "severity", "title", "description", "deduct_score", "source_bill_type", "source_bill_id", "source_bill_no", "attachment_ids", "status", "recorded_by", "resolved_at", "resolution_note"},
				Tenant:  true,
			},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/pur")

	// 采购任务动态预览（花多少钱，纯读无落库）
	g.POST("/preview", r.Perm(PermOrderList), m.h.Preview)

	// 采购价目表
	g.GET("/price-lists", r.Perm(PermPriceListList), m.h.ListPriceLists)
	g.POST("/price-lists", r.Perm(PermPriceListAdd), r.OperLog("采购价目表", httpx.OpCreate), m.h.CreatePriceList)
	g.GET("/price-lists/:id", r.Perm(PermPriceListList), m.h.GetPriceList)
	g.PUT("/price-lists/:id", r.Perm(PermPriceListEdit), r.OperLog("采购价目表", httpx.OpUpdate), m.h.UpdatePriceList)
	g.DELETE("/price-lists/:id", r.Perm(PermPriceListRemove), r.OperLog("采购价目表", httpx.OpDelete), m.h.DeletePriceList)
	g.POST("/price-lists/:id/audit", r.Perm(PermPriceListAudit), r.OperLog("采购价目表审核", httpx.OpUpdate), m.h.AuditPriceList)
	g.POST("/price-lists/:id/unaudit", r.Perm(PermPriceListUnaudit), r.OperLog("采购价目表反审核", httpx.OpUpdate), m.h.UnauditPriceList)

	// 候选供应商价格聚合（未税/含税三套方案）
	g.POST("/price-candidates", r.Perm(PermPriceListList), m.h.PriceCandidates)

	// 采购申请
	g.GET("/requisitions", r.Perm(PermRequisitionList), m.h.ListRequisitions)
	g.POST("/requisitions", r.Perm(PermRequisitionAdd), r.OperLog("采购申请", httpx.OpCreate), m.h.CreateRequisition)
	g.GET("/requisitions/:id", r.Perm(PermRequisitionList), m.h.GetRequisition)
	g.PUT("/requisitions/:id", r.Perm(PermRequisitionEdit), r.OperLog("采购申请", httpx.OpUpdate), m.h.UpdateRequisition)
	g.DELETE("/requisitions/:id", r.Perm(PermRequisitionRemove), r.OperLog("采购申请", httpx.OpDelete), m.h.DeleteRequisition)
	g.POST("/requisitions/:id/audit", r.Perm(PermRequisitionAudit), r.OperLog("采购申请审核", httpx.OpUpdate), m.h.AuditRequisition)
	g.POST("/requisitions/:id/unaudit", r.Perm(PermRequisitionUnaudit), r.OperLog("采购申请反审核", httpx.OpUpdate), m.h.UnauditRequisition)
	g.POST("/requisitions/:id/close", r.Perm(PermRequisitionClose), r.OperLog("采购申请关闭", httpx.OpUpdate), m.h.CloseRequisition)
	g.POST("/requisitions/:id/push-rfq", r.Perm(PermRequisitionPush), r.OperLog("采购申请下推询价", httpx.OpCreate), m.h.PushRequisitionToRFQ)
	g.POST("/requisitions/:id/push-po", r.Perm(PermRequisitionPush), r.OperLog("采购申请下推订单", httpx.OpCreate), m.h.PushRequisitionToOrder)

	// 询价单
	g.GET("/rfqs", r.Perm(PermRFQList), m.h.ListRFQs)
	g.POST("/rfqs", r.Perm(PermRFQAdd), r.OperLog("询价单", httpx.OpCreate), m.h.CreateRFQ)
	g.GET("/rfqs/:id", r.Perm(PermRFQList), m.h.GetRFQ)
	g.PUT("/rfqs/:id", r.Perm(PermRFQEdit), r.OperLog("询价单", httpx.OpUpdate), m.h.UpdateRFQ)
	g.DELETE("/rfqs/:id", r.Perm(PermRFQRemove), r.OperLog("询价单", httpx.OpDelete), m.h.DeleteRFQ)
	g.POST("/rfqs/:id/send", r.Perm(PermRFQSend), r.OperLog("询价单发出", httpx.OpUpdate), m.h.SendRFQ)
	g.POST("/rfqs/:id/close", r.Perm(PermRFQClose), r.OperLog("询价单关闭", httpx.OpUpdate), m.h.CloseRFQ)

	// 供应商报价单
	g.GET("/quotes", r.Perm(PermQuoteList), m.h.ListQuotes)
	g.POST("/quotes", r.Perm(PermQuoteAdd), r.OperLog("供应商报价单", httpx.OpCreate), m.h.CreateQuote)
	g.GET("/quotes/:id", r.Perm(PermQuoteList), m.h.GetQuote)
	g.PUT("/quotes/:id", r.Perm(PermQuoteEdit), r.OperLog("供应商报价单", httpx.OpUpdate), m.h.UpdateQuote)
	g.DELETE("/quotes/:id", r.Perm(PermQuoteRemove), r.OperLog("供应商报价单", httpx.OpDelete), m.h.DeleteQuote)
	g.POST("/quotes/:id/confirm", r.Perm(PermQuoteConfirm), r.OperLog("供应商报价确认", httpx.OpUpdate), m.h.ConfirmQuote)

	// 货比三家比价矩阵 & 比价定标单（静态路由 /compares/matrix 优先于 :id）
	g.GET("/compares/matrix", r.Perm(PermCompareList), m.h.GetCompareMatrix)
	g.GET("/compares", r.Perm(PermCompareList), m.h.ListCompares)
	g.POST("/compares", r.Perm(PermCompareAdd), r.OperLog("比价定标单", httpx.OpCreate), m.h.CreateCompare)
	g.GET("/compares/:id", r.Perm(PermCompareList), m.h.GetCompare)
	g.PUT("/compares/:id", r.Perm(PermCompareEdit), r.OperLog("比价定标单", httpx.OpUpdate), m.h.UpdateCompare)
	g.DELETE("/compares/:id", r.Perm(PermCompareRemove), r.OperLog("比价定标单", httpx.OpDelete), m.h.DeleteCompare)
	g.POST("/compares/:id/audit", r.Perm(PermCompareAudit), r.OperLog("比价定标审核", httpx.OpUpdate), m.h.AuditCompare)
	g.POST("/compares/:id/unaudit", r.Perm(PermCompareUnaudit), r.OperLog("比价定标反审核", httpx.OpUpdate), m.h.UnauditCompare)
	g.POST("/compares/:id/push-po", r.Perm(PermComparePush), r.OperLog("比价定标拆单生成订单", httpx.OpCreate), m.h.PushCompareToOrders)

	// 采购订单
	g.GET("/orders", r.Perm(PermOrderList), m.h.ListOrders)
	g.POST("/orders", r.Perm(PermOrderAdd), r.OperLog("采购订单", httpx.OpCreate), m.h.CreateOrder)
	g.GET("/orders/:id", r.Perm(PermOrderList), m.h.GetOrder)
	g.PUT("/orders/:id", r.Perm(PermOrderEdit), r.OperLog("采购订单", httpx.OpUpdate), m.h.UpdateOrder)
	g.DELETE("/orders/:id", r.Perm(PermOrderRemove), r.OperLog("采购订单", httpx.OpDelete), m.h.DeleteOrder)
	g.POST("/orders/:id/audit", r.Perm(PermOrderAudit), r.OperLog("采购订单审核", httpx.OpUpdate), m.h.AuditOrder)
	g.POST("/orders/:id/unaudit", r.Perm(PermOrderUnaudit), r.OperLog("采购订单反审核", httpx.OpUpdate), m.h.UnauditOrder)
	g.POST("/orders/:id/close", r.Perm(PermOrderClose), r.OperLog("采购订单关闭", httpx.OpUpdate), m.h.CloseOrder)
	g.POST("/orders/:id/reopen", r.Perm(PermOrderClose), r.OperLog("采购订单反关闭", httpx.OpUpdate), m.h.ReopenOrder)
	g.POST("/orders/:id/push-receipt", r.Perm(PermOrderPush), r.OperLog("采购订单下推入库", httpx.OpCreate), m.h.PushOrderToReceipt)

	// 采购入库单
	g.GET("/receipts", r.Perm(PermReceiptList), m.h.ListReceipts)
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

	// WP-18 供应商 360：历史报价、信誉度评分、考评单、异常事件
	g.GET("/suppliers/:supplierId/price-history", r.Perm(PermSupplier360View), m.h.SupplierPriceHistory)
	g.GET("/suppliers/:supplierId/score", r.Perm(PermSupplier360View), m.h.GetSupplierScore)
	g.POST("/suppliers/:supplierId/score/recalc", r.Perm(PermSupplierScoreRecalc), r.OperLog("供应商信誉重算", httpx.OpUpdate), m.h.RecalcSupplierScore)
	g.GET("/suppliers/:supplierId/360", r.Perm(PermSupplier360View), m.h.GetSupplier360Summary)
	g.GET("/items/:itemId/price-history", r.Perm(PermOrderList), m.h.ItemSupplierPriceHistory)

	g.GET("/supplier-evals", r.Perm(PermSupplierEvalList), m.h.ListSupplierEvals)
	g.POST("/supplier-evals", r.Perm(PermSupplierEvalAdd), r.OperLog("供应商考评单", httpx.OpCreate), m.h.CreateSupplierEval)
	g.PUT("/supplier-evals/:id", r.Perm(PermSupplierEvalEdit), r.OperLog("供应商考评单", httpx.OpUpdate), m.h.UpdateSupplierEval)
	g.DELETE("/supplier-evals/:id", r.Perm(PermSupplierEvalRemove), r.OperLog("供应商考评单", httpx.OpDelete), m.h.DeleteSupplierEval)
	g.POST("/supplier-evals/:id/audit", r.Perm(PermSupplierEvalAudit), r.OperLog("供应商考评审核", httpx.OpUpdate), m.h.AuditSupplierEval)

	g.GET("/supplier-incidents", r.Perm(PermSupplierIncidentList), m.h.ListSupplierIncidents)
	g.POST("/supplier-incidents", r.Perm(PermSupplierIncidentAdd), r.OperLog("供应商异常事件", httpx.OpCreate), m.h.CreateSupplierIncident)
	g.PUT("/supplier-incidents/:id", r.Perm(PermSupplierIncidentEdit), r.OperLog("供应商异常事件", httpx.OpUpdate), m.h.UpdateSupplierIncident)
	g.DELETE("/supplier-incidents/:id", r.Perm(PermSupplierIncidentRemove), r.OperLog("供应商异常事件", httpx.OpDelete), m.h.DeleteSupplierIncident)
}
