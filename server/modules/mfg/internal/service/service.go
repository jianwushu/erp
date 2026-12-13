package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	invapi "base-admin/modules/inv/api"
	mdmapi "base-admin/modules/mdm/api"
	msgapi "base-admin/modules/message/api"
	mfgapi "base-admin/modules/mfg/api"
	"base-admin/modules/mfg/model"
	purapi "base-admin/modules/pur/api"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm/clause"
)

var hundred = decimal.NewFromInt(100)

// Service mfg 生产管理核心服务（实现 mfgapi.Service）。
type Service struct {
	mdm  mdmapi.Service
	bill billapi.Service
	inv  invapi.Service
	pur  purapi.Service
	msg  msgapi.Sender
	tx   *pgdb.TxManager
}

var _ mfgapi.Service = (*Service)(nil)

// New 创建 mfg 核心服务实例。
func New(mdmSvc mdmapi.Service, billSvc billapi.Service, invSvc invapi.Service, purSvc purapi.Service, msgSender msgapi.Sender) *Service {
	return &Service{
		mdm:  mdmSvc,
		bill: billSvc,
		inv:  invSvc,
		pur:  purSvc,
		msg:  msgSender,
	}
}

// MDM 返回 mdm 只读服务供同模块 impexp Provider 使用。
func (s *Service) MDM() mdmapi.Service { return s.mdm }

// BindKernel 绑定事务管理器并向 bill/inv 注册提供者。
func (s *Service) BindKernel(k *boot.Kernel) {
	if k != nil {
		s.tx = k.Tx
	}
	if s.bill != nil {
		s.bill.RegisterSource(billtype.MfgOrder, &moSourceProvider{})
		s.bill.RegisterReconcileChecker("mfg", s)
		s.bill.RegisterDashboardProvider("mfg", s.DashboardMetrics)
	}
	if s.inv != nil {
		s.inv.RegisterSupplyDemand(&moSupplyDemandProvider{})
	}
}

func (s *Service) inTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	if s.tx != nil {
		return s.tx.InTx(ctx, fn)
	}
	return fn(ctx)
}

func (s *Service) nextCode(ctx context.Context, bt, fallbackPrefix string) (string, error) {
	if s.bill != nil {
		code, err := s.bill.NextCode(ctx, bt, nil)
		if err == nil && code != "" {
			return code, nil
		}
	}
	return fmt.Sprintf("%s%s%s", fallbackPrefix, time.Now().Format("20060102"), strings.ToUpper(pgdb.NewID().String()[:6])), nil
}

func currentUserID(ctx context.Context) *uuid.UUID {
	if id, ok := auth.FromCtx(ctx); ok && id.UserID != uuid.Nil {
		uid := id.UserID
		return &uid
	}
	return nil
}

func decPtr(d decimal.Decimal) *decimal.Decimal {
	v := d
	return &v
}

func NormalizePage(page, pageSize int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 500 {
		pageSize = 500
	}
	return page, pageSize
}

// ============================================================================
// bill.SourceProvider（mfg_order）
// ============================================================================

type moSourceProvider struct{}

func (p *moSourceProvider) LockLines(txCtx context.Context, lineIDs []uuid.UUID) (map[uuid.UUID]billapi.SourceLineInfo, error) {
	out := make(map[uuid.UUID]billapi.SourceLineInfo, len(lineIDs))
	if len(lineIDs) == 0 {
		return out, nil
	}
	var orders []model.MfgOrder
	if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ?", lineIDs).Find(&orders).Error; err != nil {
		return nil, err
	}
	for _, o := range orders {
		out[o.ID] = billapi.SourceLineInfo{
			SrcID:  o.ID,
			LineID: o.ID,
			LineNo: 1,
			Qty:    o.PlanQty,
			Closed: o.Closed,
		}
	}
	return out, nil
}

func (p *moSourceProvider) Writeback(txCtx context.Context, items []billapi.WritebackItem) error {
	db := pgdb.DB(txCtx)
	for _, it := range items {
		var o model.MfgOrder
		if err := db.Where("id = ?", it.SrcID).First(&o).Error; err != nil {
			continue
		}
		execStatus := docstate.ExecNone
		if it.ExecutedQty.GreaterThanOrEqual(o.PlanQty) && o.PlanQty.IsPositive() {
			execStatus = docstate.ExecDone
		} else if it.ExecutedQty.IsPositive() {
			execStatus = docstate.ExecPartial
		}
		_ = db.Model(&model.MfgOrder{}).Where("id = ?", o.ID).Updates(map[string]any{
			"completed_qty": it.ExecutedQty,
			"exec_status":   execStatus,
		}).Error
	}
	return nil
}

func (p *moSourceProvider) Summary(ctx context.Context, billID uuid.UUID) (*billapi.DocSummary, error) {
	var o model.MfgOrder
	if err := pgdb.DB(ctx).Where("id = ?", billID).First(&o).Error; err != nil {
		return nil, nil
	}
	return &billapi.DocSummary{
		BillType:      billtype.MfgOrder,
		BillID:        o.ID.String(),
		BillNo:        o.BillNo,
		DocStatus:     o.DocStatus,
		BillDate:      o.BillDate.Format("2006-01-02"),
		AmountWithTax: o.EstTotalCost.StringFixed(2),
	}, nil
}

// ============================================================================
// inv.SupplyDemandProvider（在制 MO 产成品预计入库 + 子件预计出库）
// ============================================================================

type moSupplyDemandProvider struct{}

func (p *moSupplyDemandProvider) Name() string { return billtype.MfgOrder }

func (p *moSupplyDemandProvider) ListSupplyDemand(ctx context.Context, filter invapi.SupplyDemandFilter) ([]invapi.SupplyDemandItem, error) {
	db := pgdb.DB(ctx)
	statuses := []string{docstate.Approved}
	if filter.IncludeDraft {
		statuses = append(statuses, docstate.Draft, docstate.Pending)
	}
	var orders []model.MfgOrder
	if err := db.Where("doc_status IN ? AND closed = false AND mfg_status NOT IN ?",
		statuses, []string{docstate.MfgFinished, docstate.MfgClosed}).Find(&orders).Error; err != nil {
		return nil, err
	}
	if len(orders) == 0 {
		return nil, nil
	}

	whSet := make(map[uuid.UUID]bool, len(filter.WarehouseIDs))
	for _, w := range filter.WarehouseIDs {
		whSet[w] = true
	}
	itemSet := make(map[uuid.UUID]bool, len(filter.ItemIDs))
	for _, it := range filter.ItemIDs {
		itemSet[it] = true
	}

	orderMap := make(map[uuid.UUID]model.MfgOrder, len(orders))
	orderIDs := make([]uuid.UUID, 0, len(orders))
	out := make([]invapi.SupplyDemandItem, 0, len(orders)*2)

	for _, o := range orders {
		orderMap[o.ID] = o
		orderIDs = append(orderIDs, o.ID)

		// 1. 产成品预计入库
		remain := o.PlanQty.Sub(o.CompletedQty)
		if remain.IsPositive() {
			whID := invapi.ZeroUUID
			if o.TargetWhID != nil {
				whID = *o.TargetWhID
			}
			if (len(whSet) == 0 || whSet[whID]) && (len(itemSet) == 0 || itemSet[o.ItemID]) {
				expDate := o.BillDate
				if o.PlanEndDate != nil {
					expDate = *o.PlanEndDate
				}
				if matchDateFilter(expDate, filter.FromDate, filter.ToDate) {
					stage := invapi.SupplyDemandStageOpenOrder
					if o.DocStatus == docstate.Draft {
						stage = invapi.SupplyDemandStageDraft
					} else if o.DocStatus == docstate.Pending {
						stage = invapi.SupplyDemandStagePendingAudit
					}
					out = append(out, invapi.SupplyDemandItem{
						Direction:    invapi.DirectionIn,
						Stage:        stage,
						BillType:     billtype.MfgOrder,
						BillID:       o.ID,
						BillNo:       o.BillNo,
						BillLineID:   o.ID,
						WarehouseID:  whID,
						ItemID:       o.ItemID,
						ExpectedDate: expDate,
						Qty:          remain,
						OwnerID:      o.OwnerID,
						PlanTrackNo:  o.PlanTrackNo,
					})
				}
			}
		}
	}

	// 2. 子件预计出库（用料需求）
	var boms []model.MfgOrderBom
	if err := db.Where("order_id IN ?", orderIDs).Find(&boms).Error; err != nil {
		return nil, err
	}
	for _, b := range boms {
		o := orderMap[b.OrderID]
		remainNeed := b.RequiredQty.Sub(b.IssuedQty)
		if !remainNeed.IsPositive() {
			continue
		}
		whID := invapi.ZeroUUID
		if b.IssueWhID != nil {
			whID = *b.IssueWhID
		}
		if (len(whSet) > 0 && !whSet[whID]) || (len(itemSet) > 0 && !itemSet[b.ChildItemID]) {
			continue
		}
		expDate := o.BillDate
		if o.PlanStartDate != nil {
			expDate = *o.PlanStartDate
		}
		if !matchDateFilter(expDate, filter.FromDate, filter.ToDate) {
			continue
		}
		unreserved := remainNeed.Sub(b.ReservedQty)
		if unreserved.IsNegative() {
			unreserved = decimal.Zero
		}
		stage := invapi.SupplyDemandStageOpenOrder
		if o.DocStatus == docstate.Draft {
			stage = invapi.SupplyDemandStageDraft
		} else if o.DocStatus == docstate.Pending {
			stage = invapi.SupplyDemandStagePendingAudit
		}
		out = append(out, invapi.SupplyDemandItem{
			Direction:     invapi.DirectionOut,
			Stage:         stage,
			BillType:      billtype.MfgOrder,
			BillID:        o.ID,
			BillNo:        o.BillNo,
			BillLineID:    b.ID,
			WarehouseID:   whID,
			ItemID:        b.ChildItemID,
			ExpectedDate:  expDate,
			Qty:           remainNeed,
			UnreservedQty: unreserved,
			OwnerID:       o.OwnerID,
			PlanTrackNo:   o.PlanTrackNo,
		})
	}
	return out, nil
}

func matchDateFilter(d time.Time, from, to *time.Time) bool {
	if from != nil && d.Before(*from) {
		return false
	}
	if to != nil && d.After(*to) {
		return false
	}
	return true
}
