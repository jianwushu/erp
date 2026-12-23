package service

import (
	"context"
	"strings"

	coreapi "base-admin/modules/core/api"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
)

// 编译期断言：*Service 实现 core/api.Service。
var _ coreapi.Service = (*Service)(nil)

// ListUserIDsByPerms 查询当前租户下：
// 1. 启用且未删除、拥有 permCodes 中任意权限码（角色与菜单均启用且未删除）的用户；
// 2. 显式并入内置 super_admin 角色的启用且未删除用户（超管不依赖 sys_role_menu）。
func (s *Service) ListUserIDsByPerms(ctx context.Context, permCodes []string) ([]uuid.UUID, error) {
	seenCode := make(map[string]struct{}, len(permCodes))
	codes := make([]string, 0, len(permCodes))
	for _, raw := range permCodes {
		c := strings.TrimSpace(raw)
		if c == "" {
			continue
		}
		if _, ok := seenCode[c]; !ok {
			seenCode[c] = struct{}{}
			codes = append(codes, c)
		}
	}
	if len(codes) == 0 {
		return nil, nil
	}

	var permUserIDs []uuid.UUID
	if err := pgdb.DB(ctx).
		Table("sys_user u").
		Select("DISTINCT u.id").
		Joins("JOIN sys_user_role ur ON ur.user_id = u.id").
		Joins("JOIN sys_role r ON r.id = ur.role_id AND r.status = 1 AND r.deleted_at IS NULL").
		Joins("JOIN sys_role_menu rm ON rm.role_id = r.id").
		Joins("JOIN sys_menu m ON m.id = rm.menu_id AND m.status = 1 AND m.deleted_at IS NULL").
		Where("u.status = 1 AND u.deleted_at IS NULL AND m.perms IN ?", codes).
		Pluck("u.id", &permUserIDs).Error; err != nil {
		return nil, err
	}

	var adminUserIDs []uuid.UUID
	if err := pgdb.DB(ctx).
		Table("sys_user u").
		Select("DISTINCT u.id").
		Joins("JOIN sys_user_role ur ON ur.user_id = u.id").
		Joins("JOIN sys_role r ON r.id = ur.role_id AND r.is_builtin = true AND r.code = ? AND r.status = 1 AND r.deleted_at IS NULL", coreapi.RoleCodeSuperAdmin).
		Where("u.status = 1 AND u.deleted_at IS NULL").
		Pluck("u.id", &adminUserIDs).Error; err != nil {
		return nil, err
	}

	seenUID := make(map[uuid.UUID]struct{}, len(permUserIDs)+len(adminUserIDs))
	result := make([]uuid.UUID, 0, len(permUserIDs)+len(adminUserIDs))
	for _, uid := range permUserIDs {
		if uid == uuid.Nil {
			continue
		}
		if _, ok := seenUID[uid]; !ok {
			seenUID[uid] = struct{}{}
			result = append(result, uid)
		}
	}
	for _, uid := range adminUserIDs {
		if uid == uuid.Nil {
			continue
		}
		if _, ok := seenUID[uid]; !ok {
			seenUID[uid] = struct{}{}
			result = append(result, uid)
		}
	}
	return result, nil
}
