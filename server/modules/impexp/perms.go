package impexp

import "base-admin/pkg/appkit/authz"

// Perms 返回模块声明的权限码。
// 系统管理下的独立「导入导出」页面已下线，导入导出改为业务页面内的工具入口，当前模块不再声明页面权限码。
func (m *Module) Perms() []authz.Perm {
	return nil
}
