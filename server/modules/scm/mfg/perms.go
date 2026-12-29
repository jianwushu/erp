package mfg

import "base-admin/pkg/appkit/authz"

// 权限码集中声明，路由仅通过 r.Perm(变量) 引用，且必须与 sql/seed.sql 完全一致。
var (
	// 生产订单（MO）
	PermOrderList       = authz.Perm{Code: "mfg:order:list", Name: "生产订单查询"}
	PermOrderAdd        = authz.Perm{Code: "mfg:order:add", Name: "生产订单新增"}
	PermOrderEdit       = authz.Perm{Code: "mfg:order:edit", Name: "生产订单编辑"}
	PermOrderRemove     = authz.Perm{Code: "mfg:order:remove", Name: "生产订单删除"}
	PermOrderAudit      = authz.Perm{Code: "mfg:order:audit", Name: "生产订单审核"}
	PermOrderSubmit     = authz.Perm{Code: "mfg:order:submit", Name: "生产订单提交审批"}
	PermOrderUnaudit    = authz.Perm{Code: "mfg:order:unaudit", Name: "生产订单反审核"}
	PermOrderRelease    = authz.Perm{Code: "mfg:order:release", Name: "生产订单下达与预扣"}
	PermOrderReserve    = authz.Perm{Code: "mfg:order:reserve", Name: "生产订单缺料再预扣"}
	PermOrderSubstitute = authz.Perm{Code: "mfg:order:substitute", Name: "生产订单替代料替换"}
	PermOrderClose      = authz.Perm{Code: "mfg:order:close", Name: "生产订单关闭结案"}
	PermOrderImport     = authz.Perm{Code: "mfg:order:import", Name: "生产订单导入"}
	PermOrderExport     = authz.Perm{Code: "mfg:order:export", Name: "生产订单导出"}

	// 生产订单变更单（审核后不支持反审核，仅支持新增反向变更单）
	PermOrderChangeList   = authz.Perm{Code: "mfg:order_change:list", Name: "生产订单变更查询"}
	PermOrderChangeAdd    = authz.Perm{Code: "mfg:order_change:add", Name: "生产订单变更新增"}
	PermOrderChangeRemove = authz.Perm{Code: "mfg:order_change:remove", Name: "生产订单变更删除"}
	PermOrderChangeAudit  = authz.Perm{Code: "mfg:order_change:audit", Name: "生产订单变更审核"}

	// 缺料处理（缺料明细在生产订单详情中查看）
	PermShortageTrigger = authz.Perm{Code: "mfg:shortage:trigger", Name: "缺料触发补采"}
	PermShortageSubMO   = authz.Perm{Code: "mfg:shortage:sub-mo", Name: "缺料自制补产"}

	// 生产领料（MPK）
	PermPickList    = authz.Perm{Code: "mfg:pick:list", Name: "生产领料查询"}
	PermPickAdd     = authz.Perm{Code: "mfg:pick:add", Name: "生产领料新增"}
	PermPickEdit    = authz.Perm{Code: "mfg:pick:edit", Name: "生产领料编辑"}
	PermPickRemove  = authz.Perm{Code: "mfg:pick:remove", Name: "生产领料删除"}
	PermPickAudit   = authz.Perm{Code: "mfg:pick:audit", Name: "生产领料审核过账"}
	PermPickUnaudit = authz.Perm{Code: "mfg:pick:unaudit", Name: "生产领料反审核冲销"}

	// 生产退料（MRT）
	PermReturnList    = authz.Perm{Code: "mfg:return:list", Name: "生产退料查询"}
	PermReturnAdd     = authz.Perm{Code: "mfg:return:add", Name: "生产退料新增"}
	PermReturnEdit    = authz.Perm{Code: "mfg:return:edit", Name: "生产退料编辑"}
	PermReturnRemove  = authz.Perm{Code: "mfg:return:remove", Name: "生产退料删除"}
	PermReturnAudit   = authz.Perm{Code: "mfg:return:audit", Name: "生产退料审核过账"}
	PermReturnUnaudit = authz.Perm{Code: "mfg:return:unaudit", Name: "生产退料反审核冲销"}

	// 生产入库（MRC）
	PermReceiptList    = authz.Perm{Code: "mfg:receipt:list", Name: "生产入库查询"}
	PermReceiptAdd     = authz.Perm{Code: "mfg:receipt:add", Name: "生产入库新增"}
	PermReceiptEdit    = authz.Perm{Code: "mfg:receipt:edit", Name: "生产入库编辑"}
	PermReceiptRemove  = authz.Perm{Code: "mfg:receipt:remove", Name: "生产入库删除"}
	PermReceiptAudit   = authz.Perm{Code: "mfg:receipt:audit", Name: "生产入库审核过账"}
	PermReceiptUnaudit = authz.Perm{Code: "mfg:receipt:unaudit", Name: "生产入库反审核冲销"}

	// 下推工单（MES 接口推送）
	PermMesPushList    = authz.Perm{Code: "mfg:mes_push:list", Name: "下推工单查询"}
	PermMesPushConfig  = authz.Perm{Code: "mfg:mes_push:config", Name: "MES接口配置"}
	PermMesPushExecute = authz.Perm{Code: "mfg:mes_push:execute", Name: "推送工单至MES"}
)

// AllPerms 返回本模块声明的全部权限码（用于 seed 一致性单测校验）。
func AllPerms() []authz.Perm {
	return []authz.Perm{
		PermOrderList,
		PermOrderAdd,
		PermOrderEdit,
		PermOrderRemove,
		PermOrderAudit,
		PermOrderSubmit,
		PermOrderUnaudit,
		PermOrderRelease,
		PermOrderReserve,
		PermOrderSubstitute,
		PermOrderClose,
		PermOrderImport,
		PermOrderExport,
		PermOrderChangeList,
		PermOrderChangeAdd,
		PermOrderChangeRemove,
		PermOrderChangeAudit,
		PermShortageTrigger,
		PermShortageSubMO,
		PermPickList,
		PermPickAdd,
		PermPickEdit,
		PermPickRemove,
		PermPickAudit,
		PermPickUnaudit,
		PermReturnList,
		PermReturnAdd,
		PermReturnEdit,
		PermReturnRemove,
		PermReturnAudit,
		PermReturnUnaudit,
		PermReceiptList,
		PermReceiptAdd,
		PermReceiptEdit,
		PermReceiptRemove,
		PermReceiptAudit,
		PermReceiptUnaudit,
		PermMesPushList,
		PermMesPushConfig,
		PermMesPushExecute,
	}
}

// Perms 返回本模块声明的全部权限码，供 boot 启动校验与路由鉴权检查。
func (m *Module) Perms() []authz.Perm {
	return AllPerms()
}
