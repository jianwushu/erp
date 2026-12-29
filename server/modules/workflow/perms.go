package workflow

import "base-admin/pkg/appkit/authz"

// 权限码声明（唯一来源，与 sql/seed.sql 中 sys_menu.perms 严格一致）。
var (
	PermInstanceStart     = authz.Perm{Code: "workflow:instance:start", Name: "发起申请"}
	PermCenterView        = authz.Perm{Code: "workflow:center:view", Name: "我的审批"}
	PermTaskHandle        = authz.Perm{Code: "workflow:task:handle", Name: "审批处理"}
	PermInstanceWithdraw  = authz.Perm{Code: "workflow:instance:withdraw", Name: "撤回申请"}
	PermInstanceRemind    = authz.Perm{Code: "workflow:instance:remind", Name: "催办申请"}
	PermDelegateManage    = authz.Perm{Code: "workflow:delegate:manage", Name: "审批代理"}
	PermDefList           = authz.Perm{Code: "workflow:definition:list", Name: "流程列表"}
	PermDefAdd            = authz.Perm{Code: "workflow:definition:add", Name: "新增流程"}
	PermDefEdit           = authz.Perm{Code: "workflow:definition:edit", Name: "编辑流程"}
	PermDefPublish        = authz.Perm{Code: "workflow:definition:publish", Name: "发布流程"}
	PermDefRemove         = authz.Perm{Code: "workflow:definition:remove", Name: "删除流程"}
	PermDefIO             = authz.Perm{Code: "workflow:definition:io", Name: "导入导出"}
	PermInstanceList      = authz.Perm{Code: "workflow:instance:list", Name: "流程监控"}
	PermInstanceExport    = authz.Perm{Code: "workflow:instance:export", Name: "实例导出"}
	PermInstanceTerminate = authz.Perm{Code: "workflow:instance:terminate", Name: "强制终止"}
	PermInstanceRemove    = authz.Perm{Code: "workflow:instance:remove", Name: "实例清理"}
)

func modulePerms() []authz.Perm {
	return []authz.Perm{
		PermInstanceStart,
		PermCenterView,
		PermTaskHandle,
		PermInstanceWithdraw,
		PermInstanceRemind,
		PermDelegateManage,
		PermDefList,
		PermDefAdd,
		PermDefEdit,
		PermDefPublish,
		PermDefRemove,
		PermDefIO,
		PermInstanceList,
		PermInstanceExport,
		PermInstanceTerminate,
		PermInstanceRemove,
	}
}
