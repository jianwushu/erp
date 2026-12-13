package service

import (
	"context"
	"errors"

	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/mdm/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ListMrpWarehouses 查询启用且参与 MRP 运算的仓库列表。
func (s *Service) ListMrpWarehouses(ctx context.Context) ([]mdmapi.WarehouseInfo, error) {
	var rows []model.Warehouse
	if err := pgdb.DB(ctx).
		Where("status = ? AND is_mrp_included = ?", "active", true).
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
			IsMrpIncluded:  w.IsMrpIncluded,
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
		Where("bom_item_id IN ?", ids).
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

// ListActiveBomEdges 返回租户内全部已审核 BOM 的父子物料关系边（供 MRP 计算低层码 LLC）。
func (s *Service) ListActiveBomEdges(ctx context.Context) ([]mdmapi.BomEdge, error) {
	var boms []model.Bom
	if err := pgdb.DB(ctx).
		Where("doc_status = ?", docstate.Approved).
		Order("is_default DESC, updated_at DESC").
		Find(&boms).Error; err != nil {
		return nil, err
	}
	if len(boms) == 0 {
		return nil, nil
	}
	// 每个父物料取主/默认 BOM 的边集合（避免多版本噪音），同时兼顾明确存在的 BOM 边
	bomParent := make(map[uuid.UUID]uuid.UUID, len(boms))
	bomIDs := make([]uuid.UUID, 0, len(boms))
	seenParent := make(map[uuid.UUID]bool, len(boms))
	for _, b := range boms {
		if seenParent[b.ParentItemID] {
			continue
		}
		seenParent[b.ParentItemID] = true
		bomParent[b.ID] = b.ParentItemID
		bomIDs = append(bomIDs, b.ID)
	}
	var items []model.BomItem
	if err := pgdb.DB(ctx).Where("bom_id IN ?", bomIDs).Find(&items).Error; err != nil {
		return nil, err
	}
	edges := make([]mdmapi.BomEdge, 0, len(items))
	for _, it := range items {
		edges = append(edges, mdmapi.BomEdge{
			BomID:        it.BomID,
			ParentItemID: bomParent[it.BomID],
			ChildItemID:  it.ChildItemID,
		})
	}
	return edges, nil
}
