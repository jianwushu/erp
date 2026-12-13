package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	finapi "base-admin/modules/fin/api"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/fin/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Service fin 财务接口核心服务（实现 finapi.Service）。
type Service struct {
	mdm  mdmapi.Service
	bill billapi.Service
	tx   *pgdb.TxManager
}

var _ finapi.Service = (*Service)(nil)

func New(mdmSvc mdmapi.Service, billSvc billapi.Service) *Service {
	return &Service{mdm: mdmSvc, bill: billSvc}
}

func (s *Service) MDM() mdmapi.Service { return s.mdm }

// BindKernel 绑定事务管理器并向 bill_outbox 订阅 bill.doc.approved 事件。
func (s *Service) BindKernel(k *boot.Kernel) {
	if k != nil {
		s.tx = k.Tx
	}
	if s.bill != nil {
		s.bill.Subscribe(billapi.TopicDocApproved, "fin.ap_ar", s.HandleDocApproved)
		s.bill.RegisterReconcileChecker("fin", s)
		s.bill.RegisterDashboardProvider("fin", s.DashboardMetrics)
	}
}

func (s *Service) inTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	if s.tx != nil {
		return s.tx.InTx(ctx, fn)
	}
	return fn(ctx)
}

func (s *Service) nextCode(ctx context.Context, bt, prefix string) (string, error) {
	if s.bill != nil {
		code, err := s.bill.NextCode(ctx, bt, nil)
		if err == nil && code != "" {
			return code, nil
		}
	}
	return fmt.Sprintf("%s%s%s", prefix, time.Now().Format("20060102"), strings.ToUpper(pgdb.NewID().String()[:6])), nil
}

func currentUserID(ctx context.Context) *uuid.UUID {
	if id, ok := auth.FromCtx(ctx); ok && id.UserID != uuid.Nil {
		uid := id.UserID
		return &uid
	}
	return nil
}

// ============================================================================
// 对外契约 finapi.Service 实现（供 sal 信用控制、客户 360 回款准时率与反审核守卫调用）
// ============================================================================

// ArBalance 查询客户当前未核销应收总余额与已逾期金额。
func (s *Service) ArBalance(ctx context.Context, customerID uuid.UUID) (*finapi.ArBalanceResp, error) {
	res := &finapi.ArBalanceResp{CustomerID: customerID}
	if customerID == uuid.Nil {
		return res, nil
	}
	db := pgdb.DB(ctx)
	if db == nil {
		return res, nil
	}
	type agg struct {
		Total   decimal.Decimal
		Overdue decimal.Decimal
	}
	var a agg
	today := time.Now().Format("2006-01-02")
	err := db.Table("fin_ar").
		Select("COALESCE(SUM(balance_amount), 0) AS total, COALESCE(SUM(CASE WHEN due_date IS NOT NULL AND due_date < ? AND balance_amount > 0 THEN balance_amount ELSE 0 END), 0) AS overdue", today).
		Where("deleted_at IS NULL AND customer_id = ? AND doc_status = ?", customerID, docstate.Approved).
		Scan(&a).Error
	if err != nil {
		return nil, err
	}
	res.TotalBalance = money.RoundAmount(a.Total)
	res.OverdueAmount = money.RoundAmount(a.Overdue)
	return res, nil
}

func (s *Service) CustomerArBalance(ctx context.Context, customerID uuid.UUID) (decimal.Decimal, decimal.Decimal, error) {
	resp, err := s.ArBalance(ctx, customerID)
	if err != nil || resp == nil {
		return decimal.Zero, decimal.Zero, err
	}
	return resp.TotalBalance, resp.OverdueAmount, nil
}

// CustomerOnTimePaymentRate 计算客户近 since 以来到期应收的账期内按时核销比例（docs/27 §3.2）。
func (s *Service) CustomerOnTimePaymentRate(ctx context.Context, customerID uuid.UUID, since time.Time) (decimal.Decimal, bool, error) {
	if customerID == uuid.Nil {
		return decimal.NewFromInt(100), false, nil
	}
	db := pgdb.DB(ctx)
	if db == nil {
		return decimal.NewFromInt(100), false, nil
	}
	today := time.Now().Truncate(24 * time.Hour)
	var rows []model.FinAR
	if err := db.Where("customer_id = ? AND doc_status = ? AND is_red = FALSE AND due_date IS NOT NULL AND due_date >= ? AND due_date <= ?",
		customerID, docstate.Approved, since, today).Find(&rows).Error; err != nil {
		return decimal.Zero, false, err
	}
	if len(rows) == 0 {
		return decimal.NewFromInt(100), false, nil
	}
	var totalDue, onTimeSettled decimal.Decimal
	for _, r := range rows {
		if !r.AmountWithTax.IsPositive() {
			continue
		}
		totalDue = totalDue.Add(r.AmountWithTax)
		if r.BalanceAmount.LessThanOrEqual(decimal.Zero) && r.LastSettledAt != nil && r.DueDate != nil {
			if !r.LastSettledAt.Truncate(24 * time.Hour).After(r.DueDate.Truncate(24 * time.Hour)) {
				onTimeSettled = onTimeSettled.Add(r.AmountWithTax)
			}
		}
	}
	if !totalDue.IsPositive() {
		return decimal.NewFromInt(100), false, nil
	}
	rate := onTimeSettled.Div(totalDue).Mul(decimal.NewFromInt(100)).Round(2)
	return rate, true, nil
}

// HasSettledOrVouchered 检查来源业务单据对应的应付/应收是否已核销或已生成凭证（docs/28 §2）。
func (s *Service) HasSettledOrVouchered(ctx context.Context, sourceBillType string, sourceBillID uuid.UUID) (bool, error) {
	if sourceBillID == uuid.Nil {
		return false, nil
	}
	db := pgdb.DB(ctx)
	var cnt int64
	_ = db.Model(&model.FinAP{}).
		Where("source_bill_type = ? AND source_bill_id = ? AND (settled_amount <> 0 OR voucher_id IS NOT NULL)", sourceBillType, sourceBillID).
		Count(&cnt).Error
	if cnt > 0 {
		return true, nil
	}
	_ = db.Model(&model.FinAR{}).
		Where("source_bill_type = ? AND source_bill_id = ? AND (settled_amount <> 0 OR voucher_id IS NOT NULL)", sourceBillType, sourceBillID).
		Count(&cnt).Error
	return cnt > 0, nil
}
