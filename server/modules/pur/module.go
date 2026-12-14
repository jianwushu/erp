package pur

import (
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
				Columns: []string{"id", "bill_no", "bill_date", "dept_id", "applicant_id", "required_date", "doc_status", "exec_status", "closed", "closed_by", "closed_at", "close_reason", "source_channel", "total_qty", "est_amount", "est_amount_with_tax", "remark", "version", "wf_instance_id", "approved_by", "approved_at"},
				Tenant:  true,
			},
			{
				Name:    "pur_requisition_item",
				Columns: []string{"id", "requisition_id", "line_no", "item_id", "unit_id", "qty", "linked_qty", "executed_qty", "suggested_supplier_id", "est_price", "tax_rate", "est_price_with_tax", "est_amount", "est_amount_with_tax", "required_date", "closed", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_order",
				Columns: []string{"id", "bill_no", "bill_date", "supplier_id", "buyer_id", "dept_id", "requester_id", "requester_dept_id", "warehouse_id", "currency_code", "exchange_rate", "tax_included", "payment_term_id", "expected_date", "source_compare_id", "source_pr_id", "has_compare", "source_channel", "doc_status", "exec_status", "closed", "closed_by", "closed_at", "close_reason", "total_qty", "total_amount", "total_tax_amount", "total_amount_with_tax", "base_amount", "base_amount_with_tax", "extra_fee", "est_amount_with_tax", "est_saving", "actual_receipt_amount", "actual_receipt_amount_with_tax", "actual_return_amount", "actual_return_amount_with_tax", "remark", "version", "wf_instance_id", "approved_by", "approved_at"},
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
				Name:    "pur_receipt",
				Columns: []string{"id", "bill_no", "bill_date", "supplier_id", "warehouse_id", "order_id", "currency_code", "exchange_rate", "tax_included", "source_channel", "doc_status", "exec_status", "post_seq", "total_qty", "total_amount", "total_tax_amount", "total_amount_with_tax", "base_amount", "base_amount_with_tax", "on_time_delivery", "remark", "version", "wf_instance_id", "approved_by", "approved_at"},
				Tenant:  true,
			},
			{
				Name:    "pur_receipt_item",
				Columns: []string{"id", "receipt_id", "line_no", "po_id", "po_item_id", "item_id", "unit_id", "qty", "base_qty", "linked_qty", "returned_qty", "warehouse_id", "location_id", "batch_no", "prod_date", "expiry_date", "serial_nos", "price", "tax_rate", "price_with_tax", "amount", "tax_amount", "amount_with_tax", "base_amount", "base_amount_with_tax", "inv_unit_cost", "inv_amount", "on_time", "remark"},
				Tenant:  true,
			},
			{
				Name:    "pur_return",
				Columns: []string{"id", "bill_no", "bill_date", "supplier_id", "warehouse_id", "receipt_id", "order_id", "currency_code", "exchange_rate", "tax_included", "return_reason", "is_quality_issue", "source_channel", "doc_status", "post_seq", "total_qty", "total_amount", "total_tax_amount", "total_amount_with_tax", "base_amount", "base_amount_with_tax", "remark", "version", "wf_instance_id", "approved_by", "approved_at"},
				Tenant:  true,
			},
			{
				Name:    "pur_return_item",
				Columns: []string{"id", "return_id", "line_no", "receipt_id", "receipt_item_id", "po_id", "po_item_id", "item_id", "unit_id", "qty", "base_qty", "warehouse_id", "location_id", "batch_no", "serial_nos", "price", "tax_rate", "price_with_tax", "amount", "tax_amount", "amount_with_tax", "base_amount", "base_amount_with_tax", "inv_unit_cost", "inv_amount", "remark"},
				Tenant:  true,
			},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/pur")

	// 采购单据公用组织人员下拉（需求部门 / 需求人 / 采购员）与实时最优取价
	g.GET("/org-options", m.h.ListOrgOptions)
	g.GET("/best-price", m.h.LookupBestPrice)

	// 采购价目表（审核后不支持反审核，通过价目变更单局部调价或手动截止 + 新建下期价目表替换）
	g.GET("/price-lists", r.Perm(PermPriceListList), m.h.ListPriceLists)
	g.POST("/price-lists", r.Perm(PermPriceListAdd), r.OperLog("采购价目表", httpx.OpCreate), m.h.CreatePriceList)
	g.GET("/price-lists/line-changes", r.Perm(PermPriceListList), m.h.ListPriceLineChanges)
	g.GET("/price-lists/:id", r.Perm(PermPriceListList), m.h.GetPriceList)
	g.PUT("/price-lists/:id", r.Perm(PermPriceListEdit), r.OperLog("采购价目表", httpx.OpUpdate), m.h.UpdatePriceList)
	g.DELETE("/price-lists/:id", r.Perm(PermPriceListRemove), r.OperLog("采购价目表", httpx.OpDelete), m.h.DeletePriceList)
	g.POST("/price-lists/:id/submit", r.Perm(PermPriceListSubmit), r.OperLog("采购价目表提交审批", httpx.OpUpdate), m.h.SubmitPriceList)
	g.POST("/price-lists/:id/audit", r.Perm(PermPriceListAudit), r.OperLog("采购价目表审核", httpx.OpUpdate), m.h.AuditPriceList)
	g.POST("/price-lists/:id/close", r.Perm(PermPriceListClose), r.OperLog("采购价目表截止", httpx.OpUpdate), m.h.ClosePriceList)

	// 采购价目变更单（审核后即生效，不支持反审核）
	g.GET("/price-changes", r.Perm(PermPriceChangeList), m.h.ListPriceChanges)
	g.POST("/price-changes", r.Perm(PermPriceChangeAdd), r.OperLog("采购价目变更单", httpx.OpCreate), m.h.CreatePriceChange)
	g.GET("/price-changes/:id", r.Perm(PermPriceChangeList), m.h.GetPriceChange)
	g.PUT("/price-changes/:id", r.Perm(PermPriceChangeEdit), r.OperLog("采购价目变更单", httpx.OpUpdate), m.h.UpdatePriceChange)
	g.DELETE("/price-changes/:id", r.Perm(PermPriceChangeRemove), r.OperLog("采购价目变更单", httpx.OpDelete), m.h.DeletePriceChange)
	g.POST("/price-changes/:id/submit", r.Perm(PermPriceChangeSubmit), r.OperLog("采购价目变更提交审批", httpx.OpUpdate), m.h.SubmitPriceChange)
	g.POST("/price-changes/:id/audit", r.Perm(PermPriceChangeAudit), r.OperLog("采购价目变更审核生效", httpx.OpUpdate), m.h.AuditPriceChange)

	// 采购申请
	g.GET("/requisitions", r.Perm(PermRequisitionList), m.h.ListRequisitions)
	g.POST("/requisitions", r.Perm(PermRequisitionAdd), r.OperLog("采购申请", httpx.OpCreate), m.h.CreateRequisition)
	g.GET("/requisitions/:id", r.Perm(PermRequisitionList), m.h.GetRequisition)
	g.PUT("/requisitions/:id", r.Perm(PermRequisitionEdit), r.OperLog("采购申请", httpx.OpUpdate), m.h.UpdateRequisition)
	g.DELETE("/requisitions/:id", r.Perm(PermRequisitionRemove), r.OperLog("采购申请", httpx.OpDelete), m.h.DeleteRequisition)
	g.POST("/requisitions/:id/submit", r.Perm(PermRequisitionSubmit), r.OperLog("采购申请提交审批", httpx.OpUpdate), m.h.SubmitRequisition)
	g.POST("/requisitions/:id/audit", r.Perm(PermRequisitionAudit), r.OperLog("采购申请审核", httpx.OpUpdate), m.h.AuditRequisition)
	g.POST("/requisitions/:id/unaudit", r.Perm(PermRequisitionUnaudit), r.OperLog("采购申请反审核", httpx.OpUpdate), m.h.UnauditRequisition)
	g.POST("/requisitions/:id/close", r.Perm(PermRequisitionClose), r.OperLog("采购申请关闭", httpx.OpUpdate), m.h.CloseRequisition)
	g.POST("/requisitions/:id/push-po", r.Perm(PermRequisitionPush), r.OperLog("采购申请下推订单", httpx.OpCreate), m.h.PushRequisitionToOrder)

	// 采购订单
	g.GET("/orders", r.Perm(PermOrderList), m.h.ListOrders)
	g.POST("/orders", r.Perm(PermOrderAdd), r.OperLog("采购订单", httpx.OpCreate), m.h.CreateOrder)
	g.GET("/orders/:id", r.Perm(PermOrderList), m.h.GetOrder)
	g.PUT("/orders/:id", r.Perm(PermOrderEdit), r.OperLog("采购订单", httpx.OpUpdate), m.h.UpdateOrder)
	g.DELETE("/orders/:id", r.Perm(PermOrderRemove), r.OperLog("采购订单", httpx.OpDelete), m.h.DeleteOrder)
	g.POST("/orders/:id/submit", r.Perm(PermOrderSubmit), r.OperLog("采购订单提交审批", httpx.OpUpdate), m.h.SubmitOrder)
	g.POST("/orders/:id/audit", r.Perm(PermOrderAudit), r.OperLog("采购订单审核", httpx.OpUpdate), m.h.AuditOrder)
	g.POST("/orders/:id/unaudit", r.Perm(PermOrderUnaudit), r.OperLog("采购订单反审核", httpx.OpUpdate), m.h.UnauditOrder)
	g.POST("/orders/:id/close", r.Perm(PermOrderClose), r.OperLog("采购订单关闭", httpx.OpUpdate), m.h.CloseOrder)
	g.POST("/orders/:id/reopen", r.Perm(PermOrderClose), r.OperLog("采购订单反关闭", httpx.OpUpdate), m.h.ReopenOrder)
	g.POST("/orders/:id/push-receipt", r.Perm(PermOrderPush), r.OperLog("采购订单下推入库", httpx.OpCreate), m.h.PushOrderToReceipt)

	// 采购订单变更单
	g.GET("/order-changes", r.Perm(PermOrderChangeList), m.h.ListOrderChanges)
	g.POST("/order-changes", r.Perm(PermOrderChangeAdd), r.OperLog("采购订单变更单", httpx.OpCreate), m.h.CreateOrderChange)
	g.GET("/order-changes/:id", r.Perm(PermOrderChangeList), m.h.GetOrderChange)
	g.DELETE("/order-changes/:id", r.Perm(PermOrderChangeRemove), r.OperLog("采购订单变更单", httpx.OpDelete), m.h.DeleteOrderChange)
	g.POST("/order-changes/:id/submit", r.Perm(PermOrderChangeSubmit), r.OperLog("采购订单变更提交审批", httpx.OpUpdate), m.h.SubmitOrderChange)
	// 变更单审核后即生效，不支持反审核；恢复变更请新增一张反向变更单
	g.POST("/order-changes/:id/audit", r.Perm(PermOrderChangeAudit), r.OperLog("采购订单变更审核生效", httpx.OpUpdate), m.h.AuditOrderChange)
	// 上游单据行变更明细下钻（采购订单行 / 采购申请行）
	g.GET("/line-changes", r.Perm(PermOrderChangeList), m.h.ListLineChanges)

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
}
