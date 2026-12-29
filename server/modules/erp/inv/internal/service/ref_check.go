package service

import (
	"context"

	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/inv/model"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

// CheckMDMRef 向 mdm 注册的库存引用检查回调：
// 1. 现存/预留/在途任一非零 -> Active=true, Used=true（禁止删除且禁止停用）
// 2. 存在历史库存流水 -> Used=true（禁止删除/改关键属性，允许停用）
func (s *Service) CheckMDMRef(ctx context.Context, entity mdmapi.RefEntityType, id uuid.UUID) (mdmapi.RefCheckResult, error) {
	db := pgdb.DB(ctx)
	var cnt int64
	switch entity {
	case mdmapi.RefEntityItem:
		if err := db.Model(&model.InvStock{}).
			Where("item_id = ? AND (on_hand_qty <> 0 OR reserved_qty <> 0 OR in_transit_qty <> 0)", id).
			Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Active: true, Reason: "存在现存/预留/在途库存"}, nil
		}
		if err := db.Model(&model.InvLedger{}).Where("item_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Reason: "存在库存流水记录"}, nil
		}
	case mdmapi.RefEntityWarehouse:
		if err := db.Model(&model.InvStock{}).
			Where("warehouse_id = ? AND (on_hand_qty <> 0 OR reserved_qty <> 0 OR in_transit_qty <> 0)", id).
			Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Active: true, Reason: "存在现存/预留/在途库存"}, nil
		}
		if err := db.Model(&model.InvLedger{}).Where("warehouse_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Reason: "存在库存流水记录"}, nil
		}
	case mdmapi.RefEntityLocation:
		if err := db.Model(&model.InvStock{}).
			Where("location_id = ? AND (on_hand_qty <> 0 OR reserved_qty <> 0 OR in_transit_qty <> 0)", id).
			Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Active: true, Reason: "存在现存/预留/在途库存"}, nil
		}
		if err := db.Model(&model.InvLedger{}).Where("location_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Reason: "存在库存流水记录"}, nil
		}
	}
	return mdmapi.RefCheckResult{}, nil
}
