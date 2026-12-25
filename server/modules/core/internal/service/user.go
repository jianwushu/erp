package service

import (
	"context"
	"strings"

	coreapi "base-admin/modules/core/api"
	"base-admin/modules/core/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

type UserQuery struct {
	httpx.PageQuery
	Keyword string     `form:"keyword"`
	DeptID  *uuid.UUID `form:"deptId"`
	Status  *int16     `form:"status"`
}

type SaveUserReq struct {
	DeptID   *uuid.UUID     `json:"deptId"`
	Username string         `json:"username"`
	Password string         `json:"password"`
	Nickname string         `json:"nickname" binding:"required"`
	Email    string         `json:"email"`
	Phone    string         `json:"phone"`
	Gender   string         `json:"gender"`
	Status   int16          `json:"status"`
	Remark   string         `json:"remark"`
	RoleIDs  []uuid.UUID    `json:"roleIds"`
	Ext      map[string]any `json:"ext"` // 扩展字段（如 wecomUserId / feishuOpenId）；更新时为 nil 表示保持原值
}

func (s *Service) ListUsers(ctx context.Context, q UserQuery) (httpx.PageResult[model.SysUser], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&model.SysUser{})
	db = authz.DataScope(ctx, db, authz.ScopeCols{Dept: "dept_id", User: "id"})
	// 非超级管理员查询用户管理列表时隐藏超级管理员账号，避免暴露与无效操作。
	if sc, ok := authz.FromCtx(ctx); !ok || !sc.IsAdmin {
		db = db.Where(
			"NOT EXISTS (SELECT 1 FROM sys_user_role ur JOIN sys_role r ON r.id = ur.role_id WHERE ur.user_id = sys_user.id AND r.code = ? AND r.is_builtin = true AND r.deleted_at IS NULL)",
			coreapi.RoleCodeSuperAdmin,
		)
	}

	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("(username ILIKE ? OR nickname ILIKE ? OR phone ILIKE ?)", like, like, like)
	}
	if q.DeptID != nil {
		db = db.Where("dept_id IN (SELECT id FROM sys_dept WHERE deleted_at IS NULL AND (id = ? OR ancestors @> ARRAY[?::uuid]))", *q.DeptID, *q.DeptID)
	}
	if q.Status != nil {
		db = db.Where("status = ?", *q.Status)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[model.SysUser]{}, err
	}
	var list []model.SysUser
	if err := db.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[model.SysUser]{}, err
	}

	if len(list) > 0 {
		deptIDs := make([]uuid.UUID, 0)
		userIDs := make([]uuid.UUID, len(list))
		for i, u := range list {
			userIDs[i] = u.ID
			if u.DeptID != nil {
				deptIDs = append(deptIDs, *u.DeptID)
			}
		}
		deptMap := make(map[uuid.UUID]string)
		if len(deptIDs) > 0 {
			var depts []model.SysDept
			_ = pgdb.DB(ctx).Select("id", "name").Where("id IN ?", deptIDs).Find(&depts).Error
			for _, d := range depts {
				deptMap[d.ID] = d.Name
			}
		}
		var urs []model.SysUserRole
		_ = pgdb.DB(ctx).Where("user_id IN ?", userIDs).Find(&urs).Error
		roleMap := make(map[uuid.UUID][]uuid.UUID)
		for _, ur := range urs {
			roleMap[ur.UserID] = append(roleMap[ur.UserID], ur.RoleID)
		}
		for i := range list {
			if list[i].DeptID != nil {
				list[i].DeptName = deptMap[*list[i].DeptID]
			}
			list[i].RoleIDs = roleMap[list[i].ID]
		}
		fillAuditNames(ctx, list,
			func(u *model.SysUser) (*uuid.UUID, *uuid.UUID) { return u.CreatedBy, u.UpdatedBy },
			func(u *model.SysUser, created, updated string) {
				u.CreatedByName = created
				u.UpdatedByName = updated
			})
	}

	return httpx.PageResult[model.SysUser]{List: list, Total: total}, nil
}

func (s *Service) ensureUserManageable(ctx context.Context, id uuid.UUID) (*model.SysUser, error) {
	var u model.SysUser
	db := pgdb.DB(ctx).Model(&model.SysUser{}).Where("id = ?", id)
	db = authz.DataScope(ctx, db, authz.ScopeCols{Dept: "dept_id", User: "id"})
	if err := db.First(&u).Error; err != nil {
		return nil, httpx.ForbiddenKey("core.user.forbidden_scope")
	}
	return &u, nil
}

func (s *Service) ensureRolesAssignable(ctx context.Context, roleIDs []uuid.UUID) error {
	dedup := make([]uuid.UUID, 0, len(roleIDs))
	seen := make(map[uuid.UUID]bool, len(roleIDs))
	for _, rid := range roleIDs {
		if rid == uuid.Nil || seen[rid] {
			continue
		}
		seen[rid] = true
		dedup = append(dedup, rid)
	}
	if len(dedup) == 0 {
		return nil
	}
	var roles []model.SysRole
	if err := pgdb.DB(ctx).Where("id IN ?", dedup).Find(&roles).Error; err != nil {
		return err
	}
	if len(roles) != len(dedup) {
		return httpx.BadRequestKey("core.user.role_not_found")
	}
	sc, ok := authz.FromCtx(ctx)
	if !ok {
		return httpx.UnauthorizedKey("appkit.unauthorized")
	}
	if sc.IsAdmin {
		return nil
	}
	roleIDsValid := make([]uuid.UUID, 0, len(roles))
	for _, r := range roles {
		if r.IsBuiltin && r.Code == coreapi.RoleCodeSuperAdmin {
			return httpx.ForbiddenKey("core.user.cannot_assign_admin")
		}
		// 非超管不得分配数据范围大于自身权限的角色。
		if !sc.AllData && (r.DataScope == authz.ScopeAll || r.DataScope == authz.ScopeCustomDept) {
			return httpx.ForbiddenKey("core.user.cannot_assign_role")
		}
		roleIDsValid = append(roleIDsValid, r.ID)
	}
	// 目标角色的功能权限必须是操作者权限的子集，防止越权提权。
	var perms []string
	if err := pgdb.DB(ctx).Table("sys_role_menu rm").
		Joins("JOIN sys_menu m ON m.id = rm.menu_id").
		Where("rm.role_id IN ? AND m.perms IS NOT NULL AND m.perms <> ''", roleIDsValid).
		Pluck("m.perms", &perms).Error; err != nil {
		return err
	}
	for _, p := range perms {
		if !sc.HasPerm(p) {
			return httpx.ForbiddenKey("core.user.cannot_assign_role")
		}
	}
	return nil
}

// hasAdminRole 判断角色 ID 集合中是否包含内置超级管理员角色。
func (s *Service) hasAdminRole(ctx context.Context, roleIDs []uuid.UUID) (bool, error) {
	if len(roleIDs) == 0 {
		return false, nil
	}
	var cnt int64
	if err := pgdb.DB(ctx).Model(&model.SysRole{}).
		Where("id IN ? AND is_builtin = true AND code = ?", roleIDs, coreapi.RoleCodeSuperAdmin).
		Count(&cnt).Error; err != nil {
		return false, err
	}
	return cnt > 0, nil
}

// countActiveAdmins 统计当前租户内启用且未删除的超级管理员数量。
func (s *Service) countActiveAdmins(ctx context.Context) (int64, error) {
	var cnt int64
	err := pgdb.DB(ctx).Table("sys_user u").
		Joins("JOIN sys_user_role ur ON ur.user_id = u.id").
		Joins("JOIN sys_role r ON r.id = ur.role_id AND r.is_builtin = true AND r.code = ? AND r.status = 1 AND r.deleted_at IS NULL", coreapi.RoleCodeSuperAdmin).
		Where("u.deleted_at IS NULL AND u.status = 1").
		Select("COUNT(DISTINCT u.id)").
		Scan(&cnt).Error
	return cnt, err
}

func (s *Service) CreateUser(ctx context.Context, req SaveUserReq) (*model.SysUser, error) {
	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" {
		return nil, httpx.BadRequestKey("core.user.username_required")
	}
	if err := s.ensureRolesAssignable(ctx, req.RoleIDs); err != nil {
		return nil, err
	}
	pwd := strings.TrimSpace(req.Password)
	if pwd == "" {
		pwd = s.GetConfigValue(ctx, "sys.user.initPassword", "Admin@123")
	}
	if len(pwd) < 6 {
		return nil, httpx.BadRequestKey("core.auth.password_too_short")
	}
	hash, err := auth.HashPassword(pwd)
	if err != nil {
		return nil, err
	}
	gender := req.Gender
	if gender == "" {
		gender = "unknown"
	}

	u := &model.SysUser{
		DeptID:       req.DeptID,
		Username:     req.Username,
		PasswordHash: hash,
		Nickname:     req.Nickname,
		Email:        req.Email,
		Phone:        req.Phone,
		Gender:       gender,
		Status:       req.Status,
		TokenVersion: 1,
		Remark:       req.Remark,
		Ext:          model.JSONMap(req.Ext),
	}
	err = s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Create(u).Error; err != nil {
			return err
		}
		return s.replaceUserRoles(txCtx, u.ID, req.RoleIDs)
	})
	return u, err
}

func (s *Service) UpdateUser(ctx context.Context, id uuid.UUID, req SaveUserReq) error {
	return s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		old, err := s.ensureUserManageable(txCtx, id)
		if err != nil {
			return err
		}
		targetIsAdmin, err := s.isUserAdmin(txCtx, id)
		if err != nil {
			return err
		}
		sc, ok := authz.FromCtx(txCtx)
		if !ok || sc == nil {
			return httpx.UnauthorizedKey("appkit.unauthorized")
		}
		if targetIsAdmin {
			if !sc.IsAdmin {
				return httpx.ForbiddenKey("core.user.cannot_modify_admin")
			}
			if req.Status == 0 {
				return httpx.BadRequestKey("core.user.cannot_modify_admin")
			}
		}
		rolesChanged := false
		if req.RoleIDs != nil {
			if err := s.ensureRolesAssignable(txCtx, req.RoleIDs); err != nil {
				return err
			}
			var curRoleIDs []uuid.UUID
			if err := pgdb.DB(txCtx).Model(&model.SysUserRole{}).Where("user_id = ?", id).Pluck("role_id", &curRoleIDs).Error; err != nil {
				return err
			}
			rolesChanged = !sameUUIDSet(curRoleIDs, req.RoleIDs)
		}
		// 禁止移除最后一个启用的超级管理员（含管理员给自己降权）。
		if targetIsAdmin && rolesChanged {
			willBeAdmin, err := s.hasAdminRole(txCtx, req.RoleIDs)
			if err != nil {
				return err
			}
			if !willBeAdmin {
				cnt, err := s.countActiveAdmins(txCtx)
				if err != nil {
					return err
				}
				if cnt <= 1 {
					return httpx.BadRequestKey("core.user.cannot_remove_last_admin")
				}
			}
		}
		updates := map[string]any{
			"dept_id":  req.DeptID,
			"nickname": req.Nickname,
			"email":    req.Email,
			"phone":    req.Phone,
			"gender":   req.Gender,
			"status":   req.Status,
			"remark":   req.Remark,
		}
		if req.Ext != nil {
			updates["ext"] = model.JSONMap(req.Ext)
		}
		if err := pgdb.DB(txCtx).Model(&model.SysUser{}).Where("id = ?", id).Updates(updates).Error; err != nil {
			return err
		}
		if rolesChanged {
			if err := s.replaceUserRoles(txCtx, id, req.RoleIDs); err != nil {
				return err
			}
		}
		deptChanged := (old.DeptID == nil) != (req.DeptID == nil) || (old.DeptID != nil && req.DeptID != nil && *old.DeptID != *req.DeptID)
		disabled := old.Status == 1 && req.Status != 1
		// 仅在鉴权结果真正变化（角色、部门、停用）时作废旧令牌
		if disabled || rolesChanged || deptChanged {
			return s.bumpTokenVersion(txCtx, id)
		}
		return nil
	})
}

func (s *Service) DeleteUser(ctx context.Context, id uuid.UUID) error {
	if me, ok := auth.FromCtx(ctx); ok && me.UserID == id {
		return httpx.BadRequestKey("core.user.cannot_delete_self")
	}
	if _, err := s.ensureUserManageable(ctx, id); err != nil {
		return err
	}
	isAdmin, err := s.isUserAdmin(ctx, id)
	if err != nil {
		return err
	}
	if isAdmin {
		return httpx.BadRequestKey("core.user.cannot_delete_admin")
	}
	return s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		if err := s.bumpTokenVersion(txCtx, id); err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Where("id = ?", id).Delete(&model.SysUser{}).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Where("user_id = ?", id).Delete(&model.SysUserRole{}).Error
	})
}

func (s *Service) ResetUserPassword(ctx context.Context, id uuid.UUID, newPwd string) error {
	if _, err := s.ensureUserManageable(ctx, id); err != nil {
		return err
	}
	targetIsAdmin, err := s.isUserAdmin(ctx, id)
	if err != nil {
		return err
	}
	if targetIsAdmin {
		if sc, ok := authz.FromCtx(ctx); !ok || !sc.IsAdmin {
			return httpx.ForbiddenKey("core.user.cannot_modify_admin")
		}
	}
	if strings.TrimSpace(newPwd) == "" {
		newPwd = s.GetConfigValue(ctx, "sys.user.initPassword", "Admin@123")
	}
	if len(newPwd) < 6 {
		return httpx.BadRequestKey("core.auth.password_too_short")
	}
	hash, err := auth.HashPassword(newPwd)
	if err != nil {
		return err
	}
	return s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Model(&model.SysUser{}).Where("id = ?", id).Update("password_hash", hash).Error; err != nil {
			return err
		}
		return s.bumpTokenVersion(txCtx, id)
	})
}

func (s *Service) replaceUserRoles(ctx context.Context, userID uuid.UUID, roleIDs []uuid.UUID) error {
	if err := pgdb.DB(ctx).Where("user_id = ?", userID).Delete(&model.SysUserRole{}).Error; err != nil {
		return err
	}
	if len(roleIDs) == 0 {
		return nil
	}
	rows := make([]model.SysUserRole, 0, len(roleIDs))
	seen := make(map[uuid.UUID]bool, len(roleIDs))
	for _, rid := range roleIDs {
		if rid == uuid.Nil || seen[rid] {
			continue
		}
		seen[rid] = true
		rows = append(rows, model.SysUserRole{UserID: userID, RoleID: rid})
	}
	if len(rows) == 0 {
		return nil
	}
	return pgdb.DB(ctx).Create(&rows).Error
}
