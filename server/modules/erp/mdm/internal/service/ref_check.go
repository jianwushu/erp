package service

import (
	"context"
	"fmt"

	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/mdm/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

// RegisterRefChecker 注册下游业务模块的基础资料引用检查器。
func (s *Service) RegisterRefChecker(name string, fn mdmapi.RefChecker) {
	if name == "" || fn == nil {
		return
	}
	s.refMu.Lock()
	defer s.refMu.Unlock()
	if s.refCheckers == nil {
		s.refCheckers = make(map[string]mdmapi.RefChecker)
	}
	s.refCheckers[name] = fn
}

func (s *Service) snapshotRefCheckers() []mdmapi.RefChecker {
	s.refMu.RLock()
	defer s.refMu.RUnlock()
	out := make([]mdmapi.RefChecker, 0, len(s.refCheckers))
	for _, fn := range s.refCheckers {
		out = append(out, fn)
	}
	return out
}

func (s *Service) checkExternalRefs(ctx context.Context, entity mdmapi.RefEntityType, id uuid.UUID) (mdmapi.RefCheckResult, error) {
	var merged mdmapi.RefCheckResult
	for _, fn := range s.snapshotRefCheckers() {
		res, err := fn(ctx, entity, id)
		if err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if res.Active {
			merged.Active = true
			merged.Used = true
			if res.Reason != "" {
				merged.Reason = res.Reason
			}
			// 已经明确存在在途引用，直接短路返回
			return merged, nil
		}
		if res.Used && !merged.Used {
			merged.Used = true
			merged.Reason = res.Reason
		}
	}
	return merged, nil
}

func (s *Service) guardDelete(ctx context.Context, entity mdmapi.RefEntityType, id uuid.UUID, label string) error {
	res, err := s.checkExternalRefs(ctx, entity, id)
	if err != nil {
		return err
	}
	if res.Used {
		reason := res.Reason
		if reason == "" {
			reason = "存在业务引用"
		}
		return httpx.BadRequest(fmt.Sprintf("该%s已有业务记录（%s），禁止删除，请改为停用", label, reason))
	}
	return nil
}

func (s *Service) guardDeactivate(ctx context.Context, entity mdmapi.RefEntityType, id uuid.UUID, label string) error {
	res, err := s.checkExternalRefs(ctx, entity, id)
	if err != nil {
		return err
	}
	if res.Active {
		reason := res.Reason
		if reason == "" {
			reason = "存在在途单据或库存"
		}
		return httpx.BadRequest(fmt.Sprintf("该%s%s，请先处理后再停用", label, reason))
	}
	return nil
}

func (s *Service) guardItemKeyAttrChange(ctx context.Context, id uuid.UUID, attrLabel string) error {
	if used, reason, err := s.checkItemInternalRefs(ctx, id); err != nil {
		return err
	} else if used {
		return httpx.BadRequest(fmt.Sprintf("该物料已被%s引用，禁止修改%s", reason, attrLabel))
	}
	res, err := s.checkExternalRefs(ctx, mdmapi.RefEntityItem, id)
	if err != nil {
		return err
	}
	if res.Used {
		reason := res.Reason
		if reason == "" {
			reason = "业务单据或库存"
		}
		return httpx.BadRequest(fmt.Sprintf("该物料已有%s记录，禁止修改%s", reason, attrLabel))
	}
	return nil
}

func (s *Service) checkItemInternalRefs(ctx context.Context, itemID uuid.UUID) (bool, string, error) {
	db := pgdb.DB(ctx)
	var cnt int64
	if err := db.Model(&model.Bom{}).Where("parent_item_id = ?", itemID).Limit(1).Count(&cnt).Error; err != nil {
		return false, "", err
	}
	if cnt > 0 {
		return true, "BOM 父件", nil
	}
	if err := db.Model(&model.BomItem{}).Where("child_item_id = ?", itemID).Limit(1).Count(&cnt).Error; err != nil {
		return false, "", err
	}
	if cnt > 0 {
		return true, "BOM 子件", nil
	}
	if err := db.Model(&model.BomSubstitute{}).Where("sub_item_id = ?", itemID).Limit(1).Count(&cnt).Error; err != nil {
		return false, "", err
	}
	if cnt > 0 {
		return true, "BOM 替代料", nil
	}
	return false, "", nil
}
