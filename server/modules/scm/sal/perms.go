package sal

import "base-admin/pkg/appkit/authz"

var (
	// 销售价目表
	PermPriceListList    = authz.Perm{Code: "sal:price_list:list", Name: "销售价目表查询"}
	PermPriceListAdd     = authz.Perm{Code: "sal:price_list:add", Name: "销售价目表新增"}
	PermPriceListEdit    = authz.Perm{Code: "sal:price_list:edit", Name: "销售价目表编辑"}
	PermPriceListRemove  = authz.Perm{Code: "sal:price_list:remove", Name: "销售价目表删除"}
	PermPriceListAudit   = authz.Perm{Code: "sal:price_list:audit", Name: "销售价目表审核"}
	PermPriceListSubmit  = authz.Perm{Code: "sal:price_list:submit", Name: "销售价目表提交审批"}
	PermPriceListClose   = authz.Perm{Code: "sal:price_list:close", Name: "销售价目表截止"}
	PermPriceListImport  = authz.Perm{Code: "sal:price_list:import", Name: "销售价目表导入"}
	PermPriceListExport  = authz.Perm{Code: "sal:price_list:export", Name: "销售价目表导出"}

	// 销售报价
	PermQuotationList    = authz.Perm{Code: "sal:quotation:list", Name: "销售报价查询"}
	PermQuotationAdd     = authz.Perm{Code: "sal:quotation:add", Name: "销售报价新增"}
	PermQuotationEdit    = authz.Perm{Code: "sal:quotation:edit", Name: "销售报价编辑"}
	PermQuotationRemove  = authz.Perm{Code: "sal:quotation:remove", Name: "销售报价删除"}
	PermQuotationAudit   = authz.Perm{Code: "sal:quotation:audit", Name: "销售报价审核"}
	PermQuotationSubmit  = authz.Perm{Code: "sal:quotation:submit", Name: "销售报价提交审批"}
	PermQuotationUnaudit = authz.Perm{Code: "sal:quotation:unaudit", Name: "销售报价反审核"}
	PermQuotationClose   = authz.Perm{Code: "sal:quotation:close", Name: "销售报价关闭"}
	PermQuotationPush    = authz.Perm{Code: "sal:quotation:push", Name: "报价下推订单"}

	// 销售订单
	PermOrderList    = authz.Perm{Code: "sal:order:list", Name: "销售订单查询"}
	PermOrderAdd     = authz.Perm{Code: "sal:order:add", Name: "销售订单新增"}
	PermOrderEdit    = authz.Perm{Code: "sal:order:edit", Name: "销售订单编辑"}
	PermOrderRemove  = authz.Perm{Code: "sal:order:remove", Name: "销售订单删除"}
	PermOrderAudit   = authz.Perm{Code: "sal:order:audit", Name: "销售订单审核"}
	PermOrderSubmit  = authz.Perm{Code: "sal:order:submit", Name: "销售订单提交审批"}
	PermOrderUnaudit = authz.Perm{Code: "sal:order:unaudit", Name: "销售订单反审核"}
	PermOrderClose   = authz.Perm{Code: "sal:order:close", Name: "销售订单关闭"}
	PermOrderPush    = authz.Perm{Code: "sal:order:push", Name: "订单下推出库"}
	PermOrderImport  = authz.Perm{Code: "sal:order:import", Name: "销售订单导入"}
	PermOrderExport  = authz.Perm{Code: "sal:order:export", Name: "销售订单导出"}

	// 销售订单变更单（审核后不支持反审核，仅支持新增反向变更单）
	PermOrderChangeList   = authz.Perm{Code: "sal:order_change:list", Name: "销售订单变更查询"}
	PermOrderChangeAdd    = authz.Perm{Code: "sal:order_change:add", Name: "销售订单变更新增"}
	PermOrderChangeRemove = authz.Perm{Code: "sal:order_change:remove", Name: "销售订单变更删除"}
	PermOrderChangeAudit  = authz.Perm{Code: "sal:order_change:audit", Name: "销售订单变更审核"}
	PermOrderChangeSubmit = authz.Perm{Code: "sal:order_change:submit", Name: "销售订单变更提交审批"}

	// 销售出库
	PermOutboundList    = authz.Perm{Code: "sal:outbound:list", Name: "销售出库查询"}
	PermOutboundAdd     = authz.Perm{Code: "sal:outbound:add", Name: "销售出库新增"}
	PermOutboundEdit    = authz.Perm{Code: "sal:outbound:edit", Name: "销售出库编辑"}
	PermOutboundRemove  = authz.Perm{Code: "sal:outbound:remove", Name: "销售出库删除"}
	PermOutboundAudit   = authz.Perm{Code: "sal:outbound:audit", Name: "销售出库审核"}
	PermOutboundUnaudit = authz.Perm{Code: "sal:outbound:unaudit", Name: "销售出库反审核"}
	PermOutboundPush    = authz.Perm{Code: "sal:outbound:push", Name: "出库下推退货"}

	// 发运管理
	PermShipmentList    = authz.Perm{Code: "sal:shipment:list", Name: "发运记录查询"}
	PermShipmentAdd     = authz.Perm{Code: "sal:shipment:add", Name: "发运记录新增"}
	PermShipmentEdit    = authz.Perm{Code: "sal:shipment:edit", Name: "发运记录编辑"}
	PermShipmentRemove  = authz.Perm{Code: "sal:shipment:remove", Name: "发运记录删除"}
	PermShipmentDeliver = authz.Perm{Code: "sal:shipment:deliver", Name: "发运签收操作"}

	// 销售退货
	PermReturnList    = authz.Perm{Code: "sal:return:list", Name: "销售退货查询"}
	PermReturnAdd     = authz.Perm{Code: "sal:return:add", Name: "销售退货新增"}
	PermReturnEdit    = authz.Perm{Code: "sal:return:edit", Name: "销售退货编辑"}
	PermReturnRemove  = authz.Perm{Code: "sal:return:remove", Name: "销售退货删除"}
	PermReturnAudit   = authz.Perm{Code: "sal:return:audit", Name: "销售退货审核"}
	PermReturnUnaudit = authz.Perm{Code: "sal:return:unaudit", Name: "销售退货反审核"}
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{
		PermPriceListList, PermPriceListAdd, PermPriceListEdit, PermPriceListRemove, PermPriceListAudit, PermPriceListSubmit, PermPriceListClose, PermPriceListImport, PermPriceListExport,
		PermQuotationList, PermQuotationAdd, PermQuotationEdit, PermQuotationRemove, PermQuotationAudit, PermQuotationSubmit, PermQuotationUnaudit, PermQuotationClose, PermQuotationPush,
		PermOrderList, PermOrderAdd, PermOrderEdit, PermOrderRemove, PermOrderAudit, PermOrderSubmit, PermOrderUnaudit, PermOrderClose, PermOrderPush, PermOrderImport, PermOrderExport,
		PermOrderChangeList, PermOrderChangeAdd, PermOrderChangeRemove, PermOrderChangeAudit, PermOrderChangeSubmit,
		PermOutboundList, PermOutboundAdd, PermOutboundEdit, PermOutboundRemove, PermOutboundAudit, PermOutboundUnaudit, PermOutboundPush,
		PermShipmentList, PermShipmentAdd, PermShipmentEdit, PermShipmentRemove, PermShipmentDeliver,
		PermReturnList, PermReturnAdd, PermReturnEdit, PermReturnRemove, PermReturnAudit, PermReturnUnaudit,
	}
}
