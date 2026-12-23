package pur

import "base-admin/pkg/appkit/authz"

var (
	// 采购价目表（审核后不支持反审核，通过价目变更表调价或手动截止+新建下期价目表替换）
	PermPriceListList   = authz.Perm{Code: "pur:price_list:list", Name: "采购价目表查询"}
	PermPriceListAdd    = authz.Perm{Code: "pur:price_list:add", Name: "采购价目表新增"}
	PermPriceListEdit   = authz.Perm{Code: "pur:price_list:edit", Name: "采购价目表编辑"}
	PermPriceListRemove = authz.Perm{Code: "pur:price_list:remove", Name: "采购价目表删除"}
	PermPriceListSubmit = authz.Perm{Code: "pur:price_list:submit", Name: "采购价目表提交审批"}
	PermPriceListClose  = authz.Perm{Code: "pur:price_list:close", Name: "采购价目表截止"}
	PermPriceListImport = authz.Perm{Code: "pur:price_list:import", Name: "采购价目表导入"}
	PermPriceListExport = authz.Perm{Code: "pur:price_list:export", Name: "采购价目表导出"}

	// 采购价目变更单（审核后不支持反审核，需要再次调整请新增变更单）
	PermPriceChangeList   = authz.Perm{Code: "pur:price_change:list", Name: "价目变更查询"}
	PermPriceChangeAdd    = authz.Perm{Code: "pur:price_change:add", Name: "价目变更新增"}
	PermPriceChangeEdit   = authz.Perm{Code: "pur:price_change:edit", Name: "价目变更编辑"}
	PermPriceChangeRemove = authz.Perm{Code: "pur:price_change:remove", Name: "价目变更删除"}
	PermPriceChangeSubmit = authz.Perm{Code: "pur:price_change:submit", Name: "价目变更提交审批"}

	// 采购申请
	PermRequisitionList    = authz.Perm{Code: "pur:requisition:list", Name: "采购申请查询"}
	PermRequisitionAdd     = authz.Perm{Code: "pur:requisition:add", Name: "采购申请新增"}
	PermRequisitionEdit    = authz.Perm{Code: "pur:requisition:edit", Name: "采购申请编辑"}
	PermRequisitionRemove  = authz.Perm{Code: "pur:requisition:remove", Name: "采购申请删除"}
	PermRequisitionUnaudit = authz.Perm{Code: "pur:requisition:unaudit", Name: "采购申请反审核"}
	PermRequisitionSubmit  = authz.Perm{Code: "pur:requisition:submit", Name: "采购申请提交审批"}
	PermRequisitionClose   = authz.Perm{Code: "pur:requisition:close", Name: "采购申请关闭"}
	PermRequisitionReopen  = authz.Perm{Code: "pur:requisition:reopen", Name: "采购申请重新打开"}
	PermRequisitionPush    = authz.Perm{Code: "pur:requisition:push", Name: "采购申请下推"}

	// 采购订单
	PermOrderList    = authz.Perm{Code: "pur:order:list", Name: "采购订单查询"}
	PermOrderAdd     = authz.Perm{Code: "pur:order:add", Name: "采购订单新增"}
	PermOrderEdit    = authz.Perm{Code: "pur:order:edit", Name: "采购订单编辑"}
	PermOrderRemove  = authz.Perm{Code: "pur:order:remove", Name: "采购订单删除"}
	PermOrderUnaudit = authz.Perm{Code: "pur:order:unaudit", Name: "采购订单反审核"}
	PermOrderSubmit  = authz.Perm{Code: "pur:order:submit", Name: "采购订单提交审批"}
	PermOrderClose   = authz.Perm{Code: "pur:order:close", Name: "采购订单关闭"}
	PermOrderReopen  = authz.Perm{Code: "pur:order:reopen", Name: "采购订单重新打开"}
	PermOrderPush    = authz.Perm{Code: "pur:order:push", Name: "采购订单下推入库"}
	PermOrderImport  = authz.Perm{Code: "pur:order:import", Name: "采购订单导入"}
	PermOrderExport  = authz.Perm{Code: "pur:order:export", Name: "采购订单导出"}

	// 采购订单变更单（审核后不支持反审核，仅支持新增反向变更单）
	PermOrderChangeList   = authz.Perm{Code: "pur:order_change:list", Name: "采购订单变更查询"}
	PermOrderChangeAdd    = authz.Perm{Code: "pur:order_change:add", Name: "采购订单变更新增"}
	PermOrderChangeRemove = authz.Perm{Code: "pur:order_change:remove", Name: "采购订单变更删除"}
	PermOrderChangeSubmit = authz.Perm{Code: "pur:order_change:submit", Name: "采购订单变更提交审批"}

	// 采购收料单
	PermReceiveList    = authz.Perm{Code: "pur:receive:list", Name: "采购收料查询"}
	PermReceiveAdd     = authz.Perm{Code: "pur:receive:add", Name: "采购收料新增"}
	PermReceiveEdit    = authz.Perm{Code: "pur:receive:edit", Name: "采购收料编辑"}
	PermReceiveRemove  = authz.Perm{Code: "pur:receive:remove", Name: "采购收料删除"}
	PermReceiveAudit   = authz.Perm{Code: "pur:receive:audit", Name: "采购收料审核"}
	PermReceiveUnaudit = authz.Perm{Code: "pur:receive:unaudit", Name: "采购收料反审核"}
	PermReceivePush    = authz.Perm{Code: "pur:receive:push", Name: "采购收料下推入库"}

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

	// 采购询价单（含比价定标）
	PermRFQList   = authz.Perm{Code: "pur:rfq:list", Name: "采购询价查询"}
	PermRFQAdd    = authz.Perm{Code: "pur:rfq:add", Name: "采购询价新增"}
	PermRFQEdit   = authz.Perm{Code: "pur:rfq:edit", Name: "采购询价编辑"}
	PermRFQRemove = authz.Perm{Code: "pur:rfq:remove", Name: "采购询价删除"}
	PermRFQSubmit = authz.Perm{Code: "pur:rfq:submit", Name: "采购询价提交审批"}
	PermRFQAward  = authz.Perm{Code: "pur:rfq:award", Name: "采购询价定标"}
	PermRFQClose  = authz.Perm{Code: "pur:rfq:close", Name: "采购询价关闭"}
	PermRFQReopen = authz.Perm{Code: "pur:rfq:reopen", Name: "采购询价重新打开"}

	// 供应商报价单
	PermQuoteList    = authz.Perm{Code: "pur:quote:list", Name: "供应商报价查询"}
	PermQuoteAdd     = authz.Perm{Code: "pur:quote:add", Name: "供应商报价新增"}
	PermQuoteEdit    = authz.Perm{Code: "pur:quote:edit", Name: "供应商报价编辑"}
	PermQuoteRemove  = authz.Perm{Code: "pur:quote:remove", Name: "供应商报价删除"}
	PermQuoteConfirm = authz.Perm{Code: "pur:quote:confirm", Name: "供应商报价确认"}

	// 采购发运单
	PermShipmentList     = authz.Perm{Code: "pur:shipment:list", Name: "采购发运查询"}
	PermShipmentAdd      = authz.Perm{Code: "pur:shipment:add", Name: "采购发运新增"}
	PermShipmentEdit     = authz.Perm{Code: "pur:shipment:edit", Name: "采购发运编辑"}
	PermShipmentRemove   = authz.Perm{Code: "pur:shipment:remove", Name: "采购发运删除"}
	PermShipmentDispatch = authz.Perm{Code: "pur:shipment:dispatch", Name: "采购发运确认发货"}
	PermShipmentDeliver  = authz.Perm{Code: "pur:shipment:deliver", Name: "采购发运确认签收"}

	// 采购价格与成本分析报表
	PermAnalyticsView   = authz.Perm{Code: "pur:analytics:view", Name: "采购价格与成本分析查看"}
	PermAnalyticsExport = authz.Perm{Code: "pur:analytics:export", Name: "采购价格与成本分析导出"}
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{
		PermPriceListList, PermPriceListAdd, PermPriceListEdit, PermPriceListRemove, PermPriceListSubmit, PermPriceListClose, PermPriceListImport, PermPriceListExport,
		PermPriceChangeList, PermPriceChangeAdd, PermPriceChangeEdit, PermPriceChangeRemove, PermPriceChangeSubmit,
		PermRequisitionList, PermRequisitionAdd, PermRequisitionEdit, PermRequisitionRemove, PermRequisitionUnaudit, PermRequisitionSubmit, PermRequisitionClose, PermRequisitionReopen, PermRequisitionPush,
		PermRFQList, PermRFQAdd, PermRFQEdit, PermRFQRemove, PermRFQSubmit, PermRFQAward, PermRFQClose, PermRFQReopen,
		PermQuoteList, PermQuoteAdd, PermQuoteEdit, PermQuoteRemove, PermQuoteConfirm,
		PermOrderList, PermOrderAdd, PermOrderEdit, PermOrderRemove, PermOrderUnaudit, PermOrderSubmit, PermOrderClose, PermOrderReopen, PermOrderPush, PermOrderImport, PermOrderExport,
		PermOrderChangeList, PermOrderChangeAdd, PermOrderChangeRemove, PermOrderChangeSubmit,
		PermReceiveList, PermReceiveAdd, PermReceiveEdit, PermReceiveRemove, PermReceiveAudit, PermReceiveUnaudit, PermReceivePush,
		PermReceiptList, PermReceiptAdd, PermReceiptEdit, PermReceiptRemove, PermReceiptAudit, PermReceiptUnaudit, PermReceiptPush,
		PermReturnList, PermReturnAdd, PermReturnEdit, PermReturnRemove, PermReturnAudit, PermReturnUnaudit,
		PermShipmentList, PermShipmentAdd, PermShipmentEdit, PermShipmentRemove, PermShipmentDispatch, PermShipmentDeliver,
		PermAnalyticsView, PermAnalyticsExport,
	}
}
