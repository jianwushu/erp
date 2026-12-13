package plan

import "base-admin/pkg/appkit/authz"

// 权限码集中声明，路由仅通过 r.Perm(变量) 引用，且必须与 sql/seed.sql 完全一致。
var (
	// 需求池
	PermDemandList   = authz.Perm{Code: "plan:demand:list", Name: "需求池查询"}
	PermDemandAdd    = authz.Perm{Code: "plan:demand:add", Name: "需求池新增"}
	PermDemandEdit   = authz.Perm{Code: "plan:demand:edit", Name: "需求池编辑"}
	PermDemandRemove = authz.Perm{Code: "plan:demand:remove", Name: "需求池删除"}
	PermDemandSync   = authz.Perm{Code: "plan:demand:sync", Name: "同步销售需求"}

	// MRP 运算
	PermMrpList = authz.Perm{Code: "plan:mrp:list", Name: "MRP运算记录查询"}
	PermMrpRun  = authz.Perm{Code: "plan:mrp:run", Name: "执行MRP运算"}

	// 计划订单与采购成本视图
	PermOrderList    = authz.Perm{Code: "plan:order:list", Name: "计划订单查询"}
	PermOrderEdit    = authz.Perm{Code: "plan:order:edit", Name: "计划订单确认与调整"}
	PermOrderRelease = authz.Perm{Code: "plan:order:release", Name: "计划订单投放"}
	PermOrderCost    = authz.Perm{Code: "plan:order:cost", Name: "计划采购成本分析"}

	// 齐套分析与一键下达生产
	PermKittingCheck = authz.Perm{Code: "plan:kitting:check", Name: "齐套分析"}
	PermQuickPlan    = authz.Perm{Code: "plan:quick:run", Name: "销售一键下达生产"}
)

// AllPerms 返回本模块声明的全部权限码（用于 seed 一致性单测校验）。
func AllPerms() []authz.Perm {
	return []authz.Perm{
		PermDemandList,
		PermDemandAdd,
		PermDemandEdit,
		PermDemandRemove,
		PermDemandSync,
		PermMrpList,
		PermMrpRun,
		PermOrderList,
		PermOrderEdit,
		PermOrderRelease,
		PermOrderCost,
		PermKittingCheck,
		PermQuickPlan,
	}
}

// Perms 返回本模块声明的全部权限码，供 boot 启动校验与路由鉴权检查。
func (m *Module) Perms() []authz.Perm {
	return AllPerms()
}
