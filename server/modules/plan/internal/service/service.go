package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	invapi "base-admin/modules/inv/api"
	mdmapi "base-admin/modules/mdm/api"
	mfgapi "base-admin/modules/mfg/api"
	planapi "base-admin/modules/plan/api"
	"base-admin/modules/plan/model"
	purapi "base-admin/modules/pur/api"
	salapi "base-admin/modules/sal/api"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm/clause"
)

var hundred = decimal.NewFromInt(100)

// Service plan 计划管理核心服务（全系统唯一同时依赖 sal/pur/mfg/inv/mdm 的编排中枢）。
type Service struct {
	mdm  mdmapi.Service
	bill billapi.Service
	inv  invapi.Service
	pur  purapi.Service
	sal  salapi.Service
	mfg  mfgapi.Service
	tx   *pgdb.TxManager
}

var _ planapi.Service = (*Service)(nil)

// New 创建 plan 核心服务实例。
func New(
	mdmSvc mdmapi.Service,
	billSvc billapi.Service,
	invSvc invapi.Service,
	purSvc purapi.Service,
	salSvc salapi.Service,
	mfgSvc mfgapi.Service,
) *Service {
	return &Service{
		mdm:  mdmSvc,
		bill: billSvc,
		inv:  invSvc,
		pur:  purSvc,
		sal:  salSvc,
		mfg:  mfgSvc,
	}
}

// BindKernel 绑定内核事务管理器并向 bill 注册 plan_order 源单据提供者。
func (s *Service) BindKernel(k *boot.Kernel) {
	if k != nil {
		s.tx = k.Tx
	}
	if s.bill != nil {
		s.bill.RegisterSource(billtype.PlanOrder, &planOrderSourceProvider{})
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

func (s *Service) resolveMrpWhIDs(ctx context.Context) []uuid.UUID {
	if s.mdm == nil {
		return nil
	}
	whs, err := s.mdm.ListMrpWarehouses(ctx)
	if err != nil {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(whs))
	for _, w := range whs {
		ids = append(ids, w.ID)
	}
	return ids
}

// ============================================================================
// bill.SourceProvider（plan_order）
// ============================================================================

type planOrderSourceProvider struct{}

func (p *planOrderSourceProvider) LockLines(txCtx context.Context, lineIDs []uuid.UUID) (map[uuid.UUID]billapi.SourceLineInfo, error) {
	out := make(map[uuid.UUID]billapi.SourceLineInfo, len(lineIDs))
	if len(lineIDs) == 0 {
		return out, nil
	}
	var rows []model.PlanOrder
	if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ?", lineIDs).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ID] = billapi.SourceLineInfo{
			SrcID:  r.ID,
			LineID: r.ID,
			LineNo: 1,
			Qty:    r.Qty,
			Closed: r.Status == model.PlanOrderCancelled,
		}
	}
	return out, nil
}

func (p *planOrderSourceProvider) Writeback(_ context.Context, _ []billapi.WritebackItem) error {
	return nil
}

func (p *planOrderSourceProvider) Summary(ctx context.Context, billID uuid.UUID) (*billapi.DocSummary, error) {
	var r model.PlanOrder
	if err := pgdb.DB(ctx).Where("id = ?", billID).First(&r).Error; err != nil {
		return nil, nil
	}
	return &billapi.DocSummary{
		BillType:      billtype.PlanOrder,
		BillID:        r.ID.String(),
		BillNo:        r.BillNo,
		DocStatus:     r.Status,
		BillDate:      r.PlanStartDate.Format("2006-01-02"),
		AmountWithTax: "0.00",
	}, nil
}
