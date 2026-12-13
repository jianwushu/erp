package impexp

import "base-admin/pkg/appkit/authz"

var (
	PermJobList = authz.Perm{Code: "impexp:job:list", Name: "导入导出任务查询"}
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{PermJobList}
}
