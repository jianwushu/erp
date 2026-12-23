package service

import (
	"context"
	"strings"

	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/internal/engine"
	"base-admin/modules/workflow/model"
	coreapi "base-admin/modules/core/api"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
)

// Assignee 解析后的审批人信息。
type Assignee struct {
	ID       uuid.UUID `json:"id"`
	Username string    `json:"username"`
	Nickname string    `json:"nickname"`
}

func (a Assignee) DisplayName() string {
	if strings.TrimSpace(a.Nickname) != "" {
		return a.Nickname
	}
	return a.Username
}

// RoleOption 供前端流程设计器使用的角色选项。
type RoleOption struct {
	ID   uuid.UUID `json:"id"`
	Code string    `json:"code"`
	Name string    `json:"name"`
}

// DeptOption 供前端流程设计器使用的部门选项。
type DeptOption struct {
	ID       uuid.UUID  `json:"id"`
	ParentID *uuid.UUID `json:"parentId,omitempty"`
	Name     string     `json:"name"`
	Leader   string     `json:"leader"`
}

// OrgResolver 组织人员解析器抽象（便于测试替身及未来对接独立组织扩展点）。
type OrgResolver interface {
	ResolveNodeAssignees(ctx context.Context, node model.NodeConfig, initiatorDeptID *uuid.UUID) ([]Assignee, error)
	ResolveGraphNodeAssignees(ctx context.Context, node model.GraphNode, formData map[string]any, initiatorID uuid.UUID, initiatorDeptID *uuid.UUID, customResolver wfapi.ApproverResolverFunc) ([]Assignee, error)
	FindActiveUsersByIDs(ctx context.Context, ids []uuid.UUID) ([]Assignee, error)
	FindAdminUsers(ctx context.Context) ([]Assignee, error)
	FindUserByID(ctx context.Context, id uuid.UUID) (*Assignee, error)
	ListUserOptions(ctx context.Context, keyword string) ([]Assignee, error)
	ListRoleOptions(ctx context.Context) ([]RoleOption, error)
	ListDeptOptions(ctx context.Context) ([]DeptOption, error)
}

type dbOrgResolver struct{}

func newDBOrgResolver() OrgResolver { return &dbOrgResolver{} }

func (r *dbOrgResolver) ResolveNodeAssignees(ctx context.Context, node model.NodeConfig, initiatorDeptID *uuid.UUID) ([]Assignee, error) {
	return r.ResolveGraphNodeAssignees(ctx, model.GraphNode{
		ID:           node.Key,
		Name:         node.Name,
		Type:         engine.NodeApproval,
		ApproverType: node.ApproverType,
		ApproverIDs:  node.ApproverIDs,
	}, nil, uuid.Nil, initiatorDeptID, nil)
}

func (r *dbOrgResolver) ResolveGraphNodeAssignees(
	ctx context.Context,
	node model.GraphNode,
	formData map[string]any,
	initiatorID uuid.UUID,
	initiatorDeptID *uuid.UUID,
	customResolver wfapi.ApproverResolverFunc,
) ([]Assignee, error) {
	switch node.ApproverType {
	case engine.ApproverUser:
		ids := parseUUIDs(node.ApproverIDs)
		if len(ids) == 0 {
			return nil, nil
		}
		return r.FindActiveUsersByIDs(ctx, ids)

	case engine.ApproverRole:
		roleIDs := parseUUIDs(node.ApproverIDs)
		if len(roleIDs) == 0 {
			return nil, nil
		}
		var userIDs []uuid.UUID
		if err := pgdb.DB(ctx).Table("sys_user_role").
			Where("role_id IN ?", roleIDs).
			Distinct("user_id").
			Pluck("user_id", &userIDs).Error; err != nil {
			return nil, err
		}
		if len(userIDs) == 0 {
			return nil, nil
		}
		return r.FindActiveUsersByIDs(ctx, userIDs)

	case engine.ApproverDeptLeader:
		deptIDs := parseUUIDs(node.ApproverIDs)
		if len(deptIDs) == 0 && initiatorDeptID != nil {
			deptIDs = []uuid.UUID{*initiatorDeptID}
		}
		if len(deptIDs) == 0 {
			return nil, nil
		}
		return r.findDeptLeadersAtLevel(ctx, deptIDs, 1)

	case engine.ApproverMultiDeptLeader:
		deptIDs := parseUUIDs(node.ApproverIDs)
		if len(deptIDs) == 0 && initiatorDeptID != nil {
			deptIDs = []uuid.UUID{*initiatorDeptID}
		}
		if len(deptIDs) == 0 {
			return nil, nil
		}
		level := node.LeaderLevel
		if level <= 0 {
			level = 1
		}
		return r.findDeptLeadersAtLevel(ctx, deptIDs, level)

	case engine.ApproverFormField:
		if formData == nil || strings.TrimSpace(node.ApproverField) == "" {
			return nil, nil
		}
		rawVal, ok := formData[strings.TrimSpace(node.ApproverField)]
		if !ok || rawVal == nil {
			return nil, nil
		}
		ids := extractUUIDsFromAny(rawVal)
		if len(ids) == 0 {
			return nil, nil
		}
		return r.FindActiveUsersByIDs(ctx, ids)

	case engine.ApproverCustomResolver:
		if customResolver == nil {
			return nil, nil
		}
		ids, err := customResolver(ctx, formData, initiatorID)
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			return nil, nil
		}
		return r.FindActiveUsersByIDs(ctx, dedupeUUIDs(ids))

	default:
		return nil, nil
	}
}

// FindActiveUsersByIDs 按入参顺序返回启用的用户信息。
func (r *dbOrgResolver) FindActiveUsersByIDs(ctx context.Context, ids []uuid.UUID) ([]Assignee, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var list []Assignee
	err := pgdb.DB(ctx).Table("sys_user").
		Select("id, username, nickname").
		Where("id IN ? AND status = 1 AND deleted_at IS NULL", ids).
		Find(&list).Error
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]Assignee, len(list))
	for _, u := range list {
		byID[u.ID] = u
	}
	ordered := make([]Assignee, 0, len(list))
	seen := make(map[uuid.UUID]bool, len(list))
	for _, id := range ids {
		if seen[id] {
			continue
		}
		if u, ok := byID[id]; ok {
			seen[id] = true
			ordered = append(ordered, u)
		}
	}
	return ordered, nil
}

// FindAdminUsers 查询系统启用的管理员用户（用于 emptyStrategy=assign_admin）。
func (r *dbOrgResolver) FindAdminUsers(ctx context.Context) ([]Assignee, error) {
	var userIDs []uuid.UUID
	err := pgdb.DB(ctx).Table("sys_user_role AS ur").
		Joins("JOIN sys_role AS r ON r.id = ur.role_id AND r.deleted_at IS NULL").
		Where("r.code = ? AND r.is_builtin = true AND r.status = 1", coreapi.RoleCodeSuperAdmin).
		Distinct("ur.user_id").
		Pluck("ur.user_id", &userIDs).Error
	if err != nil {
		return nil, err
	}
	if len(userIDs) > 0 {
		users, err := r.FindActiveUsersByIDs(ctx, userIDs)
		if err != nil {
			return nil, err
		}
		if len(users) > 0 {
			return users, nil
		}
	}
	// 兜底按 username = 'admin' 查找
	var fallback []Assignee
	err = pgdb.DB(ctx).Table("sys_user").
		Select("id, username, nickname").
		Where("username = 'admin' AND status = 1 AND deleted_at IS NULL").
		Limit(1).
		Find(&fallback).Error
	return fallback, err
}

// findDeptLeadersAtLevel 查找部门向上第 targetLevel 级部门负责人（1=当前部门，2=上级部门，以此类推）。
// 若目标层级部门未设置负责人，继续向上追溯最多 8 层。
func (r *dbOrgResolver) findDeptLeadersAtLevel(ctx context.Context, deptIDs []uuid.UUID, targetLevel int) ([]Assignee, error) {
	type deptRow struct {
		ID       uuid.UUID
		ParentID *uuid.UUID
		Leader   string
	}
	if targetLevel <= 0 {
		targetLevel = 1
	}
	seen := make(map[uuid.UUID]bool)
	var out []Assignee

	for _, deptID := range deptIDs {
		cur := deptID
		// 先向上走 (targetLevel - 1) 步到达目标层级部门
		validTarget := true
		for step := 1; step < targetLevel; step++ {
			var d deptRow
			err := pgdb.DB(ctx).Table("sys_dept").
				Select("id, parent_id, leader").
				Where("id = ? AND status = 1 AND deleted_at IS NULL", cur).
				Take(&d).Error
			if err != nil || d.ParentID == nil || *d.ParentID == uuid.Nil {
				validTarget = false
				break
			}
			cur = *d.ParentID
		}
		if !validTarget {
			continue
		}

		// 从目标层级部门开始查找负责人，若未设置最多再向上追溯 8 层
		for depth := 0; depth < 8; depth++ {
			var d deptRow
			err := pgdb.DB(ctx).Table("sys_dept").
				Select("id, parent_id, leader").
				Where("id = ? AND status = 1 AND deleted_at IS NULL", cur).
				Take(&d).Error
			if err != nil {
				break
			}
			leader := strings.TrimSpace(d.Leader)
			if leader != "" {
				var matched []Assignee
				if uid, parseErr := uuid.Parse(leader); parseErr == nil {
					_ = pgdb.DB(ctx).Table("sys_user").
						Select("id, username, nickname").
						Where("id = ? AND status = 1 AND deleted_at IS NULL", uid).
						Find(&matched).Error
				}
				if len(matched) == 0 {
					_ = pgdb.DB(ctx).Table("sys_user").
						Select("id, username, nickname").
						Where("(username = ? OR nickname = ?) AND status = 1 AND deleted_at IS NULL", leader, leader).
						Limit(1).
						Find(&matched).Error
				}
				for _, u := range matched {
					if !seen[u.ID] {
						seen[u.ID] = true
						out = append(out, u)
					}
				}
				if len(matched) > 0 {
					break
				}
			}
			if d.ParentID == nil || *d.ParentID == uuid.Nil {
				break
			}
			cur = *d.ParentID
		}
	}
	return out, nil
}

func (r *dbOrgResolver) FindUserByID(ctx context.Context, id uuid.UUID) (*Assignee, error) {
	var u Assignee
	err := pgdb.DB(ctx).Table("sys_user").
		Select("id, username, nickname").
		Where("id = ? AND status = 1 AND deleted_at IS NULL", id).
		Take(&u).Error
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *dbOrgResolver) ListUserOptions(ctx context.Context, keyword string) ([]Assignee, error) {
	db := pgdb.DB(ctx).Table("sys_user").
		Select("id, username, nickname").
		Where("status = 1 AND deleted_at IS NULL")
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("username ILIKE ? OR nickname ILIKE ?", like, like)
	}
	var list []Assignee
	err := db.Order("created_at ASC").Limit(200).Find(&list).Error
	return list, err
}

func (r *dbOrgResolver) ListRoleOptions(ctx context.Context) ([]RoleOption, error) {
	var list []RoleOption
	err := pgdb.DB(ctx).Table("sys_role").
		Select("id, code, name").
		Where("status = 1 AND deleted_at IS NULL").
		Order("sort ASC, created_at ASC").
		Find(&list).Error
	return list, err
}

func (r *dbOrgResolver) ListDeptOptions(ctx context.Context) ([]DeptOption, error) {
	var list []DeptOption
	err := pgdb.DB(ctx).Table("sys_dept").
		Select("id, parent_id, name, leader").
		Where("status = 1 AND deleted_at IS NULL").
		Order("sort ASC, created_at ASC").
		Find(&list).Error
	return list, err
}

func parseUUIDs(raw []string) []uuid.UUID {
	seen := make(map[uuid.UUID]bool, len(raw))
	out := make([]uuid.UUID, 0, len(raw))
	for _, s := range raw {
		id, err := uuid.Parse(strings.TrimSpace(s))
		if err != nil || id == uuid.Nil || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func dedupeUUIDs(raw []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]bool, len(raw))
	out := make([]uuid.UUID, 0, len(raw))
	for _, id := range raw {
		if id == uuid.Nil || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func extractUUIDsFromAny(v any) []uuid.UUID {
	switch x := v.(type) {
	case uuid.UUID:
		if x == uuid.Nil {
			return nil
		}
		return []uuid.UUID{x}
	case string:
		parts := strings.Split(x, ",")
		return parseUUIDs(parts)
	case []string:
		return parseUUIDs(x)
	case []any:
		strs := make([]string, 0, len(x))
		for _, item := range x {
			if s, ok := item.(string); ok {
				strs = append(strs, s)
			}
		}
		return parseUUIDs(strs)
	default:
		return nil
	}
}

// 供 handler 暴露给流程设计器的选项查询方法。
func (s *Service) ListUserOptions(ctx context.Context, keyword string) ([]Assignee, error) {
	return s.org.ListUserOptions(ctx, keyword)
}

func (s *Service) ListRoleOptions(ctx context.Context) ([]RoleOption, error) {
	return s.org.ListRoleOptions(ctx)
}

func (s *Service) ListDeptOptions(ctx context.Context) ([]DeptOption, error) {
	return s.org.ListDeptOptions(ctx)
}
