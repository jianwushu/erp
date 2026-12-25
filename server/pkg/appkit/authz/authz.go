package authz

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Perm 权限码声明，各模块在 perms.go 中定义，路由和自检引用同一份声明。
type Perm struct {
	Code string
	Name string
}

// DataScopeType 数据权限范围枚举（数值越小权限越大）。
const (
	ScopeAll          int16 = 1 // 全部数据权限
	ScopeCustomDept   int16 = 2 // 自定义部门数据权限
	ScopeOwnDept      int16 = 3 // 本部门数据权限
	ScopeDeptAndBelow int16 = 4 // 本部门及以下数据权限
	ScopeSelfOnly     int16 = 5 // 仅本人数据权限
)

// Scope 当前用户的功能权限与预计算的数据权限并集。
type Scope struct {
	UserID      uuid.UUID
	DeptID      *uuid.UUID
	IsAdmin     bool
	Permissions map[string]struct{}
	// PermsExplicit 为 true 时即使 IsAdmin 也按 Permissions 逐项判定功能权限
	// （用于多租户下按租户套餐收窄超管可调用的接口范围）。
	PermsExplicit bool

	// 数据权限（多角色并集预计算结果）
	AllData       bool
	OwnDeptAndSub bool
	OwnDeptOnly   bool
	SelfOnly      bool
	CustomDeptIDs []uuid.UUID
}

func (s *Scope) HasPerm(code string) bool {
	if s == nil {
		return false
	}
	if s.IsAdmin && !s.PermsExplicit {
		return true
	}
	_, ok := s.Permissions[code]
	return ok
}

type scopeCtxKey struct{}

func IntoCtx(ctx context.Context, sc *Scope) context.Context {
	return context.WithValue(ctx, scopeCtxKey{}, sc)
}

func FromCtx(ctx context.Context) (*Scope, bool) {
	if ctx == nil {
		return nil, false
	}
	sc, ok := ctx.Value(scopeCtxKey{}).(*Scope)
	return sc, ok && sc != nil
}

// ScopeLoader 由 core 模块实现，在鉴权中间件加载用户权限与数据范围。
type ScopeLoader interface {
	LoadScope(ctx context.Context, userID uuid.UUID, deptID *uuid.UUID, isAdmin bool) (*Scope, error)
}

// ScopeCols 指定业务表中用于数据权限过滤的列名（可为空表示不按该维度过滤）。
type ScopeCols struct {
	Dept string // 例如 "dept_id" 或 "u.dept_id"
	User string // 例如 "created_by" 或 "u.id"
}

func isValidIdent(col string) bool {
	if col == "" {
		return false
	}
	for i := 0; i < len(col); i++ {
		c := col[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '.') {
			return false
		}
	}
	return true
}

// DataScope 显式为查询注入数据权限过滤条件（纯函数，零额外查库）。
// 部门层级使用 sys_dept.ancestors (uuid[])，通过数组包含运算符 @> 实现「本部门及以下」。
func DataScope(ctx context.Context, db *gorm.DB, cols ScopeCols) *gorm.DB {
	sc, ok := FromCtx(ctx)
	if !ok {
		return db.Where("1 = 0")
	}
	if sc.IsAdmin || sc.AllData {
		return db
	}
	if (cols.Dept != "" && !isValidIdent(cols.Dept)) || (cols.User != "" && !isValidIdent(cols.User)) {
		return db.Where("1 = 0")
	}

	var conds []string
	var args []any

	if cols.Dept != "" {
		if sc.OwnDeptAndSub && sc.DeptID != nil {
			conds = append(conds, cols.Dept+" IN (SELECT id FROM sys_dept WHERE deleted_at IS NULL AND (id = ? OR ancestors @> ARRAY[?::uuid]))")
			args = append(args, *sc.DeptID, *sc.DeptID)
		} else if sc.OwnDeptOnly && sc.DeptID != nil {
			conds = append(conds, cols.Dept+" = ?")
			args = append(args, *sc.DeptID)
		}
		if len(sc.CustomDeptIDs) > 0 {
			conds = append(conds, cols.Dept+" IN ?")
			args = append(args, sc.CustomDeptIDs)
		}
	}

	if cols.User != "" && sc.SelfOnly {
		conds = append(conds, cols.User+" = ?")
		args = append(args, sc.UserID)
	}

	if len(conds) == 0 {
		return db.Where("1 = 0")
	}

	expr := conds[0]
	for i := 1; i < len(conds); i++ {
		expr += " OR " + conds[i]
	}
	return db.Where("("+expr+")", args...)
}
