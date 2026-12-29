package service

import (
	"context"
	"errors"

	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/mdm/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ListActiveWarehouses 查询当前用户有权访问且启用状态的仓库列表。
func (s *Service) ListActiveWarehouses(ctx context.Context) ([]mdmapi.WarehouseInfo, error) {
	db, err := s.ApplyWarehouseScope(ctx, pgdb.DB(ctx).Model(&model.Warehouse{}), "id")
	if err != nil {
		return nil, err
	}
	var rows []model.Warehouse
	if err := db.
		Where("status = ?", "active").
		Order("wh_code ASC, created_at ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]mdmapi.WarehouseInfo, 0, len(rows))
	for _, w := range rows {
		out = append(out, mdmapi.WarehouseInfo{
			ID:             w.ID,
			WhCode:         w.WhCode,
			WhName:         w.WhName,
			WhType:         w.WhType,
			ManagerID:      w.ManagerID,
			AllowNegative:  w.AllowNegative,
			EnableLocation: w.EnableLocation,
			Status:         w.Status,
		})
	}
	return out, nil
}

func toBomSummary(b *model.Bom) *mdmapi.BomSummary {
	if b == nil {
		return nil
	}
	return &mdmapi.BomSummary{
		ID:           b.ID,
		BomCode:      b.BomCode,
		ParentItemID: b.ParentItemID,
		BomName:      b.BomName,
		BomType:      b.BomType,
		Version:      b.Version,
		IsDefault:    b.IsDefault,
		BaseQty:      b.BaseQty,
		DocStatus:    b.DocStatus,
		CoverFileID:  b.CoverFileID,
	}
}

// GetBomSummary 按 ID 获取 BOM 头部摘要。
func (s *Service) GetBomSummary(ctx context.Context, bomID uuid.UUID) (*mdmapi.BomSummary, error) {
	var b model.Bom
	if err := pgdb.DB(ctx).Where("id = ?", bomID).First(&b).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return toBomSummary(&b), nil
}

// GetDefaultBom 获取成品默认有效 BOM（优先 is_default=true 且已审核，其次最新已审核 BOM）。
func (s *Service) GetDefaultBom(ctx context.Context, parentItemID uuid.UUID) (*mdmapi.BomSummary, error) {
	var b model.Bom
	err := pgdb.DB(ctx).
		Where("parent_item_id = ? AND doc_status = ?", parentItemID, docstate.Approved).
		Order("is_default DESC, updated_at DESC").
		First(&b).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return toBomSummary(&b), nil
}

// ListBomSubstitutes 批量查询 BOM 子件行对应的替代料列表（按 priority 升序）。
func (s *Service) ListBomSubstitutes(ctx context.Context, bomItemIDs []uuid.UUID) (map[uuid.UUID][]mdmapi.BomSubstituteInfo, error) {
	ids := UniqueUUIDs(bomItemIDs)
	out := make(map[uuid.UUID][]mdmapi.BomSubstituteInfo, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var subs []model.BomSubstitute
	if err := pgdb.DB(ctx).
		Where("bom_item_id IN ? AND status = ?", ids, "active").
		Order("priority ASC, created_at ASC").
		Find(&subs).Error; err != nil {
		return nil, err
	}
	subItemIDs := make([]uuid.UUID, 0, len(subs))
	for _, sub := range subs {
		subItemIDs = append(subItemIDs, sub.SubItemID)
	}
	itemMap, err := s.GetItems(ctx, subItemIDs)
	if err != nil {
		return nil, err
	}
	for _, sub := range subs {
		info := itemMap[sub.SubItemID]
		out[sub.BomItemID] = append(out[sub.BomItemID], mdmapi.BomSubstituteInfo{
			ID:             sub.ID,
			BomID:          sub.BomID,
			BomItemID:      sub.BomItemID,
			SubItemID:      sub.SubItemID,
			SubItemCode:    info.ItemCode,
			SubItemName:    info.ItemName,
			SubSpec:        info.Spec,
			SubUnitID:      info.BaseUnitID,
			SubUnitName:    info.BaseUnitName,
			ConversionRate: sub.ConversionRate,
			Priority:       sub.Priority,
			Remark:         sub.Remark,
		})
	}
	return out, nil
}
