package fin

import "base-admin/pkg/appkit/authz"

var (
	// 应付单
	PermAPList  = authz.Perm{Code: "fin:ap:list", Name: "应付单查询"}
	PermAPAdd   = authz.Perm{Code: "fin:ap:add", Name: "应付单新增"}
	PermAPAudit = authz.Perm{Code: "fin:ap:audit", Name: "应付单审核"}

	// 应收单
	PermARList  = authz.Perm{Code: "fin:ar:list", Name: "应收单查询"}
	PermARAdd   = authz.Perm{Code: "fin:ar:add", Name: "应收单新增"}
	PermARAudit = authz.Perm{Code: "fin:ar:audit", Name: "应收单审核"}

	// 付款单
	PermPaymentList    = authz.Perm{Code: "fin:payment:list", Name: "付款单查询"}
	PermPaymentAdd     = authz.Perm{Code: "fin:payment:add", Name: "付款单新增"}
	PermPaymentEdit    = authz.Perm{Code: "fin:payment:edit", Name: "付款单编辑"}
	PermPaymentRemove  = authz.Perm{Code: "fin:payment:remove", Name: "付款单删除"}
	PermPaymentAudit   = authz.Perm{Code: "fin:payment:audit", Name: "付款单审核"}
	PermPaymentUnaudit = authz.Perm{Code: "fin:payment:unaudit", Name: "付款单反审核"}

	// 收款单
	PermCollectionList    = authz.Perm{Code: "fin:collection:list", Name: "收款单查询"}
	PermCollectionAdd     = authz.Perm{Code: "fin:collection:add", Name: "收款单新增"}
	PermCollectionEdit    = authz.Perm{Code: "fin:collection:edit", Name: "收款单编辑"}
	PermCollectionRemove  = authz.Perm{Code: "fin:collection:remove", Name: "收款单删除"}
	PermCollectionAudit   = authz.Perm{Code: "fin:collection:audit", Name: "收款单审核"}
	PermCollectionUnaudit = authz.Perm{Code: "fin:collection:unaudit", Name: "收款单反审核"}

	// 核销与往来对账单
	PermSettleList    = authz.Perm{Code: "fin:settle:list", Name: "核销记录查询"}
	PermSettleExecute = authz.Perm{Code: "fin:settle:execute", Name: "执行核销与取消核销"}
	PermStatementView = authz.Perm{Code: "fin:statement:view", Name: "往来对账单查询"}

	// 凭证模板与业务凭证
	PermVoucherTplList    = authz.Perm{Code: "fin:voucher_tpl:list", Name: "凭证模板查询"}
	PermVoucherTplEdit    = authz.Perm{Code: "fin:voucher_tpl:edit", Name: "凭证模板维护"}
	PermVoucherList       = authz.Perm{Code: "fin:voucher:list", Name: "业务凭证查询"}
	PermVoucherAdd        = authz.Perm{Code: "fin:voucher:add", Name: "业务凭证生成/新增"}
	PermVoucherAudit      = authz.Perm{Code: "fin:voucher:audit", Name: "业务凭证审核"}
	PermVoucherUnaudit    = authz.Perm{Code: "fin:voucher:unaudit", Name: "业务凭证反审核"}
	PermVoucherRemove     = authz.Perm{Code: "fin:voucher:remove", Name: "业务凭证删除"}
	PermVoucherImport     = authz.Perm{Code: "fin:voucher:import", Name: "业务凭证导入"}
	PermVoucherExport     = authz.Perm{Code: "fin:voucher:export", Name: "业务凭证导出"}
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{
		PermAPList, PermAPAdd, PermAPAudit,
		PermARList, PermARAdd, PermARAudit,
		PermPaymentList, PermPaymentAdd, PermPaymentEdit, PermPaymentRemove, PermPaymentAudit, PermPaymentUnaudit,
		PermCollectionList, PermCollectionAdd, PermCollectionEdit, PermCollectionRemove, PermCollectionAudit, PermCollectionUnaudit,
		PermSettleList, PermSettleExecute, PermStatementView,
		PermVoucherTplList, PermVoucherTplEdit,
		PermVoucherList, PermVoucherAdd, PermVoucherAudit, PermVoucherUnaudit, PermVoucherRemove, PermVoucherImport, PermVoucherExport,
	}
}
