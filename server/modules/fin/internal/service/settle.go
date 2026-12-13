package service

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/fin/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ============================================================================
// 付款单（fin_payment）、收款单（fin_collection）、核销（fin_settle）与往来对账单
// ============================================================================

type FundDocSaveReq struct {
	PartnerID     uuid.UUID       `json:"partnerId" binding:"required"`
	BillDate      string          `json:"billDate"`
	FundType      string          `json:"fundType"` // normal / prepay / precollect
	BankAccount   string          `json:"bankAccount"`
	PayMethod     string          `json:"payMethod"`
	CurrencyCode  string          `json:"currencyCode"`
	Amount        decimal.Decimal `json:"amount" binding:"required"`
	AttachmentIDs []string        `json:"attachmentIds"`
	Remark        string          `json:"remark"`
}

type PaymentRow struct {
	model.FinPayment
	SupplierCode string `json:"supplierCode"`
	SupplierName string `json:"supplierName"`
}

type CollectionRow struct {
	model.FinCollection
	CustomerCode string `json:"customerCode"`
	CustomerName string `json:"customerName"`
}

func (s *Service) ListPayments(ctx context.Context, req APARListReq) ([]PaymentRow, int64, error) {
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 || req.PageSize > 200 {
		req.PageSize = 20
	}
	q := pgdb.DB(ctx).Model(&model.FinPayment{})
	if req.PartnerID != nil && *req.PartnerID != uuid.Nil {
		q = q.Where("supplier_id = ?", *req.PartnerID)
	}
	if strings.TrimSpace(req.DocStatus) != "" {
		q = q.Where("doc_status = ?", strings.TrimSpace(req.DocStatus))
	}
	if req.OnlyOpen {
		q = q.Where("unsettled_amount > 0")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.FinPayment
	if err := q.Order("bill_date DESC, created_at DESC").
		Offset((req.Page - 1) * req.PageSize).Limit(req.PageSize).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	out := make([]PaymentRow, 0, len(list))
	for _, it := range list {
		row := PaymentRow{FinPayment: it}
		if s.mdm != nil {
			if p, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, it.SupplierID); err == nil && p != nil {
				row.SupplierCode = p.Code
				row.SupplierName = p.Name
			}
		}
		out = append(out, row)
	}
	return out, total, nil
}

func (s *Service) CreatePayment(ctx context.Context, req FundDocSaveReq) (*model.FinPayment, error) {
	if !req.Amount.IsPositive() {
		return nil, httpx.BadRequest("付款金额必须大于 0")
	}
	billDate := time.Now().Truncate(24 * time.Hour)
	if t, err := time.Parse("2006-01-02", strings.TrimSpace(req.BillDate)); err == nil {
		billDate = t
	}
	billNo, err := s.nextCode(ctx, billtype.FinPayment, "PAY")
	if err != nil {
		return nil, err
	}
	attJSON := "[]"
	if len(req.AttachmentIDs) > 0 {
		if b, err := json.Marshal(req.AttachmentIDs); err == nil {
			attJSON = string(b)
		}
	}
	payType := strings.TrimSpace(req.FundType)
	if payType != "prepay" {
		payType = "normal"
	}
	payMethod := strings.TrimSpace(req.PayMethod)
	if payMethod == "" {
		payMethod = "bank_transfer"
	}
	cur := strings.TrimSpace(req.CurrencyCode)
	if cur == "" {
		cur = "CNY"
	}
	amt := money.RoundAmount(req.Amount)
	rec := model.FinPayment{
		BillNo:          billNo,
		BillDate:        billDate,
		SupplierID:      req.PartnerID,
		PayType:         payType,
		BankAccount:     strings.TrimSpace(req.BankAccount),
		PayMethod:       payMethod,
		CurrencyCode:    cur,
		ExchangeRate:    decimal.NewFromInt(1),
		Amount:          amt,
		SettledAmount:   decimal.Zero,
		UnsettledAmount: amt,
		AttachmentIDs:   attJSON,
		DocStatus:       docstate.Draft,
		Remark:          strings.TrimSpace(req.Remark),
		Version:         1,
	}
	if err := pgdb.DB(ctx).Create(&rec).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

func (s *Service) AuditPayment(ctx context.Context, id uuid.UUID) (*model.FinPayment, error) {
	var rec model.FinPayment
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&rec).Error; err != nil {
		return nil, err
	}
	if rec.DocStatus == docstate.Approved {
		return &rec, nil
	}
	now := time.Now()
	uid := currentUserID(ctx)
	if err := pgdb.DB(ctx).Model(&rec).Updates(map[string]any{
		"doc_status":  docstate.Approved,
		"approved_by": uid,
		"approved_at": &now,
		"version":     gorm.Expr("version + 1"),
	}).Error; err != nil {
		return nil, err
	}
	rec.DocStatus = docstate.Approved
	return &rec, nil
}

func (s *Service) UnauditPayment(ctx context.Context, id uuid.UUID) (*model.FinPayment, error) {
	var rec model.FinPayment
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&rec).Error; err != nil {
		return nil, err
	}
	if !rec.SettledAmount.IsZero() || rec.VoucherID != nil {
		return nil, httpx.BadRequest("付款单已核销或已生成凭证，请先取消核销/红冲凭证")
	}
	if err := pgdb.DB(ctx).Model(&rec).Updates(map[string]any{
		"doc_status":  docstate.Draft,
		"approved_by": nil,
		"approved_at": nil,
		"version":     gorm.Expr("version + 1"),
	}).Error; err != nil {
		return nil, err
	}
	rec.DocStatus = docstate.Draft
	return &rec, nil
}

func (s *Service) DeletePayment(ctx context.Context, id uuid.UUID) error {
	var rec model.FinPayment
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&rec).Error; err != nil {
		return err
	}
	if rec.DocStatus == docstate.Approved {
		return httpx.BadRequest("已审核付款单不可删除")
	}
	return pgdb.DB(ctx).Delete(&rec).Error
}

func (s *Service) ListCollections(ctx context.Context, req APARListReq) ([]CollectionRow, int64, error) {
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 || req.PageSize > 200 {
		req.PageSize = 20
	}
	q := pgdb.DB(ctx).Model(&model.FinCollection{})
	if req.PartnerID != nil && *req.PartnerID != uuid.Nil {
		q = q.Where("customer_id = ?", *req.PartnerID)
	}
	if strings.TrimSpace(req.DocStatus) != "" {
		q = q.Where("doc_status = ?", strings.TrimSpace(req.DocStatus))
	}
	if req.OnlyOpen {
		q = q.Where("unsettled_amount > 0")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.FinCollection
	if err := q.Order("bill_date DESC, created_at DESC").
		Offset((req.Page - 1) * req.PageSize).Limit(req.PageSize).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	out := make([]CollectionRow, 0, len(list))
	for _, it := range list {
		row := CollectionRow{FinCollection: it}
		if s.mdm != nil {
			if p, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeCustomer, it.CustomerID); err == nil && p != nil {
				row.CustomerCode = p.Code
				row.CustomerName = p.Name
			}
		}
		out = append(out, row)
	}
	return out, total, nil
}

func (s *Service) CreateCollection(ctx context.Context, req FundDocSaveReq) (*model.FinCollection, error) {
	if !req.Amount.IsPositive() {
		return nil, httpx.BadRequest("收款金额必须大于 0")
	}
	billDate := time.Now().Truncate(24 * time.Hour)
	if t, err := time.Parse("2006-01-02", strings.TrimSpace(req.BillDate)); err == nil {
		billDate = t
	}
	billNo, err := s.nextCode(ctx, billtype.FinCollection, "REC")
	if err != nil {
		return nil, err
	}
	attJSON := "[]"
	if len(req.AttachmentIDs) > 0 {
		if b, err := json.Marshal(req.AttachmentIDs); err == nil {
			attJSON = string(b)
		}
	}
	colType := strings.TrimSpace(req.FundType)
	if colType != "precollect" {
		colType = "normal"
	}
	payMethod := strings.TrimSpace(req.PayMethod)
	if payMethod == "" {
		payMethod = "bank_transfer"
	}
	cur := strings.TrimSpace(req.CurrencyCode)
	if cur == "" {
		cur = "CNY"
	}
	amt := money.RoundAmount(req.Amount)
	rec := model.FinCollection{
		BillNo:          billNo,
		BillDate:        billDate,
		CustomerID:      req.PartnerID,
		CollectType:     colType,
		BankAccount:     strings.TrimSpace(req.BankAccount),
		PayMethod:       payMethod,
		CurrencyCode:    cur,
		ExchangeRate:    decimal.NewFromInt(1),
		Amount:          amt,
		SettledAmount:   decimal.Zero,
		UnsettledAmount: amt,
		AttachmentIDs:   attJSON,
		DocStatus:       docstate.Draft,
		Remark:          strings.TrimSpace(req.Remark),
		Version:         1,
	}
	if err := pgdb.DB(ctx).Create(&rec).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

func (s *Service) AuditCollection(ctx context.Context, id uuid.UUID) (*model.FinCollection, error) {
	var rec model.FinCollection
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&rec).Error; err != nil {
		return nil, err
	}
	if rec.DocStatus == docstate.Approved {
		return &rec, nil
	}
	now := time.Now()
	uid := currentUserID(ctx)
	if err := pgdb.DB(ctx).Model(&rec).Updates(map[string]any{
		"doc_status":  docstate.Approved,
		"approved_by": uid,
		"approved_at": &now,
		"version":     gorm.Expr("version + 1"),
	}).Error; err != nil {
		return nil, err
	}
	rec.DocStatus = docstate.Approved
	return &rec, nil
}

func (s *Service) UnauditCollection(ctx context.Context, id uuid.UUID) (*model.FinCollection, error) {
	var rec model.FinCollection
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&rec).Error; err != nil {
		return nil, err
	}
	if !rec.SettledAmount.IsZero() || rec.VoucherID != nil {
		return nil, httpx.BadRequest("收款单已核销或已生成凭证，请先取消核销/红冲凭证")
	}
	if err := pgdb.DB(ctx).Model(&rec).Updates(map[string]any{
		"doc_status":  docstate.Draft,
		"approved_by": nil,
		"approved_at": nil,
		"version":     gorm.Expr("version + 1"),
	}).Error; err != nil {
		return nil, err
	}
	rec.DocStatus = docstate.Draft
	return &rec, nil
}

func (s *Service) DeleteCollection(ctx context.Context, id uuid.UUID) error {
	var rec model.FinCollection
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&rec).Error; err != nil {
		return err
	}
	if rec.DocStatus == docstate.Approved {
		return httpx.BadRequest("已审核收款单不可删除")
	}
	return pgdb.DB(ctx).Delete(&rec).Error
}

// ============================================================================
// 核销引擎（自动 FIFO 核销 / 手工核销 / 取消核销）
// ============================================================================

type SettleManualItem struct {
	TargetBillID uuid.UUID       `json:"targetBillId" binding:"required"`
	Amount       decimal.Decimal `json:"amount" binding:"required"`
}

type SettleReq struct {
	Direction  string             `json:"direction" binding:"required"` // ap / ar
	FundBillID uuid.UUID          `json:"fundBillId" binding:"required"`
	AutoFIFO   bool               `json:"autoFifo"`
	Items      []SettleManualItem `json:"items"`
	Remark     string             `json:"remark"`
}

// FIFOAllocation 纯函数：将一笔收/付款未核销金额按到期日 FIFO 分配到候选应收/应付单。
type FIFOCandidate struct {
	ID      uuid.UUID
	Balance decimal.Decimal
}

type FIFOPlan struct {
	TargetID uuid.UUID
	Amount   decimal.Decimal
}

func PlanFIFOSettlement(fundAvail decimal.Decimal, candidates []FIFOCandidate) []FIFOPlan {
	rem := money.RoundAmount(fundAvail)
	if !rem.IsPositive() {
		return nil
	}
	plans := make([]FIFOPlan, 0)
	for _, c := range candidates {
		if !rem.IsPositive() {
			break
		}
		if !c.Balance.IsPositive() {
			continue
		}
		take := rem
		if c.Balance.LessThan(take) {
			take = c.Balance
		}
		take = money.RoundAmount(take)
		if take.IsPositive() {
			plans = append(plans, FIFOPlan{TargetID: c.ID, Amount: take})
			rem = money.RoundAmount(rem.Sub(take))
		}
	}
	return plans
}

// ExecuteSettle 执行付款↔应付或收款↔应收核销（满足不变式 I10）。
func (s *Service) ExecuteSettle(ctx context.Context, req SettleReq) ([]model.FinSettle, error) {
	dir := strings.ToLower(strings.TrimSpace(req.Direction))
	if dir != "ap" && dir != "ar" {
		return nil, httpx.BadRequest("direction 必须为 ap 或 ar")
	}
	var created []model.FinSettle
	now := time.Now()
	uid := currentUserID(ctx)

	err := s.inTx(ctx, func(txCtx context.Context) error {
		tx := pgdb.DB(txCtx)
		if dir == "ap" {
			var pay model.FinPayment
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", req.FundBillID).First(&pay).Error; err != nil {
				return err
			}
			if pay.DocStatus != docstate.Approved {
				return httpx.BadRequest("仅已审核的付款单可参与核销")
			}
			if !pay.UnsettledAmount.IsPositive() {
				return httpx.BadRequest("该付款单已全部核销")
			}

			plans := make([]FIFOPlan, 0)
			if req.AutoFIFO {
				var aps []model.FinAP
				if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
					Where("supplier_id = ? AND doc_status = ? AND balance_amount > 0", pay.SupplierID, docstate.Approved).
					Order("due_date ASC NULLS LAST, bill_date ASC, created_at ASC").Find(&aps).Error; err != nil {
					return err
				}
				cands := make([]FIFOCandidate, 0, len(aps))
				for _, a := range aps {
					cands = append(cands, FIFOCandidate{ID: a.ID, Balance: a.BalanceAmount})
				}
				plans = PlanFIFOSettlement(pay.UnsettledAmount, cands)
			} else {
				for _, it := range req.Items {
					if it.Amount.IsPositive() {
						plans = append(plans, FIFOPlan{TargetID: it.TargetBillID, Amount: money.RoundAmount(it.Amount)})
					}
				}
			}
			if len(plans) == 0 {
				return httpx.BadRequest("无可核销的应付单")
			}

			totalUsed := decimal.Zero
			for _, p := range plans {
				var ap model.FinAP
				if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", p.TargetID).First(&ap).Error; err != nil {
					return err
				}
				if ap.SupplierID != pay.SupplierID || ap.DocStatus != docstate.Approved {
					return httpx.BadRequest("应付单供应商不匹配或未审核")
				}
				if p.Amount.GreaterThan(ap.BalanceAmount) {
					return httpx.BadRequest("核销金额超过应付单余额: " + ap.BillNo)
				}
				newSettled := money.RoundAmount(ap.SettledAmount.Add(p.Amount))
				newBal := money.RoundAmount(ap.AmountWithTax.Sub(newSettled))
				if err := AssertBalanceInvariant(ap.AmountWithTax, newSettled, newBal); err != nil {
					return err
				}
				if err := tx.Model(&ap).Updates(map[string]any{
					"settled_amount": newSettled,
					"balance_amount": newBal,
					"version":        gorm.Expr("version + 1"),
				}).Error; err != nil {
					return err
				}
				rec := model.FinSettle{
					ID:           pgdb.NewID(),
					Direction:    "ap",
					TargetBillID: ap.ID,
					TargetBillNo: ap.BillNo,
					FundBillID:   pay.ID,
					FundBillNo:   pay.BillNo,
					PartnerID:    pay.SupplierID,
					SettleDate:   now.Truncate(24 * time.Hour),
					SettleAmount: p.Amount,
					Remark:       strings.TrimSpace(req.Remark),
					CreatedBy:    uid,
				}
				if err := tx.Create(&rec).Error; err != nil {
					return err
				}
				created = append(created, rec)
				totalUsed = totalUsed.Add(p.Amount)
			}

			if totalUsed.GreaterThan(pay.UnsettledAmount) {
				return httpx.BadRequest("核销总额超过付款单可核销余额")
			}
			newPaySettled := money.RoundAmount(pay.SettledAmount.Add(totalUsed))
			newPayUnsettled := money.RoundAmount(pay.Amount.Sub(newPaySettled))
			return tx.Model(&pay).Updates(map[string]any{
				"settled_amount":   newPaySettled,
				"unsettled_amount": newPayUnsettled,
				"version":          gorm.Expr("version + 1"),
			}).Error
		}

		// AR 核销
		var col model.FinCollection
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", req.FundBillID).First(&col).Error; err != nil {
			return err
		}
		if col.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核的收款单可参与核销")
		}
		if !col.UnsettledAmount.IsPositive() {
			return httpx.BadRequest("该收款单已全部核销")
		}

		plans := make([]FIFOPlan, 0)
		if req.AutoFIFO {
			var ars []model.FinAR
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("customer_id = ? AND doc_status = ? AND balance_amount > 0", col.CustomerID, docstate.Approved).
				Order("due_date ASC NULLS LAST, bill_date ASC, created_at ASC").Find(&ars).Error; err != nil {
				return err
			}
			cands := make([]FIFOCandidate, 0, len(ars))
			for _, a := range ars {
				cands = append(cands, FIFOCandidate{ID: a.ID, Balance: a.BalanceAmount})
			}
			plans = PlanFIFOSettlement(col.UnsettledAmount, cands)
		} else {
			for _, it := range req.Items {
				if it.Amount.IsPositive() {
					plans = append(plans, FIFOPlan{TargetID: it.TargetBillID, Amount: money.RoundAmount(it.Amount)})
				}
			}
		}
		if len(plans) == 0 {
			return httpx.BadRequest("无可核销的应收单")
		}

		totalUsed := decimal.Zero
		for _, p := range plans {
			var ar model.FinAR
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", p.TargetID).First(&ar).Error; err != nil {
				return err
			}
			if ar.CustomerID != col.CustomerID || ar.DocStatus != docstate.Approved {
				return httpx.BadRequest("应收单客户不匹配或未审核")
			}
			if p.Amount.GreaterThan(ar.BalanceAmount) {
				return httpx.BadRequest("核销金额超过应收单余额: " + ar.BillNo)
			}
			newSettled := money.RoundAmount(ar.SettledAmount.Add(p.Amount))
			newBal := money.RoundAmount(ar.AmountWithTax.Sub(newSettled))
			if err := AssertBalanceInvariant(ar.AmountWithTax, newSettled, newBal); err != nil {
				return err
			}
			if err := tx.Model(&ar).Updates(map[string]any{
				"settled_amount":  newSettled,
				"balance_amount":  newBal,
				"last_settled_at": &now,
				"version":         gorm.Expr("version + 1"),
			}).Error; err != nil {
				return err
			}
			rec := model.FinSettle{
				ID:           pgdb.NewID(),
				Direction:    "ar",
				TargetBillID: ar.ID,
				TargetBillNo: ar.BillNo,
				FundBillID:   col.ID,
				FundBillNo:   col.BillNo,
				PartnerID:    col.CustomerID,
				SettleDate:   now.Truncate(24 * time.Hour),
				SettleAmount: p.Amount,
				Remark:       strings.TrimSpace(req.Remark),
				CreatedBy:    uid,
			}
			if err := tx.Create(&rec).Error; err != nil {
				return err
			}
			created = append(created, rec)
			totalUsed = totalUsed.Add(p.Amount)
		}

		if totalUsed.GreaterThan(col.UnsettledAmount) {
			return httpx.BadRequest("核销总额超过收款单可核销余额")
		}
		newColSettled := money.RoundAmount(col.SettledAmount.Add(totalUsed))
		newColUnsettled := money.RoundAmount(col.Amount.Sub(newColSettled))
		return tx.Model(&col).Updates(map[string]any{
			"settled_amount":   newColSettled,
			"unsettled_amount": newColUnsettled,
			"version":          gorm.Expr("version + 1"),
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// ReverseSettle 取消一条核销记录并恢复应收/应付及收付款余额。
func (s *Service) ReverseSettle(ctx context.Context, settleID uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		tx := pgdb.DB(txCtx)
		var st model.FinSettle
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", settleID).First(&st).Error; err != nil {
			return err
		}
		if st.IsReversed {
			return httpx.BadRequest("该核销记录已取消")
		}
		if st.Direction == "ap" {
			var ap model.FinAP
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", st.TargetBillID).First(&ap).Error; err != nil {
				return err
			}
			newSettled := money.RoundAmount(ap.SettledAmount.Sub(st.SettleAmount))
			newBal := money.RoundAmount(ap.AmountWithTax.Sub(newSettled))
			if err := tx.Model(&ap).Updates(map[string]any{"settled_amount": newSettled, "balance_amount": newBal}).Error; err != nil {
				return err
			}
			var pay model.FinPayment
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", st.FundBillID).First(&pay).Error; err != nil {
				return err
			}
			newPaySettled := money.RoundAmount(pay.SettledAmount.Sub(st.SettleAmount))
			newPayUnsettled := money.RoundAmount(pay.Amount.Sub(newPaySettled))
			if err := tx.Model(&pay).Updates(map[string]any{"settled_amount": newPaySettled, "unsettled_amount": newPayUnsettled}).Error; err != nil {
				return err
			}
		} else {
			var ar model.FinAR
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", st.TargetBillID).First(&ar).Error; err != nil {
				return err
			}
			newSettled := money.RoundAmount(ar.SettledAmount.Sub(st.SettleAmount))
			newBal := money.RoundAmount(ar.AmountWithTax.Sub(newSettled))
			if err := tx.Model(&ar).Updates(map[string]any{"settled_amount": newSettled, "balance_amount": newBal}).Error; err != nil {
				return err
			}
			var col model.FinCollection
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", st.FundBillID).First(&col).Error; err != nil {
				return err
			}
			newColSettled := money.RoundAmount(col.SettledAmount.Sub(st.SettleAmount))
			newColUnsettled := money.RoundAmount(col.Amount.Sub(newColSettled))
			if err := tx.Model(&col).Updates(map[string]any{"settled_amount": newColSettled, "unsettled_amount": newColUnsettled}).Error; err != nil {
				return err
			}
		}
		return tx.Model(&st).Update("is_reversed", true).Error
	})
}

func (s *Service) ListSettles(ctx context.Context, direction string, partnerID *uuid.UUID, page, pageSize int) ([]model.FinSettle, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}
	q := pgdb.DB(ctx).Model(&model.FinSettle{})
	if strings.TrimSpace(direction) != "" {
		q = q.Where("direction = ?", strings.TrimSpace(direction))
	}
	if partnerID != nil && *partnerID != uuid.Nil {
		q = q.Where("partner_id = ?", *partnerID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.FinSettle
	if err := q.Order("settle_date DESC, created_at DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// ============================================================================
// 往来对账单（供应商对账单 / 客户对账单，docs/28 §3）
// ============================================================================

type StatementLine struct {
	Date         string          `json:"date"`
	BillType     string          `json:"billType"`
	BillNo       string          `json:"billNo"`
	SourceBillNo string          `json:"sourceBillNo"`
	Summary      string          `json:"summary"`
	IncreaseAmt  decimal.Decimal `json:"increaseAmount"` // 本期新增应收/应付
	DecreaseAmt  decimal.Decimal `json:"decreaseAmount"` // 本期收款/付款
	RunningBal   decimal.Decimal `json:"runningBalance"` // 累计余额
}

type StatementResp struct {
	PartnerType    string          `json:"partnerType"`
	PartnerID      uuid.UUID       `json:"partnerId"`
	PartnerCode    string          `json:"partnerCode"`
	PartnerName    string          `json:"partnerName"`
	From           string          `json:"from"`
	To             string          `json:"to"`
	OpeningBalance decimal.Decimal `json:"openingBalance"`
	PeriodIncrease decimal.Decimal `json:"periodIncrease"`
	PeriodDecrease decimal.Decimal `json:"periodDecrease"`
	ClosingBalance decimal.Decimal `json:"closingBalance"`
	Lines          []StatementLine `json:"lines"`
}

func (s *Service) PartnerStatement(ctx context.Context, partnerType string, partnerID uuid.UUID, from, to time.Time) (*StatementResp, error) {
	if partnerID == uuid.Nil {
		return nil, httpx.BadRequest("partnerId 不能为空")
	}
	pt := strings.ToLower(strings.TrimSpace(partnerType))
	if pt != mdmapi.PartnerTypeSupplier && pt != mdmapi.PartnerTypeCustomer {
		return nil, httpx.BadRequest("partnerType 必须为 supplier 或 customer")
	}
	db := pgdb.DB(ctx)
	resp := &StatementResp{
		PartnerType: pt,
		PartnerID:   partnerID,
		From:        from.Format("2006-01-02"),
		To:          to.Format("2006-01-02"),
	}
	if s.mdm != nil {
		if p, err := s.mdm.GetPartner(ctx, pt, partnerID); err == nil && p != nil {
			resp.PartnerCode = p.Code
			resp.PartnerName = p.Name
		}
	}

	type sumRow struct{ Amt decimal.Decimal }
	var openInc, openDec sumRow
	lines := make([]StatementLine, 0)

	if pt == mdmapi.PartnerTypeSupplier {
		_ = db.Table("fin_ap").Select("COALESCE(SUM(amount_with_tax), 0) AS amt").
			Where("deleted_at IS NULL AND supplier_id = ? AND doc_status = ? AND bill_date < ?", partnerID, docstate.Approved, from).Scan(&openInc)
		_ = db.Table("fin_payment").Select("COALESCE(SUM(amount), 0) AS amt").
			Where("deleted_at IS NULL AND supplier_id = ? AND doc_status = ? AND bill_date < ?", partnerID, docstate.Approved, from).Scan(&openDec)

		var aps []model.FinAP
		_ = db.Where("supplier_id = ? AND doc_status = ? AND bill_date >= ? AND bill_date <= ?", partnerID, docstate.Approved, from, to).Find(&aps)
		for _, a := range aps {
			lines = append(lines, StatementLine{
				Date: a.BillDate.Format("2006-01-02"), BillType: billtype.FinAP, BillNo: a.BillNo,
				SourceBillNo: a.SourceBillNo, Summary: "应付单", IncreaseAmt: a.AmountWithTax, DecreaseAmt: decimal.Zero,
			})
		}
		var pays []model.FinPayment
		_ = db.Where("supplier_id = ? AND doc_status = ? AND bill_date >= ? AND bill_date <= ?", partnerID, docstate.Approved, from, to).Find(&pays)
		for _, p := range pays {
			lines = append(lines, StatementLine{
				Date: p.BillDate.Format("2006-01-02"), BillType: billtype.FinPayment, BillNo: p.BillNo,
				Summary: "付款单", IncreaseAmt: decimal.Zero, DecreaseAmt: p.Amount,
			})
		}
	} else {
		_ = db.Table("fin_ar").Select("COALESCE(SUM(amount_with_tax), 0) AS amt").
			Where("deleted_at IS NULL AND customer_id = ? AND doc_status = ? AND bill_date < ?", partnerID, docstate.Approved, from).Scan(&openInc)
		_ = db.Table("fin_collection").Select("COALESCE(SUM(amount), 0) AS amt").
			Where("deleted_at IS NULL AND customer_id = ? AND doc_status = ? AND bill_date < ?", partnerID, docstate.Approved, from).Scan(&openDec)

		var ars []model.FinAR
		_ = db.Where("customer_id = ? AND doc_status = ? AND bill_date >= ? AND bill_date <= ?", partnerID, docstate.Approved, from, to).Find(&ars)
		for _, a := range ars {
			lines = append(lines, StatementLine{
				Date: a.BillDate.Format("2006-01-02"), BillType: billtype.FinAR, BillNo: a.BillNo,
				SourceBillNo: a.SourceBillNo, Summary: "应收单", IncreaseAmt: a.AmountWithTax, DecreaseAmt: decimal.Zero,
			})
		}
		var cols []model.FinCollection
		_ = db.Where("customer_id = ? AND doc_status = ? AND bill_date >= ? AND bill_date <= ?", partnerID, docstate.Approved, from, to).Find(&cols)
		for _, c := range cols {
			lines = append(lines, StatementLine{
				Date: c.BillDate.Format("2006-01-02"), BillType: billtype.FinCollection, BillNo: c.BillNo,
				Summary: "收款单", IncreaseAmt: decimal.Zero, DecreaseAmt: c.Amount,
			})
		}
	}

	sort.Slice(lines, func(i, j int) bool {
		if lines[i].Date != lines[j].Date {
			return lines[i].Date < lines[j].Date
		}
		return lines[i].BillNo < lines[j].BillNo
	})

	resp.OpeningBalance = money.RoundAmount(openInc.Amt.Sub(openDec.Amt))
	running := resp.OpeningBalance
	var pInc, pDec decimal.Decimal
	for i := range lines {
		pInc = pInc.Add(lines[i].IncreaseAmt)
		pDec = pDec.Add(lines[i].DecreaseAmt)
		running = money.RoundAmount(running.Add(lines[i].IncreaseAmt).Sub(lines[i].DecreaseAmt))
		lines[i].RunningBal = running
	}
	resp.PeriodIncrease = money.RoundAmount(pInc)
	resp.PeriodDecrease = money.RoundAmount(pDec)
	resp.ClosingBalance = running
	resp.Lines = lines
	return resp, nil
}
