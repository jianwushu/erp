package pur

import "base-admin/pkg/appkit/authz"

var (
	// 采购价目表
	PermPriceListList    = authz.Perm{Code: "pur:price_list:list", Name: "采购价目表查询"}
	PermPriceListAdd     = authz.Perm{Code: "pur:price_list:add", Name: "采购价目表新增"}
	PermPriceListEdit    = authz.Perm{Code: "pur:price_list:edit", Name: "采购价目表编辑"}
	PermPriceListRemove  = authz.Perm{Code: "pur:price_list:remove", Name: "采购价目表删除"}
	PermPriceListAudit   = authz.Perm{Code: "pur:price_list:audit", Name: "采购价目表审核"}
	PermPriceListUnaudit = authz.Perm{Code: "pur:price_list:unaudit", Name: "采购价目表反审核"}
	PermPriceListImport  = authz.Perm{Code: "pur:price_list:import", Name: "采购价目表导入"}
	PermPriceListExport  = authz.Perm{Code: "pur:price_list:export", Name: "采购价目表导出"}

	// 采购申请
	PermRequisitionList    = authz.Perm{Code: "pur:requisition:list", Name: "采购申请查询"}
	PermRequisitionAdd     = authz.Perm{Code: "pur:requisition:add", Name: "采购申请新增"}
	PermRequisitionEdit    = authz.Perm{Code: "pur:requisition:edit", Name: "采购申请编辑"}
	PermRequisitionRemove  = authz.Perm{Code: "pur:requisition:remove", Name: "采购申请删除"}
	PermRequisitionAudit   = authz.Perm{Code: "pur:requisition:audit", Name: "采购申请审核"}
	PermRequisitionUnaudit = authz.Perm{Code: "pur:requisition:unaudit", Name: "采购申请反审核"}
	PermRequisitionClose   = authz.Perm{Code: "pur:requisition:close", Name: "采购申请关闭"}
	PermRequisitionPush    = authz.Perm{Code: "pur:requisition:push", Name: "采购申请下推"}

	// 询价单
	PermRFQList   = authz.Perm{Code: "pur:rfq:list", Name: "询价单查询"}
	PermRFQAdd    = authz.Perm{Code: "pur:rfq:add", Name: "询价单新增"}
	PermRFQEdit   = authz.Perm{Code: "pur:rfq:edit", Name: "询价单编辑"}
	PermRFQRemove = authz.Perm{Code: "pur:rfq:remove", Name: "询价单删除"}
	PermRFQSend   = authz.Perm{Code: "pur:rfq:send", Name: "询价单发出"}
	PermRFQClose  = authz.Perm{Code: "pur:rfq:close", Name: "询价单关闭"}

	// 供应商报价单
	PermQuoteList    = authz.Perm{Code: "pur:quote:list", Name: "报价单查询"}
	PermQuoteAdd     = authz.Perm{Code: "pur:quote:add", Name: "报价单新增"}
	PermQuoteEdit    = authz.Perm{Code: "pur:quote:edit", Name: "报价单编辑"}
	PermQuoteRemove  = authz.Perm{Code: "pur:quote:remove", Name: "报价单删除"}
	PermQuoteConfirm = authz.Perm{Code: "pur:quote:confirm", Name: "报价单确认"}

	// 比价定标单
	PermCompareList           = authz.Perm{Code: "pur:compare:list", Name: "比价定标查询"}
	PermCompareAdd            = authz.Perm{Code: "pur:compare:add", Name: "比价定标新增"}
	PermCompareEdit           = authz.Perm{Code: "pur:compare:edit", Name: "比价定标编辑"}
	PermCompareRemove         = authz.Perm{Code: "pur:compare:remove", Name: "比价定标删除"}
	PermCompareAudit          = authz.Perm{Code: "pur:compare:audit", Name: "比价定标审核"}
	PermCompareUnaudit        = authz.Perm{Code: "pur:compare:unaudit", Name: "比价定标反审核"}
	PermCompareOverrideLowest = authz.Perm{Code: "pur:compare:override_lowest", Name: "非最低价中标特批"}
	PermComparePush           = authz.Perm{Code: "pur:compare:push", Name: "比价下推订单"}

	// 采购订单
	PermOrderList    = authz.Perm{Code: "pur:order:list", Name: "采购订单查询"}
	PermOrderAdd     = authz.Perm{Code: "pur:order:add", Name: "采购订单新增"}
	PermOrderEdit    = authz.Perm{Code: "pur:order:edit", Name: "采购订单编辑"}
	PermOrderRemove  = authz.Perm{Code: "pur:order:remove", Name: "采购订单删除"}
	PermOrderAudit   = authz.Perm{Code: "pur:order:audit", Name: "采购订单审核"}
	PermOrderUnaudit = authz.Perm{Code: "pur:order:unaudit", Name: "采购订单反审核"}
	PermOrderClose   = authz.Perm{Code: "pur:order:close", Name: "采购订单关闭"}
	PermOrderPush    = authz.Perm{Code: "pur:order:push", Name: "采购订单下推入库"}
	PermOrderImport  = authz.Perm{Code: "pur:order:import", Name: "采购订单导入"}
	PermOrderExport  = authz.Perm{Code: "pur:order:export", Name: "采购订单导出"}

	// 采购入库单
	PermReceiptList    = authz.Perm{Code: "pur:receipt:list", Name: "采购入库查询"}
	PermReceiptAdd     = authz.Perm{Code: "pur:receipt:add", Name: "采购入库新增"}
	PermReceiptEdit    = authz.Perm{Code: "pur:receipt:edit", Name: "采购入库编辑"}
	PermReceiptRemove  = authz.Perm{Code: "pur:receipt:remove", Name: "采购入库删除"}
	PermReceiptAudit   = authz.Perm{Code: "pur:receipt:audit", Name: "采购入库审核"}
	PermReceiptUnaudit = authz.Perm{Code: "pur:receipt:unaudit", Name: "采购入库反审核"}
	PermReceiptPush    = authz.Perm{Code: "pur:receipt:push", Name: "采购入库下推退料"}

	// 采购退料单
	PermReturnList    = authz.Perm{Code: "pur:return:list", Name: "采购退料查询"}
	PermReturnAdd     = authz.Perm{Code: "pur:return:add", Name: "采购退料新增"}
	PermReturnEdit    = authz.Perm{Code: "pur:return:edit", Name: "采购退料编辑"}
	PermReturnRemove  = authz.Perm{Code: "pur:return:remove", Name: "采购退料删除"}
	PermReturnAudit   = authz.Perm{Code: "pur:return:audit", Name: "采购退料审核"}
	PermReturnUnaudit = authz.Perm{Code: "pur:return:unaudit", Name: "采购退料反审核"}

	// 供应商 360 / 考评 / 异常事件（WP-18）
	PermSupplier360View        = authz.Perm{Code: "pur:supplier360:view", Name: "供应商360查看"}
	PermSupplierScoreRecalc    = authz.Perm{Code: "pur:supplier360:recalc", Name: "供应商信誉重算"}
	PermSupplierEvalList       = authz.Perm{Code: "pur:supplier_eval:list", Name: "供应商考评查询"}
	PermSupplierEvalAdd        = authz.Perm{Code: "pur:supplier_eval:add", Name: "供应商考评新增"}
	PermSupplierEvalEdit       = authz.Perm{Code: "pur:supplier_eval:edit", Name: "供应商考评编辑"}
	PermSupplierEvalRemove     = authz.Perm{Code: "pur:supplier_eval:remove", Name: "供应商考评删除"}
	PermSupplierEvalAudit      = authz.Perm{Code: "pur:supplier_eval:audit", Name: "供应商考评审核"}
	PermSupplierIncidentList   = authz.Perm{Code: "pur:supplier_incident:list", Name: "供应商异常查询"}
	PermSupplierIncidentAdd    = authz.Perm{Code: "pur:supplier_incident:add", Name: "供应商异常新增"}
	PermSupplierIncidentEdit   = authz.Perm{Code: "pur:supplier_incident:edit", Name: "供应商异常编辑"}
	PermSupplierIncidentRemove = authz.Perm{Code: "pur:supplier_incident:remove", Name: "供应商异常删除"}
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{
		PermPriceListList, PermPriceListAdd, PermPriceListEdit, PermPriceListRemove, PermPriceListAudit, PermPriceListUnaudit, PermPriceListImport, PermPriceListExport,
		PermRequisitionList, PermRequisitionAdd, PermRequisitionEdit, PermRequisitionRemove, PermRequisitionAudit, PermRequisitionUnaudit, PermRequisitionClose, PermRequisitionPush,
		PermRFQList, PermRFQAdd, PermRFQEdit, PermRFQRemove, PermRFQSend, PermRFQClose,
		PermQuoteList, PermQuoteAdd, PermQuoteEdit, PermQuoteRemove, PermQuoteConfirm,
		PermCompareList, PermCompareAdd, PermCompareEdit, PermCompareRemove, PermCompareAudit, PermCompareUnaudit, PermCompareOverrideLowest, PermComparePush,
		PermOrderList, PermOrderAdd, PermOrderEdit, PermOrderRemove, PermOrderAudit, PermOrderUnaudit, PermOrderClose, PermOrderPush, PermOrderImport, PermOrderExport,
		PermReceiptList, PermReceiptAdd, PermReceiptEdit, PermReceiptRemove, PermReceiptAudit, PermReceiptUnaudit, PermReceiptPush,
		PermReturnList, PermReturnAdd, PermReturnEdit, PermReturnRemove, PermReturnAudit, PermReturnUnaudit,
		PermSupplier360View, PermSupplierScoreRecalc,
		PermSupplierEvalList, PermSupplierEvalAdd, PermSupplierEvalEdit, PermSupplierEvalRemove, PermSupplierEvalAudit,
		PermSupplierIncidentList, PermSupplierIncidentAdd, PermSupplierIncidentEdit, PermSupplierIncidentRemove,
	}
}
