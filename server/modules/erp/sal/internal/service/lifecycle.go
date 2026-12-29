package service

import (
	"context"
	"errors"
	"time"

	billapi "base-admin/modules/erp/bill/api"
	mdmapi "base-admin/modules/erp/mdm/api"
	saltypes "base-admin/modules/erp/sal/internal/types"
	"base-admin/modules/erp/sal/model"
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
// sal 单据接入 bill 单据生命周期（对齐 pur 方案与 docs/10-核心机制/12 §5）
//
// 注册后 sal 的提交/审核/反审核统一由 bill 引擎驱动：
//   - 提交：bill.Submit → 有启用审批流则建实例并置 pending；无流程则同事务直审；
//   - 审批通过：workflow 同步回调 → bill.handleWorkflowApproved → OnApprove；
//   - 审核：bill.Audit（直审通道）；
//   - 反审核：bill.Unaudit（守卫 + OnUnaudit 冲销）；
//   - 全过程写 bill_doc_log，实现审批痕迹可追溯。
// ============================================================================

func (s *Service) registerBillTypes() {
	if s.bill == nil {
		return
	}

	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType: billtype.SalPriceList,
		Name:     "销售价目表",
		WfFormSchema: []billapi.WfFormField{
			{Key: "billNo", Label: "单据编号", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "priceLevel", Label: "价格级别", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "currencyCode", Label: "币种", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
		},
		LoadState:    s.loadSalState(billtype.SalPriceList),
		UpdateState:  s.updateSalState(billtype.SalPriceList),
		BuildWfVars:  s.buildPriceListWfVars,
		BeforeSubmit: s.beforePriceListSubmit,
		OnApprove:    s.onPriceListApprove,
	})

	// 销售价目变更单审核后即生效，不支持反审核（与采购价目变更单一致）。
	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType: billtype.SalPriceChange,
		Name:     "销售价目变更单",
		WfFormSchema: []billapi.WfFormField{
			{Key: "billNo", Label: "变更单号", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "priceListBillNo", Label: "原价目表号", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "priceLevel", Label: "价格级别", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "currencyCode", Label: "币种", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
		},
		LoadState:   s.loadSalState(billtype.SalPriceChange),
		UpdateState: s.updateSalState(billtype.SalPriceChange),
		BuildWfVars: s.buildPriceChangeWfVars,
		OnApprove:   s.onPriceChangeApprove,
	})

	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType:      billtype.SalQuotation,
		Name:          "销售报价单",
		LoadState:     s.loadSalState(billtype.SalQuotation),
		UpdateState:   s.updateSalState(billtype.SalQuotation),
		BuildWfVars:   s.buildQuotationWfVars,
		OnUnaudit:     s.onQuotationUnaudit,
	})

	p2 := 2
	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType: billtype.SalOrder,
		Name:     "销售订单",
		WfFormSchema: []billapi.WfFormField{
			{Key: "billNo", Label: "单据编号", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "billDate", Label: "订单日期", Type: "date", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "customerName", Label: "客户", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "currencyCode", Label: "币种", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "deptId", Label: "销售部门", Type: "dept", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "ownerId", Label: "业务员", Type: "user", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "sourceChannel", Label: "来源渠道", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "remark", Label: "备注", Type: "textarea", Readonly: true, Group: "基本信息", Span: 2},
			{Key: "totalAmountWithTax", Label: "含税总金额", Type: "money", Unit: "¥", Precision: &p2, Readonly: true, Hidden: true, Group: "风控指标", Span: 1},
			{Key: "lowMargin", Label: "低毛利", Type: "switch", Readonly: true, Group: "风控指标", Span: 1},
			{Key: "belowFloorPrice", Label: "低于底价", Type: "switch", Readonly: true, Group: "风控指标", Span: 1},
			{
				Key: "items", Label: "销售订单明细", Type: "subtable", Readonly: true,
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
		LoadState:     s.loadSalState(billtype.SalOrder),
		UpdateState:   s.updateSalState(billtype.SalOrder),
		BeforeSubmit:  s.beforeOrderSubmit,
		BuildWfVars:   s.buildOrderWfVars,
		OnApprove:     s.onOrderApprove,
		BeforeUnaudit: s.beforeOrderUnaudit,
		OnUnaudit:     s.onOrderUnaudit,
	})

	// 销售订单变更单审核后即生效，不支持反审核（与采购订单变更单一致）。
	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType: billtype.SalOrderChange,
		Name:     "销售订单变更单",
		WfFormSchema: []billapi.WfFormField{
			{Key: "billNo", Label: "变更单号", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "orderBillNo", Label: "原销售订单号", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "customerName", Label: "客户", Type: "text", Readonly: true, Group: "基本信息", Span: 1},
			{Key: "changeReason", Label: "变更原因", Type: "textarea", Readonly: true, Group: "基本信息", Span: 2},
			{Key: "oldAmountWithTax", Label: "变更前含税金额", Type: "money", Unit: "¥", Precision: &p2, Readonly: true, Group: "金额对比", Span: 1},
			{Key: "totalAmountWithTax", Label: "变更后含税金额", Type: "money", Unit: "¥", Precision: &p2, Readonly: true, Group: "金额对比", Span: 1},
			{
				Key: "items", Label: "销售订单变更明细", Type: "subtable", Readonly: true,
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
		LoadState:   s.loadSalState(billtype.SalOrderChange),
		UpdateState: s.updateSalState(billtype.SalOrderChange),
		BuildWfVars: s.buildOrderChangeWfVars,
		OnApprove:   s.onOrderChangeApprove,
	})

	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType:      billtype.SalOutbound,
		Name:          "销售出库单",
		HasInventory:  true,
		LoadState:     s.loadSalState(billtype.SalOutbound),
		UpdateState:   s.updateSalState(billtype.SalOutbound),
		BuildWfVars:   s.buildOutboundWfVars,
		OnApprove:     s.onOutboundApprove,
		BeforeUnaudit: s.beforeOutboundUnaudit,
		OnUnaudit:     s.onOutboundUnaudit,
	})

	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType:     billtype.SalReturn,
		Name:         "销售退货单",
		HasInventory: true,
		LoadState:    s.loadSalState(billtype.SalReturn),
		UpdateState:  s.updateSalState(billtype.SalReturn),
		BuildWfVars:  s.buildReturnWfVars,
		OnApprove:    s.onReturnApprove,
		OnUnaudit:    s.onReturnUnaudit,
	})
}

func (s *Service) loadSalState(billType string) func(context.Context, uuid.UUID, bool) (*billapi.BillState, error) {
	return func(ctx context.Context, id uuid.UUID, forUpdate bool) (*billapi.BillState, error) {
		db := pgdb.DB(ctx)
		if forUpdate {
			db = db.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		st := &billapi.BillState{ID: id}
		switch billType {
		case billtype.SalPriceList:
			var m model.SalPriceList
			if err := db.Where("id = ?", id).First(&m).Error; err != nil {
				return nil, salStateErr(err)
			}
			st.BillNo, st.BillDate, st.DocStatus = m.BillNo, m.EffectiveFrom, m.DocStatus
			st.SourceChannel, st.Closed = docstate.ChannelManual, m.Closed
			st.WfInstanceID, st.Version = m.WfInstanceID, m.Version
		case billtype.SalPriceChange:
			var m model.SalPriceChange
			if err := db.Where("id = ?", id).First(&m).Error; err != nil {
				return nil, salStateErr(err)
			}
			st.BillNo, st.BillDate, st.DocStatus = m.BillNo, m.BillDate, m.DocStatus
			st.SourceChannel = docstate.ChannelManual
			st.WfInstanceID, st.Version = m.WfInstanceID, m.Version
		case billtype.SalQuotation:
			var m model.SalQuotation
			if err := db.Where("id = ?", id).First(&m).Error; err != nil {
				return nil, salStateErr(err)
			}
			st.BillNo, st.BillDate, st.DocStatus = m.BillNo, m.BillDate, m.DocStatus
			st.SourceChannel, st.Closed = m.SourceChannel, m.Closed
			st.WfInstanceID, st.Version = m.WfInstanceID, m.Version
		case billtype.SalOrder:
			var m model.SalOrder
			if err := db.Where("id = ?", id).First(&m).Error; err != nil {
				return nil, salStateErr(err)
			}
			st.BillNo, st.BillDate, st.DocStatus = m.BillNo, m.BillDate, m.DocStatus
			st.SourceChannel, st.Closed = m.SourceChannel, m.Closed
			st.WfInstanceID, st.Version = m.WfInstanceID, m.Version
		case billtype.SalOrderChange:
			var m model.SalOrderChange
			if err := db.Where("id = ?", id).First(&m).Error; err != nil {
				return nil, salStateErr(err)
			}
			st.BillNo, st.BillDate, st.DocStatus = m.BillNo, m.BillDate, m.DocStatus
			st.SourceChannel = docstate.ChannelManual
			st.WfInstanceID, st.Version = m.WfInstanceID, m.Version
		case billtype.SalOutbound:
			var m model.SalOutbound
			if err := db.Where("id = ?", id).First(&m).Error; err != nil {
				return nil, salStateErr(err)
			}
			st.BillNo, st.BillDate, st.DocStatus = m.BillNo, m.BillDate, m.DocStatus
			st.SourceChannel = m.SourceChannel
			st.WfInstanceID, st.Version = m.WfInstanceID, m.Version
		case billtype.SalReturn:
			var m model.SalReturn
			if err := db.Where("id = ?", id).First(&m).Error; err != nil {
				return nil, salStateErr(err)
			}
			st.BillNo, st.BillDate, st.DocStatus = m.BillNo, m.BillDate, m.DocStatus
			st.SourceChannel = m.SourceChannel
			st.WfInstanceID, st.Version = m.WfInstanceID, m.Version
		default:
			return nil, httpx.BadRequest("未支持的单据类型: " + billType)
		}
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

func salStateErr(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return httpx.NotFound("单据不存在")
	}
	return err
}

func (s *Service) updateSalState(billType string) func(context.Context, uuid.UUID, billapi.StatePatch) error {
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
		case billtype.SalPriceList:
			applySalClosePatch(upd, patch)
			target = &model.SalPriceList{}
		case billtype.SalPriceChange:
			target = &model.SalPriceChange{}
		case billtype.SalQuotation:
			applySalClosePatch(upd, patch)
			target = &model.SalQuotation{}
		case billtype.SalOrder:
			applySalClosePatch(upd, patch)
			target = &model.SalOrder{}
		case billtype.SalOrderChange:
			target = &model.SalOrderChange{}
		case billtype.SalOutbound:
			target = &model.SalOutbound{}
		case billtype.SalReturn:
			target = &model.SalReturn{}
		default:
			return httpx.BadRequest("未支持的单据类型: " + billType)
		}
		upd["version"] = gorm.Expr("version + 1")
		return pgdb.DB(txCtx).Model(target).Where("id = ?", id).Updates(upd).Error
	}
}

func applySalClosePatch(upd map[string]any, patch billapi.StatePatch) {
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

// ==================== 审批变量 ====================

func (s *Service) buildPriceListWfVars(ctx context.Context, id uuid.UUID) (map[string]any, error) {
	var m model.SalPriceList
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, salStateErr(err)
	}
	vars := map[string]any{"billNo": m.BillNo, "customerId": m.CustomerID, "priceLevel": m.PriceLevel, "currencyCode": m.CurrencyCode}
	if m.CustomerID != nil {
		vars["customerId"] = m.CustomerID.String()
	}
	return vars, nil
}

func (s *Service) buildPriceChangeWfVars(ctx context.Context, id uuid.UUID) (map[string]any, error) {
	var m model.SalPriceChange
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, salStateErr(err)
	}
	vars := map[string]any{
		"billNo":          m.BillNo,
		"priceListBillNo": m.PriceListBillNo,
		"priceLevel":      m.PriceLevel,
		"changeSeq":       m.ChangeSeq,
		"currencyCode":    m.CurrencyCode,
	}
	if m.CustomerID != nil {
		vars["customerId"] = m.CustomerID.String()
	}
	return vars, nil
}

func (s *Service) buildQuotationWfVars(ctx context.Context, id uuid.UUID) (map[string]any, error) {
	var m model.SalQuotation
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, salStateErr(err)
	}
	return map[string]any{
		"billNo":             m.BillNo,
		"customerId":         m.CustomerID.String(),
		"currencyCode":       m.CurrencyCode,
		"totalAmountWithTax": m.TotalAmountWithTax.String(),
		"belowFloorPrice":    m.BelowFloorPrice,
		"lowMargin":          m.LowMargin,
		"sourceChannel":      m.SourceChannel,
	}, nil
}

func (s *Service) buildOrderWfVars(ctx context.Context, id uuid.UUID) (map[string]any, error) {
	var m model.SalOrder
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, salStateErr(err)
	}
	customerName := ""
	if s.mdm != nil {
		if c, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeCustomer, m.CustomerID); err == nil && c != nil {
			customerName = c.Name
		}
	}
	var lines []model.SalOrderItem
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
		"customerId":         m.CustomerID.String(),
		"customerName":       customerName,
		"currencyCode":       m.CurrencyCode,
		"totalAmountWithTax": m.TotalAmountWithTax.String(),
		"belowFloorPrice":    m.BelowFloorPrice,
		"lowMargin":          m.LowMargin,
		"sourceChannel":      m.SourceChannel,
		"remark":             m.Remark,
		"items":              rows,
	}
	if m.DeptID != nil {
		vars["deptId"] = m.DeptID.String()
	}
	if m.OwnerID != nil {
		vars["ownerId"] = m.OwnerID.String()
	}
	return vars, nil
}

func (s *Service) buildOrderChangeWfVars(ctx context.Context, id uuid.UUID) (map[string]any, error) {
	var m model.SalOrderChange
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, salStateErr(err)
	}
	customerName := ""
	if s.mdm != nil {
		if c, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeCustomer, m.CustomerID); err == nil && c != nil {
			customerName = c.Name
		}
	}
	var lines []model.SalOrderChangeItem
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
	return map[string]any{
		"billNo":             m.BillNo,
		"orderId":            m.OrderID.String(),
		"orderBillNo":        m.OrderBillNo,
		"customerId":         m.CustomerID.String(),
		"customerName":       customerName,
		"changeReason":       m.ChangeReason,
		"oldAmountWithTax":   m.OldAmountTax.String(),
		"totalAmountWithTax": m.NewAmountTax.String(),
		"items":              rows,
	}, nil
}

func (s *Service) buildOutboundWfVars(ctx context.Context, id uuid.UUID) (map[string]any, error) {
	var m model.SalOutbound
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, salStateErr(err)
	}
	return map[string]any{
		"billNo":             m.BillNo,
		"customerId":         m.CustomerID.String(),
		"warehouseId":        m.WarehouseID.String(),
		"currencyCode":       m.CurrencyCode,
		"totalAmountWithTax": m.TotalAmountWithTax.String(),
		"sourceChannel":      m.SourceChannel,
	}, nil
}

func (s *Service) buildReturnWfVars(ctx context.Context, id uuid.UUID) (map[string]any, error) {
	var m model.SalReturn
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, salStateErr(err)
	}
	return map[string]any{
		"billNo":             m.BillNo,
		"customerId":         m.CustomerID.String(),
		"warehouseId":        m.WarehouseID.String(),
		"returnType":         m.ReturnType,
		"totalAmountWithTax": m.TotalAmountWithTax.String(),
		"sourceChannel":      m.SourceChannel,
	}, nil
}

// ==================== 提交审批入口（与 pur 对齐） ====================

func (s *Service) SubmitPriceList(ctx context.Context, id uuid.UUID, comment string) (*saltypes.PriceListDTO, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法提交审批", nil)
	}
	if _, err := s.bill.Submit(ctx, billapi.ActionReq{BillType: billtype.SalPriceList, BillID: id, Comment: comment}); err != nil {
		return nil, err
	}
	return s.GetPriceList(ctx, id)
}

func (s *Service) beforePriceListSubmit(ctx context.Context, id uuid.UUID) error {
	var hdr model.SalPriceList
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&hdr).Error; err != nil {
		return salStateErr(err)
	}
	if hdr.Closed {
		return httpx.BadRequest("价目表已截止，不可提交")
	}
	return nil
}

func (s *Service) SubmitQuotation(ctx context.Context, id uuid.UUID, comment string) (*saltypes.QuotationDTO, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法提交审批", nil)
	}
	if _, err := visibleQuotation(ctx, pgdb.DB(ctx), id); err != nil {
		return nil, err
	}
	if _, err := s.bill.Submit(ctx, billapi.ActionReq{BillType: billtype.SalQuotation, BillID: id, Comment: comment}); err != nil {
		return nil, err
	}
	return s.GetQuotation(ctx, id)
}

func (s *Service) SubmitOrder(ctx context.Context, id uuid.UUID, comment string) (*saltypes.OrderDTO, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法提交审批", nil)
	}
	if _, err := visibleOrder(ctx, pgdb.DB(ctx), id); err != nil {
		return nil, err
	}
	if _, err := s.bill.Submit(ctx, billapi.ActionReq{BillType: billtype.SalOrder, BillID: id, Comment: comment}); err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, id)
}

func (s *Service) SubmitOrderChange(ctx context.Context, id uuid.UUID, comment string) (*saltypes.OrderChangeDetailResp, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法提交审批", nil)
	}
	if _, err := s.bill.Submit(ctx, billapi.ActionReq{BillType: billtype.SalOrderChange, BillID: id, Comment: comment}); err != nil {
		return nil, err
	}
	return s.GetOrderChange(ctx, id)
}

// onPriceListApprove 销售价目表审批通过后，若存在 replaced_from_id，写一条 TraceOnly 替换追溯链接。
func (s *Service) onPriceListApprove(ctx context.Context, billID uuid.UUID) error {
	if s.bill == nil {
		return nil
	}
	var hdr model.SalPriceList
	if err := pgdb.DB(ctx).Where("id = ?", billID).First(&hdr).Error; err != nil {
		return err
	}
	if hdr.ReplacedFromID == nil || *hdr.ReplacedFromID == uuid.Nil {
		return nil
	}
	return s.bill.Link(ctx, billtype.SalPriceList, hdr.ID, docstate.Approved, []billapi.LinkInput{
		{
			SrcType:   billtype.SalPriceList,
			SrcID:     *hdr.ReplacedFromID,
			SrcLineID: *hdr.ReplacedFromID,
			TgtLineID: hdr.ID,
			Qty:       decimal.NewFromInt(1),
			RuleCode:  "sal_price_list_replace",
			TraceOnly: true,
		},
	})
}
