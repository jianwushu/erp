package service

import (
	"context"

	"base-admin/modules/erp/bill/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm/clause"
)

// BuiltinConvertRules 返回系统预置的 4 条采购流程管控规则（与 sql/seed.sql 对齐）。
// 仅保留路线开关与采购超收容差；默认 1 对 1 流转，拆单/合单全由前台手动作业完成。
func BuiltinConvertRules() []model.BillConvertRule {
	emptyMap := model.JSONMap{}
	zero := decimal.Zero
	return []model.BillConvertRule{
		{RuleCode: "pur_req_to_po", Name: "采购申请转采购订单", SrcType: billtype.PurRequisition, TgtType: billtype.PurOrder, Enabled: true, MergePolicy: "none", SplitPolicy: "none", OverTolerance: zero, RequireSrcApproved: true, FieldMapping: emptyMap, Remark: "采购申请下推采购订单（停用时强制请购先走询比价）", Version: 1},
		{RuleCode: "pur_po_to_receive", Name: "采购订单转采购收料", SrcType: billtype.PurOrder, TgtType: billtype.PurReceive, Enabled: true, MergePolicy: "none", SplitPolicy: "none", OverTolerance: zero, RequireSrcApproved: true, FieldMapping: emptyMap, Remark: "采购订单下推采购收料单（支持配置超收容差）", Version: 1},
		{RuleCode: "pur_receive_to_receipt", Name: "采购收料转采购入库", SrcType: billtype.PurReceive, TgtType: billtype.PurReceipt, Enabled: true, MergePolicy: "none", SplitPolicy: "none", OverTolerance: zero, RequireSrcApproved: true, FieldMapping: emptyMap, Remark: "采购收料单需入库行下推采购入库单（支持配置超收容差）", Version: 1},
		{RuleCode: "pur_po_to_receipt", Name: "采购订单转采购入库", SrcType: billtype.PurOrder, TgtType: billtype.PurReceipt, Enabled: true, MergePolicy: "none", SplitPolicy: "none", OverTolerance: zero, RequireSrcApproved: true, FieldMapping: emptyMap, Remark: "采购订单直接下推采购入库单（停用时强制先收料后入库）", Version: 1},
	}
}

// InitTenant 新建租户时初始化单据中台预置 BOTP 转换规则（幂等写入）。
// 调用方处于新租户事务上下文中，GORM 回调会自动注入 tenant_id。
func (s *Service) InitTenant(ctx context.Context, _ uuid.UUID, _ string) error {
	rules := BuiltinConvertRules()
	if len(rules) == 0 {
		return nil
	}
	return pgdb.DB(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&rules).Error
}
