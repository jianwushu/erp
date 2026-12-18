package notice

import "base-admin/pkg/appkit/authz"

var (
	PermList   = authz.Perm{Code: "notice:list", Name: "公告查询"}
	PermAdd    = authz.Perm{Code: "notice:add", Name: "公告新增"}
	PermEdit   = authz.Perm{Code: "notice:edit", Name: "公告修改"}
	PermRemove = authz.Perm{Code: "notice:remove", Name: "公告删除"}
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{PermList, PermAdd, PermEdit, PermRemove}
}
