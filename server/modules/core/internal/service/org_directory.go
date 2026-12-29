package service

import (
	"context"
	"strings"

	coreapi "base-admin/modules/core/api"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
)

type userBriefRow struct {
	ID       uuid.UUID
	Username string
	Nickname string
	DeptID   *uuid.UUID
}

func toUserBriefs(rows []userBriefRow) []coreapi.UserBrief {
	out := make([]coreapi.UserBrief, 0, len(rows))
	for _, r := range rows {
		out = append(out, coreapi.UserBrief{ID: r.ID, Username: r.Username, Nickname: r.Nickname, DeptID: r.DeptID})
	}
	return out
}

// ActiveUsersByIDs 按入参顺序返回启用且未删除的用户精简信息。
func ActiveUsersByIDs(ctx context.Context, ids []uuid.UUID) ([]coreapi.UserBrief, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []userBriefRow
	if err := pgdb.DB(ctx).Table("sys_user").
		Select("id, username, nickname, dept_id").
		Where("id IN ? AND status = 1 AND deleted_at IS NULL", ids).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]userBriefRow, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}
	ordered := make([]userBriefRow, 0, len(rows))
	seen := make(map[uuid.UUID]bool, len(rows))
	for _, id := range ids {
		if id == uuid.Nil || seen[id] {
			continue
		}
		if r, ok := byID[id]; ok {
			seen[id] = true
			ordered = append(ordered, r)
		}
	}
	return toUserBriefs(ordered), nil
}

// UserBriefByID 查询单个启用用户精简信息。
func UserBriefByID(ctx context.Context, id uuid.UUID) (*coreapi.UserBrief, error) {
	if id == uuid.Nil {
		return nil, nil
	}
	var rows []userBriefRow
	if err := pgdb.DB(ctx).Table("sys_user").
		Select("id, username, nickname, dept_id").
		Where("id = ? AND status = 1 AND deleted_at IS NULL", id).
		Limit(1).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	b := toUserBriefs(rows)[0]
	return &b, nil
}

// ListUserOptions 按关键字查询启用用户选项，最多 200 条。
func ListUserOptions(ctx context.Context, keyword string) ([]coreapi.UserBrief, error) {
	db := pgdb.DB(ctx).Table("sys_user").
		Select("id, username, nickname, dept_id").
		Where("status = 1 AND deleted_at IS NULL")
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("username ILIKE ? OR nickname ILIKE ?", like, like)
	}
	var rows []userBriefRow
	if err := db.Order("created_at ASC").Limit(200).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return toUserBriefs(rows), nil
}

// ListRoleOptions 查询启用角色选项。
func ListRoleOptions(ctx context.Context) ([]coreapi.RoleOption, error) {
	var rows []struct {
		ID   uuid.UUID
		Code string
		Name string
	}
	if err := pgdb.DB(ctx).Table("sys_role").
		Select("id, code, name").
		Where("status = 1 AND deleted_at IS NULL").
		Order("sort ASC, created_at ASC").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]coreapi.RoleOption, 0, len(rows))
	for _, r := range rows {
		out = append(out, coreapi.RoleOption{ID: r.ID, Code: r.Code, Name: r.Name})
	}
	return out, nil
}

// UserIDsByRoleIDs 返回启用角色下启用用户的去重 ID 列表。
func UserIDsByRoleIDs(ctx context.Context, roleIDs []uuid.UUID) ([]uuid.UUID, error) {
	if len(roleIDs) == 0 {
		return nil, nil
	}
	var ids []uuid.UUID
	err := pgdb.DB(ctx).
		Table("sys_user_role ur").
		Select("DISTINCT ur.user_id").
		Joins("JOIN sys_role r ON r.id = ur.role_id AND r.status = 1 AND r.deleted_at IS NULL").
		Joins("JOIN sys_user u ON u.id = ur.user_id AND u.status = 1 AND u.deleted_at IS NULL").
		Where("ur.role_id IN ?", roleIDs).
		Pluck("ur.user_id", &ids).Error
	return ids, err
}

// ListDeptOptions 查询启用部门精简信息（负责人解析为启用用户 ID）。
func ListDeptOptions(ctx context.Context) ([]coreapi.DeptBrief, error) {
	var rows []struct {
		ID       uuid.UUID
		ParentID *uuid.UUID
		Name     string
		Leader   string
	}
	if err := pgdb.DB(ctx).Table("sys_dept").
		Select("id, parent_id, name, leader").
		Where("status = 1 AND deleted_at IS NULL").
		Order("sort ASC, created_at ASC").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]coreapi.DeptBrief, 0, len(rows))
	for _, r := range rows {
		item := coreapi.DeptBrief{ID: r.ID, ParentID: r.ParentID, Name: r.Name}
		if uid := resolveLeaderUserID(ctx, r.Leader); uid != nil {
			item.LeaderUserID = uid
		}
		out = append(out, item)
	}
	return out, nil
}

// DeptChain 返回从指定部门到根部门的部门链（首元素为自身）。
func DeptChain(ctx context.Context, deptID uuid.UUID) ([]coreapi.DeptBrief, error) {
	if deptID == uuid.Nil {
		return nil, nil
	}
	out := make([]coreapi.DeptBrief, 0, 8)
	seen := make(map[uuid.UUID]bool, 8)
	cur := deptID
	for depth := 0; depth < 32 && cur != uuid.Nil && !seen[cur]; depth++ {
		seen[cur] = true
		var rows []struct {
			ID       uuid.UUID
			ParentID *uuid.UUID
			Name     string
			Leader   string
		}
		if err := pgdb.DB(ctx).Table("sys_dept").
			Select("id, parent_id, name, leader").
			Where("id = ? AND status = 1 AND deleted_at IS NULL", cur).
			Limit(1).Scan(&rows).Error; err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			break
		}
		r := rows[0]
		item := coreapi.DeptBrief{ID: r.ID, ParentID: r.ParentID, Name: r.Name}
		if uid := resolveLeaderUserID(ctx, r.Leader); uid != nil {
			item.LeaderUserID = uid
		}
		out = append(out, item)
		if r.ParentID == nil || *r.ParentID == uuid.Nil {
			break
		}
		cur = *r.ParentID
	}
	return out, nil
}

// resolveLeaderUserID 将 sys_dept.leader 字符串（用户 ID / 用户名 / 昵称）解析为启用用户 ID。
func resolveLeaderUserID(ctx context.Context, leader string) *uuid.UUID {
	s := strings.TrimSpace(leader)
	if s == "" {
		return nil
	}
	if uid, err := uuid.Parse(s); err == nil {
		var ids []uuid.UUID
		if err := pgdb.DB(ctx).Table("sys_user").
			Where("id = ? AND status = 1 AND deleted_at IS NULL", uid).
			Limit(1).Pluck("id", &ids).Error; err == nil && len(ids) > 0 {
			return &ids[0]
		}
	}
	var ids []uuid.UUID
	if err := pgdb.DB(ctx).Table("sys_user").
		Where("(username = ? OR nickname = ?) AND status = 1 AND deleted_at IS NULL", s, s).
		Order("created_at ASC").Limit(1).Pluck("id", &ids).Error; err == nil && len(ids) > 0 {
		return &ids[0]
	}
	return nil
}

// AdminUserIDs 返回内置超级管理员角色的启用用户 ID 列表，兜底按 username=admin 查找。
func AdminUserIDs(ctx context.Context) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := pgdb.DB(ctx).
		Table("sys_user_role ur").
		Select("DISTINCT ur.user_id").
		Joins("JOIN sys_role r ON r.id = ur.role_id AND r.is_builtin = true AND r.code = ? AND r.status = 1 AND r.deleted_at IS NULL", coreapi.RoleCodeSuperAdmin).
		Joins("JOIN sys_user u ON u.id = ur.user_id AND u.status = 1 AND u.deleted_at IS NULL").
		Pluck("ur.user_id", &ids).Error
	if err != nil {
		return nil, err
	}
	if len(ids) > 0 {
		return ids, nil
	}
	if err := pgdb.DB(ctx).Table("sys_user").
		Where("username = 'admin' AND status = 1 AND deleted_at IS NULL").
		Limit(1).Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

// UserRoleIDs 返回用户已分配且启用的角色 ID 列表。
func UserRoleIDs(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	if userID == uuid.Nil {
		return nil, nil
	}
	var ids []uuid.UUID
	err := pgdb.DB(ctx).
		Table("sys_user_role ur").
		Select("ur.role_id").
		Joins("JOIN sys_role r ON r.id = ur.role_id AND r.status = 1 AND r.deleted_at IS NULL").
		Where("ur.user_id = ?", userID).
		Pluck("ur.role_id", &ids).Error
	return ids, err
}
