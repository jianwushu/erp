package api

import (
	"context"

	"github.com/google/uuid"
)

// UserBrief 用户精简信息（仅用于跨模块人员选项与审批人解析，不含手机号、邮箱等敏感列）。
type UserBrief struct {
	ID       uuid.UUID  `json:"id"`
	Username string     `json:"username"`
	Nickname string     `json:"nickname"`
	DeptID   *uuid.UUID `json:"deptId,omitempty"`
}

// RoleOption 启用角色精简选项。
type RoleOption struct {
	ID   uuid.UUID `json:"id"`
	Code string    `json:"code"`
	Name string    `json:"name"`
}

// DeptBrief 部门精简信息，LeaderUserID 由 core 将 sys_dept.leader 解析为启用用户 ID 后给出。
type DeptBrief struct {
	ID           uuid.UUID  `json:"id"`
	ParentID     *uuid.UUID `json:"parentId,omitempty"`
	Name         string     `json:"name"`
	LeaderUserID *uuid.UUID `json:"leaderUserId,omitempty"`
}

// OrgDirectory 供其他模块只读查询组织人员、角色与部门的契约（禁止跨模块直接访问 core 表）。
type OrgDirectory interface {
	// ActiveUsersByIDs 按入参顺序返回启用且未删除的用户精简信息。
	ActiveUsersByIDs(ctx context.Context, ids []uuid.UUID) ([]UserBrief, error)
	// UserBriefByID 查询单个启用用户精简信息。
	UserBriefByID(ctx context.Context, id uuid.UUID) (*UserBrief, error)
	// ListUserOptions 按关键字（用户名/昵称）查询启用用户选项，最多 200 条。
	ListUserOptions(ctx context.Context, keyword string) ([]UserBrief, error)
	// ListRoleOptions 查询启用角色选项。
	ListRoleOptions(ctx context.Context) ([]RoleOption, error)
	// UserIDsByRoleIDs 返回启用角色下启用用户的去重 ID 列表。
	UserIDsByRoleIDs(ctx context.Context, roleIDs []uuid.UUID) ([]uuid.UUID, error)
	// ListDeptOptions 查询启用部门精简信息。
	ListDeptOptions(ctx context.Context) ([]DeptBrief, error)
	// DeptChain 返回从指定部门到根部门的部门链（首元素为自身）。
	DeptChain(ctx context.Context, deptID uuid.UUID) ([]DeptBrief, error)
	// AdminUserIDs 返回内置超级管理员角色的启用用户 ID 列表。
	AdminUserIDs(ctx context.Context) ([]uuid.UUID, error)
	// UserRoleIDs 返回用户已分配且启用的角色 ID 列表。
	UserRoleIDs(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
}
