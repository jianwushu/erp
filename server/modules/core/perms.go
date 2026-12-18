package core

import (
	"base-admin/modules/core/internal/notice"
	"base-admin/pkg/appkit/authz"
)

// 权限码唯一声明处，路由与启动自检均引用此处变量。
var (
	PermUserList     = authz.Perm{Code: "system:user:list", Name: "用户查询"}
	PermUserAdd      = authz.Perm{Code: "system:user:add", Name: "用户新增"}
	PermUserEdit     = authz.Perm{Code: "system:user:edit", Name: "用户修改"}
	PermUserRemove   = authz.Perm{Code: "system:user:remove", Name: "用户删除"}
	PermUserResetPwd = authz.Perm{Code: "system:user:resetPwd", Name: "重置密码"}

	PermRoleList   = authz.Perm{Code: "system:role:list", Name: "角色查询"}
	PermRoleAdd    = authz.Perm{Code: "system:role:add", Name: "角色新增"}
	PermRoleEdit   = authz.Perm{Code: "system:role:edit", Name: "角色修改"}
	PermRoleRemove = authz.Perm{Code: "system:role:remove", Name: "角色删除"}

	PermMenuList   = authz.Perm{Code: "system:menu:list", Name: "菜单查询"}
	PermMenuAdd    = authz.Perm{Code: "system:menu:add", Name: "菜单新增"}
	PermMenuEdit   = authz.Perm{Code: "system:menu:edit", Name: "菜单修改"}
	PermMenuRemove = authz.Perm{Code: "system:menu:remove", Name: "菜单删除"}

	PermDeptList   = authz.Perm{Code: "system:dept:list", Name: "部门查询"}
	PermDeptAdd    = authz.Perm{Code: "system:dept:add", Name: "部门新增"}
	PermDeptEdit   = authz.Perm{Code: "system:dept:edit", Name: "部门修改"}
	PermDeptRemove = authz.Perm{Code: "system:dept:remove", Name: "部门删除"}

	PermDictList   = authz.Perm{Code: "system:dict:list", Name: "字典查询"}
	PermDictAdd    = authz.Perm{Code: "system:dict:add", Name: "字典新增"}
	PermDictEdit   = authz.Perm{Code: "system:dict:edit", Name: "字典修改"}
	PermDictRemove = authz.Perm{Code: "system:dict:remove", Name: "字典删除"}

	PermConfigList   = authz.Perm{Code: "system:config:list", Name: "参数查询"}
	PermConfigAdd    = authz.Perm{Code: "system:config:add", Name: "参数新增"}
	PermConfigEdit   = authz.Perm{Code: "system:config:edit", Name: "参数修改"}
	PermConfigRemove = authz.Perm{Code: "system:config:remove", Name: "参数删除"}

	PermOnlineList  = authz.Perm{Code: "system:online:list", Name: "在线用户查询"}
	PermOnlineForce = authz.Perm{Code: "system:online:forceLogout", Name: "强退用户"}

	PermLogList = authz.Perm{Code: "system:log:list", Name: "日志查询"}
)

func (m *Module) Perms() []authz.Perm {
	out := []authz.Perm{
		PermUserList, PermUserAdd, PermUserEdit, PermUserRemove, PermUserResetPwd,
		PermRoleList, PermRoleAdd, PermRoleEdit, PermRoleRemove,
		PermMenuList, PermMenuAdd, PermMenuEdit, PermMenuRemove,
		PermDeptList, PermDeptAdd, PermDeptEdit, PermDeptRemove,
		PermDictList, PermDictAdd, PermDictEdit, PermDictRemove,
		PermConfigList, PermConfigAdd, PermConfigEdit, PermConfigRemove,
		PermOnlineList, PermOnlineForce,
		PermLogList,
	}
	// 通知公告（原 notice 模块）并入 core 后的权限码，唯一来源仍在内核 internal/notice/perms.go。
	out = append(out, notice.New().Perms()...)
	return out
}
