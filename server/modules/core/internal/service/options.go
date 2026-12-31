package service

import (
	"context"

	coreapi "base-admin/modules/core/api"
	"base-admin/modules/core/model"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

// RoleOption 精简只读角色选项，供用户管理/仓库权限分配下拉使用。
type RoleOption struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Code      string    `json:"code"`
	Sort      int       `json:"sort"`
	Status    int16     `json:"status"`
	IsBuiltin bool      `json:"isBuiltin"`
}

// SystemOptionsResult 系统管理与租户配置公共精简下拉选项。
type SystemOptionsResult struct {
	Depts []*model.SysDept `json:"depts"`
	Roles []RoleOption     `json:"roles"`
	Menus []*model.SysMenu `json:"menus"`
}

func (s *Service) GetSystemOptions(ctx context.Context) (*SystemOptionsResult, error) {
	depts, err := s.ListDeptTree(ctx)
	if err != nil {
		return nil, err
	}
	var roles []RoleOption
	roleDB := pgdb.DB(ctx).Model(&model.SysRole{}).
		Select("id, name, code, sort, status, is_builtin").
		Where("status = 1")
	// 非超级管理员不可在下拉选项中看到内置 super_admin 角色，防止误选或越权分配。
	if sc, ok := authz.FromCtx(ctx); !ok || sc == nil || !sc.IsAdmin {
		roleDB = roleDB.Where("NOT (is_builtin = true AND code = ?)", coreapi.RoleCodeSuperAdmin)
	}
	if err := roleDB.
		Order("sort ASC, created_at ASC").
		Scan(&roles).Error; err != nil {
		return nil, err
	}
	if roles == nil {
		roles = []RoleOption{}
	}
	menus, err := s.ListMenuTree(ctx)
	if err != nil {
		return nil, err
	}
	return &SystemOptionsResult{
		Depts: depts,
		Roles: roles,
		Menus: menus,
	}, nil
}
