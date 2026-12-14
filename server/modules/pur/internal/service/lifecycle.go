package service

import (
	"context"
	"errors"
	"time"

	billapi "base-admin/modules/bill/api"
	"base-admin/modules/pur/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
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

// SubmitReq 提交审批入参（可附审批说明）。
type SubmitReq struct {
	Comment string `json:"comment"`
}

// registerBillTypes 向 bill 中台注册 pur 各单据的生命周期规格。
func (s *Service) registerBillTypes() {
	if s.bill == nil {
		return
	}

	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType:    billtype.PurRequisition,
		Name:        "采购申请单",
		LoadState:   s.loadPurState(billtype.PurRequisition),
		UpdateState: s.updatePurState(billtype.PurRequisition),
		BuildWfVars: s.buildRequisitionWfVars,
	})

	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType:     billtype.PurPriceList,
		Name:         "采购价目表",
		LoadState:    s.loadPurState(billtype.PurPriceList),
		UpdateState:  s.updatePurState(billtype.PurPriceList),
		BuildWfVars:  s.buildPriceListWfVars,
		BeforeSubmit: s.beforePriceListSubmit,
		OnApprove:    s.onPriceListApprove,
	})

	// 采购价目变更单审核后即生效，不支持反审核，需要再次调价请新增变更单。
	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType:     billtype.PurPriceChange,
		Name:         "采购价目变更单",
		LoadState:    s.loadPurState(billtype.PurPriceChange),
		UpdateState:  s.updatePurState(billtype.PurPriceChange),
		BuildWfVars:  s.buildPriceChangeWfVars,
		BeforeSubmit: s.beforePriceChangeSubmit,
		OnApprove:    s.onPriceChangeApprove,
	})

	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType:      billtype.PurOrder,
		Name:          "采购订单",
		LoadState:     s.loadPurState(billtype.PurOrder),
		UpdateState:   s.updatePurState(billtype.PurOrder),
		BuildWfVars:   s.buildOrderWfVars,
		OnApprove:     s.onOrderApprove,
		BeforeUnaudit: s.beforeOrderUnaudit,
	})

	// 采购订单变更单审核后即生效，不支持反审核（回滚会破坏订单/申请单追溯），
	// 需恢复时由用户新增一张反向变更单。
	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType:    billtype.PurOrderChange,
		Name:        "采购订单变更单",
		LoadState:   s.loadPurState(billtype.PurOrderChange),
		UpdateState: s.updatePurState(billtype.PurOrderChange),
		BuildWfVars: s.buildOrderChangeWfVars,
		OnApprove:   s.onOrderChangeApprove,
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
			// 仅采购申请与采购订单具备关闭字段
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
			target = &model.PurRequisition{}
		case billtype.PurOrder:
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
			target = &model.PurOrder{}
		case billtype.PurPriceList:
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
			target = &model.PurPriceList{}
		case billtype.PurPriceChange:
			target = &model.PurPriceChange{}
		case billtype.PurOrderChange:
			target = &model.PurOrderChange{}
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

// ============================================================================
// 审批变量（供 wf_definition 条件分支使用）
// 金额一律以字符串下发，避免浮点误差（引擎按 ParseFloat 比较）。
// ============================================================================

func (s *Service) buildRequisitionWfVars(ctx context.Context, id uuid.UUID) (map[string]any, error) {
	var m model.PurRequisition
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, purStateErr(err)
	}
	vars := map[string]any{
		"billNo":             m.BillNo,
		"totalAmountWithTax": m.EstAmountWithTax.String(),
		"totalAmount":        m.EstAmount.String(),
		"sourceChannel":      m.SourceChannel,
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

func (s *Service) buildOrderWfVars(ctx context.Context, id uuid.UUID) (map[string]any, error) {
	var m model.PurOrder
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, purStateErr(err)
	}
	// 与审核快照口径一致：预估含税金额 = 本位币含税金额 + 运费杂费
	estWithTax := m.BaseAmountWithTax.Add(m.ExtraFee)
	vars := map[string]any{
		"billNo":             m.BillNo,
		"supplierId":         m.SupplierID.String(),
		"currencyCode":       m.CurrencyCode,
		"totalAmountWithTax": estWithTax.String(),
		"amountWithTax":      m.TotalAmountWithTax.String(),
		"hasCompare":         m.HasCompare,
		"sourceChannel":      m.SourceChannel,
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
	if m.SourceCompareID != nil {
		vars["sourceCompareId"] = m.SourceCompareID.String()
	}
	return vars, nil
}

func (s *Service) buildOrderChangeWfVars(ctx context.Context, id uuid.UUID) (map[string]any, error) {
	var m model.PurOrderChange
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, purStateErr(err)
	}
	return map[string]any{
		"billNo":             m.BillNo,
		"orderId":            m.OrderID.String(),
		"orderBillNo":        m.OrderBillNo,
		"supplierId":         m.SupplierID.String(),
		"totalAmountWithTax": m.NewAmountTax.String(),
		"oldAmountWithTax":   m.OldAmountTax.String(),
	}, nil
}
