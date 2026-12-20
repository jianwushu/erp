package workflow

import "base-admin/pkg/appkit/authz"

var (
	PermTodoList       = authz.Perm{Code: "workflow:todo:list", Name: "我的待办查询"}
	PermDoneList       = authz.Perm{Code: "workflow:done:list", Name: "我的已办查询"}
	PermTaskHandle     = authz.Perm{Code: "workflow:task:handle", Name: "审批任务处理"}
	PermInstanceMine   = authz.Perm{Code: "workflow:instance:mine", Name: "我发起的查询"}
	PermInstanceStart  = authz.Perm{Code: "workflow:instance:start", Name: "发起审批"}
	PermInstanceCancel = authz.Perm{Code: "workflow:instance:withdraw", Name: "撤回审批"}
	PermInstanceList   = authz.Perm{Code: "workflow:instance:list", Name: "全部流程实例查询"}
	PermDefList        = authz.Perm{Code: "workflow:definition:list", Name: "流程定义查询"}
	PermDefAdd         = authz.Perm{Code: "workflow:definition:add", Name: "流程定义新增"}
	PermDefEdit        = authz.Perm{Code: "workflow:definition:edit", Name: "流程定义修改"}
	PermDefRemove      = authz.Perm{Code: "workflow:definition:remove", Name: "流程定义删除"}
	PermDefExport      = authz.Perm{Code: "workflow:definition:export", Name: "流程定义导出"}
	PermDefImport      = authz.Perm{Code: "workflow:definition:import", Name: "流程定义导入"}
	PermCCList         = authz.Perm{Code: "workflow:cc:list", Name: "抄送我的查询"}
	PermDelegateManage = authz.Perm{Code: "workflow:delegate:manage", Name: "审批代理管理"}
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{
		PermTodoList,
		PermDoneList,
		PermTaskHandle,
		PermInstanceMine,
		PermInstanceStart,
		PermInstanceCancel,
		PermInstanceList,
		PermDefList,
		PermDefAdd,
		PermDefEdit,
		PermDefRemove,
		PermDefExport,
		PermDefImport,
		PermCCList,
		PermDelegateManage,
	}
}
