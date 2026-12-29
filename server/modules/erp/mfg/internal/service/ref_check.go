package service

import (
	"context"

	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/mfg/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
)

// CheckMDMRef 向 mdm 注册的生产模块引用检查回调。
func (s *Service) CheckMDMRef(ctx context.Context, entity mdmapi.RefEntityType, id uuid.UUID) (mdmapi.RefCheckResult, error) {
	db := pgdb.DB(ctx)
	var cnt int64
	switch entity {
	case mdmapi.RefEntityItem:
		if err := db.Model(&model.MfgOrder{}).
			Where("item_id = ? AND doc_status <> ? AND mfg_status <> ?", id, docstate.Voided, docstate.MfgClosed).
			Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Active: true, Reason: "存在未结案生产订单"}, nil
		}
		if err := db.Model(&model.MfgOrderBom{}).
			Joins("JOIN mfg_order o ON o.id = mfg_order_bom.order_id AND o.deleted_at IS NULL").
			Where("mfg_order_bom.child_item_id = ? AND o.doc_status <> ? AND o.mfg_status <> ?",
				id, docstate.Voided, docstate.MfgClosed).
			Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Active: true, Reason: "存在未结案生产订单用料"}, nil
		}
		if err := db.Model(&model.MfgOrder{}).Where("item_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Reason: "存在历史生产订单"}, nil
		}
		if err := db.Model(&model.MfgOrderBom{}).Where("child_item_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Reason: "存在历史生产用料记录"}, nil
		}
	case mdmapi.RefEntityBom:
		if err := db.Model(&model.MfgOrder{}).
			Where("bom_id = ? AND doc_status <> ? AND mfg_status <> ?", id, docstate.Voided, docstate.MfgClosed).
			Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Active: true, Reason: "正被未结案生产订单引用"}, nil
		}
		if err := db.Model(&model.MfgOrder{}).Where("bom_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Reason: "存在历史生产订单引用"}, nil
		}
	case mdmapi.RefEntityWarehouse:
		if err := db.Model(&model.MfgOrder{}).
			Where("target_wh_id = ? AND doc_status <> ? AND mfg_status <> ?", id, docstate.Voided, docstate.MfgClosed).
			Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Active: true, Reason: "存在未结案生产订单"}, nil
		}
		if err := db.Model(&model.MfgOrder{}).Where("target_wh_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Reason: "存在历史生产订单"}, nil
		}
	}
	return mdmapi.RefCheckResult{}, nil
}
