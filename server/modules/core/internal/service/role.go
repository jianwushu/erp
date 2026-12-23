package service

import (
	"context"
	"regexp"
	"strings"

	coreapi "base-admin/modules/core/api"
	"base-admin/modules/core/model"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

var roleCodeRegexp = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func validateRoleCode(raw string, checkFormat bool) (string, error) {
	code := strings.TrimSpace(raw)
	if code == "" {
		return "", httpx.BadRequestKey("core.role.code_invalid")
	}
	if code == coreapi.RoleCodeSuperAdmin {
		return "", httpx.BadRequestKey("core.role.code_reserved")
	}
	if checkFormat && !roleCodeRegexp.MatchString(code) {
		return "", httpx.BadRequestKey("core.role.code_invalid")
	}
	return code, nil
}

type SaveRoleReq struct {
	Name      string      `json:"name" binding:"required"`
	Code      string      `json:"code" binding:"required"`
	Sort      int         `json:"sort"`
	DataScope int16       `json:"dataScope"`
	Status    int16       `json:"status"`
	Remark    string      `json:"remark"`
	MenuIDs   []uuid.UUID `json:"menuIds"`
	DeptIDs   []uuid.UUID `json:"deptIds"`
}

func (s *Service) ListRoles(ctx context.Context, keyword string) ([]model.SysRole, error) {
	db := pgdb.DB(ctx).Model(&model.SysRole{})
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("(name ILIKE ? OR code ILIKE ?)", like, like)
	}
	var list []model.SysRole
	if err := db.Order("sort ASC, created_at ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	if len(list) > 0 {
		rids := make([]uuid.UUID, len(list))
		for i, r := range list {
			rids[i] = r.ID
		}
		var rms []model.SysRoleMenu
		_ = pgdb.DB(ctx).Where("role_id IN ?", rids).Find(&rms).Error
		rmMap := make(map[uuid.UUID][]uuid.UUID)
		for _, rm := range rms {
			rmMap[rm.RoleID] = append(rmMap[rm.RoleID], rm.MenuID)
		}
		var rds []model.SysRoleDept
		_ = pgdb.DB(ctx).Where("role_id IN ?", rids).Find(&rds).Error
		rdMap := make(map[uuid.UUID][]uuid.UUID)
		for _, rd := range rds {
			rdMap[rd.RoleID] = append(rdMap[rd.RoleID], rd.DeptID)
		}
		for i := range list {
			list[i].MenuIDs = rmMap[list[i].ID]
			list[i].DeptIDs = rdMap[list[i].ID]
		}
	}
	return list, nil
}

func (s *Service) CreateRole(ctx context.Context, req SaveRoleReq) (*model.SysRole, error) {
	code, err := validateRoleCode(req.Code, true)
	if err != nil {
		return nil, err
	}
	if req.DataScope == 0 {
		req.DataScope = authz.ScopeSelfOnly
	}
	role := &model.SysRole{
		Name:      req.Name,
		Code:      code,
		Sort:      req.Sort,
		DataScope: req.DataScope,
		Status:    req.Status,
		Remark:    req.Remark,
	}
	err = s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Create(role).Error; err != nil {
			return err
		}
		if err := s.replaceRoleMenus(txCtx, role.ID, req.MenuIDs); err != nil {
			return err
		}
		return s.replaceRoleDepts(txCtx, role.ID, req.DeptIDs)
	})
	return role, err
}

func (s *Service) UpdateRole(ctx context.Context, id uuid.UUID, req SaveRoleReq) error {
	return s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		var old model.SysRole
		if err := pgdb.DB(txCtx).Where("id = ?", id).First(&old).Error; err != nil {
			return err
		}
		if old.IsBuiltin && old.Code == coreapi.RoleCodeSuperAdmin {
			return httpx.BadRequestKey("core.role.builtin_readonly")
		}
		trimmedCode := strings.TrimSpace(req.Code)
		if old.IsBuiltin && old.Code != trimmedCode {
			return httpx.BadRequestKey("core.role.builtin_readonly")
		}
		code, err := validateRoleCode(trimmedCode, trimmedCode != old.Code)
		if err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Model(&model.SysRole{}).Where("id = ?", id).Updates(map[string]any{
			"name":       req.Name,
			"code":       code,
			"sort":       req.Sort,
			"data_scope": req.DataScope,
			"status":     req.Status,
			"remark":     req.Remark,
		}).Error; err != nil {
			return err
		}

		var curMenuIDs []uuid.UUID
		if err := pgdb.DB(txCtx).Model(&model.SysRoleMenu{}).Where("role_id = ?", id).Pluck("menu_id", &curMenuIDs).Error; err != nil {
			return err
		}
		var curDeptIDs []uuid.UUID
		if err := pgdb.DB(txCtx).Model(&model.SysRoleDept{}).Where("role_id = ?", id).Pluck("dept_id", &curDeptIDs).Error; err != nil {
			return err
		}
		menusChanged := !sameUUIDSet(curMenuIDs, req.MenuIDs)
		deptsChanged := !sameUUIDSet(curDeptIDs, req.DeptIDs)

		if menusChanged {
			if err := s.replaceRoleMenus(txCtx, id, req.MenuIDs); err != nil {
				return err
			}
		}
		if deptsChanged {
			if err := s.replaceRoleDepts(txCtx, id, req.DeptIDs); err != nil {
				return err
			}
		}

		// 仅名称、编码、排序、备注等展示性字段变化时不影响鉴权，无需作废用户令牌
		permChanged := menusChanged || deptsChanged || old.DataScope != req.DataScope || old.Status != req.Status
		if !permChanged {
			return nil
		}
		var userIDs []uuid.UUID
		if err := pgdb.DB(txCtx).Model(&model.SysUserRole{}).Where("role_id = ?", id).Pluck("user_id", &userIDs).Error; err != nil {
			return err
		}
		for _, uid := range userIDs {
			if err := s.bumpTokenVersion(txCtx, uid); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) DeleteRole(ctx context.Context, id uuid.UUID) error {
	var old model.SysRole
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&old).Error; err != nil {
		return err
	}
	if old.IsBuiltin {
		return httpx.BadRequestKey("core.role.builtin_undeletable")
	}
	return s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Where("id = ?", id).Delete(&model.SysRole{}).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Where("role_id = ?", id).Delete(&model.SysRoleMenu{}).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Where("role_id = ?", id).Delete(&model.SysRoleDept{}).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Where("role_id = ?", id).Delete(&model.SysUserRole{}).Error
	})
}

func (s *Service) replaceRoleMenus(ctx context.Context, roleID uuid.UUID, menuIDs []uuid.UUID) error {
	if err := pgdb.DB(ctx).Where("role_id = ?", roleID).Delete(&model.SysRoleMenu{}).Error; err != nil {
		return err
	}
	if len(menuIDs) == 0 {
		return nil
	}
	rows := make([]model.SysRoleMenu, 0, len(menuIDs))
	seen := make(map[uuid.UUID]bool, len(menuIDs))
	for _, mid := range menuIDs {
		if mid == uuid.Nil || seen[mid] {
			continue
		}
		seen[mid] = true
		rows = append(rows, model.SysRoleMenu{RoleID: roleID, MenuID: mid})
	}
	if len(rows) == 0 {
		return nil
	}
	return pgdb.DB(ctx).Create(&rows).Error
}

func (s *Service) replaceRoleDepts(ctx context.Context, roleID uuid.UUID, deptIDs []uuid.UUID) error {
	if err := pgdb.DB(ctx).Where("role_id = ?", roleID).Delete(&model.SysRoleDept{}).Error; err != nil {
		return err
	}
	if len(deptIDs) == 0 {
		return nil
	}
	rows := make([]model.SysRoleDept, 0, len(deptIDs))
	seen := make(map[uuid.UUID]bool, len(deptIDs))
	for _, did := range deptIDs {
		if did == uuid.Nil || seen[did] {
			continue
		}
		seen[did] = true
		rows = append(rows, model.SysRoleDept{RoleID: roleID, DeptID: did})
	}
	if len(rows) == 0 {
		return nil
	}
	return pgdb.DB(ctx).Create(&rows).Error
}
