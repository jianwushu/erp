package service

import (
	"context"

	"base-admin/modules/bill/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm/clause"
)

// BuiltinConvertRules 返回系统预置的 BOTP 单据转换规则（与 sql/seed.sql 对齐）。
func BuiltinConvertRules() []model.BillConvertRule {
	emptyMap := model.JSONMap{}
	zero := decimal.Zero
	return []model.BillConvertRule{
		{RuleCode: "pur_req_to_po", Name: "采购申请转采购订单", SrcType: billtype.PurRequisition, TgtType: billtype.PurOrder, Enabled: true, MergePolicy: "by_partner", SplitPolicy: "by_supplier", OverTolerance: zero, RequireSrcApproved: true, FieldMapping: emptyMap, Remark: "允许采购申请直接下推采购订单", Version: 1},
		{RuleCode: "pur_po_to_receive", Name: "采购订单转采购收料", SrcType: billtype.PurOrder, TgtType: billtype.PurReceive, Enabled: true, MergePolicy: "by_partner", SplitPolicy: "none", OverTolerance: zero, RequireSrcApproved: true, FieldMapping: emptyMap, Remark: "采购订单下推采购收料单（区分入库与非入库物料）", Version: 1},
		{RuleCode: "pur_receive_to_receipt", Name: "采购收料转采购入库", SrcType: billtype.PurReceive, TgtType: billtype.PurReceipt, Enabled: true, MergePolicy: "by_partner", SplitPolicy: "none", OverTolerance: zero, RequireSrcApproved: true, FieldMapping: emptyMap, Remark: "采购收料单中需入库物料下推采购入库单", Version: 1},
		{RuleCode: "pur_po_to_receipt", Name: "采购订单转采购入库", SrcType: billtype.PurOrder, TgtType: billtype.PurReceipt, Enabled: true, MergePolicy: "by_partner", SplitPolicy: "none", OverTolerance: zero, RequireSrcApproved: true, FieldMapping: emptyMap, Remark: "采购订单直接下推采购入库单（轻量可选流程）", Version: 1},
		{RuleCode: "pur_receipt_to_return", Name: "采购入库转采购退料", SrcType: billtype.PurReceipt, TgtType: billtype.PurReturn, Enabled: true, MergePolicy: "none", SplitPolicy: "none", OverTolerance: zero, RequireSrcApproved: true, FieldMapping: emptyMap, Remark: "基于原入库单行退料", Version: 1},
		{RuleCode: "sal_quote_to_order", Name: "销售报价转销售订单", SrcType: billtype.SalQuotation, TgtType: billtype.SalOrder, Enabled: true, MergePolicy: "none", SplitPolicy: "none", OverTolerance: zero, RequireSrcApproved: true, FieldMapping: emptyMap, Remark: "销售报价下推销售订单", Version: 1},
		{RuleCode: "sal_order_to_outbound", Name: "销售订单转销售出库", SrcType: billtype.SalOrder, TgtType: billtype.SalOutbound, Enabled: true, MergePolicy: "by_partner", SplitPolicy: "by_warehouse", OverTolerance: zero, RequireSrcApproved: true, FieldMapping: emptyMap, Remark: "销售订单下推销售出库单", Version: 1},
		{RuleCode: "sal_outbound_to_return", Name: "销售出库转销售退货", SrcType: billtype.SalOutbound, TgtType: billtype.SalReturn, Enabled: true, MergePolicy: "none", SplitPolicy: "none", OverTolerance: zero, RequireSrcApproved: true, FieldMapping: emptyMap, Remark: "基于原出库单行退货", Version: 1},
		{RuleCode: "mfg_order_to_pick", Name: "生产订单转生产领料", SrcType: billtype.MfgOrder, TgtType: billtype.MfgPick, Enabled: true, MergePolicy: "none", SplitPolicy: "by_warehouse", OverTolerance: zero, RequireSrcApproved: true, FieldMapping: emptyMap, Remark: "生产订单下推领料单", Version: 1},
		{RuleCode: "mfg_order_to_receipt", Name: "生产订单转完工入库", SrcType: billtype.MfgOrder, TgtType: billtype.MfgReceipt, Enabled: true, MergePolicy: "none", SplitPolicy: "none", OverTolerance: zero, RequireSrcApproved: true, FieldMapping: emptyMap, Remark: "生产订单下推完工入库单", Version: 1},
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
