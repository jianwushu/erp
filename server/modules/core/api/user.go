package api

import (
	"context"

	"github.com/google/uuid"
)

// RoleCodeSuperAdmin 内置超级管理员角色编码（平台租户、普通租户、演示租户统一）。
const RoleCodeSuperAdmin = "super_admin"

// Service core 模块对外暴露的只读能力契约，供其他模块（如 platform/message）调用，
// 避免跨模块直接访问 sys_user / sys_role / sys_menu 等核心表。
type Service interface {
	// ListUserIDsByPerms 查询当前租户下：
	// 1. 启用且未删除、拥有 permCodes 中任意权限码（角色与菜单均启用且未删除）的用户；
	// 2. 显式并入内置 super_admin 角色的启用且未删除用户（超管走权限短路，不依赖 sys_role_menu）。
	// 返回结果已去重；permCodes 有效集合为空时返回 nil, nil。
	ListUserIDsByPerms(ctx context.Context, permCodes []string) ([]uuid.UUID, error)
}
