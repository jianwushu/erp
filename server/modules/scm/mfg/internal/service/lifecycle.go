package service

import (
	"context"
	"errors"
	"time"

	billapi "base-admin/modules/bill/api"
	"base-admin/modules/scm/mfg/model"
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
// mfg 单据接入 bill 单据生命周期（对齐 pur/sal 方案）
//
// 注册后生产订单的提交/审核/反审核由 bill 引擎驱动：
//   - 提交：bill.Submit → 有启用审批流则建实例并置 pending；无流程则同事务直审；
//   - 审批通过：workflow 同步回调 → bill.handleWorkflowApproved → OnApprove；
//   - 直审：bill.Audit；
//   - 反审核：bill.Unaudit（守卫 + OnUnaudit 冲销/释放预扣）；
//   - 全过程写 bill_doc_log，实现审批痕迹可追溯。
// ============================================================================

// SubmitReq 提交审批入参（可附审批说明）。
type SubmitReq struct {
	Comment string `json:"comment"`
}

// registerBillTypes 向 bill 中台注册生产订单生命周期规格。
func (s *Service) registerBillTypes() {
	if s.bill == nil {
		return
	}
	s.bill.RegisterBillType(billapi.BillTypeSpec{
		BillType:      billtype.MfgOrder,
		Name:          "生产订单",
		LoadState:     s.loadMfgState(billtype.MfgOrder),
		UpdateState:   s.updateMfgState(billtype.MfgOrder),
		BuildWfVars:   s.buildOrderWfVars,
		OnApprove:     s.onOrderApprove,
		BeforeUnaudit: s.beforeOrderUnaudit,
		OnUnaudit:     s.onOrderUnaudit,
	})
}

func (s *Service) loadMfgState(billType string) func(context.Context, uuid.UUID, bool) (*billapi.BillState, error) {
	return func(ctx context.Context, id uuid.UUID, forUpdate bool) (*billapi.BillState, error) {
		db := pgdb.DB(ctx)
		if forUpdate {
			db = db.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		var m model.MfgOrder
		if err := db.Where("id = ?", id).First(&m).Error; err != nil {
			return nil, mfgStateErr(err)
		}
		st := &billapi.BillState{
			ID:            m.ID,
			BillNo:        m.BillNo,
			BillDate:      m.BillDate,
			DocStatus:     m.DocStatus,
			SourceChannel: m.SourceChannel,
			Closed:        m.Closed,
			WfInstanceID:  m.WfInstanceID,
			Version:       m.Version,
		}
		if st.SourceChannel == docstate.ChannelMCP && s.bill != nil {
			confirmed, err := s.bill.IsAIDraftConfirmed(ctx, billtype.MfgOrder, id)
			if err != nil {
				return nil, err
			}
			st.AIConfirmed = confirmed
		}
		return st, nil
	}
}

func mfgStateErr(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return httpx.NotFoundKey("mfg.err.orderNotFound")
	}
	return err
}

func (s *Service) updateMfgState(billType string) func(context.Context, uuid.UUID, billapi.StatePatch) error {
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
		upd["version"] = gorm.Expr("version + 1")
		return pgdb.DB(txCtx).Model(&model.MfgOrder{}).Where("id = ?", id).Updates(upd).Error
	}
}

func (s *Service) buildOrderWfVars(ctx context.Context, id uuid.UUID) (map[string]any, error) {
	var m model.MfgOrder
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, mfgStateErr(err)
	}
	vars := map[string]any{
		"billNo":        m.BillNo,
		"itemId":        m.ItemID.String(),
		"planQty":       m.PlanQty.String(),
		"planTrackNo":   m.PlanTrackNo,
		"priority":      m.Priority,
		"sourceChannel": m.SourceChannel,
	}
	if m.DeptID != nil {
		vars["deptId"] = m.DeptID.String()
	}
	if m.OwnerID != nil {
		vars["ownerId"] = m.OwnerID.String()
	}
	return vars, nil
}

// onOrderApprove 生产订单审核生效的同事务业务效果：审核后进入计划中（planned）态。
// 自动下达预扣在提交/直审调用链返回后按参数 mfg.order.auto_release_on_approve 触发。
func (s *Service) onOrderApprove(txCtx context.Context, id uuid.UUID) error {
	var head model.MfgOrder
	if err := pgdb.DB(txCtx).Where("id = ?", id).First(&head).Error; err != nil {
		return mfgStateErr(err)
	}
	now := time.Now()
	return pgdb.DB(txCtx).Model(&model.MfgOrder{}).Where("id = ?", id).Updates(map[string]any{
		"mfg_status": docstate.MfgPlanned,
		"updated_at": now,
		"version":    gorm.Expr("version + 1"),
	}).Error
}

// beforeOrderUnaudit 反审核前的业务守卫：仅允许未开工、无领料且无下游单据的生产订单反审核。
func (s *Service) beforeOrderUnaudit(ctx context.Context, id uuid.UUID) error {
	var head model.MfgOrder
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return mfgStateErr(err)
	}
	if head.Closed || head.MfgStatus == docstate.MfgStarted || head.MfgStatus == docstate.MfgFinished || head.MfgStatus == docstate.MfgClosed {
		return httpx.BadRequest("生产订单已开工、完工或结案，禁止反审核")
	}
	var issuedCnt int64
	if err := pgdb.DB(ctx).Model(&model.MfgOrderBom{}).
		Where("order_id = ? AND issued_qty > 0", id).
		Count(&issuedCnt).Error; err != nil {
		return err
	}
	if issuedCnt > 0 {
		return httpx.BadRequest("生产订单已有领料，禁止反审核")
	}
	downstreams := []struct {
		table string
		label string
	}{
		{"mfg_pick", "生产领料单"},
		{"mfg_return", "生产退料单"},
		{"mfg_receipt", "生产完工入库单"},
	}
	for _, ds := range downstreams {
		var cnt int64
		if err := pgdb.DB(ctx).Table(ds.table).
			Where("order_id = ? AND deleted_at IS NULL", id).
			Count(&cnt).Error; err != nil {
			return err
		}
		if cnt > 0 {
			return httpx.BadRequest("生产订单已存在下游" + ds.label + "，请先删除或作废后再反审核")
		}
	}
	return nil
}

// onOrderUnaudit 反审核生产订单的同事务业务效果：释放预扣、清空用料行预扣/缺口并回到计划中状态。
func (s *Service) onOrderUnaudit(txCtx context.Context, id uuid.UUID) error {
	db := pgdb.DB(txCtx)
	var head model.MfgOrder
	if err := db.Where("id = ?", id).First(&head).Error; err != nil {
		return mfgStateErr(err)
	}
	if s.inv != nil {
		if err := s.inv.ReleaseReserve(txCtx, billtype.MfgOrder, head.ID, nil); err != nil {
			return err
		}
	}
	if err := db.Model(&model.MfgOrderBom{}).Where("order_id = ?", head.ID).Updates(map[string]any{
		"reserved_qty": decimal.Zero,
		"shortage_qty": decimal.Zero,
	}).Error; err != nil {
		return err
	}
	now := time.Now()
	_ = db.Model(&model.MfgShortageLog{}).
		Where("order_id = ? AND resolved = false", head.ID).
		Updates(map[string]any{"resolved": true, "resolved_at": &now, "updated_at": now}).Error
	uid := currentUserID(txCtx)
	return db.Model(&model.MfgOrder{}).Where("id = ?", head.ID).Updates(map[string]any{
		"mfg_status":  docstate.MfgPlanned,
		"approved_by": nil,
		"approved_at": nil,
		"released_by": nil,
		"released_at": nil,
		"updated_by":  uid,
		"updated_at":  now,
		"version":     gorm.Expr("version + 1"),
	}).Error
}
