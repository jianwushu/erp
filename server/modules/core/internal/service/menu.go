package service

import (
	"context"

	"base-admin/modules/core/model"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

func (s *Service) GetUserMenuTree(ctx context.Context, userID uuid.UUID, isAdmin bool) ([]*model.SysMenu, error) {
	db := pgdb.DB(ctx)
	regMods := s.k.RegisteredModules()

	var menus []model.SysMenu
	q := db.Model(&model.SysMenu{}).Where("status = 1 AND menu_type IN ('D','M') AND module IN ?", regMods).Order("sort ASC, created_at ASC")
	if !isAdmin {
		q = q.Where("id IN (?)",
			db.Table("sys_role_menu rm").
				Select("rm.menu_id").
				Joins("JOIN sys_user_role ur ON ur.role_id = rm.role_id").
				Joins("JOIN sys_role r ON r.id = ur.role_id").
				Where("ur.user_id = ? AND r.status = 1 AND r.deleted_at IS NULL", userID))
	}
	if err := q.Find(&menus).Error; err != nil {
		return nil, err
	}
	menus, err := s.applyMenuFilters(ctx, menus)
	if err != nil {
		return nil, err
	}
	return buildMenuTree(menus), nil
}

func (s *Service) ListMenuTree(ctx context.Context) ([]*model.SysMenu, error) {
	var menus []model.SysMenu
	if err := pgdb.DB(ctx).Where("module IN ?", s.k.RegisteredModules()).Order("sort ASC, created_at ASC").Find(&menus).Error; err != nil {
		return nil, err
	}
	menus, err := s.applyMenuFilters(ctx, menus)
	if err != nil {
		return nil, err
	}
	fillAuditNames(ctx, menus,
		func(m *model.SysMenu) (*uuid.UUID, *uuid.UUID) { return m.CreatedBy, m.UpdatedBy },
		func(m *model.SysMenu, created, updated string) {
			m.CreatedByName = created
			m.UpdatedByName = updated
		})
	return buildMenuTree(menus), nil
}

func (s *Service) applyMenuFilters(ctx context.Context, menus []model.SysMenu) ([]model.SysMenu, error) {
	if len(s.k.Ext.MenuFilter.Items()) == 0 || len(menus) == 0 {
		return menus, nil
	}
	items := make([]ext.MenuItem, len(menus))
	for i, m := range menus {
		items[i] = ext.MenuItem{ID: m.ID, Module: m.Module, Perms: m.Perms}
	}
	var err error
	for _, f := range s.k.Ext.MenuFilter.Items() {
		items, err = f.Value(ctx, items)
		if err != nil {
			return nil, err
		}
	}
	allowed := make(map[uuid.UUID]bool, len(items))
	for _, it := range items {
		allowed[it.ID] = true
	}
	filtered := menus[:0]
	for _, m := range menus {
		if allowed[m.ID] {
			filtered = append(filtered, m)
		}
	}
	return filtered, nil
}

func buildMenuTree(menus []model.SysMenu) []*model.SysMenu {
	nodes := make(map[uuid.UUID]*model.SysMenu, len(menus))
	for i := range menus {
		m := menus[i]
		m.Children = nil
		nodes[m.ID] = &m
	}
	var roots []*model.SysMenu
	for i := range menus {
		n := nodes[menus[i].ID]
		if n.ParentID != nil {
			if p, ok := nodes[*n.ParentID]; ok {
				p.Children = append(p.Children, n)
				continue
			}
		}
		roots = append(roots, n)
	}
	return roots
}

func (s *Service) CreateMenu(ctx context.Context, m *model.SysMenu) error {
	if err := s.ensureGlobalAdminWrite(ctx, "core.menu.forbidden"); err != nil {
		return err
	}
	if m.Module == "" {
		m.Module = "core"
	} else {
		allowed := false
		for _, reg := range s.k.RegisteredModules() {
			if reg == m.Module {
				allowed = true
				break
			}
		}
		if !allowed {
			return httpx.BadRequestKey("core.menu.invalid_params")
		}
	}
	return pgdb.DB(ctx).Create(m).Error
}

func (s *Service) UpdateMenu(ctx context.Context, id uuid.UUID, m *model.SysMenu) error {
	if err := s.ensureGlobalAdminWrite(ctx, "core.menu.forbidden"); err != nil {
		return err
	}
	if m.ParentID != nil && *m.ParentID == id {
		return httpx.BadRequestKey("core.menu.parent_self")
	}
	if m.ParentID != nil {
		var all []model.SysMenu
		if err := pgdb.DB(ctx).Select("id, parent_id").Find(&all).Error; err != nil {
			return err
		}
		parentMap := make(map[uuid.UUID]*uuid.UUID, len(all))
		for i := range all {
			parentMap[all[i].ID] = all[i].ParentID
		}
		cur := m.ParentID
		visited := make(map[uuid.UUID]bool)
		for cur != nil {
			if *cur == id {
				return httpx.BadRequestKey("core.menu.parent_cycle")
			}
			if visited[*cur] {
				break
			}
			visited[*cur] = true
			cur = parentMap[*cur]
		}
	}
	return pgdb.DB(ctx).Model(&model.SysMenu{}).Where("id = ?", id).Updates(map[string]any{
		"parent_id": m.ParentID,
		"menu_type": m.MenuType,
		"name":      m.Name,
		"i18n_key":  m.I18nKey,
		"path":      m.Path,
		"component": m.Component,
		"perms":     m.Perms,
		"icon":      m.Icon,
		"sort":      m.Sort,
		"visible":   m.Visible,
		"status":    m.Status,
	}).Error
}

func (s *Service) DeleteMenu(ctx context.Context, id uuid.UUID) error {
	if err := s.ensureGlobalAdminWrite(ctx, "core.menu.forbidden"); err != nil {
		return err
	}
	var childCnt int64
	if err := pgdb.DB(ctx).Model(&model.SysMenu{}).Where("parent_id = ?", id).Count(&childCnt).Error; err != nil {
		return err
	}
	if childCnt > 0 {
		return httpx.BadRequestKey("core.menu.has_children")
	}
	return s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Where("id = ?", id).Delete(&model.SysMenu{}).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Where("menu_id = ?", id).Delete(&model.SysRoleMenu{}).Error
	})
}
