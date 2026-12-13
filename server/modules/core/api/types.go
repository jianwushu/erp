package api

import "github.com/google/uuid"

// UserBrief 供其他业务模块引用的最小用户 DTO（禁止跨模块直接访问 sys_user 表）。
type UserBrief struct {
	ID       uuid.UUID  `json:"id"`
	DeptID   *uuid.UUID `json:"deptId,omitempty"`
	Username string     `json:"username"`
	Nickname string     `json:"nickname"`
	Status   int16      `json:"status"`
}

// DeptBrief 供其他业务模块引用的最小部门 DTO。
type DeptBrief struct {
	ID       uuid.UUID  `json:"id"`
	ParentID *uuid.UUID `json:"parentId,omitempty"`
	Name     string     `json:"name"`
}
