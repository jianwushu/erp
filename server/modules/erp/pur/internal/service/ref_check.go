package service

import (
	"context"

	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/pur/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
)

// CheckMDMRef 向 mdm 注册的采购模块引用检查回调。
func (s *Service) CheckMDMRef(ctx context.Context, entity mdmapi.RefEntityType, id uuid.UUID) (mdmapi.RefCheckResult, error) {
	db := pgdb.DB(ctx)
	var cnt int64
	switch entity {
	case mdmapi.RefEntityItem:
		// 在途采购订单（未作废、未关闭且未执行完毕）
		if err := db.Model(&model.PurOrderItem{}).
			Joins("JOIN pur_order o ON o.id = pur_order_item.order_id AND o.deleted_at IS NULL").
			Where("pur_order_item.item_id = ? AND o.doc_status <> ? AND o.closed = FALSE AND o.exec_status <> ?",
				id, docstate.Voided, docstate.ExecDone).
			Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Active: true, Reason: "存在在途采购订单"}, nil
		}
		if err := db.Model(&model.PurOrderItem{}).Where("item_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Reason: "存在历史采购订单"}, nil
		}
		if err := db.Model(&model.PurReceiptItem{}).Where("item_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Reason: "存在历史采购入库单"}, nil
		}
		if err := db.Model(&model.PurRequisitionItem{}).Where("item_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Reason: "存在历史采购申请"}, nil
		}
	case mdmapi.RefEntitySupplier:
		if err := db.Model(&model.PurOrder{}).
			Where("supplier_id = ? AND doc_status <> ? AND closed = FALSE AND exec_status <> ?",
				id, docstate.Voided, docstate.ExecDone).
			Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Active: true, Reason: "存在在途采购订单"}, nil
		}
		if err := db.Model(&model.PurOrder{}).Where("supplier_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Reason: "存在历史采购订单"}, nil
		}
		if err := db.Model(&model.PurReceipt{}).Where("supplier_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Reason: "存在历史采购入库单"}, nil
		}
	case mdmapi.RefEntityWarehouse:
		if err := db.Model(&model.PurReceipt{}).
			Where("warehouse_id = ? AND doc_status IN ?", id, []string{docstate.Draft, docstate.Pending}).
			Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Active: true, Reason: "存在未审核采购入库单"}, nil
		}
		if err := db.Model(&model.PurReceipt{}).Where("warehouse_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Reason: "存在历史采购入库单"}, nil
		}
	}
	return mdmapi.RefCheckResult{}, nil
}
