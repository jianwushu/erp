package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
// 业务凭证模板与凭证生成引擎（强制校验借贷必相等 ∑debit == ∑credit，docs/28 §4）
// ============================================================================

// VoucherTplEntry 凭证模板单行分录定义。
type VoucherTplEntry struct {
	Direction   string `json:"direction"`   // debit / credit
	AccountCode string `json:"accountCode"` // 科目编码，如 1403 / 2202
	AccountName string `json:"accountName"` // 科目名称
	AmountExpr  string `json:"amountExpr"`  // amount / tax_amount / amount_with_tax / cost_amount
	Summary     string `json:"summary"`     // 可选分录摘要
	AuxPartner  bool   `json:"auxPartner"`  // 是否挂伙伴辅助核算
}

// BuiltinVoucherTemplates 内置标准业务凭证模板（当租户尚未自定义模板时自动回退使用）。
func BuiltinVoucherTemplates() []model.FinVoucherTpl {
	mustJSON := func(v any) string {
		b, _ := json.Marshal(v)
		return string(b)
	}
	return []model.FinVoucherTpl{
		{
			Code: "TPL_FIN_AP", Name: "采购应付入账", SourceBillType: billtype.FinAP, VoucherWord: "记", SummaryTpl: "采购入库应付",
			EntriesJSON: mustJSON([]VoucherTplEntry{
				{Direction: "debit", AccountCode: "1403", AccountName: "原材料/库存商品", AmountExpr: "amount"},
				{Direction: "debit", AccountCode: "2221.01", AccountName: "应交税费-应交增值税(进项税额)", AmountExpr: "tax_amount"},
				{Direction: "credit", AccountCode: "2202", AccountName: "应付账款", AmountExpr: "amount_with_tax", AuxPartner: true},
			}),
			Enabled: true,
		},
		{
			Code: "TPL_FIN_AR", Name: "销售应收确认", SourceBillType: billtype.FinAR, VoucherWord: "记", SummaryTpl: "销售出库确认收入",
			EntriesJSON: mustJSON([]VoucherTplEntry{
				{Direction: "debit", AccountCode: "1122", AccountName: "应收账款", AmountExpr: "amount_with_tax", AuxPartner: true},
				{Direction: "credit", AccountCode: "6001", AccountName: "主营业务收入", AmountExpr: "amount"},
				{Direction: "credit", AccountCode: "2221.02", AccountName: "应交税费-应交增值税(销项税额)", AmountExpr: "tax_amount"},
			}),
			Enabled: true,
		},
		{
			Code: "TPL_FIN_PAYMENT", Name: "供应商付款", SourceBillType: billtype.FinPayment, VoucherWord: "付", SummaryTpl: "支付供应商货款",
			EntriesJSON: mustJSON([]VoucherTplEntry{
				{Direction: "debit", AccountCode: "2202", AccountName: "应付账款", AmountExpr: "amount", AuxPartner: true},
				{Direction: "credit", AccountCode: "1002", AccountName: "银行存款", AmountExpr: "amount"},
			}),
			Enabled: true,
		},
		{
			Code: "TPL_FIN_COLLECTION", Name: "客户收款", SourceBillType: billtype.FinCollection, VoucherWord: "收", SummaryTpl: "收到客户货款",
			EntriesJSON: mustJSON([]VoucherTplEntry{
				{Direction: "debit", AccountCode: "1002", AccountName: "银行存款", AmountExpr: "amount"},
				{Direction: "credit", AccountCode: "1122", AccountName: "应收账款", AmountExpr: "amount", AuxPartner: true},
			}),
			Enabled: true,
		},
	}
}

// ValidateVoucherBalance 纯函数：强制校验凭证借贷必相等且总额非零。
func ValidateVoucherBalance(items []model.FinVoucherItem) (debitSum, creditSum decimal.Decimal, err error) {
	if len(items) < 2 {
		return decimal.Zero, decimal.Zero, httpx.BadRequest("业务凭证至少包含两条分录")
	}
	for _, it := range items {
		if strings.TrimSpace(it.AccountCode) == "" {
			return decimal.Zero, decimal.Zero, httpx.BadRequest("分录科目编码不能为空")
		}
		debitSum = debitSum.Add(it.DebitAmount)
		creditSum = creditSum.Add(it.CreditAmount)
	}
	debitSum = money.RoundAmount(debitSum)
	creditSum = money.RoundAmount(creditSum)
	if !debitSum.Equal(creditSum) {
		return debitSum, creditSum, httpx.BadRequest(
			fmt.Sprintf("凭证借贷不平衡（借方 %s != 贷方 %s）", debitSum.StringFixed(2), creditSum.StringFixed(2)),
		)
	}
	if debitSum.IsZero() && creditSum.IsZero() {
		return debitSum, creditSum, httpx.BadRequest("凭证借贷总额不能均为 0")
	}
	return debitSum, creditSum, nil
}

// BuildVoucherEntries 纯函数：根据模板分录规则与单据金额变量构造凭证分录并校验借贷平衡。
func BuildVoucherEntries(entries []VoucherTplEntry, vars map[string]decimal.Decimal, summary, partnerType string, partnerID *uuid.UUID, partnerName, sourceBillNo string) ([]model.FinVoucherItem, decimal.Decimal, decimal.Decimal, error) {
	items := make([]model.FinVoucherItem, 0, len(entries))
	lineNo := 1
	for _, e := range entries {
		amt := money.RoundAmount(vars[e.AmountExpr])
		if amt.IsZero() {
			continue
		}
		dir := strings.ToLower(strings.TrimSpace(e.Direction))
		var debit, credit decimal.Decimal
		if dir == "debit" {
			debit = amt
		} else {
			credit = amt
		}
		lineSum := strings.TrimSpace(e.Summary)
		if lineSum == "" {
			lineSum = summary
		}
		it := model.FinVoucherItem{
			ID:           pgdb.NewID(),
			LineNo:       lineNo,
			Summary:      lineSum,
			AccountCode:  strings.TrimSpace(e.AccountCode),
			AccountName:  strings.TrimSpace(e.AccountName),
			Direction:    dir,
			DebitAmount:  debit,
			CreditAmount: credit,
			SourceBillNo: sourceBillNo,
		}
		if e.AuxPartner && partnerID != nil && *partnerID != uuid.Nil {
			it.AuxPartnerType = partnerType
			it.AuxPartnerID = partnerID
			it.AuxPartnerName = partnerName
		}
		items = append(items, it)
		lineNo++
	}
	debitSum, creditSum, err := ValidateVoucherBalance(items)
	if err != nil {
		return nil, decimal.Zero, decimal.Zero, err
	}
	return items, debitSum, creditSum, nil
}

// ============================================================================
// 凭证模板 CRUD
// ============================================================================

type VoucherTplSaveReq struct {
	Code           string            `json:"code" binding:"required"`
	Name           string            `json:"name" binding:"required"`
	SourceBillType string            `json:"sourceBillType" binding:"required"`
	VoucherWord    string            `json:"voucherWord"`
	SummaryTpl     string            `json:"summaryTpl"`
	Entries        []VoucherTplEntry `json:"entries"`
	Enabled        *bool             `json:"enabled"`
	Remark         string            `json:"remark"`
}

func (s *Service) ListVoucherTpls(ctx context.Context) ([]model.FinVoucherTpl, error) {
	var list []model.FinVoucherTpl
	if err := pgdb.DB(ctx).Order("source_bill_type ASC, code ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	if len(list) == 0 {
		// 首次查看自动返回内置模板列表（不自动写库，或按需由用户初始化）
		return BuiltinVoucherTemplates(), nil
	}
	return list, nil
}

func (s *Service) SaveVoucherTpl(ctx context.Context, id *uuid.UUID, req VoucherTplSaveReq) (*model.FinVoucherTpl, error) {
	b, err := json.Marshal(req.Entries)
	if err != nil {
		return nil, httpx.BadRequest("分录规则格式无效")
	}
	word := strings.TrimSpace(req.VoucherWord)
	if word == "" {
		word = "记"
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if id != nil && *id != uuid.Nil {
		var rec model.FinVoucherTpl
		if err := pgdb.DB(ctx).Where("id = ?", *id).First(&rec).Error; err != nil {
			return nil, err
		}
		rec.Code = strings.TrimSpace(req.Code)
		rec.Name = strings.TrimSpace(req.Name)
		rec.SourceBillType = strings.TrimSpace(req.SourceBillType)
		rec.VoucherWord = word
		rec.SummaryTpl = strings.TrimSpace(req.SummaryTpl)
		rec.EntriesJSON = string(b)
		rec.Enabled = enabled
		rec.Remark = strings.TrimSpace(req.Remark)
		if err := pgdb.DB(ctx).Save(&rec).Error; err != nil {
			return nil, err
		}
		return &rec, nil
	}
	rec := model.FinVoucherTpl{
		Code:           strings.TrimSpace(req.Code),
		Name:           strings.TrimSpace(req.Name),
		SourceBillType: strings.TrimSpace(req.SourceBillType),
		VoucherWord:    word,
		SummaryTpl:     strings.TrimSpace(req.SummaryTpl),
		EntriesJSON:    string(b),
		Enabled:        enabled,
		Remark:         strings.TrimSpace(req.Remark),
	}
	if err := pgdb.DB(ctx).Create(&rec).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

func (s *Service) findVoucherTemplate(ctx context.Context, sourceBillType string) (*model.FinVoucherTpl, []VoucherTplEntry, error) {
	var tpl model.FinVoucherTpl
	err := pgdb.DB(ctx).Where("source_bill_type = ? AND enabled = TRUE", sourceBillType).First(&tpl).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		for _, bt := range BuiltinVoucherTemplates() {
			if bt.SourceBillType == sourceBillType {
				tpl = bt
				err = nil
				break
			}
		}
	}
	if err != nil {
		return nil, nil, httpx.BadRequest("未找到可用的凭证模板: " + sourceBillType)
	}
	var entries []VoucherTplEntry
	if err := json.Unmarshal([]byte(tpl.EntriesJSON), &entries); err != nil {
		return nil, nil, err
	}
	return &tpl, entries, nil
}

// ============================================================================
// 业务凭证 CRUD、从来源单据生成、审核/反审核、回写外部凭证号
// ============================================================================

type VoucherDetailResp struct {
	model.FinVoucher
	Items []model.FinVoucherItem `json:"items"`
}

type VoucherGenerateReq struct {
	SourceBillType string    `json:"sourceBillType" binding:"required"` // fin_ap / fin_ar / fin_payment / fin_collection
	SourceBillID   uuid.UUID `json:"sourceBillId" binding:"required"`
}

type VoucherManualItemReq struct {
	Summary        string          `json:"summary"`
	AccountCode    string          `json:"accountCode" binding:"required"`
	AccountName    string          `json:"accountName"`
	Direction      string          `json:"direction" binding:"required"`
	DebitAmount    decimal.Decimal `json:"debitAmount"`
	CreditAmount   decimal.Decimal `json:"creditAmount"`
	AuxPartnerType string          `json:"auxPartnerType"`
	AuxPartnerName string          `json:"auxPartnerName"`
	SourceBillNo   string          `json:"sourceBillNo"`
}

type VoucherCreateReq struct {
	VoucherWord       string                 `json:"voucherWord"`
	VoucherDate       string                 `json:"voucherDate"`
	Summary           string                 `json:"summary"`
	SourceBillType    string                 `json:"sourceBillType"`
	SourceBillNo      string                 `json:"sourceBillNo"`
	ExternalVoucherNo string                 `json:"externalVoucherNo"`
	Remark            string                 `json:"remark"`
	Items             []VoucherManualItemReq `json:"items" binding:"required"`
}

func (s *Service) ListVouchers(ctx context.Context, periodMonth, docStatus, keyword string, page, pageSize int) ([]model.FinVoucher, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}
	q := pgdb.DB(ctx).Model(&model.FinVoucher{})
	if strings.TrimSpace(periodMonth) != "" {
		q = q.Where("period_month = ?", strings.TrimSpace(periodMonth))
	}
	if strings.TrimSpace(docStatus) != "" {
		q = q.Where("doc_status = ?", strings.TrimSpace(docStatus))
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("bill_no ILIKE ? OR source_bill_no ILIKE ? OR external_voucher_no ILIKE ? OR summary ILIKE ?", like, like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.FinVoucher
	if err := q.Order("voucher_date DESC, created_at DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func (s *Service) GetVoucher(ctx context.Context, id uuid.UUID) (*VoucherDetailResp, error) {
	var head model.FinVoucher
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	var items []model.FinVoucherItem
	if err := pgdb.DB(ctx).Where("voucher_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	return &VoucherDetailResp{FinVoucher: head, Items: items}, nil
}

// CreateManualVoucher 手工制证或 Excel 导入凭证（强制借贷平衡校验）。
func (s *Service) CreateManualVoucher(ctx context.Context, req VoucherCreateReq) (*VoucherDetailResp, error) {
	vDate := time.Now().Truncate(24 * time.Hour)
	if t, err := time.Parse("2006-01-02", strings.TrimSpace(req.VoucherDate)); err == nil {
		vDate = t
	}
	word := strings.TrimSpace(req.VoucherWord)
	if word == "" {
		word = "记"
	}
	items := make([]model.FinVoucherItem, 0, len(req.Items))
	for i, it := range req.Items {
		items = append(items, model.FinVoucherItem{
			ID:             pgdb.NewID(),
			LineNo:         i + 1,
			Summary:        strings.TrimSpace(it.Summary),
			AccountCode:    strings.TrimSpace(it.AccountCode),
			AccountName:    strings.TrimSpace(it.AccountName),
			Direction:      strings.ToLower(strings.TrimSpace(it.Direction)),
			DebitAmount:    money.RoundAmount(it.DebitAmount),
			CreditAmount:   money.RoundAmount(it.CreditAmount),
			AuxPartnerType: strings.TrimSpace(it.AuxPartnerType),
			AuxPartnerName: strings.TrimSpace(it.AuxPartnerName),
			SourceBillNo:   strings.TrimSpace(it.SourceBillNo),
		})
	}
	debitSum, creditSum, err := ValidateVoucherBalance(items)
	if err != nil {
		return nil, err
	}
	billNo, err := s.nextCode(ctx, billtype.FinVoucher, "VCH")
	if err != nil {
		return nil, err
	}
	head := model.FinVoucher{
		BillNo:            billNo,
		VoucherWord:       word,
		VoucherDate:       vDate,
		PeriodMonth:       vDate.Format("2006-01"),
		SourceBillType:    strings.TrimSpace(req.SourceBillType),
		SourceBillNo:      strings.TrimSpace(req.SourceBillNo),
		Summary:           strings.TrimSpace(req.Summary),
		TotalDebit:        debitSum,
		TotalCredit:       creditSum,
		DocStatus:         docstate.Draft,
		ExternalVoucherNo: strings.TrimSpace(req.ExternalVoucherNo),
		Remark:            strings.TrimSpace(req.Remark),
		Version:           1,
	}
	err = s.inTx(ctx, func(txCtx context.Context) error {
		tx := pgdb.DB(txCtx)
		if err := tx.Create(&head).Error; err != nil {
			return err
		}
		for i := range items {
			items[i].VoucherID = head.ID
		}
		return tx.Create(&items).Error
	})
	if err != nil {
		return nil, err
	}
	return &VoucherDetailResp{FinVoucher: head, Items: items}, nil
}

// GenerateVoucherFromDoc 按凭证模板从 fin_ap / fin_ar / fin_payment / fin_collection 生成借贷平衡的业务凭证。
func (s *Service) GenerateVoucherFromDoc(ctx context.Context, req VoucherGenerateReq) (*VoucherDetailResp, error) {
	tpl, entries, err := s.findVoucherTemplate(ctx, req.SourceBillType)
	if err != nil {
		return nil, err
	}
	db := pgdb.DB(ctx)
	var vDate time.Time
	var srcNo, partnerType, partnerName string
	var partnerID *uuid.UUID
	vars := make(map[string]decimal.Decimal)

	switch req.SourceBillType {
	case billtype.FinAP:
		var ap model.FinAP
		if err := db.Where("id = ?", req.SourceBillID).First(&ap).Error; err != nil {
			return nil, err
		}
		if ap.VoucherID != nil {
			return nil, httpx.BadRequest("该应付单已生成凭证")
		}
		vDate = ap.BillDate
		srcNo = ap.BillNo
		partnerType = mdmapi.PartnerTypeSupplier
		pid := ap.SupplierID
		partnerID = &pid
		vars["amount"] = ap.Amount
		vars["tax_amount"] = ap.TaxAmount
		vars["amount_with_tax"] = ap.AmountWithTax
	case billtype.FinAR:
		var ar model.FinAR
		if err := db.Where("id = ?", req.SourceBillID).First(&ar).Error; err != nil {
			return nil, err
		}
		if ar.VoucherID != nil {
			return nil, httpx.BadRequest("该应收单已生成凭证")
		}
		vDate = ar.BillDate
		srcNo = ar.BillNo
		partnerType = mdmapi.PartnerTypeCustomer
		pid := ar.CustomerID
		partnerID = &pid
		vars["amount"] = ar.Amount
		vars["tax_amount"] = ar.TaxAmount
		vars["amount_with_tax"] = ar.AmountWithTax
		vars["cost_amount"] = ar.CostAmount
	case billtype.FinPayment:
		var pay model.FinPayment
		if err := db.Where("id = ?", req.SourceBillID).First(&pay).Error; err != nil {
			return nil, err
		}
		if pay.VoucherID != nil {
			return nil, httpx.BadRequest("该付款单已生成凭证")
		}
		vDate = pay.BillDate
		srcNo = pay.BillNo
		partnerType = mdmapi.PartnerTypeSupplier
		pid := pay.SupplierID
		partnerID = &pid
		vars["amount"] = pay.Amount
		vars["amount_with_tax"] = pay.Amount
	case billtype.FinCollection:
		var col model.FinCollection
		if err := db.Where("id = ?", req.SourceBillID).First(&col).Error; err != nil {
			return nil, err
		}
		if col.VoucherID != nil {
			return nil, httpx.BadRequest("该收款单已生成凭证")
		}
		vDate = col.BillDate
		srcNo = col.BillNo
		partnerType = mdmapi.PartnerTypeCustomer
		pid := col.CustomerID
		partnerID = &pid
		vars["amount"] = col.Amount
		vars["amount_with_tax"] = col.Amount
	default:
		return nil, httpx.BadRequest("不支持的来源单据类型: " + req.SourceBillType)
	}

	if s.mdm != nil && partnerID != nil {
		if p, err := s.mdm.GetPartner(ctx, partnerType, *partnerID); err == nil && p != nil {
			partnerName = p.Name
		}
	}

	summary := strings.TrimSpace(tpl.SummaryTpl)
	if summary == "" {
		summary = tpl.Name
	}
	summary = fmt.Sprintf("%s %s", summary, srcNo)

	items, debitSum, creditSum, err := BuildVoucherEntries(entries, vars, summary, partnerType, partnerID, partnerName, srcNo)
	if err != nil {
		return nil, err
	}

	billNo, err := s.nextCode(ctx, billtype.FinVoucher, "VCH")
	if err != nil {
		return nil, err
	}
	srcID := req.SourceBillID
	head := model.FinVoucher{
		BillNo:         billNo,
		VoucherWord:    tpl.VoucherWord,
		VoucherDate:    vDate,
		PeriodMonth:    vDate.Format("2006-01"),
		SourceBillType: req.SourceBillType,
		SourceBillID:   &srcID,
		SourceBillNo:   srcNo,
		Summary:        summary,
		TotalDebit:     debitSum,
		TotalCredit:    creditSum,
		DocStatus:      docstate.Draft,
		Version:        1,
	}

	err = s.inTx(ctx, func(txCtx context.Context) error {
		tx := pgdb.DB(txCtx)
		if err := tx.Create(&head).Error; err != nil {
			return err
		}
		for i := range items {
			items[i].VoucherID = head.ID
		}
		if err := tx.Create(&items).Error; err != nil {
			return err
		}
		// 回写来源单据 voucher_id
		switch req.SourceBillType {
		case billtype.FinAP:
			return tx.Model(&model.FinAP{}).Where("id = ?", srcID).Update("voucher_id", head.ID).Error
		case billtype.FinAR:
			return tx.Model(&model.FinAR{}).Where("id = ?", srcID).Update("voucher_id", head.ID).Error
		case billtype.FinPayment:
			return tx.Model(&model.FinPayment{}).Where("id = ?", srcID).Update("voucher_id", head.ID).Error
		case billtype.FinCollection:
			return tx.Model(&model.FinCollection{}).Where("id = ?", srcID).Update("voucher_id", head.ID).Error
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &VoucherDetailResp{FinVoucher: head, Items: items}, nil
}

func (s *Service) AuditVoucher(ctx context.Context, id uuid.UUID) (*model.FinVoucher, error) {
	var head model.FinVoucher
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	if head.DocStatus == docstate.Approved {
		return &head, nil
	}
	now := time.Now()
	uid := currentUserID(ctx)
	if err := pgdb.DB(ctx).Model(&head).Updates(map[string]any{
		"doc_status":  docstate.Approved,
		"approved_by": uid,
		"approved_at": &now,
		"version":     gorm.Expr("version + 1"),
	}).Error; err != nil {
		return nil, err
	}
	head.DocStatus = docstate.Approved
	return &head, nil
}

func (s *Service) UnauditVoucher(ctx context.Context, id uuid.UUID) (*model.FinVoucher, error) {
	var head model.FinVoucher
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	if err := pgdb.DB(ctx).Model(&head).Updates(map[string]any{
		"doc_status":  docstate.Draft,
		"approved_by": nil,
		"approved_at": nil,
		"version":     gorm.Expr("version + 1"),
	}).Error; err != nil {
		return nil, err
	}
	head.DocStatus = docstate.Draft
	return &head, nil
}

func (s *Service) DeleteVoucher(ctx context.Context, id uuid.UUID) error {
	var head model.FinVoucher
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return err
	}
	if head.DocStatus == docstate.Approved {
		return httpx.BadRequest("已审核凭证不可删除")
	}
	return s.inTx(ctx, func(txCtx context.Context) error {
		tx := pgdb.DB(txCtx)
		if head.SourceBillID != nil {
			switch head.SourceBillType {
			case billtype.FinAP:
				_ = tx.Model(&model.FinAP{}).Where("id = ?", *head.SourceBillID).Update("voucher_id", nil).Error
			case billtype.FinAR:
				_ = tx.Model(&model.FinAR{}).Where("id = ?", *head.SourceBillID).Update("voucher_id", nil).Error
			case billtype.FinPayment:
				_ = tx.Model(&model.FinPayment{}).Where("id = ?", *head.SourceBillID).Update("voucher_id", nil).Error
			case billtype.FinCollection:
				_ = tx.Model(&model.FinCollection{}).Where("id = ?", *head.SourceBillID).Update("voucher_id", nil).Error
			}
		}
		return tx.Delete(&head).Error
	})
}

// UpdateExternalVoucherNo 回写外部总账凭证号（金蝶/用友双向对账）。
func (s *Service) UpdateExternalVoucherNo(ctx context.Context, billNo, externalNo string) error {
	return pgdb.DB(ctx).Model(&model.FinVoucher{}).
		Where("bill_no = ?", strings.TrimSpace(billNo)).
		Update("external_voucher_no", strings.TrimSpace(externalNo)).Error
}
