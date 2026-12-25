package service

import (
	"context"
	"strings"

	"base-admin/modules/core/model"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

func (s *Service) ListDictTypes(ctx context.Context, keyword string) ([]model.SysDictType, error) {
	db := pgdb.DB(ctx).Model(&model.SysDictType{})
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("(name ILIKE ? OR code ILIKE ?)", like, like)
	}
	var list []model.SysDictType
	if err := db.Order("created_at ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	fillAuditNames(ctx, list,
		func(d *model.SysDictType) (*uuid.UUID, *uuid.UUID) { return d.CreatedBy, d.UpdatedBy },
		func(d *model.SysDictType, created, updated string) {
			d.CreatedByName = created
			d.UpdatedByName = updated
		})
	return list, nil
}

func (s *Service) CreateDictType(ctx context.Context, dt *model.SysDictType) error {
	if err := s.ensureGlobalAdminWrite(ctx, "core.dict.forbidden"); err != nil {
		return err
	}
	dt.Code = strings.TrimSpace(dt.Code)
	return pgdb.DB(ctx).Create(dt).Error
}

func (s *Service) UpdateDictType(ctx context.Context, id uuid.UUID, dt *model.SysDictType) error {
	if err := s.ensureGlobalAdminWrite(ctx, "core.dict.forbidden"); err != nil {
		return err
	}
	return s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		var old model.SysDictType
		if err := pgdb.DB(txCtx).Where("id = ?", id).First(&old).Error; err != nil {
			return err
		}
		newCode := strings.TrimSpace(dt.Code)
		if err := pgdb.DB(txCtx).Model(&model.SysDictType{}).Where("id = ?", id).Updates(map[string]any{
			"name":   dt.Name,
			"code":   newCode,
			"status": dt.Status,
			"remark": dt.Remark,
		}).Error; err != nil {
			return err
		}
		if old.Code != newCode {
			return pgdb.DB(txCtx).Model(&model.SysDictData{}).Where("dict_code = ?", old.Code).Update("dict_code", newCode).Error
		}
		return nil
	})
}

func (s *Service) DeleteDictType(ctx context.Context, id uuid.UUID) error {
	if err := s.ensureGlobalAdminWrite(ctx, "core.dict.forbidden"); err != nil {
		return err
	}
	var old model.SysDictType
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&old).Error; err != nil {
		return err
	}
	return s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Where("id = ?", id).Delete(&model.SysDictType{}).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Where("dict_code = ?", old.Code).Delete(&model.SysDictData{}).Error
	})
}

func (s *Service) ListDictData(ctx context.Context, dictCode string, onlyEnabled bool) ([]model.SysDictData, error) {
	db := pgdb.DB(ctx).Model(&model.SysDictData{}).Where("dict_code = ?", dictCode)
	if onlyEnabled {
		db = db.Where("status = 1")
	}
	var list []model.SysDictData
	if err := db.Order("sort ASC, created_at ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	if !onlyEnabled {
		fillAuditNames(ctx, list,
			func(d *model.SysDictData) (*uuid.UUID, *uuid.UUID) { return d.CreatedBy, d.UpdatedBy },
			func(d *model.SysDictData, created, updated string) {
				d.CreatedByName = created
				d.UpdatedByName = updated
			})
	}
	return list, nil
}

func (s *Service) CreateDictData(ctx context.Context, dd *model.SysDictData) error {
	if err := s.ensureGlobalAdminWrite(ctx, "core.dict.forbidden"); err != nil {
		return err
	}
	if dd.LabelI18n == nil {
		dd.LabelI18n = model.I18nMap{}
	}
	return pgdb.DB(ctx).Create(dd).Error
}

func (s *Service) UpdateDictData(ctx context.Context, id uuid.UUID, dd *model.SysDictData) error {
	if err := s.ensureGlobalAdminWrite(ctx, "core.dict.forbidden"); err != nil {
		return err
	}
	if dd.LabelI18n == nil {
		dd.LabelI18n = model.I18nMap{}
	}
	return pgdb.DB(ctx).Model(&model.SysDictData{}).Where("id = ?", id).Updates(map[string]any{
		"label":      dd.Label,
		"label_i18n": dd.LabelI18n,
		"value":      dd.Value,
		"tag_type":   dd.TagType,
		"sort":       dd.Sort,
		"status":     dd.Status,
		"remark":     dd.Remark,
	}).Error
}

func (s *Service) DeleteDictData(ctx context.Context, id uuid.UUID) error {
	if err := s.ensureGlobalAdminWrite(ctx, "core.dict.forbidden"); err != nil {
		return err
	}
	return pgdb.DB(ctx).Where("id = ?", id).Delete(&model.SysDictData{}).Error
}
