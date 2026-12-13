package fin

import (
	billapi "base-admin/modules/bill/api"
	finapi "base-admin/modules/fin/api"
	"base-admin/modules/fin/internal/handler"
	finimpexp "base-admin/modules/fin/internal/impexp"
	"base-admin/modules/fin/internal/service"
	"base-admin/modules/fin/locales"
	impexpapi "base-admin/modules/impexp/api"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
)

// Module ERP 财务接口模块（应付/应收、收付款核销、往来对账单、业务凭证引擎与金蝶/用友导出导入）。
type Module struct {
	svc       *service.Service
	h         *handler.Handler
	impexpReg impexpapi.Registry
}

func New(mdmSvc mdmapi.Service, billSvc billapi.Service, impexpReg ...impexpapi.Registry) *Module {
	var reg impexpapi.Registry
	if len(impexpReg) > 0 {
		reg = impexpReg[0]
	}
	svc := service.New(mdmSvc, billSvc)
	return &Module{
		svc:       svc,
		h:         handler.New(svc),
		impexpReg: reg,
	}
}

func (m *Module) Name() string { return "fin" }

func (m *Module) DependsOn() []string { return []string{"core", "bill", "mdm"} }

func (m *Module) API() finapi.Service { return m.svc }

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}
	m.svc.BindKernel(k)
	finimpexp.Register(m.impexpReg, m.svc, finimpexp.Perms{
		VoucherImport: PermVoucherImport,
		VoucherExport: PermVoucherExport,
	})
	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "fin",
		SchemaFile: "server/modules/fin/sql/schema.sql",
		SeedFile:   "server/modules/fin/sql/seed.sql",
		TenantFile: "server/modules/fin/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{Name: "fin_ap", Columns: []string{"id", "bill_no", "bill_date", "supplier_id", "source_bill_type", "source_bill_id", "source_bill_no", "is_red", "currency_code", "exchange_rate", "amount", "tax_amount", "amount_with_tax", "settled_amount", "balance_amount", "due_date", "doc_status", "voucher_id", "remark", "version"}, Tenant: true},
			{Name: "fin_ar", Columns: []string{"id", "bill_no", "bill_date", "customer_id", "source_bill_type", "source_bill_id", "source_bill_no", "is_red", "currency_code", "exchange_rate", "amount", "tax_amount", "amount_with_tax", "cost_amount", "settled_amount", "balance_amount", "due_date", "last_settled_at", "doc_status", "voucher_id", "remark", "version"}, Tenant: true},
			{Name: "fin_payment", Columns: []string{"id", "bill_no", "bill_date", "supplier_id", "pay_type", "bank_account", "pay_method", "currency_code", "exchange_rate", "amount", "settled_amount", "unsettled_amount", "attachment_ids", "doc_status", "voucher_id", "remark", "version"}, Tenant: true},
			{Name: "fin_collection", Columns: []string{"id", "bill_no", "bill_date", "customer_id", "collect_type", "bank_account", "pay_method", "currency_code", "exchange_rate", "amount", "settled_amount", "unsettled_amount", "attachment_ids", "doc_status", "voucher_id", "remark", "version"}, Tenant: true},
			{Name: "fin_settle", Columns: []string{"id", "direction", "target_bill_id", "target_bill_no", "fund_bill_id", "fund_bill_no", "partner_id", "settle_date", "settle_amount", "is_reversed", "remark"}, Tenant: true},
			{Name: "fin_voucher_tpl", Columns: []string{"id", "code", "name", "source_bill_type", "voucher_word", "summary_tpl", "entries_json", "enabled", "remark"}, Tenant: true},
			{Name: "fin_voucher", Columns: []string{"id", "bill_no", "voucher_word", "voucher_date", "period_month", "source_bill_type", "source_bill_id", "source_bill_no", "summary", "total_debit", "total_credit", "doc_status", "external_voucher_no", "exported_format", "exported_at", "remark", "version"}, Tenant: true},
			{Name: "fin_voucher_item", Columns: []string{"id", "voucher_id", "line_no", "summary", "account_code", "account_name", "direction", "debit_amount", "credit_amount", "aux_partner_type", "aux_partner_id", "aux_partner_name", "source_bill_no"}, Tenant: true},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/fin")

	// 应付单
	g.GET("/aps", r.Perm(PermAPList), m.h.ListAP)
	g.POST("/aps", r.Perm(PermAPAdd), r.OperLog("应付单新增", httpx.OpCreate), m.h.CreateAP)
	g.POST("/aps/:id/audit", r.Perm(PermAPAudit), r.OperLog("应付单审核", httpx.OpUpdate), m.h.AuditAP)

	// 应收单 & 客户应收余额
	g.GET("/ars", r.Perm(PermARList), m.h.ListAR)
	g.POST("/ars", r.Perm(PermARAdd), r.OperLog("应收单新增", httpx.OpCreate), m.h.CreateAR)
	g.POST("/ars/:id/audit", r.Perm(PermARAudit), r.OperLog("应收单审核", httpx.OpUpdate), m.h.AuditAR)
	g.GET("/customers/:customerId/ar-balance", r.Perm(PermARList), m.h.ArBalance)

	// 付款单
	g.GET("/payments", r.Perm(PermPaymentList), m.h.ListPayments)
	g.POST("/payments", r.Perm(PermPaymentAdd), r.OperLog("付款单新增", httpx.OpCreate), m.h.CreatePayment)
	g.POST("/payments/:id/audit", r.Perm(PermPaymentAudit), r.OperLog("付款单审核", httpx.OpUpdate), m.h.AuditPayment)
	g.POST("/payments/:id/unaudit", r.Perm(PermPaymentUnaudit), r.OperLog("付款单反审核", httpx.OpUpdate), m.h.UnauditPayment)
	g.DELETE("/payments/:id", r.Perm(PermPaymentRemove), r.OperLog("付款单删除", httpx.OpDelete), m.h.DeletePayment)

	// 收款单
	g.GET("/collections", r.Perm(PermCollectionList), m.h.ListCollections)
	g.POST("/collections", r.Perm(PermCollectionAdd), r.OperLog("收款单新增", httpx.OpCreate), m.h.CreateCollection)
	g.POST("/collections/:id/audit", r.Perm(PermCollectionAudit), r.OperLog("收款单审核", httpx.OpUpdate), m.h.AuditCollection)
	g.POST("/collections/:id/unaudit", r.Perm(PermCollectionUnaudit), r.OperLog("收款单反审核", httpx.OpUpdate), m.h.UnauditCollection)
	g.DELETE("/collections/:id", r.Perm(PermCollectionRemove), r.OperLog("收款单删除", httpx.OpDelete), m.h.DeleteCollection)

	// 核销与往来对账单
	g.GET("/settles", r.Perm(PermSettleList), m.h.ListSettles)
	g.POST("/settles", r.Perm(PermSettleExecute), r.OperLog("执行往来核销", httpx.OpCreate), m.h.ExecuteSettle)
	g.POST("/settles/:id/reverse", r.Perm(PermSettleExecute), r.OperLog("取消往来核销", httpx.OpUpdate), m.h.ReverseSettle)
	g.GET("/statements", r.Perm(PermStatementView), m.h.PartnerStatement)

	// 凭证模板与业务凭证
	g.GET("/voucher-tpls", r.Perm(PermVoucherTplList), m.h.ListVoucherTpls)
	g.POST("/voucher-tpls", r.Perm(PermVoucherTplEdit), r.OperLog("凭证模板新增", httpx.OpCreate), m.h.CreateVoucherTpl)
	g.PUT("/voucher-tpls/:id", r.Perm(PermVoucherTplEdit), r.OperLog("凭证模板编辑", httpx.OpUpdate), m.h.UpdateVoucherTpl)

	g.GET("/vouchers", r.Perm(PermVoucherList), m.h.ListVouchers)
	g.GET("/vouchers/:id", r.Perm(PermVoucherList), m.h.GetVoucher)
	g.POST("/vouchers", r.Perm(PermVoucherAdd), r.OperLog("手工新增凭证", httpx.OpCreate), m.h.CreateVoucher)
	g.POST("/vouchers/generate", r.Perm(PermVoucherAdd), r.OperLog("按模板生成凭证", httpx.OpCreate), m.h.GenerateVoucher)
	g.POST("/vouchers/:id/audit", r.Perm(PermVoucherAudit), r.OperLog("业务凭证审核", httpx.OpUpdate), m.h.AuditVoucher)
	g.POST("/vouchers/:id/unaudit", r.Perm(PermVoucherUnaudit), r.OperLog("业务凭证反审核", httpx.OpUpdate), m.h.UnauditVoucher)
	g.DELETE("/vouchers/:id", r.Perm(PermVoucherRemove), r.OperLog("业务凭证删除", httpx.OpDelete), m.h.DeleteVoucher)
}
