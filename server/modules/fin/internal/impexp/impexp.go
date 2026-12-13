package impexp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"base-admin/modules/fin/internal/service"
	"base-admin/modules/fin/model"
	impexpapi "base-admin/modules/impexp/api"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Perms 由 fin.Module 传入导入导出权限码。
type Perms struct {
	VoucherImport authz.Perm
	VoucherExport authz.Perm
}

// Register 向 impexp 中台注册标准凭证（导入/导出）、金蝶云星空格式导出、用友 U8/YonSuite 格式导出。
func Register(reg impexpapi.Registry, svc *service.Service, perms Perms) {
	if reg == nil {
		return
	}
	reg.RegisterProvider(&standardVoucherProvider{svc: svc, importPerm: perms.VoucherImport, exportPerm: perms.VoucherExport})
	reg.RegisterProvider(&kingdeeVoucherProvider{svc: svc, importPerm: perms.VoucherImport, exportPerm: perms.VoucherExport})
	reg.RegisterProvider(&yonyouVoucherProvider{svc: svc, importPerm: perms.VoucherImport, exportPerm: perms.VoucherExport})
}

func queryVouchersWithItems(ctx context.Context, query map[string]any) ([]model.FinVoucher, map[uuid.UUID][]model.FinVoucherItem, error) {
	db := pgdb.DB(ctx).Model(&model.FinVoucher{})
	if query != nil {
		if v, ok := query["periodMonth"]; ok && v != nil {
			if s := strings.TrimSpace(fmt.Sprint(v)); s != "" {
				db = db.Where("period_month = ?", s)
			}
		}
		if v, ok := query["docStatus"]; ok && v != nil {
			if s := strings.TrimSpace(fmt.Sprint(v)); s != "" {
				db = db.Where("doc_status = ?", s)
			}
		}
	}
	var docs []model.FinVoucher
	if err := db.Order("voucher_date ASC, bill_no ASC").Find(&docs).Error; err != nil {
		return nil, nil, err
	}
	if len(docs) == 0 {
		return docs, map[uuid.UUID][]model.FinVoucherItem{}, nil
	}
	ids := make([]uuid.UUID, 0, len(docs))
	for _, d := range docs {
		ids = append(ids, d.ID)
	}
	var items []model.FinVoucherItem
	if err := pgdb.DB(ctx).Where("voucher_id IN ?", ids).Order("voucher_id ASC, line_no ASC").Find(&items).Error; err != nil {
		return nil, nil, err
	}
	itemMap := make(map[uuid.UUID][]model.FinVoucherItem)
	for _, it := range items {
		itemMap[it.VoucherID] = append(itemMap[it.VoucherID], it)
	}
	return docs, itemMap, nil
}

// ============================================================================
// 1. fin.voucher — 标准凭证导入导出（支持手工凭证导入 + 外部总账凭证号回传对账）
// ============================================================================

type standardVoucherProvider struct {
	svc        *service.Service
	importPerm authz.Perm
	exportPerm authz.Perm
}

func (p *standardVoucherProvider) Key() string            { return "fin.voucher" }
func (p *standardVoucherProvider) Name() string           { return "业务凭证（标准格式）" }
func (p *standardVoucherProvider) ImportPerm() authz.Perm { return p.importPerm }
func (p *standardVoucherProvider) ExportPerm() authz.Perm { return p.exportPerm }

func (p *standardVoucherProvider) TemplateColumns() []impexpapi.ColumnDef {
	return []impexpapi.ColumnDef{
		{Key: "billNo", Title: "凭证号(留空新建/填已有回写外部号)", IsHeader: true, Width: 20},
		{Key: "voucherWord", Title: "凭证字", Example: "记", IsHeader: true, Width: 10},
		{Key: "voucherDate", Title: "凭证日期", Required: true, Example: "2026-12-12", IsHeader: true, Width: 14},
		{Key: "lineNo", Title: "分录号", Example: "1", Width: 10},
		{Key: "summary", Title: "摘要", Required: true, Example: "手工调整分录", Width: 26},
		{Key: "accountCode", Title: "科目编码", Required: true, Example: "1002", Width: 16},
		{Key: "accountName", Title: "科目名称", Example: "银行存款", Width: 22},
		{Key: "debitAmount", Title: "借方金额", Example: "1000.00", Width: 14},
		{Key: "creditAmount", Title: "贷方金额", Example: "0.00", Width: 14},
		{Key: "auxPartnerName", Title: "辅助核算(往来单位)", Width: 20},
		{Key: "sourceBillNo", Title: "来源单号", Width: 18},
		{Key: "externalVoucherNo", Title: "外部总账凭证号", IsHeader: true, Width: 18},
	}
}

func (p *standardVoucherProvider) ValidateAndImport(ctx context.Context, rows []impexpapi.Row, opts impexpapi.ImportOpts) (*impexpapi.ImportResult, error) {
	res := &impexpapi.ImportResult{TotalRows: len(rows)}
	type group struct {
		billNo      string
		word        string
		date        string
		externalNo  string
		summary     string
		sourceNo    string
		rowNums     []int
		items       []service.VoucherManualItemReq
	}
	order := make([]string, 0)
	groups := make(map[string]*group)

	for _, r := range rows {
		billNo := strings.TrimSpace(r.Values["billNo"])
		extNo := strings.TrimSpace(r.Values["externalVoucherNo"])
		accCode := strings.TrimSpace(r.Values["accountCode"])
		vDate := strings.TrimSpace(r.Values["voucherDate"])

		// 模式 A：仅回写外部总账凭证号（填写了 billNo + externalVoucherNo 且未填科目编码）
		if billNo != "" && extNo != "" && accCode == "" {
			if !opts.DryRun {
				if err := p.svc.UpdateExternalVoucherNo(ctx, billNo, extNo); err != nil {
					res.Errors = append(res.Errors, impexpapi.RowError{RowNum: r.RowNum, Field: "billNo", Message: err.Error()})
					continue
				}
			}
			res.SuccessRows++
			continue
		}

		// 模式 B：批量导入手工调整凭证（按 billNo 或 voucherDate+voucherWord 分组）
		if vDate == "" {
			vDate = time.Now().Format("2006-01-02")
		}
		if _, err := time.Parse("2006-01-02", vDate); err != nil {
			res.Errors = append(res.Errors, impexpapi.RowError{RowNum: r.RowNum, Field: "voucherDate", Message: "凭证日期须为 YYYY-MM-DD"})
			continue
		}
		if accCode == "" {
			res.Errors = append(res.Errors, impexpapi.RowError{RowNum: r.RowNum, Field: "accountCode", Message: "科目编码不能为空"})
			continue
		}
		debit, _ := decimal.NewFromString(strings.TrimSpace(r.Values["debitAmount"]))
		credit, _ := decimal.NewFromString(strings.TrimSpace(r.Values["creditAmount"]))
		dir := "debit"
		if credit.IsPositive() && debit.IsZero() {
			dir = "credit"
		}
		word := strings.TrimSpace(r.Values["voucherWord"])
		if word == "" {
			word = "记"
		}
		gKey := billNo
		if gKey == "" {
			gKey = vDate + "|" + word
		}
		g, ok := groups[gKey]
		if !ok {
			g = &group{
				billNo:     billNo,
				word:       word,
				date:       vDate,
				externalNo: extNo,
				summary:    strings.TrimSpace(r.Values["summary"]),
				sourceNo:   strings.TrimSpace(r.Values["sourceBillNo"]),
			}
			groups[gKey] = g
			order = append(order, gKey)
		}
		g.rowNums = append(g.rowNums, r.RowNum)
		g.items = append(g.items, service.VoucherManualItemReq{
			Summary:        strings.TrimSpace(r.Values["summary"]),
			AccountCode:    accCode,
			AccountName:    strings.TrimSpace(r.Values["accountName"]),
			Direction:      dir,
			DebitAmount:    debit,
			CreditAmount:   credit,
			AuxPartnerName: strings.TrimSpace(r.Values["auxPartnerName"]),
			SourceBillNo:   strings.TrimSpace(r.Values["sourceBillNo"]),
		})
	}

	for _, k := range order {
		g := groups[k]
		if opts.DryRun {
			// 试跑校验借贷平衡
			checkItems := make([]model.FinVoucherItem, 0, len(g.items))
			for _, it := range g.items {
				checkItems = append(checkItems, model.FinVoucherItem{
					AccountCode:  it.AccountCode,
					Direction:    it.Direction,
					DebitAmount:  it.DebitAmount,
					CreditAmount: it.CreditAmount,
				})
			}
			if _, _, err := service.ValidateVoucherBalance(checkItems); err != nil {
				for _, rn := range g.rowNums {
					res.Errors = append(res.Errors, impexpapi.RowError{RowNum: rn, Field: "debitAmount", Message: err.Error()})
				}
				continue
			}
			res.SuccessRows += len(g.rowNums)
			continue
		}
		_, err := p.svc.CreateManualVoucher(ctx, service.VoucherCreateReq{
			VoucherWord:       g.word,
			VoucherDate:       g.date,
			Summary:           g.summary,
			SourceBillNo:      g.sourceNo,
			ExternalVoucherNo: g.externalNo,
			Items:             g.items,
		})
		if err != nil {
			for _, rn := range g.rowNums {
				res.Errors = append(res.Errors, impexpapi.RowError{RowNum: rn, Field: "voucher", Message: err.Error()})
			}
			continue
		}
		res.SuccessRows += len(g.rowNums)
	}
	return res, nil
}

func (p *standardVoucherProvider) Export(ctx context.Context, query map[string]any, w impexpapi.RowWriter) error {
	docs, itemMap, err := queryVouchersWithItems(ctx, query)
	if err != nil {
		return err
	}
	for _, d := range docs {
		for _, it := range itemMap[d.ID] {
			if err := w.WriteRow([]any{
				d.BillNo,
				d.VoucherWord,
				d.VoucherDate.Format("2006-01-02"),
				it.LineNo,
				it.Summary,
				it.AccountCode,
				it.AccountName,
				it.DebitAmount.StringFixed(2),
				it.CreditAmount.StringFixed(2),
				it.AuxPartnerName,
				it.SourceBillNo,
				d.ExternalVoucherNo,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// ============================================================================
// 2. fin.voucher.kingdee — 金蝶云星空标准凭证导出模板
// ============================================================================

type kingdeeVoucherProvider struct {
	svc        *service.Service
	importPerm authz.Perm
	exportPerm authz.Perm
}

func (p *kingdeeVoucherProvider) Key() string            { return "fin.voucher.kingdee" }
func (p *kingdeeVoucherProvider) Name() string           { return "业务凭证（金蝶云星空格式）" }
func (p *kingdeeVoucherProvider) ImportPerm() authz.Perm { return p.importPerm }
func (p *kingdeeVoucherProvider) ExportPerm() authz.Perm { return p.exportPerm }

func (p *kingdeeVoucherProvider) TemplateColumns() []impexpapi.ColumnDef {
	return []impexpapi.ColumnDef{
		{Key: "FDate", Title: "日期(FDate)", Width: 14},
		{Key: "FYearPeriod", Title: "会计期间(FYearPeriod)", Width: 12},
		{Key: "FVoucherGroupID", Title: "凭证字(FVoucherGroupID)", Width: 10},
		{Key: "FVoucherGroupNo", Title: "凭证号(FVoucherGroupNo)", Width: 18},
		{Key: "FEntryID", Title: "分录序号(FEntryID)", Width: 10},
		{Key: "FExplanation", Title: "摘要(FExplanation)", Width: 26},
		{Key: "FAccountID", Title: "科目编码(FAccountID)", Width: 16},
		{Key: "FAccountName", Title: "科目名称", Width: 22},
		{Key: "FCurrencyID", Title: "币别(FCurrencyID)", Width: 10},
		{Key: "FDebit", Title: "借方金额(FDebit)", Width: 14},
		{Key: "FCredit", Title: "贷方金额(FCredit)", Width: 14},
		{Key: "FDetailID", Title: "核算维度(往来单位)", Width: 20},
	}
}

func (p *kingdeeVoucherProvider) ValidateAndImport(_ context.Context, rows []impexpapi.Row, _ impexpapi.ImportOpts) (*impexpapi.ImportResult, error) {
	return &impexpapi.ImportResult{
		TotalRows: len(rows),
		Errors:    []impexpapi.RowError{{RowNum: 1, Field: "format", Message: "金蝶模板仅用于导出；导入请使用标准凭证模板 fin.voucher"}},
	}, nil
}

func (p *kingdeeVoucherProvider) Export(ctx context.Context, query map[string]any, w impexpapi.RowWriter) error {
	docs, itemMap, err := queryVouchersWithItems(ctx, query)
	if err != nil {
		return err
	}
	for _, d := range docs {
		for _, it := range itemMap[d.ID] {
			if err := w.WriteRow([]any{
				d.VoucherDate.Format("2006-01-02"),
				d.PeriodMonth,
				d.VoucherWord,
				d.BillNo,
				it.LineNo,
				it.Summary,
				it.AccountCode,
				it.AccountName,
				"PRE001",
				it.DebitAmount.StringFixed(2),
				it.CreditAmount.StringFixed(2),
				it.AuxPartnerName,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// ============================================================================
// 3. fin.voucher.yonyou — 用友 U8 / YonSuite 标准凭证导出模板
// ============================================================================

type yonyouVoucherProvider struct {
	svc        *service.Service
	importPerm authz.Perm
	exportPerm authz.Perm
}

func (p *yonyouVoucherProvider) Key() string            { return "fin.voucher.yonyou" }
func (p *yonyouVoucherProvider) Name() string           { return "业务凭证（用友U8/YonSuite格式）" }
func (p *yonyouVoucherProvider) ImportPerm() authz.Perm { return p.importPerm }
func (p *yonyouVoucherProvider) ExportPerm() authz.Perm { return p.exportPerm }

func (p *yonyouVoucherProvider) TemplateColumns() []impexpapi.ColumnDef {
	return []impexpapi.ColumnDef{
		{Key: "dbill_date", Title: "制单日期(dbill_date)", Width: 14},
		{Key: "csign", Title: "凭证类别(csign)", Width: 10},
		{Key: "ino_id", Title: "凭证编号(ino_id)", Width: 18},
		{Key: "inid", Title: "分录行号(inid)", Width: 10},
		{Key: "cdigest", Title: "摘要(cdigest)", Width: 26},
		{Key: "ccode", Title: "科目编码(ccode)", Width: 16},
		{Key: "ccode_name", Title: "科目名称", Width: 22},
		{Key: "md", Title: "借方金额(md)", Width: 14},
		{Key: "mc", Title: "贷方金额(mc)", Width: 14},
		{Key: "ccus_sup", Title: "往来辅助核算", Width: 20},
		{Key: "coutno_id", Title: "外部业务单号", Width: 18},
	}
}

func (p *yonyouVoucherProvider) ValidateAndImport(_ context.Context, rows []impexpapi.Row, _ impexpapi.ImportOpts) (*impexpapi.ImportResult, error) {
	return &impexpapi.ImportResult{
		TotalRows: len(rows),
		Errors:    []impexpapi.RowError{{RowNum: 1, Field: "format", Message: "用友模板仅用于导出；导入请使用标准凭证模板 fin.voucher"}},
	}, nil
}

func (p *yonyouVoucherProvider) Export(ctx context.Context, query map[string]any, w impexpapi.RowWriter) error {
	docs, itemMap, err := queryVouchersWithItems(ctx, query)
	if err != nil {
		return err
	}
	for _, d := range docs {
		for _, it := range itemMap[d.ID] {
			if err := w.WriteRow([]any{
				d.VoucherDate.Format("2006-01-02"),
				d.VoucherWord,
				d.BillNo,
				it.LineNo,
				it.Summary,
				it.AccountCode,
				it.AccountName,
				it.DebitAmount.StringFixed(2),
				it.CreditAmount.StringFixed(2),
				it.AuxPartnerName,
				it.SourceBillNo,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}
