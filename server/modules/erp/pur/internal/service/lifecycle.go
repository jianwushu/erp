package service

import (
	"context"
	"errors"
	"strings"
	"time"

	billapi "base-admin/modules/erp/bill/api"
	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/pur/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ============================================================================
// pur 单据接入 bill 单据生命周期（对齐 docs/10-核心机制/12 §5）
//
// 注册后 pur 的提交/审核/反审核全部由 bill 引擎驱动：
//   - 提交：bill.Submit → 有启用审批流则建实例并置 pending；无流程则同事务直审；
//   - 审批通过：workflow 同步回调 → bill.handleWorkflowApproved → OnApprove（过账/反写/快照）；
//   - 审核：bill.Audit（仅保留给有直审权限的岗位）；
//   - 反审核：bill.Unaudit（守卫 + OnUnaudit 冲销）；
//   - 全过程写 bill_doc_log，实现审批痕迹可追溯。
// ============================================================================

// registerBillTypes 向 bill 中台注册 pur 各单据的生命周期规格。
func (s *Service) registerBillTypes() {
	if s.bill == nil {
		return
	}

	p2 := 2
	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType: billtype.PurRequisition,
		Name:     "采购申请单",
		WfFormSchema: []billapi.WfFormField{
			{Key: "billNo", Label: "单据编号", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "billDate", Label: "单据日期", Type: "date", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "deptId", Label: "申请部门", Type: "dept", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "applicantId", Label: "申请人", Type: "user", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "requiredDate", Label: "需求日期", Type: "date", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "sourceChannel", Label: "来源渠道", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "remark", Label: "申请说明", Type: "textarea", Readonly: true, Group: "基本信息", Span: 2},
			{Key: "totalQty", Label: "合计数量", Type: "number", Precision: &p2, Readonly: true, Hidden: true, Group: "金额与数量", Span: 1},
			{Key: "totalAmountWithTax", Label: "预估含税金额", Type: "money", Unit: "¥", Precision: &p2, Readonly: true, Hidden: true, Group: "金额与数量", Span: 1},
			{
				Key: "items", Label: "采购申请明细", Type: "subtable", Readonly: true,
				Columns: []billapi.WfSubTableColumn{
					{Key: "itemCode", Label: "物料编码", Type: "text", Readonly: true, Width: 120},
					{Key: "itemName", Label: "物料名称", Type: "text", Readonly: true, Width: 160},
					{Key: "spec", Label: "规格型号", Type: "text", Readonly: true, Width: 120},
					{Key: "unitName", Label: "单位", Type: "text", Readonly: true, Width: 70},
					{Key: "qty", Label: "申请数量", Type: "number", Precision: &p2, Readonly: true, Width: 100},
					{Key: "estPriceWithTax", Label: "预估含税单价", Type: "text", Readonly: true, Width: 110},
					{Key: "estAmountWithTax", Label: "预估含税金额", Type: "money", Precision: &p2, Readonly: true, Width: 120},
					{Key: "requiredDate", Label: "需求日期", Type: "date", Readonly: true, Width: 110},
					{Key: "remark", Label: "备注", Type: "text", Readonly: true, Width: 140},
				},
			},
		},
		LoadState:   s.loadPurState(billtype.PurRequisition),
		UpdateState: s.updatePurState(billtype.PurRequisition),
		BuildWfVars: s.buildRequisitionWfVars,
	})

	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType: billtype.PurPriceList,
		Name:     "采购价目表",
		WfFormSchema: []billapi.WfFormField{
			{Key: "billNo", Label: "单据编号", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "scope", Label: "适用范围", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "priceType", Label: "价格类型", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
		},
		LoadState:    s.loadPurState(billtype.PurPriceList),
		UpdateState:  s.updatePurState(billtype.PurPriceList),
		BuildWfVars:  s.buildPriceListWfVars,
		BeforeSubmit: s.beforePriceListSubmit,
		OnApprove:    s.onPriceListApprove,
	})

	// 采购价目变更单审核后即生效，不支持反审核，需要再次调价请新增变更单。
	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType: billtype.PurPriceChange,
		Name:     "采购价目变更单",
		WfFormSchema: []billapi.WfFormField{
			{Key: "billNo", Label: "变更单号", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "priceListBillNo", Label: "原价目表号", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "scope", Label: "适用范围", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "priceType", Label: "价格类型", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
		},
		LoadState:    s.loadPurState(billtype.PurPriceChange),
		UpdateState:  s.updatePurState(billtype.PurPriceChange),
		BuildWfVars:  s.buildPriceChangeWfVars,
		BeforeSubmit: s.beforePriceChangeSubmit,
		OnApprove:    s.onPriceChangeApprove,
	})

	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType:    billtype.PurRFQ,
		Name:        "采购询价单",
		LoadState:   s.loadPurState(billtype.PurRFQ),
		UpdateState: s.updatePurState(billtype.PurRFQ),
		OnApprove:   s.onRFQApprove,
	})

	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType: billtype.PurRFQAward,
		Name:     "采购询价定标",
		WfFormSchema: []billapi.WfFormField{
			{Key: "billNo", Label: "询价单号", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "title", Label: "询价主题", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "deptId", Label: "申请部门", Type: "dept", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "buyerId", Label: "采购员", Type: "user", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "supplierCount", Label: "受邀供应商数", Type: "number", Readonly: true, Group: "比价定标", Span: 1},
			{Key: "quotedCount", Label: "已报价供应商数", Type: "number", Readonly: true, Group: "比价定标", Span: 1},
			{Key: "itemCount", Label: "询价物料行数", Type: "number", Readonly: true, Group: "比价定标", Span: 1},
			{Key: "awardedAmountWithTax", Label: "中标含税总额", Type: "money", Unit: "¥", Precision: &p2, Readonly: true, Group: "比价定标", Span: 1},
			{Key: "hasNonLowest", Label: "含非最低价中标", Type: "switch", Readonly: true, Group: "比价定标", Span: 1},
			{Key: "awardReason", Label: "定标理由", Type: "textarea", Readonly: true, Group: "比价定标", Span: 2},
		},
		LoadState:   s.loadPurState(billtype.PurRFQAward),
		UpdateState: s.updatePurState(billtype.PurRFQAward),
		BuildWfVars: s.buildRFQAwardWfVars,
		OnApprove:   s.onRFQAwardApprove,
	})

	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType:    billtype.PurQuote,
		Name:        "供应商报价单",
		LoadState:   s.loadPurState(billtype.PurQuote),
		UpdateState: s.updatePurState(billtype.PurQuote),
	})

	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType: billtype.PurOrder,
		Name:     "采购订单",
		WfFormSchema: []billapi.WfFormField{
			{Key: "billNo", Label: "单据编号", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "billDate", Label: "订单日期", Type: "date", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "supplierName", Label: "供应商", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "currencyCode", Label: "币种", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "deptId", Label: "采购部门", Type: "dept", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "buyerId", Label: "采购员", Type: "user", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "sourceChannel", Label: "来源渠道", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "remark", Label: "备注", Type: "textarea", Readonly: true, Group: "基本信息", Span: 2},
			{Key: "totalAmountWithTax", Label: "预估含税总额(本位币)", Type: "money", Unit: "¥", Precision: &p2, Readonly: true, Group: "金额与预算", Span: 1},
			{Key: "amountWithTax", Label: "订单含税金额(原币)", Type: "money", Precision: &p2, Readonly: true, Hidden: true, Group: "金额与预算", Span: 1},
			{Key: "fromApprovedPr", Label: "来自已审采购申请", Type: "switch", Readonly: true, Group: "金额与预算", Span: 1},
			{Key: "fromApprovedRfq", Label: "来自已审询价定标", Type: "switch", Readonly: true, Group: "金额与预算", Span: 1},
			{Key: "prBudgetRemain", Label: "申请单预算余额", Type: "money", Unit: "¥", Precision: &p2, Readonly: true, Group: "金额与预算", Span: 1},
			{Key: "prAmountExceedPct", Label: "超预算比例", Type: "number", Unit: "%", Precision: &p2, Readonly: true, Group: "金额与预算", Span: 1},
			{Key: "prQtyExceeded", Label: "是否超数量", Type: "switch", Readonly: true, Group: "金额与预算", Span: 1},
			{
				Key: "items", Label: "采购订单明细", Type: "subtable", Readonly: true,
				Columns: []billapi.WfSubTableColumn{
					{Key: "itemCode", Label: "物料编码", Type: "text", Readonly: true, Width: 120},
					{Key: "itemName", Label: "物料名称", Type: "text", Readonly: true, Width: 160},
					{Key: "spec", Label: "规格型号", Type: "text", Readonly: true, Width: 120},
					{Key: "unitName", Label: "单位", Type: "text", Readonly: true, Width: 70},
					{Key: "qty", Label: "数量", Type: "number", Precision: &p2, Readonly: true, Width: 95},
					{Key: "priceWithTax", Label: "含税单价", Type: "text", Readonly: true, Width: 105},
					{Key: "taxRate", Label: "税率", Type: "text", Readonly: true, Width: 75},
					{Key: "amountWithTax", Label: "含税金额", Type: "money", Precision: &p2, Readonly: true, Width: 120},
					{Key: "expectedDate", Label: "预计交期", Type: "date", Readonly: true, Width: 110},
					{Key: "remark", Label: "备注", Type: "text", Readonly: true, Width: 140},
				},
			},
		},
		LoadState:     s.loadPurState(billtype.PurOrder),
		UpdateState:   s.updatePurState(billtype.PurOrder),
		BuildWfVars:   s.buildOrderWfVars,
		OnApprove:     s.onOrderApprove,
		BeforeUnaudit: s.beforeOrderUnaudit,
	})

	// 采购订单变更单审核后即生效，不支持反审核（回滚会破坏订单/申请单追溯），
	// 需恢复时由用户新增一张反向变更单。
	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType: billtype.PurOrderChange,
		Name:     "采购订单变更单",
		WfFormSchema: []billapi.WfFormField{
			{Key: "billNo", Label: "变更单号", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "orderBillNo", Label: "原采购订单号", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "supplierName", Label: "供应商", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "changeReason", Label: "变更原因", Type: "textarea", Readonly: true, Group: "基本信息", Span: 2},
			{Key: "oldAmountWithTax", Label: "变更前含税金额", Type: "money", Unit: "¥", Precision: &p2, Readonly: true, Group: "金额对比", Span: 1},
			{Key: "totalAmountWithTax", Label: "变更后含税金额", Type: "money", Unit: "¥", Precision: &p2, Readonly: true, Group: "金额对比", Span: 1},
			{Key: "amountDiff", Label: "金额变动差额", Type: "money", Unit: "¥", Precision: &p2, Readonly: true, Group: "金额对比", Span: 1},
			{
				Key: "items", Label: "订单变更明细", Type: "subtable", Readonly: true,
				Columns: []billapi.WfSubTableColumn{
					{Key: "changeTypeLabel", Label: "变更类型", Type: "text", Readonly: true, Width: 85},
					{Key: "itemCode", Label: "物料编码", Type: "text", Readonly: true, Width: 120},
					{Key: "itemName", Label: "物料名称", Type: "text", Readonly: true, Width: 160},
					{Key: "oldQty", Label: "原数量", Type: "number", Precision: &p2, Readonly: true, Width: 95},
					{Key: "newQty", Label: "新数量", Type: "number", Precision: &p2, Readonly: true, Width: 95},
					{Key: "oldPriceWithTax", Label: "原含税单价", Type: "text", Readonly: true, Width: 110},
					{Key: "newPriceWithTax", Label: "新含税单价", Type: "text", Readonly: true, Width: 110},
					{Key: "remark", Label: "备注", Type: "text", Readonly: true, Width: 140},
				},
			},
		},
		LoadState:   s.loadPurState(billtype.PurOrderChange),
		UpdateState: s.updatePurState(billtype.PurOrderChange),
		BuildWfVars: s.buildOrderChangeWfVars,
		OnApprove:   s.onOrderChangeApprove,
	})

	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType:      billtype.PurReceive,
		Name:          "采购收料单",
		HasInventory:  false,
		LoadState:     s.loadPurState(billtype.PurReceive),
		UpdateState:   s.updatePurState(billtype.PurReceive),
		OnApprove:     s.onReceiveApprove,
		OnUnaudit:     s.onReceiveUnaudit,
		BeforeUnaudit: s.beforeReceiveUnaudit,
	})

	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType:      billtype.PurReceipt,
		Name:          "采购入库单",
		HasInventory:  true,
		LoadState:     s.loadPurState(billtype.PurReceipt),
		UpdateState:   s.updatePurState(billtype.PurReceipt),
		OnApprove:     s.onReceiptApprove,
		OnUnaudit:     s.onReceiptUnaudit,
		BeforeUnaudit: s.beforeReceiptUnaudit,
	})

	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType:     billtype.PurReturn,
		Name:         "采购退料单",
		HasInventory: true,
		LoadState:    s.loadPurState(billtype.PurReturn),
		UpdateState:  s.updatePurState(billtype.PurReturn),
		OnApprove:    s.onReturnApprove,
		OnUnaudit:    s.onReturnUnaudit,
	})
}

// loadPurState 返回指定单据类型的 LoadState 实现（forUpdate 时行锁）。
func (s *Service) loadPurState(billType string) func(context.Context, uuid.UUID, bool) (*billapi.BillState, error) {
	return func(ctx context.Context, id uuid.UUID, forUpdate bool) (*billapi.BillState, error) {
		db := pgdb.DB(ctx)
		if forUpdate {
			db = db.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		st := &billapi.BillState{ID: id}
		switch billType {
		case billtype.PurRequisition:
			var m model.PurRequisition
			if err := db.Where("id = ?", id).First(&m).Error; err != nil {
				return nil, purStateErr(err)
			}
			st.BillNo, st.BillDate, st.DocStatus = m.BillNo, m.BillDate, m.DocStatus
			st.SourceChannel, st.Closed = m.SourceChannel, m.Closed
			st.WfInstanceID, st.Version = m.WfInstanceID, m.Version
		case billtype.PurPriceList:
			var m model.PurPriceList
			if err := db.Where("id = ?", id).First(&m).Error; err != nil {
				return nil, purStateErr(err)
			}
			st.BillNo, st.DocStatus, st.Closed = m.BillNo, m.DocStatus, m.Closed
			st.BillDate = m.EffectiveFrom
			st.SourceChannel = docstate.ChannelManual
			st.WfInstanceID, st.Version = m.WfInstanceID, m.Version
		case billtype.PurPriceChange:
			var m model.PurPriceChange
			if err := db.Where("id = ?", id).First(&m).Error; err != nil {
				return nil, purStateErr(err)
			}
			st.BillNo, st.BillDate, st.DocStatus = m.BillNo, m.BillDate, m.DocStatus
			st.SourceChannel = docstate.ChannelManual
			st.WfInstanceID, st.Version = m.WfInstanceID, m.Version
		case billtype.PurRFQ:
			var m model.PurRFQ
			if err := db.Where("id = ?", id).First(&m).Error; err != nil {
				return nil, purStateErr(err)
			}
			st.BillNo, st.BillDate, st.DocStatus = m.BillNo, m.BillDate, m.DocStatus
			st.Closed = m.Closed
			st.SourceChannel = docstate.ChannelManual
			st.WfInstanceID, st.Version = m.WfInstanceID, m.Version
		case billtype.PurRFQAward:
			var m model.PurRFQ
			if err := db.Where("id = ?", id).First(&m).Error; err != nil {
				return nil, purStateErr(err)
			}
			awStatus := strings.TrimSpace(m.AwardStatus)
			if awStatus == "" {
				awStatus = docstate.Draft
			}
			st.BillNo, st.BillDate, st.DocStatus = m.BillNo, m.BillDate, awStatus
			st.Closed = m.Closed
			st.SourceChannel = docstate.ChannelManual
			st.WfInstanceID, st.Version = m.AwardWfInstanceID, m.Version
		case billtype.PurQuote:
			var m model.PurQuote
			if err := db.Where("id = ?", id).First(&m).Error; err != nil {
				return nil, purStateErr(err)
			}
			st.BillNo, st.BillDate, st.DocStatus = m.BillNo, m.QuoteDate, m.DocStatus
			st.SourceChannel = docstate.ChannelManual
			st.WfInstanceID, st.Version = m.WfInstanceID, m.Version
		case billtype.PurOrder:
			var m model.PurOrder
			if err := db.Where("id = ?", id).First(&m).Error; err != nil {
				return nil, purStateErr(err)
			}
			st.BillNo, st.BillDate, st.DocStatus = m.BillNo, m.BillDate, m.DocStatus
			st.SourceChannel, st.Closed = m.SourceChannel, m.Closed
			st.WfInstanceID, st.Version = m.WfInstanceID, m.Version
		case billtype.PurOrderChange:
			var m model.PurOrderChange
			if err := db.Where("id = ?", id).First(&m).Error; err != nil {
				return nil, purStateErr(err)
			}
			st.BillNo, st.BillDate, st.DocStatus = m.BillNo, m.BillDate, m.DocStatus
			st.SourceChannel = docstate.ChannelManual
			st.WfInstanceID, st.Version = m.WfInstanceID, m.Version
		case billtype.PurReceive:
			var m model.PurReceive
			if err := db.Where("id = ?", id).First(&m).Error; err != nil {
				return nil, purStateErr(err)
			}
			st.BillNo, st.BillDate, st.DocStatus = m.BillNo, m.BillDate, m.DocStatus
			st.SourceChannel = m.SourceChannel
			st.WfInstanceID, st.Version = m.WfInstanceID, m.Version
		case billtype.PurReceipt:
			var m model.PurReceipt
			if err := db.Where("id = ?", id).First(&m).Error; err != nil {
				return nil, purStateErr(err)
			}
			st.BillNo, st.BillDate, st.DocStatus = m.BillNo, m.BillDate, m.DocStatus
			st.SourceChannel = m.SourceChannel
			st.WfInstanceID, st.Version = m.WfInstanceID, m.Version
		case billtype.PurReturn:
			var m model.PurReturn
			if err := db.Where("id = ?", id).First(&m).Error; err != nil {
				return nil, purStateErr(err)
			}
			st.BillNo, st.BillDate, st.DocStatus = m.BillNo, m.BillDate, m.DocStatus
			st.SourceChannel = m.SourceChannel
			st.WfInstanceID, st.Version = m.WfInstanceID, m.Version
		default:
			return nil, httpx.BadRequest("未支持的单据类型: " + billType)
		}
		// MCP 生成的草稿必须先在 AI 草稿箱人工确认（bill_ai_draft.status = confirmed）才允许提交
		if st.SourceChannel == docstate.ChannelMCP && s.bill != nil {
			confirmed, err := s.bill.IsAIDraftConfirmed(ctx, billType, id)
			if err != nil {
				return nil, err
			}
			st.AIConfirmed = confirmed
		}
		return st, nil
	}
}

func purStateErr(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return httpx.NotFound("单据不存在")
	}
	return err
}

// updatePurState 返回指定单据类型的 UpdateState 实现。
func (s *Service) updatePurState(billType string) func(context.Context, uuid.UUID, billapi.StatePatch) error {
	return func(txCtx context.Context, id uuid.UUID, patch billapi.StatePatch) error {
		now := time.Now()
		upd := map[string]any{"updated_at": now}
		if patch.DocStatus != nil {
			upd["doc_status"] = *patch.DocStatus
		}
		if patch.WfInstanceID != nil {
			upd["wf_instance_id"] = *patch.WfInstanceID
		}
		if patch.ApprovedAt != nil {
			upd["approved_at"] = *patch.ApprovedAt
		}
		if patch.ApprovedBy != nil {
			upd["approved_by"] = *patch.ApprovedBy
		}

		var target any
		switch billType {
		case billtype.PurRequisition:
			// 仅采购申请、采购订单与价目表具备关闭字段
			applyClosePatch(upd, patch)
			target = &model.PurRequisition{}
		case billtype.PurOrder:
			applyClosePatch(upd, patch)
			target = &model.PurOrder{}
		case billtype.PurPriceList:
			applyClosePatch(upd, patch)
			target = &model.PurPriceList{}
		case billtype.PurPriceChange:
			target = &model.PurPriceChange{}
		case billtype.PurRFQ:
			applyClosePatch(upd, patch)
			target = &model.PurRFQ{}
		case billtype.PurRFQAward:
			awUpd := map[string]any{
				"updated_at": time.Now(),
				"version":    gorm.Expr("version + 1"),
			}
			if patch.DocStatus != nil {
				awUpd["award_status"] = *patch.DocStatus
			}
			if patch.WfInstanceID != nil {
				awUpd["award_wf_instance_id"] = *patch.WfInstanceID
			}
			return pgdb.DB(txCtx).Model(&model.PurRFQ{}).Where("id = ?", id).Updates(awUpd).Error
		case billtype.PurQuote:
			target = &model.PurQuote{}
		case billtype.PurOrderChange:
			target = &model.PurOrderChange{}
		case billtype.PurReceive:
			target = &model.PurReceive{}
		case billtype.PurReceipt:
			target = &model.PurReceipt{}
		case billtype.PurReturn:
			target = &model.PurReturn{}
		default:
			return httpx.BadRequest("未支持的单据类型: " + billType)
		}
		upd["version"] = gorm.Expr("version + 1")
		return pgdb.DB(txCtx).Model(target).Where("id = ?", id).Updates(upd).Error
	}
}

// applyClosePatch 将单据状态补丁中的关闭相关字段追加到更新列表。
func applyClosePatch(upd map[string]any, patch billapi.StatePatch) {
	if patch.Closed != nil {
		upd["closed"] = *patch.Closed
	}
	if patch.ClosedAt != nil {
		upd["closed_at"] = *patch.ClosedAt
	}
	if patch.ClosedBy != nil {
		upd["closed_by"] = *patch.ClosedBy
	}
	if patch.CloseReason != nil {
		upd["close_reason"] = *patch.CloseReason
	}
}

// ============================================================================
// 审批变量（供 wf_definition 条件分支使用）
// 金额一律以字符串下发，避免浮点误差（引擎按 ParseFloat 比较）。
// ============================================================================

func (s *Service) buildRequisitionWfVars(ctx context.Context, id uuid.UUID) (map[string]any, error) {
	var m model.PurRequisition
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, purStateErr(err)
	}
	var lines []model.PurRequisitionItem
	_ = pgdb.DB(ctx).Where("requisition_id = ?", id).Order("line_no ASC").Find(&lines).Error
	itemIDs := make([]uuid.UUID, 0, len(lines))
	for _, ln := range lines {
		itemIDs = append(itemIDs, ln.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	rows := make([]map[string]any, 0, len(lines))
	for _, ln := range lines {
		info := itemMap[ln.ItemID]
		reqDate := ""
		if ln.RequiredDate != nil {
			reqDate = ln.RequiredDate.Format("2006-01-02")
		}
		rows = append(rows, map[string]any{
			"itemCode":         info.ItemCode,
			"itemName":         info.ItemName,
			"spec":             info.Spec,
			"unitName":         info.BaseUnitName,
			"qty":              ln.Qty.Round(2).String(),
			"estPriceWithTax":  "¥ " + ln.EstPriceWithTax.StringFixed(2),
			"estAmountWithTax": ln.EstAmountWithTax.StringFixed(2),
			"requiredDate":     reqDate,
			"remark":           ln.Remark,
		})
	}

	// 采购申请按预估含税金额（totalAmountWithTax）分流审批；
	// 金额字段由需求部门填写、采购专员/经理核价（字段权限 erp:field:pur_est_price），totalQty 保留供数量条件使用。
	vars := map[string]any{
		"billNo":             m.BillNo,
		"billDate":           m.BillDate.Format("2006-01-02"),
		"totalQty":           m.TotalQty.String(),
		"totalAmountWithTax": m.EstAmountWithTax.String(),
		"totalAmount":        m.EstAmount.String(),
		"sourceChannel":      m.SourceChannel,
		"remark":             m.Remark,
		"items":              rows,
	}
	if m.RequiredDate != nil {
		vars["requiredDate"] = m.RequiredDate.Format("2006-01-02")
	}
	if m.DeptID != nil {
		vars["deptId"] = m.DeptID.String()
	}
	if m.ApplicantID != nil {
		vars["applicantId"] = m.ApplicantID.String()
	}
	return vars, nil
}

func (s *Service) buildPriceListWfVars(ctx context.Context, id uuid.UUID) (map[string]any, error) {
	var m model.PurPriceList
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, purStateErr(err)
	}
	vars := map[string]any{
		"billNo":    m.BillNo,
		"scope":     m.Scope,
		"priceType": m.PriceType,
	}
	if m.SupplierID != nil && *m.SupplierID != uuid.Nil {
		vars["supplierId"] = m.SupplierID.String()
	}
	return vars, nil
}

func (s *Service) buildPriceChangeWfVars(ctx context.Context, id uuid.UUID) (map[string]any, error) {
	var m model.PurPriceChange
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, purStateErr(err)
	}
	vars := map[string]any{
		"billNo":          m.BillNo,
		"priceListId":     m.PriceListID.String(),
		"priceListBillNo": m.PriceListBillNo,
		"scope":           m.Scope,
		"priceType":       m.PriceType,
	}
	if m.SupplierID != nil && *m.SupplierID != uuid.Nil {
		vars["supplierId"] = m.SupplierID.String()
	}
	return vars, nil
}

func (s *Service) buildRFQAwardWfVars(ctx context.Context, id uuid.UUID) (map[string]any, error) {
	db := pgdb.DB(ctx)
	var m model.PurRFQ
	if err := db.Where("id = ?", id).First(&m).Error; err != nil {
		return nil, purStateErr(err)
	}
	var supStat struct {
		Total  int64 `gorm:"column:total"`
		Quoted int64 `gorm:"column:quoted"`
	}
	if err := db.Model(&model.PurRFQSupplier{}).
		Select("COUNT(*) AS total, COUNT(*) FILTER (WHERE invite_status = 'quoted') AS quoted").
		Where("rfq_id = ?", id).Scan(&supStat).Error; err != nil {
		return nil, err
	}
	var itemCount int64
	if err := db.Model(&model.PurRFQItem{}).Where("rfq_id = ?", id).Count(&itemCount).Error; err != nil {
		return nil, err
	}

	var quoteIDs []uuid.UUID
	if err := db.Model(&model.PurQuote{}).
		Where("rfq_id = ? AND quote_status IN ?", id, []string{QuoteStatusConfirmed, QuoteStatusAwarded}).
		Pluck("id", &quoteIDs).Error; err != nil {
		return nil, err
	}
	awardedAmount := decimal.Zero
	hasNonLowest := false
	if len(quoteIDs) > 0 {
		var quoteItems []model.PurQuoteItem
		if err := db.Where("quote_id IN ?", quoteIDs).Find(&quoteItems).Error; err != nil {
			return nil, err
		}
		lowestByItem := make(map[uuid.UUID]decimal.Decimal)
		for _, qi := range quoteItems {
			if qi.PriceWithTax.IsPositive() {
				if cur, ok := lowestByItem[qi.ItemID]; !ok || qi.PriceWithTax.LessThan(cur) {
					lowestByItem[qi.ItemID] = qi.PriceWithTax
				}
			}
		}
		for _, qi := range quoteItems {
			if !qi.IsWinner {
				continue
			}
			qty := qi.WinQty
			if !qty.IsPositive() {
				qty = qi.Qty
			}
			awardedAmount = awardedAmount.Add(qi.PriceWithTax.Mul(qty))
			if low, ok := lowestByItem[qi.ItemID]; ok && qi.PriceWithTax.GreaterThan(low) {
				hasNonLowest = true
			}
		}
	}

	vars := map[string]any{
		"billNo":               m.BillNo,
		"title":                m.Title,
		"supplierCount":        supStat.Total,
		"quotedCount":          supStat.Quoted,
		"itemCount":            itemCount,
		"awardedAmountWithTax": awardedAmount.Round(2).StringFixed(2),
		"hasNonLowest":         hasNonLowest,
		"awardReason":          m.AwardReason,
		"sourceChannel":        docstate.ChannelManual,
	}
	if m.SourcePRID != nil {
		vars["sourcePrId"] = m.SourcePRID.String()
	}
	if m.BuyerID != nil {
		vars["buyerId"] = m.BuyerID.String()
	}
	if m.DeptID != nil {
		vars["deptId"] = m.DeptID.String()
	}
	return vars, nil
}

func (s *Service) buildOrderWfVars(ctx context.Context, id uuid.UUID) (map[string]any, error) {
	var m model.PurOrder
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, purStateErr(err)
	}
	// 与审核快照口径一致：预估含税金额 = 本位币含税金额 + 运费杂费
	estWithTax := m.BaseAmountWithTax.Add(m.ExtraFee)
	fromApprovedRFQ, err := s.orderFromApprovedRFQ(ctx, id)
	if err != nil {
		return nil, err
	}
	prEval, err := s.evalOrderPRBudget(ctx, id, estWithTax)
	if err != nil {
		return nil, err
	}
	supplierName := ""
	if s.mdm != nil {
		if p, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, m.SupplierID); err == nil && p != nil {
			supplierName = p.Name
		}
	}
	var lines []model.PurOrderItem
	_ = pgdb.DB(ctx).Where("order_id = ?", id).Order("line_no ASC").Find(&lines).Error
	itemIDs := make([]uuid.UUID, 0, len(lines))
	for _, ln := range lines {
		itemIDs = append(itemIDs, ln.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	rows := make([]map[string]any, 0, len(lines))
	for _, ln := range lines {
		info := itemMap[ln.ItemID]
		expDate := ""
		if ln.ExpectedDate != nil {
			expDate = ln.ExpectedDate.Format("2006-01-02")
		}
		rows = append(rows, map[string]any{
			"itemCode":      info.ItemCode,
			"itemName":      info.ItemName,
			"spec":          info.Spec,
			"unitName":      info.BaseUnitName,
			"qty":           ln.Qty.Round(2).String(),
			"priceWithTax":  "¥ " + ln.PriceWithTax.StringFixed(2),
			"taxRate":       ln.TaxRate.Round(2).String() + "%",
			"amountWithTax": ln.AmountWithTax.StringFixed(2),
			"expectedDate":  expDate,
			"remark":        ln.Remark,
		})
	}
	vars := map[string]any{
		"billNo":             m.BillNo,
		"billDate":           m.BillDate.Format("2006-01-02"),
		"supplierId":         m.SupplierID.String(),
		"supplierName":       supplierName,
		"currencyCode":       m.CurrencyCode,
		"totalAmountWithTax": estWithTax.String(),
		"amountWithTax":      m.TotalAmountWithTax.String(),
		"sourceChannel":      m.SourceChannel,
		"remark":             m.Remark,
		"items":              rows,
		// fromApprovedPr / prBudgetRemain / prAmountDiff / prAmountExceedPct / prQtyExceeded：
		// 供 pur_order 流程条件分流与租户自定义配置：
		// 默认简化分支为 fromApprovedPr == true && prAmountExceedPct <= 0（可按需调整容差或追加 prQtyExceeded == false）。
		"fromApprovedPr":    prEval.FromApprovedPR,
		"prBudgetRemain":    prEval.BudgetRemain.String(),
		"prAmountDiff":      prEval.AmountDiff.String(),
		"prAmountExceedPct": prEval.ExceedPct.String(),
		"prQtyExceeded":     prEval.QtyExceeded,
		// fromApprovedRfq：保留询价定标来源标识，供租户按需扩展条件分支。
		"fromApprovedRfq": fromApprovedRFQ,
	}
	if m.DeptID != nil {
		vars["deptId"] = m.DeptID.String()
	}
	if m.BuyerID != nil {
		vars["buyerId"] = m.BuyerID.String()
	}
	if m.RequesterID != nil {
		vars["requesterId"] = m.RequesterID.String()
	}
	if m.RequesterDeptID != nil {
		vars["requesterDeptId"] = m.RequesterDeptID.String()
	}
	return vars, nil
}

func (s *Service) buildOrderChangeWfVars(ctx context.Context, id uuid.UUID) (map[string]any, error) {
	var m model.PurOrderChange
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, purStateErr(err)
	}
	supplierName := ""
	if s.mdm != nil {
		if p, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, m.SupplierID); err == nil && p != nil {
			supplierName = p.Name
		}
	}
	var lines []model.PurOrderChangeItem
	_ = pgdb.DB(ctx).Where("change_id = ?", id).Order("line_no ASC").Find(&lines).Error
	itemIDs := make([]uuid.UUID, 0, len(lines))
	for _, ln := range lines {
		itemIDs = append(itemIDs, ln.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	rows := make([]map[string]any, 0, len(lines))
	for _, ln := range lines {
		info := itemMap[ln.ItemID]
		ctLabel := "修改"
		if ln.ChangeType == "add" {
			ctLabel = "新增"
		}
		rows = append(rows, map[string]any{
			"changeTypeLabel": ctLabel,
			"itemCode":        info.ItemCode,
			"itemName":        info.ItemName,
			"oldQty":          ln.OldQty.Round(2).String(),
			"newQty":          ln.NewQty.Round(2).String(),
			"oldPriceWithTax": "¥ " + ln.OldPriceWithTax.StringFixed(2),
			"newPriceWithTax": "¥ " + ln.NewPriceWithTax.StringFixed(2),
			"remark":          ln.Remark,
		})
	}
	amountDiff := m.NewAmountTax.Sub(m.OldAmountTax)
	return map[string]any{
		"billNo":             m.BillNo,
		"orderId":            m.OrderID.String(),
		"orderBillNo":        m.OrderBillNo,
		"supplierId":         m.SupplierID.String(),
		"supplierName":       supplierName,
		"changeReason":       m.ChangeReason,
		"totalAmountWithTax": m.NewAmountTax.String(),
		"oldAmountWithTax":   m.OldAmountTax.String(),
		"amountDiff":         amountDiff.String(),
		"items":              rows,
	}, nil
}

// ============================================================================
// 订单采购申请溯源与预算偏离判定
// 支持两条链路：
//   1. 采购申请 -> 直接下推采购订单（src_type = pur_requisition）
//   2. 采购申请 -> 已审已定标询价单 -> 中标报价单 -> 下推采购订单（src_type = pur_quote）
// ============================================================================

var prZeroBudgetExceedPct = decimal.NewFromInt(999999)

type orderPRBudgetEval struct {
	FromApprovedPR bool
	BudgetRemain   decimal.Decimal
	AmountDiff     decimal.Decimal
	ExceedPct      decimal.Decimal
	QtyExceeded    bool
}

type prSourceHead struct {
	ID               uuid.UUID       `gorm:"column:id"`
	DocStatus        string          `gorm:"column:doc_status"`
	Closed           bool            `gorm:"column:closed"`
	EstAmountWithTax decimal.Decimal `gorm:"column:est_amount_with_tax"`
}

type prSourceLine struct {
	ID            uuid.UUID       `gorm:"column:id"`
	RequisitionID uuid.UUID       `gorm:"column:requisition_id"`
	Qty           decimal.Decimal `gorm:"column:qty"`
	Closed        bool            `gorm:"column:closed"`
}

type prSourceQuoteLine struct {
	ID        uuid.UUID  `gorm:"column:id"`
	QuoteID   uuid.UUID  `gorm:"column:quote_id"`
	RFQItemID *uuid.UUID `gorm:"column:rfq_item_id"`
	IsWinner  bool       `gorm:"column:is_winner"`
}

type prSourceRFQItem struct {
	ID        uuid.UUID  `gorm:"column:id"`
	RFQID     uuid.UUID  `gorm:"column:rfq_id"`
	SrcType   string     `gorm:"column:src_type"`
	SrcID     *uuid.UUID `gorm:"column:src_id"`
	SrcLineID *uuid.UUID `gorm:"column:src_line_id"`
}

// evaluateOrderPRBudget 判定订单是否全部来源于「已审核且未关闭」的采购申请，并计算预算偏离与数量超限。
//
// 预算口径：
//   - 源 PR 合计预估含税总额 - 同源 PR 下其他（已审核或审批中、未关闭）订单已占用的含税总额 = 本单可用剩余预算；
//   - 本单含税总额（BaseAmountWithTax + ExtraFee）<= 可用剩余预算时，ExceedPct = 0；
//   - 若可用剩余预算 <= 0 且本单总额 > 0（如 0 元申请或预算已耗尽），ExceedPct = 999999，防止容差配置误放行。
func evaluateOrderPRBudget(
	orderTotalWithTax decimal.Decimal,
	lines []orderRfqSourceLine,
	prs map[uuid.UUID]prSourceHead,
	prLines map[uuid.UUID]prSourceLine,
	quotes map[uuid.UUID]rfqSourceQuote,
	rfqs map[uuid.UUID]rfqSourceAward,
	quoteLines map[uuid.UUID]prSourceQuoteLine,
	rfqItems map[uuid.UUID]prSourceRFQItem,
	otherUsedAmount decimal.Decimal,
	otherUsedQtyByPRLine map[uuid.UUID]decimal.Decimal,
) orderPRBudgetEval {
	if len(lines) == 0 {
		return orderPRBudgetEval{}
	}
	prSeen := make(map[uuid.UUID]struct{})
	orderQtyByPRLine := make(map[uuid.UUID]decimal.Decimal)

	for _, ln := range lines {
		var prID, prLineID uuid.UUID
		switch ln.SrcType {
		case billtype.PurRequisition:
			if ln.SrcID == nil || ln.SrcLineID == nil {
				return orderPRBudgetEval{}
			}
			prID = *ln.SrcID
			prLineID = *ln.SrcLineID
		case billtype.PurQuote:
			if ln.SrcID == nil || ln.SrcLineID == nil {
				return orderPRBudgetEval{}
			}
			q, ok := quotes[*ln.SrcID]
			if !ok || q.RFQID == nil {
				return orderPRBudgetEval{}
			}
			rfq, ok := rfqs[*q.RFQID]
			if !ok || rfq.DocStatus != docstate.Approved || rfq.RFQStatus != RFQStatusAwarded {
				return orderPRBudgetEval{}
			}
			ql, ok := quoteLines[*ln.SrcLineID]
			if !ok || ql.QuoteID != q.ID || !ql.IsWinner || ql.RFQItemID == nil {
				return orderPRBudgetEval{}
			}
			ri, ok := rfqItems[*ql.RFQItemID]
			if !ok || ri.RFQID != rfq.ID || ri.SrcType != billtype.PurRequisition || ri.SrcID == nil || ri.SrcLineID == nil {
				return orderPRBudgetEval{}
			}
			prID = *ri.SrcID
			prLineID = *ri.SrcLineID
		default:
			return orderPRBudgetEval{}
		}

		pr, ok := prs[prID]
		if !ok || pr.DocStatus != docstate.Approved || pr.Closed {
			return orderPRBudgetEval{}
		}
		pl, ok := prLines[prLineID]
		if !ok || pl.RequisitionID != pr.ID || pl.Closed {
			return orderPRBudgetEval{}
		}
		prSeen[pr.ID] = struct{}{}
		orderQtyByPRLine[pl.ID] = orderQtyByPRLine[pl.ID].Add(ln.Qty)
	}

	prTotalEst := decimal.Zero
	for pid := range prSeen {
		prTotalEst = prTotalEst.Add(prs[pid].EstAmountWithTax)
	}
	budgetRemain := prTotalEst.Sub(otherUsedAmount)
	if budgetRemain.IsNegative() {
		budgetRemain = decimal.Zero
	}
	amountDiff := orderTotalWithTax.Sub(budgetRemain)

	exceedPct := decimal.Zero
	if amountDiff.IsPositive() {
		if budgetRemain.IsPositive() {
			exceedPct = amountDiff.Div(budgetRemain).Mul(decimal.NewFromInt(100)).Round(2)
		} else {
			exceedPct = prZeroBudgetExceedPct
		}
	}

	qtyExceeded := false
	for plID, qty := range orderQtyByPRLine {
		used := otherUsedQtyByPRLine[plID]
		if qty.Add(used).GreaterThan(prLines[plID].Qty) {
			qtyExceeded = true
			break
		}
	}

	return orderPRBudgetEval{
		FromApprovedPR: true,
		BudgetRemain:   budgetRemain,
		AmountDiff:     amountDiff,
		ExceedPct:      exceedPct,
		QtyExceeded:    qtyExceeded,
	}
}

func (s *Service) evalOrderPRBudget(ctx context.Context, orderID uuid.UUID, orderTotalWithTax decimal.Decimal) (orderPRBudgetEval, error) {
	db := pgdb.DB(ctx)
	var rows []model.PurOrderItem
	if err := db.Select("id, src_type, src_id, src_line_id, qty, price_with_tax").
		Where("order_id = ?", orderID).Find(&rows).Error; err != nil {
		return orderPRBudgetEval{}, err
	}
	if len(rows) == 0 {
		return orderPRBudgetEval{}, nil
	}

	lines := make([]orderRfqSourceLine, 0, len(rows))
	prIDSet := make(map[uuid.UUID]struct{})
	prLineIDSet := make(map[uuid.UUID]struct{})
	quoteIDSet := make(map[uuid.UUID]struct{})
	quoteLineIDSet := make(map[uuid.UUID]struct{})

	for _, r := range rows {
		lines = append(lines, orderRfqSourceLine{
			SrcType:      r.SrcType,
			SrcID:        r.SrcID,
			SrcLineID:    r.SrcLineID,
			Qty:          r.Qty,
			PriceWithTax: r.PriceWithTax,
		})
		switch r.SrcType {
		case billtype.PurRequisition:
			if r.SrcID == nil || r.SrcLineID == nil {
				return orderPRBudgetEval{}, nil
			}
			prIDSet[*r.SrcID] = struct{}{}
			prLineIDSet[*r.SrcLineID] = struct{}{}
		case billtype.PurQuote:
			if r.SrcID == nil || r.SrcLineID == nil {
				return orderPRBudgetEval{}, nil
			}
			quoteIDSet[*r.SrcID] = struct{}{}
			quoteLineIDSet[*r.SrcLineID] = struct{}{}
		default:
			return orderPRBudgetEval{}, nil
		}
	}

	quotes := make(map[uuid.UUID]rfqSourceQuote, len(quoteIDSet))
	rfqs := make(map[uuid.UUID]rfqSourceAward)
	quoteLines := make(map[uuid.UUID]prSourceQuoteLine, len(quoteLineIDSet))
	rfqItems := make(map[uuid.UUID]prSourceRFQItem)

	if len(quoteIDSet) > 0 {
		quoteIDs := uuidSetToSlice(quoteIDSet)
		var qRows []rfqSourceQuote
		if err := db.Model(&model.PurQuote{}).Select("id, rfq_id").Where("id IN ?", quoteIDs).Find(&qRows).Error; err != nil {
			return orderPRBudgetEval{}, err
		}
		rfqIDSet := make(map[uuid.UUID]struct{})
		for _, q := range qRows {
			quotes[q.ID] = q
			if q.RFQID != nil {
				rfqIDSet[*q.RFQID] = struct{}{}
			}
		}
		if len(rfqIDSet) > 0 {
			var rRows []rfqSourceAward
			if err := db.Model(&model.PurRFQ{}).Select("id, doc_status, rfq_status").
				Where("id IN ?", uuidSetToSlice(rfqIDSet)).Find(&rRows).Error; err != nil {
				return orderPRBudgetEval{}, err
			}
			for _, r := range rRows {
				rfqs[r.ID] = r
			}
		}

		quoteLineIDs := uuidSetToSlice(quoteLineIDSet)
		var qlRows []prSourceQuoteLine
		if err := db.Model(&model.PurQuoteItem{}).Select("id, quote_id, rfq_item_id, is_winner").
			Where("id IN ?", quoteLineIDs).Find(&qlRows).Error; err != nil {
			return orderPRBudgetEval{}, err
		}
		rfqItemIDSet := make(map[uuid.UUID]struct{})
		for _, ql := range qlRows {
			quoteLines[ql.ID] = ql
			if ql.RFQItemID != nil {
				rfqItemIDSet[*ql.RFQItemID] = struct{}{}
			}
		}
		if len(rfqItemIDSet) > 0 {
			var riRows []prSourceRFQItem
			if err := db.Model(&model.PurRFQItem{}).Select("id, rfq_id, src_type, src_id, src_line_id").
				Where("id IN ?", uuidSetToSlice(rfqItemIDSet)).Find(&riRows).Error; err != nil {
				return orderPRBudgetEval{}, err
			}
			for _, ri := range riRows {
				rfqItems[ri.ID] = ri
				if ri.SrcType == billtype.PurRequisition && ri.SrcID != nil && ri.SrcLineID != nil {
					prIDSet[*ri.SrcID] = struct{}{}
					prLineIDSet[*ri.SrcLineID] = struct{}{}
				}
			}
		}
	}

	if len(prIDSet) == 0 || len(prLineIDSet) == 0 {
		return orderPRBudgetEval{}, nil
	}

	prIDs := uuidSetToSlice(prIDSet)
	var prRows []prSourceHead
	if err := db.Model(&model.PurRequisition{}).Select("id, doc_status, closed, est_amount_with_tax").
		Where("id IN ?", prIDs).Find(&prRows).Error; err != nil {
		return orderPRBudgetEval{}, err
	}
	prs := make(map[uuid.UUID]prSourceHead, len(prRows))
	for _, p := range prRows {
		prs[p.ID] = p
	}

	prLineIDs := uuidSetToSlice(prLineIDSet)
	var plRows []prSourceLine
	if err := db.Model(&model.PurRequisitionItem{}).Select("id, requisition_id, qty, closed").
		Where("id IN ?", prLineIDs).Find(&plRows).Error; err != nil {
		return orderPRBudgetEval{}, err
	}
	prLines := make(map[uuid.UUID]prSourceLine, len(plRows))
	for _, pl := range plRows {
		prLines[pl.ID] = pl
	}

	// 汇总同批源 PR 下，其他（审批中或已审核、未关闭）订单已占用的含税总额与各申请行数量，防止拆单绕过预算。
	otherUsedAmount, otherUsedQtyByPRLine, err := s.loadOtherPRUsage(ctx, orderID, prIDs, prLineIDs)
	if err != nil {
		return orderPRBudgetEval{}, err
	}

	return evaluateOrderPRBudget(
		orderTotalWithTax,
		lines,
		prs,
		prLines,
		quotes,
		rfqs,
		quoteLines,
		rfqItems,
		otherUsedAmount,
		otherUsedQtyByPRLine,
	), nil
}

// loadOtherPRUsage 统计同批源采购申请单下，除 excludeOrderID 外其他「审批中/已审核且未关闭」采购订单
// 已占用的含税总额（BaseAmountWithTax + ExtraFee）以及各源申请行已占用的数量。
func (s *Service) loadOtherPRUsage(ctx context.Context, excludeOrderID uuid.UUID, prIDs, prLineIDs []uuid.UUID) (decimal.Decimal, map[uuid.UUID]decimal.Decimal, error) {
	db := pgdb.DB(ctx)
	otherOrderIDs := make(map[uuid.UUID]struct{})
	usedQtyByPRLine := make(map[uuid.UUID]decimal.Decimal)

	activeStatuses := []string{docstate.Pending, docstate.Approved}

	// 路径 1：采购申请直推的订单行
	type directRow struct {
		OrderID   uuid.UUID       `gorm:"column:order_id"`
		SrcLineID *uuid.UUID      `gorm:"column:src_line_id"`
		Qty       decimal.Decimal `gorm:"column:qty"`
	}
	var directRows []directRow
	if err := db.Table("pur_order_item oi").
		Select("oi.order_id, oi.src_line_id, oi.qty").
		Joins("JOIN pur_order o ON o.id = oi.order_id AND o.deleted_at IS NULL").
		Where("oi.order_id <> ? AND oi.src_type = ? AND oi.src_id IN ? AND o.doc_status IN ? AND o.closed = false",
			excludeOrderID, billtype.PurRequisition, prIDs, activeStatuses).
		Scan(&directRows).Error; err != nil {
		return decimal.Zero, nil, err
	}
	prLineFilter := make(map[uuid.UUID]struct{}, len(prLineIDs))
	for _, id := range prLineIDs {
		prLineFilter[id] = struct{}{}
	}
	for _, r := range directRows {
		otherOrderIDs[r.OrderID] = struct{}{}
		if r.SrcLineID != nil {
			if _, ok := prLineFilter[*r.SrcLineID]; ok {
				usedQtyByPRLine[*r.SrcLineID] = usedQtyByPRLine[*r.SrcLineID].Add(r.Qty)
			}
		}
	}

	// 路径 2：采购申请 -> 询价 -> 报价 -> 订单
	type rfqRow struct {
		OrderID  uuid.UUID       `gorm:"column:order_id"`
		PRLineID *uuid.UUID      `gorm:"column:pr_line_id"`
		Qty      decimal.Decimal `gorm:"column:qty"`
	}
	var rfqRows []rfqRow
	if err := db.Table("pur_order_item oi").
		Select("oi.order_id, ri.src_line_id AS pr_line_id, oi.qty").
		Joins("JOIN pur_order o ON o.id = oi.order_id AND o.deleted_at IS NULL").
		Joins("JOIN pur_quote_item qi ON qi.id = oi.src_line_id").
		Joins("JOIN pur_rfq_item ri ON ri.id = qi.rfq_item_id").
		Where("oi.order_id <> ? AND oi.src_type = ? AND ri.src_type = ? AND ri.src_id IN ? AND o.doc_status IN ? AND o.closed = false",
			excludeOrderID, billtype.PurQuote, billtype.PurRequisition, prIDs, activeStatuses).
		Scan(&rfqRows).Error; err != nil {
		return decimal.Zero, nil, err
	}
	for _, r := range rfqRows {
		otherOrderIDs[r.OrderID] = struct{}{}
		if r.PRLineID != nil {
			if _, ok := prLineFilter[*r.PRLineID]; ok {
				usedQtyByPRLine[*r.PRLineID] = usedQtyByPRLine[*r.PRLineID].Add(r.Qty)
			}
		}
	}

	if len(otherOrderIDs) == 0 {
		return decimal.Zero, usedQtyByPRLine, nil
	}

	type orderAmt struct {
		BaseAmountWithTax decimal.Decimal `gorm:"column:base_amount_with_tax"`
		ExtraFee          decimal.Decimal `gorm:"column:extra_fee"`
	}
	var amts []orderAmt
	if err := db.Model(&model.PurOrder{}).
		Select("base_amount_with_tax, extra_fee").
		Where("id IN ?", uuidSetToSlice(otherOrderIDs)).
		Find(&amts).Error; err != nil {
		return decimal.Zero, nil, err
	}
	totalUsed := decimal.Zero
	for _, a := range amts {
		totalUsed = totalUsed.Add(a.BaseAmountWithTax).Add(a.ExtraFee)
	}
	return totalUsed, usedQtyByPRLine, nil
}

func uuidSetToSlice(m map[uuid.UUID]struct{}) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(m))
	for id := range m {
		out = append(out, id)
	}
	return out
}

// ============================================================================
// 订单来源判定：是否来自「已审核且已定标」的询价中标报价
// ============================================================================

// orderRfqSourceLine 订单行来源判定所需的最小字段集（便于单测）。
type orderRfqSourceLine struct {
	SrcType      string
	SrcID        *uuid.UUID
	SrcLineID    *uuid.UUID
	Qty          decimal.Decimal
	PriceWithTax decimal.Decimal
}

type rfqSourceQuote struct {
	ID    uuid.UUID  `gorm:"column:id"`
	RFQID *uuid.UUID `gorm:"column:rfq_id"`
}

type rfqSourceAward struct {
	ID        uuid.UUID `gorm:"column:id"`
	DocStatus string    `gorm:"column:doc_status"`
	RFQStatus string    `gorm:"column:rfq_status"`
}

type rfqSourceQuoteLine struct {
	ID           uuid.UUID       `gorm:"column:id"`
	QuoteID      uuid.UUID       `gorm:"column:quote_id"`
	Qty          decimal.Decimal `gorm:"column:qty"`
	WinQty       decimal.Decimal `gorm:"column:win_qty"`
	PriceWithTax decimal.Decimal `gorm:"column:price_with_tax"`
	IsWinner     bool            `gorm:"column:is_winner"`
}

// allLinesFromAwardedRFQ 判定订单是否完全来源于已审核且已定标的询价中标报价：
//   - 所有订单行均来自报价行（src_type=pur_quote 且 src_id/src_line_id 非空）；
//   - 对应报价行属于中标行，订单行含税单价与中标报价一致，数量不超过中标数量（win_qty，未填时取报价数量）；
//   - 对应报价所属询价单均已审核（doc_status=approved）且已定标（rfq_status=awarded）。
//
// 任一条件不满足返回 false，订单回落到常规金额审批流。
func allLinesFromAwardedRFQ(lines []orderRfqSourceLine, quotes map[uuid.UUID]rfqSourceQuote, rfqs map[uuid.UUID]rfqSourceAward, quoteLines map[uuid.UUID]rfqSourceQuoteLine) bool {
	if len(lines) == 0 {
		return false
	}
	for _, ln := range lines {
		if ln.SrcType != billtype.PurQuote || ln.SrcID == nil || ln.SrcLineID == nil {
			return false
		}
		q, ok := quotes[*ln.SrcID]
		if !ok || q.RFQID == nil {
			return false
		}
		rfq, ok := rfqs[*q.RFQID]
		if !ok || rfq.DocStatus != docstate.Approved || rfq.RFQStatus != RFQStatusAwarded {
			return false
		}
		qi, ok := quoteLines[*ln.SrcLineID]
		if !ok || qi.QuoteID != q.ID || !qi.IsWinner {
			return false
		}
		if !qi.PriceWithTax.Equal(ln.PriceWithTax) {
			return false
		}
		awardedQty := qi.WinQty
		if !awardedQty.IsPositive() {
			awardedQty = qi.Qty
		}
		if awardedQty.IsPositive() && ln.Qty.GreaterThan(awardedQty) {
			return false
		}
	}
	return true
}

func (s *Service) orderFromApprovedRFQ(ctx context.Context, orderID uuid.UUID) (bool, error) {
	db := pgdb.DB(ctx)
	var rows []model.PurOrderItem
	if err := db.Select("id, src_type, src_id, src_line_id, qty, price_with_tax").
		Where("order_id = ?", orderID).Find(&rows).Error; err != nil {
		return false, err
	}
	lines := make([]orderRfqSourceLine, 0, len(rows))
	quoteIDs := make([]uuid.UUID, 0)
	lineIDs := make([]uuid.UUID, 0)
	quoteSeen := make(map[uuid.UUID]struct{})
	lineSeen := make(map[uuid.UUID]struct{})
	for _, r := range rows {
		lines = append(lines, orderRfqSourceLine{
			SrcType:      r.SrcType,
			SrcID:        r.SrcID,
			SrcLineID:    r.SrcLineID,
			Qty:          r.Qty,
			PriceWithTax: r.PriceWithTax,
		})
		if r.SrcType == billtype.PurQuote && r.SrcID != nil {
			if _, ok := quoteSeen[*r.SrcID]; !ok {
				quoteSeen[*r.SrcID] = struct{}{}
				quoteIDs = append(quoteIDs, *r.SrcID)
			}
		}
		if r.SrcType == billtype.PurQuote && r.SrcLineID != nil {
			if _, ok := lineSeen[*r.SrcLineID]; !ok {
				lineSeen[*r.SrcLineID] = struct{}{}
				lineIDs = append(lineIDs, *r.SrcLineID)
			}
		}
	}
	if len(quoteIDs) == 0 || len(lineIDs) == 0 {
		return false, nil
	}

	var qRows []rfqSourceQuote
	if err := db.Model(&model.PurQuote{}).Select("id, rfq_id").Where("id IN ?", quoteIDs).Find(&qRows).Error; err != nil {
		return false, err
	}
	quotes := make(map[uuid.UUID]rfqSourceQuote, len(qRows))
	rfqIDs := make([]uuid.UUID, 0)
	rfqSeen := make(map[uuid.UUID]struct{})
	for _, q := range qRows {
		quotes[q.ID] = q
		if q.RFQID != nil {
			if _, ok := rfqSeen[*q.RFQID]; !ok {
				rfqSeen[*q.RFQID] = struct{}{}
				rfqIDs = append(rfqIDs, *q.RFQID)
			}
		}
	}
	rfqs := make(map[uuid.UUID]rfqSourceAward, len(rfqIDs))
	if len(rfqIDs) > 0 {
		var rRows []rfqSourceAward
		if err := db.Model(&model.PurRFQ{}).Select("id, doc_status, rfq_status").Where("id IN ?", rfqIDs).Find(&rRows).Error; err != nil {
			return false, err
		}
		for _, r := range rRows {
			rfqs[r.ID] = r
		}
	}

	var lRows []rfqSourceQuoteLine
	if err := db.Model(&model.PurQuoteItem{}).
		Select("id, quote_id, qty, win_qty, price_with_tax, is_winner").
		Where("id IN ?", lineIDs).Find(&lRows).Error; err != nil {
		return false, err
	}
	quoteLines := make(map[uuid.UUID]rfqSourceQuoteLine, len(lRows))
	for _, l := range lRows {
		quoteLines[l.ID] = l
	}
	return allLinesFromAwardedRFQ(lines, quotes, rfqs, quoteLines), nil
}
