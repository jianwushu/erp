package tenant

import "base-admin/pkg/appkit/authz"

var (
	PermList   = authz.Perm{Code: "tenant:list", Name: "租户查询"}
	PermAdd    = authz.Perm{Code: "tenant:add", Name: "租户新增"}
	PermEdit   = authz.Perm{Code: "tenant:edit", Name: "租户修改"}
	PermRemove = authz.Perm{Code: "tenant:remove", Name: "租户删除"}

	PermPackageList   = authz.Perm{Code: "tenant:package:list", Name: "套餐查询"}
	PermPackageAdd    = authz.Perm{Code: "tenant:package:add", Name: "套餐新增"}
	PermPackageEdit   = authz.Perm{Code: "tenant:package:edit", Name: "套餐修改"}
	PermPackageRemove = authz.Perm{Code: "tenant:package:remove", Name: "套餐删除"}
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{
		PermList, PermAdd, PermEdit, PermRemove,
		PermPackageList, PermPackageAdd, PermPackageEdit, PermPackageRemove,
	}
}
