package api

import (
	"context"

	"github.com/google/uuid"
)

// RoleCodeSuperAdmin 内置超级管理员角色编码（平台租户、普通租户、演示租户统一）。
const RoleCodeSuperAdmin = "super_admin"

// UserIdentity 用户的外部推送身份（来源于 sys_user.ext 与 email），供消息中心专人推送使用。
type UserIdentity struct {
	UserID       uuid.UUID `json:"userId"`
	Email        string    `json:"email"`
	WeComUserID  string    `json:"wecomUserId,omitempty"`
	FeishuOpenID string    `json:"feishuOpenId,omitempty"`
}

// UserDirectory 供其他模块只读查询用户/角色关系的契约（禁止跨模块直接访问 core 表）。
type UserDirectory interface {
	// ResolveRoleUsers 返回启用角色编码对应的去重用户 ID 列表。
	ResolveRoleUsers(ctx context.Context, roleCodes []string) ([]uuid.UUID, error)
	// ListUserIDsByPerms 按权限码解析启用用户（角色/菜单均启用，内置 super_admin 短路并入）。
	ListUserIDsByPerms(ctx context.Context, permCodes []string) ([]uuid.UUID, error)
	// UserIdentities 批量查询用户的外部推送身份。
	UserIdentities(ctx context.Context, userIDs []uuid.UUID) ([]UserIdentity, error)
	// UserNames 批量解析用户显示名（昵称优先，昵称为空时回退用户名），用于审计字段展示。
	UserNames(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]string, error)
}

// Service 为 core 模块对外只读契约的统一名称（与 UserDirectory 等价）。
type Service = UserDirectory
