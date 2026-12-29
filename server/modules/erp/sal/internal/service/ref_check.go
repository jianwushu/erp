package service

import (
	"context"

	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/sal/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
)

// CheckMDMRef 向 mdm 注册的销售模块引用检查回调。
func (s *Service) CheckMDMRef(ctx context.Context, entity mdmapi.RefEntityType, id uuid.UUID) (mdmapi.RefCheckResult, error) {
	db := pgdb.DB(ctx)
	var cnt int64
	switch entity {
	case mdmapi.RefEntityItem:
		if err := db.Model(&model.SalOrderItem{}).
			Joins("JOIN sal_order o ON o.id = sal_order_item.order_id AND o.deleted_at IS NULL").
			Where("sal_order_item.item_id = ? AND o.doc_status <> ? AND o.closed = FALSE AND o.exec_status <> ?",
				id, docstate.Voided, docstate.ExecDone).
			Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Active: true, Reason: "存在在途销售订单"}, nil
		}
		if err := db.Model(&model.SalOrderItem{}).Where("item_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Reason: "存在历史销售订单"}, nil
		}
		if err := db.Model(&model.SalOutboundItem{}).Where("item_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Reason: "存在历史销售出库单"}, nil
		}
	case mdmapi.RefEntityCustomer:
		if err := db.Model(&model.SalOrder{}).
			Where("customer_id = ? AND doc_status <> ? AND closed = FALSE AND exec_status <> ?",
				id, docstate.Voided, docstate.ExecDone).
			Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Active: true, Reason: "存在在途销售订单"}, nil
		}
		if err := db.Model(&model.SalOrder{}).Where("customer_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Reason: "存在历史销售订单"}, nil
		}
		if err := db.Model(&model.SalOutbound{}).Where("customer_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Reason: "存在历史销售出库单"}, nil
		}
	case mdmapi.RefEntityWarehouse:
		if err := db.Model(&model.SalOutbound{}).
			Where("warehouse_id = ? AND doc_status IN ?", id, []string{docstate.Draft, docstate.Pending}).
			Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Active: true, Reason: "存在未审核销售出库单"}, nil
		}
		if err := db.Model(&model.SalOutbound{}).Where("warehouse_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Reason: "存在历史销售出库单"}, nil
		}
	case mdmapi.RefEntityPaymentTerm:
		if err := db.Model(&model.SalOrder{}).Where("payment_term_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Reason: "存在历史销售订单"}, nil
		}
		if err := db.Model(&model.SalQuotation{}).Where("payment_term_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
			return mdmapi.RefCheckResult{}, err
		}
		if cnt > 0 {
			return mdmapi.RefCheckResult{Used: true, Reason: "存在历史销售报价单"}, nil
		}
	}
	return mdmapi.RefCheckResult{}, nil
}
