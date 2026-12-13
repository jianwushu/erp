package inv

import "base-admin/pkg/appkit/authz"

var (
	// 核心查询
	PermStockList      = authz.Perm{Code: "inv:stock:list", Name: "实时库存查询"}
	PermProjectionList = authz.Perm{Code: "inv:projection:list", Name: "库存供需推演"}
	PermLedgerList     = authz.Perm{Code: "inv:ledger:list", Name: "库存流水查询"}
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

	// 库存预警
	PermAlertList    = authz.Perm{Code: "inv:alert:list", Name: "库存预警查询"}
	PermAlertEdit    = authz.Perm{Code: "inv:alert:edit", Name: "预警规则配置"}
	PermAlertScan    = authz.Perm{Code: "inv:alert:scan", Name: "触发预警巡检"}
	PermAlertResolve = authz.Perm{Code: "inv:alert:resolve", Name: "解除库存预警"}

	// 收发存与月结
	PermSummaryList = authz.Perm{Code: "inv:summary:list", Name: "收发存汇总查询"}
	PermPeriodClose = authz.Perm{Code: "inv:period:close", Name: "库存月结关账"}
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{
		PermStockList,
		PermProjectionList,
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

		PermAlertList,
		PermAlertEdit,
		PermAlertScan,
		PermAlertResolve,

		PermSummaryList,
		PermPeriodClose,
	}
}
