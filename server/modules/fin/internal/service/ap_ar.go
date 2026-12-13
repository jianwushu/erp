package service

import (
	"context"
	"encoding/json"
	"errors"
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
)

// ============================================================================
// 应付单（fin_ap）与应收单（fin_ar）+ bill.doc.approved Outbox 自动生成
// ============================================================================

type docApprovedPayload struct {
	BillType          string `json:"billType"`
	BillID            string `json:"billId"`
	BillNo            string `json:"billNo"`
	SupplierID        string `json:"supplierId"`
	CustomerID        string `json:"customerId"`
	BillDate          string `json:"billDate"`
	CurrencyCode      string `json:"currencyCode"`
	ExchangeRate      string `json:"exchangeRate"`
	BaseAmount        string `json:"baseAmount"`
	BaseAmountWithTax string `json:"baseAmountWithTax"`
	TotalCostAmount   string `json:"totalCostAmount"`
}

// HandleDocApproved 订阅 bill_outbox 的 bill.doc.approved 事件，幂等生成应付/应收单（docs/28 §2）。
func (s *Service) HandleDocApproved(ctx context.Context, _ uuid.UUID, _ string, payload []byte) error {
	var p docApprovedPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return err
	}
	srcID, err := uuid.Parse(strings.TrimSpace(p.BillID))
	if err != nil || srcID == uuid.Nil {
		return nil
	}
	billDate := time.Now().Truncate(24 * time.Hour)
	if p.BillDate != "" {
		if t, err := time.Parse("2006-01-02", p.BillDate); err == nil {
			billDate = t
		}
	}
	cur := strings.TrimSpace(p.CurrencyCode)
	if cur == "" {
		cur = "CNY"
	}
	exRate := decimal.NewFromInt(1)
	if p.ExchangeRate != "" {
		if d, err := decimal.NewFromString(p.ExchangeRate); err == nil && d.IsPositive() {
			exRate = d
		}
	}
	amt, _ := decimal.NewFromString(p.BaseAmount)
	amtTax, _ := decimal.NewFromString(p.BaseAmountWithTax)
	costAmt, _ := decimal.NewFromString(p.TotalCostAmount)
	taxAmt := money.RoundAmount(amtTax.Sub(amt))

	switch p.BillType {
	case billtype.PurReceipt, billtype.PurReturn:
		supID, err := uuid.Parse(strings.TrimSpace(p.SupplierID))
		if err != nil || supID == uuid.Nil {
			return nil
		}
		isRed := p.BillType == billtype.PurReturn
		if isRed {
			amt = amt.Neg()
			taxAmt = taxAmt.Neg()
			amtTax = amtTax.Neg()
		}
		return s.ensureAPFromSource(ctx, supID, p.BillType, srcID, p.BillNo, billDate, cur, exRate, amt, taxAmt, amtTax, isRed)

	case billtype.SalOutbound, billtype.SalReturn:
		custID, err := uuid.Parse(strings.TrimSpace(p.CustomerID))
		if err != nil || custID == uuid.Nil {
			return nil
		}
		isRed := p.BillType == billtype.SalReturn
		if isRed {
			amt = amt.Neg()
			taxAmt = taxAmt.Neg()
			amtTax = amtTax.Neg()
			costAmt = costAmt.Neg()
		}
		return s.ensureARFromSource(ctx, custID, p.BillType, srcID, p.BillNo, billDate, cur, exRate, amt, taxAmt, amtTax, costAmt, isRed)
	default:
		return nil
	}
}

func (s *Service) ensureAPFromSource(ctx context.Context, supplierID uuid.UUID, srcType string, srcID uuid.UUID, srcNo string, billDate time.Time, cur string, exRate, amt, taxAmt, amtWithTax decimal.Decimal, isRed bool) error {
	var existing model.FinAP
	err := pgdb.DB(ctx).Where("source_bill_type = ? AND source_bill_id = ?", srcType, srcID).First(&existing).Error
	if err == nil {
		return nil // 幂等
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	dueDays := 30
	if s.mdm != nil {
		if p, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, supplierID); err == nil && p != nil && p.CreditDays > 0 {
			dueDays = p.CreditDays
		}
	}
	due := billDate.AddDate(0, 0, dueDays)
	billNo, err := s.nextCode(ctx, billtype.FinAP, "AP")
	if err != nil {
		return err
	}
	now := time.Now()
	rec := model.FinAP{
		BillNo:         billNo,
		BillDate:       billDate,
		SupplierID:     supplierID,
		SourceBillType: srcType,
		SourceBillID:   &srcID,
		SourceBillNo:   srcNo,
		IsRed:          isRed,
		CurrencyCode:   cur,
		ExchangeRate:   exRate,
		Amount:         money.RoundAmount(amt),
		TaxAmount:      money.RoundAmount(taxAmt),
		AmountWithTax:  money.RoundAmount(amtWithTax),
		SettledAmount:  decimal.Zero,
		BalanceAmount:  money.RoundAmount(amtWithTax),
		DueDate:        &due,
		DocStatus:      docstate.Approved,
		ApprovedAt:     &now,
		Version:        1,
	}
	return pgdb.DB(ctx).Create(&rec).Error
}

func (s *Service) ensureARFromSource(ctx context.Context, customerID uuid.UUID, srcType string, srcID uuid.UUID, srcNo string, billDate time.Time, cur string, exRate, amt, taxAmt, amtWithTax, costAmt decimal.Decimal, isRed bool) error {
	var existing model.FinAR
	err := pgdb.DB(ctx).Where("source_bill_type = ? AND source_bill_id = ?", srcType, srcID).First(&existing).Error
	if err == nil {
		return nil // 幂等
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	dueDays := 30
	if s.mdm != nil {
		if p, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeCustomer, customerID); err == nil && p != nil && p.CreditDays > 0 {
			dueDays = p.CreditDays
		}
	}
	due := billDate.AddDate(0, 0, dueDays)
	billNo, err := s.nextCode(ctx, billtype.FinAR, "AR")
	if err != nil {
		return err
	}
	now := time.Now()
	rec := model.FinAR{
		BillNo:         billNo,
		BillDate:       billDate,
		CustomerID:     customerID,
		SourceBillType: srcType,
		SourceBillID:   &srcID,
		SourceBillNo:   srcNo,
		IsRed:          isRed,
		CurrencyCode:   cur,
		ExchangeRate:   exRate,
		Amount:         money.RoundAmount(amt),
		TaxAmount:      money.RoundAmount(taxAmt),
		AmountWithTax:  money.RoundAmount(amtWithTax),
		CostAmount:     money.RoundAmount(costAmt),
		SettledAmount:  decimal.Zero,
		BalanceAmount:  money.RoundAmount(amtWithTax),
		DueDate:        &due,
		DocStatus:      docstate.Approved,
		ApprovedAt:     &now,
		Version:        1,
	}
	return pgdb.DB(ctx).Create(&rec).Error
}

// ============================================================================
// AP / AR 列表、手工创建与审核
// ============================================================================

type APARListReq struct {
	PartnerID *uuid.UUID
	DocStatus string
	OnlyOpen  bool
	Keyword   string
	Page      int
	PageSize  int
}

type APRow struct {
	model.FinAP
	SupplierCode string `json:"supplierCode"`
	SupplierName string `json:"supplierName"`
}

type ARRow struct {
	model.FinAR
	CustomerCode string `json:"customerCode"`
	CustomerName string `json:"customerName"`
}

type ManualAPARCreateReq struct {
	PartnerID     uuid.UUID       `json:"partnerId" binding:"required"`
	BillDate      string          `json:"billDate"`
	DueDate       string          `json:"dueDate"`
	CurrencyCode  string          `json:"currencyCode"`
	Amount        decimal.Decimal `json:"amount"`
	TaxAmount     decimal.Decimal `json:"taxAmount"`
	AmountWithTax decimal.Decimal `json:"amountWithTax" binding:"required"`
	IsRed         bool            `json:"isRed"`
	Remark        string          `json:"remark"`
}

func (s *Service) ListAP(ctx context.Context, req APARListReq) ([]APRow, int64, error) {
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 || req.PageSize > 200 {
		req.PageSize = 20
	}
	q := pgdb.DB(ctx).Model(&model.FinAP{})
	if req.PartnerID != nil && *req.PartnerID != uuid.Nil {
		q = q.Where("supplier_id = ?", *req.PartnerID)
	}
	if strings.TrimSpace(req.DocStatus) != "" {
		q = q.Where("doc_status = ?", strings.TrimSpace(req.DocStatus))
	}
	if req.OnlyOpen {
		q = q.Where("balance_amount <> 0")
	}
	if kw := strings.TrimSpace(req.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("bill_no ILIKE ? OR source_bill_no ILIKE ?", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.FinAP
	if err := q.Order("bill_date DESC, created_at DESC").
		Offset((req.Page - 1) * req.PageSize).Limit(req.PageSize).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	out := make([]APRow, 0, len(list))
	for _, it := range list {
		row := APRow{FinAP: it}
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

func (s *Service) CreateManualAP(ctx context.Context, req ManualAPARCreateReq) (*model.FinAP, error) {
	billDate := time.Now().Truncate(24 * time.Hour)
	if t, err := time.Parse("2006-01-02", strings.TrimSpace(req.BillDate)); err == nil {
		billDate = t
	}
	var due *time.Time
	if t, err := time.Parse("2006-01-02", strings.TrimSpace(req.DueDate)); err == nil {
		due = &t
	} else {
		d := billDate.AddDate(0, 0, 30)
		due = &d
	}
	cur := strings.TrimSpace(req.CurrencyCode)
	if cur == "" {
		cur = "CNY"
	}
	amtTax := money.RoundAmount(req.AmountWithTax)
	amt := money.RoundAmount(req.Amount)
	tax := money.RoundAmount(req.TaxAmount)
	if amt.IsZero() && tax.IsZero() {
		amt = amtTax
	}
	billNo, err := s.nextCode(ctx, billtype.FinAP, "AP")
	if err != nil {
		return nil, err
	}
	rec := model.FinAP{
		BillNo:        billNo,
		BillDate:      billDate,
		SupplierID:    req.PartnerID,
		IsRed:         req.IsRed || amtTax.IsNegative(),
		CurrencyCode:  cur,
		ExchangeRate:  decimal.NewFromInt(1),
		Amount:        amt,
		TaxAmount:     tax,
		AmountWithTax: amtTax,
		SettledAmount: decimal.Zero,
		BalanceAmount: amtTax,
		DueDate:       due,
		DocStatus:     docstate.Draft,
		Remark:        strings.TrimSpace(req.Remark),
		Version:       1,
	}
	if err := pgdb.DB(ctx).Create(&rec).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

func (s *Service) AuditAP(ctx context.Context, id uuid.UUID) (*model.FinAP, error) {
	var rec model.FinAP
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

func (s *Service) ListAR(ctx context.Context, req APARListReq) ([]ARRow, int64, error) {
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 || req.PageSize > 200 {
		req.PageSize = 20
	}
	q := pgdb.DB(ctx).Model(&model.FinAR{})
	if req.PartnerID != nil && *req.PartnerID != uuid.Nil {
		q = q.Where("customer_id = ?", *req.PartnerID)
	}
	if strings.TrimSpace(req.DocStatus) != "" {
		q = q.Where("doc_status = ?", strings.TrimSpace(req.DocStatus))
	}
	if req.OnlyOpen {
		q = q.Where("balance_amount <> 0")
	}
	if kw := strings.TrimSpace(req.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("bill_no ILIKE ? OR source_bill_no ILIKE ?", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.FinAR
	if err := q.Order("bill_date DESC, created_at DESC").
		Offset((req.Page - 1) * req.PageSize).Limit(req.PageSize).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	out := make([]ARRow, 0, len(list))
	for _, it := range list {
		row := ARRow{FinAR: it}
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

func (s *Service) CreateManualAR(ctx context.Context, req ManualAPARCreateReq) (*model.FinAR, error) {
	billDate := time.Now().Truncate(24 * time.Hour)
	if t, err := time.Parse("2006-01-02", strings.TrimSpace(req.BillDate)); err == nil {
		billDate = t
	}
	var due *time.Time
	if t, err := time.Parse("2006-01-02", strings.TrimSpace(req.DueDate)); err == nil {
		due = &t
	} else {
		d := billDate.AddDate(0, 0, 30)
		due = &d
	}
	cur := strings.TrimSpace(req.CurrencyCode)
	if cur == "" {
		cur = "CNY"
	}
	amtTax := money.RoundAmount(req.AmountWithTax)
	amt := money.RoundAmount(req.Amount)
	tax := money.RoundAmount(req.TaxAmount)
	if amt.IsZero() && tax.IsZero() {
		amt = amtTax
	}
	billNo, err := s.nextCode(ctx, billtype.FinAR, "AR")
	if err != nil {
		return nil, err
	}
	rec := model.FinAR{
		BillNo:        billNo,
		BillDate:      billDate,
		CustomerID:    req.PartnerID,
		IsRed:         req.IsRed || amtTax.IsNegative(),
		CurrencyCode:  cur,
		ExchangeRate:  decimal.NewFromInt(1),
		Amount:        amt,
		TaxAmount:     tax,
		AmountWithTax: amtTax,
		SettledAmount: decimal.Zero,
		BalanceAmount: amtTax,
		DueDate:       due,
		DocStatus:     docstate.Draft,
		Remark:        strings.TrimSpace(req.Remark),
		Version:       1,
	}
	if err := pgdb.DB(ctx).Create(&rec).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

func (s *Service) AuditAR(ctx context.Context, id uuid.UUID) (*model.FinAR, error) {
	var rec model.FinAR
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

// AssertBalanceInvariant 校验不变式 I10：balance_amount = amount_with_tax - settled_amount。
func AssertBalanceInvariant(amountWithTax, settled, balance decimal.Decimal) error {
	expected := money.RoundAmount(amountWithTax.Sub(settled))
	if !expected.Equal(money.RoundAmount(balance)) {
		return httpx.BadRequest("余额不变式校验失败（balance_amount != amount_with_tax - settled_amount）")
	}
	return nil
}
