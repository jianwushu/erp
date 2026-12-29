package inv

import "base-admin/pkg/appkit/authz"

var (
	// 核心查询
	PermStockList   = authz.Perm{Code: "inv:stock:list", Name: "实时库存查询"}
	PermLedgerList  = authz.Perm{Code: "inv:ledger:list", Name: "库存流水查询"}
	PermReserveList    = authz.Perm{Code: "inv:reserve:list", Name: "库存预留查询"}
	PermBatchList      = authz.Perm{Code: "inv:batch:list", Name: "批次档案查询"}
	PermSerialList     = authz.Perm{Code: "inv:serial:list", Name: "序列号查询"}

	// 期初库存单
	PermInitList    = authz.Perm{Code: "inv:init:list", Name: "期初库存查询"}
	PermInitAdd     = authz.Perm{Code: "inv:init:add", Name: "期初库存新增"}
	PermInitEdit    = authz.Perm{Code: "inv:init:edit", Name: "期初库存修改"}
	PermInitRemove  = authz.Perm{Code: "inv:init:remove", Name: "期初库存删除"}
	PermInitAudit   = authz.Perm{Code: "inv:init:audit", Name: "期初库存审核"}
	PermInitUnaudit = authz.Perm{Code: "inv:init:unaudit", Name: "期初库存反审核"}
	PermInitImport  = authz.Perm{Code: "inv:init:import", Name: "期初库存导入"}
	PermInitExport  = authz.Perm{Code: "inv:init:export", Name: "期初库存导出"}

	// 其他入库单
	PermOtherInList    = authz.Perm{Code: "inv:other_in:list", Name: "其他入库查询"}
	PermOtherInAdd     = authz.Perm{Code: "inv:other_in:add", Name: "其他入库新增"}
	PermOtherInEdit    = authz.Perm{Code: "inv:other_in:edit", Name: "其他入库修改"}
	PermOtherInRemove  = authz.Perm{Code: "inv:other_in:remove", Name: "其他入库删除"}
	PermOtherInAudit   = authz.Perm{Code: "inv:other_in:audit", Name: "其他入库审核"}
	PermOtherInUnaudit = authz.Perm{Code: "inv:other_in:unaudit", Name: "其他入库反审核"}

	// 其他出库单
	PermOtherOutList    = authz.Perm{Code: "inv:other_out:list", Name: "其他出库查询"}
	PermOtherOutAdd     = authz.Perm{Code: "inv:other_out:add", Name: "其他出库新增"}
	PermOtherOutEdit    = authz.Perm{Code: "inv:other_out:edit", Name: "其他出库修改"}
	PermOtherOutRemove  = authz.Perm{Code: "inv:other_out:remove", Name: "其他出库删除"}
	PermOtherOutAudit   = authz.Perm{Code: "inv:other_out:audit", Name: "其他出库审核"}
	PermOtherOutUnaudit = authz.Perm{Code: "inv:other_out:unaudit", Name: "其他出库反审核"}

	// 库存调拨单
	PermTransferList    = authz.Perm{Code: "inv:transfer:list", Name: "库存调拨查询"}
	PermTransferAdd     = authz.Perm{Code: "inv:transfer:add", Name: "库存调拨新增"}
	PermTransferEdit    = authz.Perm{Code: "inv:transfer:edit", Name: "库存调拨修改"}
	PermTransferRemove  = authz.Perm{Code: "inv:transfer:remove", Name: "库存调拨删除"}
	PermTransferAudit   = authz.Perm{Code: "inv:transfer:audit", Name: "库存调拨审核"}
	PermTransferReceive = authz.Perm{Code: "inv:transfer:receive", Name: "库存调拨调入确认"}
	PermTransferUnaudit = authz.Perm{Code: "inv:transfer:unaudit", Name: "库存调拨反审核"}

	// 盘点管理
	PermCountList   = authz.Perm{Code: "inv:count:list", Name: "盘点管理查询"}
	PermCountAdd    = authz.Perm{Code: "inv:count:add", Name: "盘点方案新增"}
	PermCountEdit   = authz.Perm{Code: "inv:count:edit", Name: "实盘录入与复盘"}
	PermCountFreeze = authz.Perm{Code: "inv:count:freeze", Name: "启动盘点与冻结"}
	PermCountAudit  = authz.Perm{Code: "inv:count:audit", Name: "盘盈盘亏审核"}

	// 收发存汇总
	PermSummaryList = authz.Perm{Code: "inv:summary:list", Name: "收发存汇总查询"}

	// 预警中心
	PermAlertList   = authz.Perm{Code: "inv:alert:list", Name: "库存预警查询"}
	PermAlertManage = authz.Perm{Code: "inv:alert:manage", Name: "预警规则管理与解除"}
	PermAlertScan   = authz.Perm{Code: "inv:alert:scan", Name: "立即巡检库存预警"}

	// 领用申请单
	PermRequisitionList    = authz.Perm{Code: "inv:requisition:list", Name: "领用申请查询"}
	PermRequisitionAdd     = authz.Perm{Code: "inv:requisition:add", Name: "领用申请新增"}
	PermRequisitionEdit    = authz.Perm{Code: "inv:requisition:edit", Name: "领用申请修改"}
	PermRequisitionRemove  = authz.Perm{Code: "inv:requisition:remove", Name: "领用申请删除"}
	PermRequisitionSubmit  = authz.Perm{Code: "inv:requisition:submit", Name: "领用申请提交审批"}
	PermRequisitionUnaudit = authz.Perm{Code: "inv:requisition:unaudit", Name: "领用申请反审核"}
	PermRequisitionClose   = authz.Perm{Code: "inv:requisition:close", Name: "领用申请关闭"}
	PermRequisitionReopen  = authz.Perm{Code: "inv:requisition:reopen", Name: "领用申请重开"}
	PermRequisitionPush    = authz.Perm{Code: "inv:requisition:push", Name: "领用申请下推发料"}
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{
		PermStockList,
		PermLedgerList,
		PermReserveList,
		PermBatchList,
		PermSerialList,

		PermInitList,
		PermInitAdd,
		PermInitEdit,
		PermInitRemove,
		PermInitAudit,
		PermInitUnaudit,
		PermInitImport,
		PermInitExport,

		PermOtherInList,
		PermOtherInAdd,
		PermOtherInEdit,
		PermOtherInRemove,
		PermOtherInAudit,
		PermOtherInUnaudit,

		PermOtherOutList,
		PermOtherOutAdd,
		PermOtherOutEdit,
		PermOtherOutRemove,
		PermOtherOutAudit,
		PermOtherOutUnaudit,

		PermTransferList,
		PermTransferAdd,
		PermTransferEdit,
		PermTransferRemove,
		PermTransferAudit,
		PermTransferReceive,
		PermTransferUnaudit,

		PermCountList,
		PermCountAdd,
		PermCountEdit,
		PermCountFreeze,
		PermCountAudit,

		PermSummaryList,

		PermAlertList,
		PermAlertManage,
		PermAlertScan,

		PermRequisitionList,
		PermRequisitionAdd,
		PermRequisitionEdit,
		PermRequisitionRemove,
		PermRequisitionSubmit,
		PermRequisitionUnaudit,
		PermRequisitionClose,
		PermRequisitionReopen,
		PermRequisitionPush,
	}
}
