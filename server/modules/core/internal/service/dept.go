package service

import (
	"context"

	"base-admin/modules/core/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

func (s *Service) ListDeptTree(ctx context.Context) ([]*model.SysDept, error) {
	var depts []model.SysDept
	if err := pgdb.DB(ctx).Order("sort ASC, created_at ASC").Find(&depts).Error; err != nil {
		return nil, err
	}
	nodes := make(map[uuid.UUID]*model.SysDept, len(depts))
	for i := range depts {
		d := depts[i]
		d.Children = nil
		nodes[d.ID] = &d
	}
	var roots []*model.SysDept
	for i := range depts {
		n := nodes[depts[i].ID]
		if n.ParentID != nil {
			if p, ok := nodes[*n.ParentID]; ok {
				p.Children = append(p.Children, n)
				continue
			}
		}
		roots = append(roots, n)
	}
	if len(nodes) > 0 {
		ids := make([]*uuid.UUID, 0, len(nodes)*2)
		for _, n := range nodes {
			ids = append(ids, n.CreatedBy, n.UpdatedBy)
		}
		names := ResolveUserNames(ctx, ids...)
		for _, n := range nodes {
			n.CreatedByName = AuditName(names, n.CreatedBy)
			n.UpdatedByName = AuditName(names, n.UpdatedBy)
		}
	}
	return roots, nil
}

func (s *Service) CreateDept(ctx context.Context, d *model.SysDept) error {
	ancestors := model.UUIDArray{}
	if d.ParentID != nil && *d.ParentID != uuid.Nil {
		var parent model.SysDept
		if err := pgdb.DB(ctx).Where("id = ?", *d.ParentID).First(&parent).Error; err != nil {
			return httpx.BadRequestKey("core.dept.parent_not_found")
		}
		ancestors = append(append(model.UUIDArray{}, parent.Ancestors...), parent.ID)
	}
	d.Ancestors = ancestors
	return pgdb.DB(ctx).Create(d).Error
}

func (s *Service) UpdateDept(ctx context.Context, id uuid.UUID, d *model.SysDept) error {
	if d.ParentID != nil && *d.ParentID == id {
		return httpx.BadRequestKey("core.dept.parent_self")
	}
	return s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		var old model.SysDept
		if err := pgdb.DB(txCtx).Where("id = ?", id).First(&old).Error; err != nil {
			return err
		}
		newAncestors := model.UUIDArray{}
		if d.ParentID != nil && *d.ParentID != uuid.Nil {
			var parent model.SysDept
			if err := pgdb.DB(txCtx).Where("id = ?", *d.ParentID).First(&parent).Error; err != nil {
				return httpx.BadRequestKey("core.dept.parent_not_found")
			}
			for _, a := range parent.Ancestors {
				if a == id {
					return httpx.BadRequestKey("core.dept.parent_descendant")
				}
			}
			newAncestors = append(append(model.UUIDArray{}, parent.Ancestors...), parent.ID)
		}
		if err := pgdb.DB(txCtx).Model(&model.SysDept{}).Where("id = ?", id).Updates(map[string]any{
			"parent_id": d.ParentID,
			"ancestors": newAncestors,
			"name":      d.Name,
			"sort":      d.Sort,
			"leader":    d.Leader,
			"phone":     d.Phone,
			"email":     d.Email,
			"status":    d.Status,
		}).Error; err != nil {
			return err
		}

		if !sameUUIDPtr(old.ParentID, d.ParentID) {
			var children []model.SysDept
			if err := pgdb.DB(txCtx).Where("ancestors @> ARRAY[?::uuid]", id).Find(&children).Error; err != nil {
				return err
			}
			for _, child := range children {
				idx := -1
				for i, a := range child.Ancestors {
					if a == id {
						idx = i
						break
					}
				}
				if idx >= 0 {
					updated := append(append(model.UUIDArray{}, newAncestors...), child.Ancestors[idx:]...)
					if err := pgdb.DB(txCtx).Model(&model.SysDept{}).Where("id = ?", child.ID).Update("ancestors", updated).Error; err != nil {
						return err
					}
				}
			}
		}
		return nil
	})
}

func (s *Service) DeleteDept(ctx context.Context, id uuid.UUID) error {
	var childCnt int64
	if err := pgdb.DB(ctx).Model(&model.SysDept{}).Where("parent_id = ?", id).Count(&childCnt).Error; err != nil {
		return err
	}
	if childCnt > 0 {
		return httpx.BadRequestKey("core.dept.has_children")
	}
	var userCnt int64
	if err := pgdb.DB(ctx).Model(&model.SysUser{}).Where("dept_id = ?", id).Count(&userCnt).Error; err != nil {
		return err
	}
	if userCnt > 0 {
		return httpx.BadRequestKey("core.dept.has_users")
	}
	return pgdb.DB(ctx).Where("id = ?", id).Delete(&model.SysDept{}).Error
}

func sameUUIDPtr(a, b *uuid.UUID) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}
