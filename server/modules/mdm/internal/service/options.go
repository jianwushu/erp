package service

import (
	"context"
	"strings"

	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/mdm/model"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

const (
	defaultItemOptionLimit = 200
	maxItemOptionLimit     = 500
)

// ListActiveItems 返回启用中的物料精简只读选项（不含价格/成本等敏感列）。
func (s *Service) ListActiveItems(ctx context.Context, keyword string, limit int) ([]mdmapi.ItemOption, error) {
	if limit <= 0 {
		limit = defaultItemOptionLimit
	} else if limit > maxItemOptionLimit {
		limit = maxItemOptionLimit
	}
	db := pgdb.DB(ctx).Model(&model.Item{}).Where("status = ?", "active")
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("item_code ILIKE ? OR item_name ILIKE ? OR spec ILIKE ?", like, like, like)
	}
	var rows []model.Item
	if err := db.Select("id", "item_code", "item_name", "spec", "model", "item_type", "supply_type", "category_id", "base_unit_id", "track_mode", "default_wh_id").
		Order("item_code ASC").
		Limit(limit).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]mdmapi.ItemOption, 0, len(rows))
	for _, r := range rows {
		out = append(out, mdmapi.ItemOption{
			ID:          r.ID,
			ItemCode:    r.ItemCode,
			ItemName:    r.ItemName,
			Spec:        r.Spec,
			Model:       r.Model,
			ItemType:    r.ItemType,
			SupplyType:  r.SupplyType,
			CategoryID:  r.CategoryID,
			BaseUnitID:  r.BaseUnitID,
			TrackMode:   r.TrackMode,
			DefaultWhID: r.DefaultWhID,
		})
	}
	return out, nil
}

// ListActiveCategories 返回启用中的物料分类精简只读选项。
func (s *Service) ListActiveCategories(ctx context.Context) ([]mdmapi.CategoryOption, error) {
	var rows []model.Category
	if err := pgdb.DB(ctx).Model(&model.Category{}).
		Select("id", "parent_id", "cat_code", "cat_name", "sort").
		Where("status = ?", "active").
		Order("sort ASC, cat_code ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]mdmapi.CategoryOption, 0, len(rows))
	for _, r := range rows {
		out = append(out, mdmapi.CategoryOption{
			ID:       r.ID,
			ParentID: r.ParentID,
			CatCode:  r.CatCode,
			CatName:  r.CatName,
		})
	}
	return out, nil
}

// ListActiveLocations 返回启用中的库位精简只读选项（强制应用 L4 仓库数据权限过滤）。
func (s *Service) ListActiveLocations(ctx context.Context, warehouseID *uuid.UUID) ([]mdmapi.LocationOption, error) {
	db := pgdb.DB(ctx).Model(&model.Location{}).
		Select("id", "warehouse_id", "loc_code", "loc_name").
		Where("status = ?", "active")
	if warehouseID != nil && *warehouseID != uuid.Nil {
		allowed, err := s.AllowsWarehouse(ctx, *warehouseID)
		if err != nil {
			return nil, err
		}
		if !allowed {
			return []mdmapi.LocationOption{}, nil
		}
		db = db.Where("warehouse_id = ?", *warehouseID)
	} else {
		var err error
		db, err = s.ApplyWarehouseScope(ctx, db, "warehouse_id")
		if err != nil {
			return nil, err
		}
	}
	var rows []model.Location
	if err := db.Order("loc_code ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]mdmapi.LocationOption, 0, len(rows))
	for _, r := range rows {
		out = append(out, mdmapi.LocationOption{
			ID:          r.ID,
			WarehouseID: r.WarehouseID,
			LocCode:     r.LocCode,
			LocName:     r.LocName,
		})
	}
	return out, nil
}
