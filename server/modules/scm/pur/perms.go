package pur

import "base-admin/pkg/appkit/authz"

var (
	// 采购价目表（审核后不支持反审核，通过价目变更表调价或手动截止+新建下期价目表替换）
	PermPriceListList   = authz.Perm{Code: "pur:price_list:list", Name: "采购价目表查询"}
	PermPriceListAdd    = authz.Perm{Code: "pur:price_list:add", Name: "采购价目表新增"}
	PermPriceListEdit   = authz.Perm{Code: "pur:price_list:edit", Name: "采购价目表编辑"}
	PermPriceListRemove = authz.Perm{Code: "pur:price_list:remove", Name: "采购价目表删除"}
	PermPriceListAudit  = authz.Perm{Code: "pur:price_list:audit", Name: "采购价目表审核"}
	PermPriceListSubmit = authz.Perm{Code: "pur:price_list:submit", Name: "采购价目表提交审批"}
	PermPriceListClose  = authz.Perm{Code: "pur:price_list:close", Name: "采购价目表截止"}
	PermPriceListImport = authz.Perm{Code: "pur:price_list:import", Name: "采购价目表导入"}
	PermPriceListExport = authz.Perm{Code: "pur:price_list:export", Name: "采购价目表导出"}

	// 采购价目变更单（审核后不支持反审核，需要再次调整请新增变更单）
	PermPriceChangeList   = authz.Perm{Code: "pur:price_change:list", Name: "价目变更查询"}
	PermPriceChangeAdd    = authz.Perm{Code: "pur:price_change:add", Name: "价目变更新增"}
	PermPriceChangeEdit   = authz.Perm{Code: "pur:price_change:edit", Name: "价目变更编辑"}
	PermPriceChangeRemove = authz.Perm{Code: "pur:price_change:remove", Name: "价目变更删除"}
	PermPriceChangeAudit  = authz.Perm{Code: "pur:price_change:audit", Name: "价目变更审核"}
	PermPriceChangeSubmit = authz.Perm{Code: "pur:price_change:submit", Name: "价目变更提交审批"}

	// 采购申请
	PermRequisitionList    = authz.Perm{Code: "pur:requisition:list", Name: "采购申请查询"}
	PermRequisitionAdd     = authz.Perm{Code: "pur:requisition:add", Name: "采购申请新增"}
	PermRequisitionEdit    = authz.Perm{Code: "pur:requisition:edit", Name: "采购申请编辑"}
	PermRequisitionRemove  = authz.Perm{Code: "pur:requisition:remove", Name: "采购申请删除"}
	PermRequisitionAudit   = authz.Perm{Code: "pur:requisition:audit", Name: "采购申请审核"}
	PermRequisitionUnaudit = authz.Perm{Code: "pur:requisition:unaudit", Name: "采购申请反审核"}
	PermRequisitionSubmit  = authz.Perm{Code: "pur:requisition:submit", Name: "采购申请提交审批"}
	PermRequisitionClose   = authz.Perm{Code: "pur:requisition:close", Name: "采购申请关闭"}
	PermRequisitionPush    = authz.Perm{Code: "pur:requisition:push", Name: "采购申请下推"}

	// 采购订单
	PermOrderList    = authz.Perm{Code: "pur:order:list", Name: "采购订单查询"}
	PermOrderAdd     = authz.Perm{Code: "pur:order:add", Name: "采购订单新增"}
	PermOrderEdit    = authz.Perm{Code: "pur:order:edit", Name: "采购订单编辑"}
	PermOrderRemove  = authz.Perm{Code: "pur:order:remove", Name: "采购订单删除"}
	PermOrderAudit   = authz.Perm{Code: "pur:order:audit", Name: "采购订单审核"}
	PermOrderUnaudit = authz.Perm{Code: "pur:order:unaudit", Name: "采购订单反审核"}
	PermOrderSubmit  = authz.Perm{Code: "pur:order:submit", Name: "采购订单提交审批"}
	PermOrderClose   = authz.Perm{Code: "pur:order:close", Name: "采购订单关闭"}
	PermOrderPush    = authz.Perm{Code: "pur:order:push", Name: "采购订单下推入库"}
	PermOrderImport  = authz.Perm{Code: "pur:order:import", Name: "采购订单导入"}
	PermOrderExport  = authz.Perm{Code: "pur:order:export", Name: "采购订单导出"}

	// 采购订单变更单（审核后不支持反审核，仅支持新增反向变更单）
	PermOrderChangeList   = authz.Perm{Code: "pur:order_change:list", Name: "采购订单变更查询"}
	PermOrderChangeAdd    = authz.Perm{Code: "pur:order_change:add", Name: "采购订单变更新增"}
	PermOrderChangeRemove = authz.Perm{Code: "pur:order_change:remove", Name: "采购订单变更删除"}
	PermOrderChangeAudit  = authz.Perm{Code: "pur:order_change:audit", Name: "采购订单变更审核"}
	PermOrderChangeSubmit = authz.Perm{Code: "pur:order_change:submit", Name: "采购订单变更提交审批"}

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
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{
		PermPriceListList, PermPriceListAdd, PermPriceListEdit, PermPriceListRemove, PermPriceListAudit, PermPriceListSubmit, PermPriceListClose, PermPriceListImport, PermPriceListExport,
		PermPriceChangeList, PermPriceChangeAdd, PermPriceChangeEdit, PermPriceChangeRemove, PermPriceChangeAudit, PermPriceChangeSubmit,
		PermRequisitionList, PermRequisitionAdd, PermRequisitionEdit, PermRequisitionRemove, PermRequisitionAudit, PermRequisitionUnaudit, PermRequisitionSubmit, PermRequisitionClose, PermRequisitionPush,
		PermOrderList, PermOrderAdd, PermOrderEdit, PermOrderRemove, PermOrderAudit, PermOrderUnaudit, PermOrderSubmit, PermOrderClose, PermOrderPush, PermOrderImport, PermOrderExport,
		PermOrderChangeList, PermOrderChangeAdd, PermOrderChangeRemove, PermOrderChangeAudit, PermOrderChangeSubmit,
		PermReceiptList, PermReceiptAdd, PermReceiptEdit, PermReceiptRemove, PermReceiptAudit, PermReceiptUnaudit, PermReceiptPush,
		PermReturnList, PermReturnAdd, PermReturnEdit, PermReturnRemove, PermReturnAudit, PermReturnUnaudit,
	}
}
