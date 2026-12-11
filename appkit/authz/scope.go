package authz

import (
	"context"
	"sync"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	DataScopeAll          = 1 // 全部数据
	DataScopeDept         = 2 // 本部门数据
	DataScopeDeptAndChild = 3 // 本部门及下级部门数据
	DataScopeSelf         = 4 // 仅本人数据
	DataScopeCustom       = 5 // 自定义部门数据
)

// ScopeInfo 预计算后的用户权限与数据范围快照（查询期纯函数使用，零查库开销）。
type ScopeInfo struct {
	UserID         uuid.UUID
	Username       string
	DeptID         uuid.UUID
	IsTenantAdmin  bool
	Permissions    map[string]struct{}
	ScopeAll       bool
	AllowedDeptIDs []uuid.UUID
	IncludeSelf    bool
	// Ext 供业务侧扩展自定义数据权限（例如 ERP 的 warehouseScope / allowedWarehouseIDs）
	Ext map[string]any
}

const (
	ExtWarehouseAll = "warehouseScopeAll"
	ExtWarehouseIDs = "allowedWarehouseIDs"
)

// AllowsWarehouse 判断当前用户是否有权操作/查看指定仓库。
func (s *ScopeInfo) AllowsWarehouse(warehouseID uuid.UUID) bool {
	if s == nil || s.IsTenantAdmin {
		return true
	}
	if all, ok := s.Ext[ExtWarehouseAll].(bool); ok && all {
		return true
	}
	ids, _ := s.Ext[ExtWarehouseIDs].([]uuid.UUID)
	for _, id := range ids {
		if id == warehouseID {
			return true
		}
	}
	return false
}

// ApplyWarehouseScope 纯函数：为 GORM 查询强制注入仓库数据权限过滤（Fail-Closed：未授权任何仓库时返回 1=0）。
func ApplyWarehouseScope(db *gorm.DB, s *ScopeInfo, tableAlias, whCol string) *gorm.DB {
	if s == nil || s.IsTenantAdmin {
		return db
	}
	if all, ok := s.Ext[ExtWarehouseAll].(bool); ok && all {
		return db
	}
	if whCol == "" {
		whCol = "warehouse_id"
	}
	if tableAlias != "" {
		whCol = tableAlias + "." + whCol
	}
	ids, _ := s.Ext[ExtWarehouseIDs].([]uuid.UUID)
	if len(ids) == 0 {
		return db.Where("1 = 0")
	}
	return db.Where(whCol+" IN ?", ids)
}

func (s *ScopeInfo) HasPerm(perm string) bool {
	if s == nil {
		return false
	}
	if s.IsTenantAdmin {
		return true
	}
	if _, ok := s.Permissions["*"]; ok {
		return true
	}
	_, ok := s.Permissions[perm]
	return ok
}

// ApplyDeptScope 纯函数：为 GORM 查询追加组织部门数据权限过滤。
func ApplyDeptScope(db *gorm.DB, s *ScopeInfo, tableAlias, deptCol string) *gorm.DB {
	if s == nil || s.IsTenantAdmin || s.ScopeAll {
		return db
	}
	if deptCol == "" {
		deptCol = "dept_id"
	}
	creatorCol := "created_by"
	if tableAlias != "" {
		deptCol = tableAlias + "." + deptCol
		creatorCol = tableAlias + "." + creatorCol
	}
	switch {
	case len(s.AllowedDeptIDs) > 0 && s.IncludeSelf:
		return db.Where("("+deptCol+" IN ? OR "+creatorCol+" = ?)", s.AllowedDeptIDs, s.Username)
	case len(s.AllowedDeptIDs) > 0:
		return db.Where(deptCol+" IN ?", s.AllowedDeptIDs)
	default:
		return db.Where(creatorCol+" = ?", s.Username)
	}
}

// OptionDep 声明某下拉选项权限可由哪些业务权限自动派生（沿用 admin-hh 优秀机制）。
type OptionDep struct {
	OptionPerm    string   // 如 scm:supplier:option
	GrantedByAny  []string // 如 scm:po:add / scm:po:edit
}

type Registry struct {
	mu   sync.RWMutex
	deps map[string][]string
}

func NewRegistry() *Registry {
	return &Registry{deps: make(map[string][]string)}
}

func (r *Registry) RegisterOptionDeps(list ...OptionDep) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, d := range list {
		r.deps[d.OptionPerm] = append(r.deps[d.OptionPerm], d.GrantedByAny...)
	}
}

// Allows 检查权限（支持 OptionDep 自动派生）。
func (r *Registry) Allows(s *ScopeInfo, perm string) bool {
	if s.HasPerm(perm) {
		return true
	}
	r.mu.RLock()
	parents := r.deps[perm]
	r.mu.RUnlock()
	for _, p := range parents {
		if s.HasPerm(p) {
			return true
		}
	}
	return false
}

// ScopeLoader 由业务模块（sys）实现并注入，加载当前用户的权限与多角色并集数据范围。
type ScopeLoader interface {
	LoadUserScope(ctx context.Context, userID uuid.UUID) (*ScopeInfo, error)
}

type scopeCtxKey struct{}

func WithScope(ctx context.Context, s *ScopeInfo) context.Context {
	return context.WithValue(ctx, scopeCtxKey{}, s)
}

func FromContext(ctx context.Context) (*ScopeInfo, bool) {
	if ctx == nil {
		return nil, false
	}
	s, ok := ctx.Value(scopeCtxKey{}).(*ScopeInfo)
	return s, ok && s != nil
}
