package bill

import "base-admin/pkg/appkit/authz"

var (
	PermCodeRuleList    = authz.Perm{Code: "bill:code_rule:list", Name: "编码规则查询"}
	PermCodeRuleEdit    = authz.Perm{Code: "bill:code_rule:edit", Name: "编码规则编辑"}
	PermConvertRuleList = authz.Perm{Code: "bill:convert_rule:list", Name: "转换规则查询"}
	PermConvertRuleEdit = authz.Perm{Code: "bill:convert_rule:edit", Name: "转换规则编辑"}
	PermParamList       = authz.Perm{Code: "bill:param:list", Name: "业务参数查询"}
	PermParamEdit       = authz.Perm{Code: "bill:param:edit", Name: "业务参数编辑"}
	PermDocLogList      = authz.Perm{Code: "bill:doc_log:list", Name: "单据动作日志查询"}
	PermDashboardView   = authz.Perm{Code: "bill:dashboard:view", Name: "供应链驾驶舱查看"}
	PermReconcileList   = authz.Perm{Code: "bill:reconcile:list", Name: "每日对账报告查询"}
	PermReconcileRun    = authz.Perm{Code: "bill:reconcile:run", Name: "手动执行每日对账"}
	PermTraceView       = authz.Perm{Code: "bill:trace:view", Name: "单据全链路追溯"}
	PermAIDraftList      = authz.Perm{Code: "bill:ai_draft:list", Name: "AI草稿箱查询"}
	PermAIDraftConfirm   = authz.Perm{Code: "bill:ai_draft:confirm", Name: "确认或作废AI草稿"}
	PermAttachmentUpload = authz.Perm{Code: "bill:attachment:upload", Name: "单据凭证附件上传与编辑"}
	PermAttachmentDelete = authz.Perm{Code: "bill:attachment:delete", Name: "单据凭证附件删除"}
	PermVoucherList      = authz.Perm{Code: "bill:voucher:list", Name: "票据与合同台账查询"}
	PermVoucherEdit      = authz.Perm{Code: "bill:voucher:edit", Name: "票据与合同台账编辑"}
	PermVoucherDelete    = authz.Perm{Code: "bill:voucher:delete", Name: "票据与合同台账删除"}
	PermVoucherOverride  = authz.Perm{Code: "bill:voucher:override", Name: "已完结单据凭证特权维护"}

	// L5 字段级敏感权限（对齐 docs/43 §3）。
	PermFieldPurPrice       = authz.Perm{Code: "erp:field:pur_price", Name: "查看采购价"}
	PermFieldPurEstPrice    = authz.Perm{Code: "erp:field:pur_est_price", Name: "查看采购申请预估金额"}
	PermFieldSalPrice       = authz.Perm{Code: "erp:field:sal_price", Name: "查看销售价"}
	PermFieldInvCost        = authz.Perm{Code: "erp:field:inv_cost", Name: "查看库存成本"}
	PermFieldMargin         = authz.Perm{Code: "erp:field:margin", Name: "查看毛利"}
	PermFieldPartnerContact = authz.Perm{Code: "erp:field:partner_contact", Name: "查看伙伴联系方式"}
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{
		PermCodeRuleList,
		PermCodeRuleEdit,
		PermConvertRuleList,
		PermConvertRuleEdit,
		PermParamList,
		PermParamEdit,
		PermDocLogList,
		PermDashboardView,
		PermReconcileList,
		PermReconcileRun,
		PermTraceView,
		PermAIDraftList,
		PermAIDraftConfirm,
		PermAttachmentUpload,
		PermAttachmentDelete,
		PermVoucherList,
		PermVoucherEdit,
		PermVoucherDelete,
		PermVoucherOverride,
		PermFieldPurPrice,
		PermFieldPurEstPrice,
		PermFieldSalPrice,
		PermFieldInvCost,
		PermFieldMargin,
		PermFieldPartnerContact,
	}
}
