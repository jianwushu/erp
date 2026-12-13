package sal

import "base-admin/pkg/appkit/authz"

var (
	// 商机管理
	PermOpportunityList   = authz.Perm{Code: "sal:opportunity:list", Name: "商机查询"}
	PermOpportunityAdd    = authz.Perm{Code: "sal:opportunity:add", Name: "商机新增"}
	PermOpportunityEdit   = authz.Perm{Code: "sal:opportunity:edit", Name: "商机编辑"}
	PermOpportunityRemove = authz.Perm{Code: "sal:opportunity:remove", Name: "商机删除"}
	PermOpportunityStage  = authz.Perm{Code: "sal:opportunity:stage", Name: "商机阶段推进"}
	PermOpportunityPush   = authz.Perm{Code: "sal:opportunity:push", Name: "商机转化下推"}

	// 销售计划
	PermForecastList    = authz.Perm{Code: "sal:forecast:list", Name: "销售计划查询"}
	PermForecastAdd     = authz.Perm{Code: "sal:forecast:add", Name: "销售计划新增"}
	PermForecastEdit    = authz.Perm{Code: "sal:forecast:edit", Name: "销售计划编辑"}
	PermForecastRemove  = authz.Perm{Code: "sal:forecast:remove", Name: "销售计划删除"}
	PermForecastAudit   = authz.Perm{Code: "sal:forecast:audit", Name: "销售计划审核"}
	PermForecastUnaudit = authz.Perm{Code: "sal:forecast:unaudit", Name: "销售计划反审核"}
	PermForecastClose   = authz.Perm{Code: "sal:forecast:close", Name: "销售计划关闭"}

	// 销售价目表
	PermPriceListList    = authz.Perm{Code: "sal:price_list:list", Name: "销售价目表查询"}
	PermPriceListAdd     = authz.Perm{Code: "sal:price_list:add", Name: "销售价目表新增"}
	PermPriceListEdit    = authz.Perm{Code: "sal:price_list:edit", Name: "销售价目表编辑"}
	PermPriceListRemove  = authz.Perm{Code: "sal:price_list:remove", Name: "销售价目表删除"}
	PermPriceListAudit   = authz.Perm{Code: "sal:price_list:audit", Name: "销售价目表审核"}
	PermPriceListUnaudit = authz.Perm{Code: "sal:price_list:unaudit", Name: "销售价目表反审核"}
	PermPriceListImport  = authz.Perm{Code: "sal:price_list:import", Name: "销售价目表导入"}
	PermPriceListExport  = authz.Perm{Code: "sal:price_list:export", Name: "销售价目表导出"}

	// 销售报价
	PermQuotationList    = authz.Perm{Code: "sal:quotation:list", Name: "销售报价查询"}
	PermQuotationAdd     = authz.Perm{Code: "sal:quotation:add", Name: "销售报价新增"}
	PermQuotationEdit    = authz.Perm{Code: "sal:quotation:edit", Name: "销售报价编辑"}
	PermQuotationRemove  = authz.Perm{Code: "sal:quotation:remove", Name: "销售报价删除"}
	PermQuotationAudit   = authz.Perm{Code: "sal:quotation:audit", Name: "销售报价审核"}
	PermQuotationUnaudit = authz.Perm{Code: "sal:quotation:unaudit", Name: "销售报价反审核"}
	PermQuotationClose   = authz.Perm{Code: "sal:quotation:close", Name: "销售报价关闭"}
	PermQuotationPush    = authz.Perm{Code: "sal:quotation:push", Name: "报价下推订单"}

	// 销售订单
	PermOrderList    = authz.Perm{Code: "sal:order:list", Name: "销售订单查询"}
	PermOrderAdd     = authz.Perm{Code: "sal:order:add", Name: "销售订单新增"}
	PermOrderEdit    = authz.Perm{Code: "sal:order:edit", Name: "销售订单编辑"}
	PermOrderRemove  = authz.Perm{Code: "sal:order:remove", Name: "销售订单删除"}
	PermOrderAudit   = authz.Perm{Code: "sal:order:audit", Name: "销售订单审核"}
	PermOrderUnaudit = authz.Perm{Code: "sal:order:unaudit", Name: "销售订单反审核"}
	PermOrderClose   = authz.Perm{Code: "sal:order:close", Name: "销售订单关闭"}
	PermOrderPush    = authz.Perm{Code: "sal:order:push", Name: "订单下推出库"}
	PermOrderImport  = authz.Perm{Code: "sal:order:import", Name: "销售订单导入"}
	PermOrderExport  = authz.Perm{Code: "sal:order:export", Name: "销售订单导出"}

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

	// 客户 360 / 评价 / 异常事件（WP-18）
	PermCustomer360View        = authz.Perm{Code: "sal:customer360:view", Name: "客户360查看"}
	PermCustomerScoreRecalc    = authz.Perm{Code: "sal:customer360:recalc", Name: "客户信誉重算"}
	PermCustomerEvalList       = authz.Perm{Code: "sal:customer_eval:list", Name: "客户评价查询"}
	PermCustomerEvalAdd        = authz.Perm{Code: "sal:customer_eval:add", Name: "客户评价新增"}
	PermCustomerEvalEdit       = authz.Perm{Code: "sal:customer_eval:edit", Name: "客户评价编辑"}
	PermCustomerEvalRemove     = authz.Perm{Code: "sal:customer_eval:remove", Name: "客户评价删除"}
	PermCustomerEvalAudit      = authz.Perm{Code: "sal:customer_eval:audit", Name: "客户评价审核"}
	PermCustomerIncidentList   = authz.Perm{Code: "sal:customer_incident:list", Name: "客户异常查询"}
	PermCustomerIncidentAdd    = authz.Perm{Code: "sal:customer_incident:add", Name: "客户异常新增"}
	PermCustomerIncidentEdit   = authz.Perm{Code: "sal:customer_incident:edit", Name: "客户异常编辑"}
	PermCustomerIncidentRemove = authz.Perm{Code: "sal:customer_incident:remove", Name: "客户异常删除"}
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{
		PermOpportunityList, PermOpportunityAdd, PermOpportunityEdit, PermOpportunityRemove, PermOpportunityStage, PermOpportunityPush,
		PermForecastList, PermForecastAdd, PermForecastEdit, PermForecastRemove, PermForecastAudit, PermForecastUnaudit, PermForecastClose,
		PermPriceListList, PermPriceListAdd, PermPriceListEdit, PermPriceListRemove, PermPriceListAudit, PermPriceListUnaudit, PermPriceListImport, PermPriceListExport,
		PermQuotationList, PermQuotationAdd, PermQuotationEdit, PermQuotationRemove, PermQuotationAudit, PermQuotationUnaudit, PermQuotationClose, PermQuotationPush,
		PermOrderList, PermOrderAdd, PermOrderEdit, PermOrderRemove, PermOrderAudit, PermOrderUnaudit, PermOrderClose, PermOrderPush, PermOrderImport, PermOrderExport,
		PermOutboundList, PermOutboundAdd, PermOutboundEdit, PermOutboundRemove, PermOutboundAudit, PermOutboundUnaudit, PermOutboundPush,
		PermShipmentList, PermShipmentAdd, PermShipmentEdit, PermShipmentRemove, PermShipmentDeliver,
		PermReturnList, PermReturnAdd, PermReturnEdit, PermReturnRemove, PermReturnAudit, PermReturnUnaudit,
		PermCustomer360View, PermCustomerScoreRecalc,
		PermCustomerEvalList, PermCustomerEvalAdd, PermCustomerEvalEdit, PermCustomerEvalRemove, PermCustomerEvalAudit,
		PermCustomerIncidentList, PermCustomerIncidentAdd, PermCustomerIncidentEdit, PermCustomerIncidentRemove,
	}
}
