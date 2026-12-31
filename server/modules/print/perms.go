package printmod

import "base-admin/pkg/appkit/authz"

var (
	PermTemplateList   = authz.Perm{Code: "print:template:list", Name: "查看打印模板"}
	PermTemplateAdd    = authz.Perm{Code: "print:template:add", Name: "新增打印模板"}
	PermTemplateEdit   = authz.Perm{Code: "print:template:edit", Name: "编辑与设计打印模板"}
	PermTemplateRemove = authz.Perm{Code: "print:template:remove", Name: "删除打印模板"}
	PermTemplateIO     = authz.Perm{Code: "print:template:io", Name: "导入导出打印模板"}
	PermLogList        = authz.Perm{Code: "print:log:list", Name: "查看打印日志"}
)

func modulePerms() []authz.Perm {
	return []authz.Perm{
		PermTemplateList,
		PermTemplateAdd,
		PermTemplateEdit,
		PermTemplateRemove,
		PermTemplateIO,
		PermLogList,
	}
}
