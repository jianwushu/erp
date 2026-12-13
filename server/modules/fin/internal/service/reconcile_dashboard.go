package service

import (
	"context"
	"fmt"
	"time"

	billapi "base-admin/modules/bill/api"
	"base-admin/modules/fin/model"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const maxFinReconcileSamples = 50

// ReconcileChecks 执行财务模块不变式检查：I10 应收/应付余额与核销记录一致。
func (s *Service) ReconcileChecks(ctx context.Context) ([]billapi.ReconcileCheckResult, error) {
	return []billapi.ReconcileCheckResult{
		s.checkI10FinBalances(ctx),
	}, nil
}

func (s *Service) checkI10FinBalances(ctx context.Context) billapi.ReconcileCheckResult {
	res := billapi.ReconcileCheckResult{
		Code:   "I10",
		Name:   "应收应付余额一致（fin_ar/fin_ap vs fin_settle）",
		Module: "fin",
		Status: "passed",
	}
	db := pgdb.DB(ctx)

	type settleAgg struct {
		Direction    string          `gorm:"column:direction"`
		TargetBillID uuid.UUID       `gorm:"column:target_bill_id"`
		SettledSum   decimal.Decimal `gorm:"column:settled_sum"`
	}
	var settles []settleAgg
	if err := db.Model(&model.FinSettle{}).
		Select("direction, target_bill_id, COALESCE(SUM(settle_amount), 0) AS settled_sum").
		Where("is_reversed = false").
		Group("direction, target_bill_id").
		Scan(&settles).Error; err != nil {
		res.Status = "failed"
		res.DiffCount = 1
		res.Error = err.Error()
		return res
	}
	apSettled := make(map[uuid.UUID]decimal.Decimal)
	arSettled := make(map[uuid.UUID]decimal.Decimal)
	for _, st := range settles {
		if st.Direction == "ap" {
			apSettled[st.TargetBillID] = st.SettledSum
		} else if st.Direction == "ar" {
			arSettled[st.TargetBillID] = st.SettledSum
		}
	}

	var aps []model.FinAP
	if err := db.Find(&aps).Error; err != nil {
		res.Status = "failed"
		res.DiffCount = 1
		res.Error = err.Error()
		return res
	}
	for _, ap := range aps {
		expSettled := apSettled[ap.ID]
		expBal := ap.AmountWithTax.Sub(expSettled)
		if !ap.SettledAmount.Equal(expSettled) || !ap.BalanceAmount.Equal(expBal) {
			res.DiffCount++
			if len(res.Samples) < maxFinReconcileSamples {
				res.Samples = append(res.Samples, billapi.ReconcileDiff{
					Key:      "fin_ap:" + ap.BillNo,
					Summary:  "应付单余额/已核销金额与核销流水不一致",
					Expected: fmt.Sprintf("settled=%s, balance=%s", expSettled.StringFixed(2), expBal.StringFixed(2)),
					Actual:   fmt.Sprintf("settled=%s, balance=%s", ap.SettledAmount.StringFixed(2), ap.BalanceAmount.StringFixed(2)),
					Diff:     ap.BalanceAmount.Sub(expBal).StringFixed(2),
				})
			}
		}
	}

	var ars []model.FinAR
	if err := db.Find(&ars).Error; err != nil {
		res.Status = "failed"
		res.DiffCount = 1
		res.Error = err.Error()
		return res
	}
	for _, ar := range ars {
		expSettled := arSettled[ar.ID]
		expBal := ar.AmountWithTax.Sub(expSettled)
		if !ar.SettledAmount.Equal(expSettled) || !ar.BalanceAmount.Equal(expBal) {
			res.DiffCount++
			if len(res.Samples) < maxFinReconcileSamples {
				res.Samples = append(res.Samples, billapi.ReconcileDiff{
					Key:      "fin_ar:" + ar.BillNo,
					Summary:  "应收单余额/已核销金额与核销流水不一致",
					Expected: fmt.Sprintf("settled=%s, balance=%s", expSettled.StringFixed(2), expBal.StringFixed(2)),
					Actual:   fmt.Sprintf("settled=%s, balance=%s", ar.SettledAmount.StringFixed(2), ar.BalanceAmount.StringFixed(2)),
					Diff:     ar.BalanceAmount.Sub(expBal).StringFixed(2),
				})
			}
		}
	}

	if res.DiffCount > 0 {
		res.Status = "failed"
	}
	return res
}

// DashboardMetrics 返回财务模块驾驶舱指标（应收余额、逾期应收、应付余额、逾期应付、待审单据数）。
func (s *Service) DashboardMetrics(ctx context.Context) (map[string]any, error) {
	db := pgdb.DB(ctx)
	today := time.Now().Format("2006-01-02")

	canSeeSal := false
	canSeePur := false
	if sc, ok := authz.FromCtx(ctx); ok && sc != nil {
		canSeeSal = sc.HasPerm("erp:field:sal_price")
		canSeePur = sc.HasPerm("erp:field:pur_price")
	}

	var arBalance, arOverdue, apBalance, apOverdue decimal.Decimal
	_ = db.Model(&model.FinAR{}).
		Select("COALESCE(SUM(balance_amount), 0)").
		Where("doc_status = ?", docstate.Approved).
		Scan(&arBalance).Error
	_ = db.Model(&model.FinAR{}).
		Select("COALESCE(SUM(balance_amount), 0)").
		Where("doc_status = ? AND balance_amount > 0 AND due_date IS NOT NULL AND due_date < ?", docstate.Approved, today).
		Scan(&arOverdue).Error

	_ = db.Model(&model.FinAP{}).
		Select("COALESCE(SUM(balance_amount), 0)").
		Where("doc_status = ?", docstate.Approved).
		Scan(&apBalance).Error
	_ = db.Model(&model.FinAP{}).
		Select("COALESCE(SUM(balance_amount), 0)").
		Where("doc_status = ? AND balance_amount > 0 AND due_date IS NOT NULL AND due_date < ?", docstate.Approved, today).
		Scan(&apOverdue).Error

	var pendingCount int64
	for _, tbl := range []string{"fin_ap", "fin_ar", "fin_payment", "fin_collection", "fin_voucher"} {
		var c int64
		_ = db.Table(tbl).Where("doc_status = ? AND deleted_at IS NULL", docstate.Pending).Count(&c).Error
		pendingCount += c
	}

	res := map[string]any{
		"arMasked":     !canSeeSal,
		"apMasked":     !canSeePur,
		"pendingCount": pendingCount,
	}
	if canSeeSal {
		res["arBalance"] = arBalance.StringFixed(2)
		res["arOverdue"] = arOverdue.StringFixed(2)
	} else {
		res["arBalance"] = nil
		res["arOverdue"] = nil
	}
	if canSeePur {
		res["apBalance"] = apBalance.StringFixed(2)
		res["apOverdue"] = apOverdue.StringFixed(2)
	} else {
		res["apBalance"] = nil
		res["apOverdue"] = nil
	}
	return res, nil
}
