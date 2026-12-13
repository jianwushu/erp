package service

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/pur/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/appkit/tenant"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ============================================================================
// WP-18 供应商 360：历史报价走势、信誉度评分模型、考评单、异常事件、交易摘要
// ============================================================================

// SupplierPriceHistoryItem 供应商历史报价/成交记录（对齐 docs/27 §1.1）。
type SupplierPriceHistoryItem struct {
	Date         string           `json:"date"`
	SourceType   string           `json:"sourceType"` // pur_quote / pur_price_list / pur_order
	BillID       uuid.UUID        `json:"billId"`
	BillNo       string           `json:"billNo"`
	SupplierID   uuid.UUID        `json:"supplierId"`
	SupplierCode string           `json:"supplierCode,omitempty"`
	SupplierName string           `json:"supplierName,omitempty"`
	ItemID       uuid.UUID        `json:"itemId"`
	ItemCode     string           `json:"itemCode"`
	ItemName     string           `json:"itemName"`
	Spec         string           `json:"spec"`
	Qty          decimal.Decimal  `json:"qty"`
	UnitName     string           `json:"unitName"`
	CurrencyCode string           `json:"currencyCode"`
	Price        *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate      *decimal.Decimal `json:"taxRate,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	PriceWithTax *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LeadTimeDays int              `json:"leadTimeDays"`
	PaymentTerm  string           `json:"paymentTerm"`
	IsWinner     bool             `json:"isWinner"`
	ChangePct    *decimal.Decimal `json:"changePct,omitempty" mask:"erp:field:pur_price" sens:"S2"`
}

// PriceHistoryStats 价格统计摘要（最低/最高/近 90 天均价）。
type PriceHistoryStats struct {
	MinPrice        *decimal.Decimal `json:"minPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	MaxPrice        *decimal.Decimal `json:"maxPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Avg90dPrice     *decimal.Decimal `json:"avg90dPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	MinPriceWithTax *decimal.Decimal `json:"minPriceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	MaxPriceWithTax *decimal.Decimal `json:"maxPriceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	Avg90dWithTax   *decimal.Decimal `json:"avg90dWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	RecordCount     int              `json:"recordCount"`
}

// SupplierPriceHistoryResp 供应商历史报价响应。
type SupplierPriceHistoryResp struct {
	Items []SupplierPriceHistoryItem `json:"items"`
	Stats PriceHistoryStats          `json:"stats"`
}

// SupplierPriceHistory 汇总 pur_quote_item / pur_price_list_item / pur_order_item 历史记录（docs/27 §1.1）。
func (s *Service) SupplierPriceHistory(ctx context.Context, supplierID uuid.UUID, itemID *uuid.UUID, from, to *time.Time) (*SupplierPriceHistoryResp, error) {
	if supplierID == uuid.Nil {
		return nil, httpx.BadRequest("supplierId 不能为空")
	}
	db := pgdb.DB(ctx)
	var rows []SupplierPriceHistoryItem

	// 1. 供应商报价单（已确认）
	type quoteRow struct {
		BillID       uuid.UUID
		BillNo       string
		BillDate     time.Time
		SupplierID   uuid.UUID
		CurrencyCode string
		ItemID       uuid.UUID
		Qty          decimal.Decimal
		Price        decimal.Decimal
		TaxRate      decimal.Decimal
		PriceWithTax decimal.Decimal
		LeadTimeDays int
		QuoteItemID  uuid.UUID
	}
	qQuote := db.Table("pur_quote_item qi").
		Select("q.id AS bill_id, q.bill_no, q.bill_date, q.supplier_id, q.currency_code, qi.item_id, qi.qty, qi.price, qi.tax_rate, qi.price_with_tax, qi.lead_time_days, qi.id AS quote_item_id").
		Joins("JOIN pur_quote q ON q.id = qi.quote_id AND q.deleted_at IS NULL").
		Where("q.supplier_id = ? AND q.quote_status = ?", supplierID, "confirmed")
	if itemID != nil && *itemID != uuid.Nil {
		qQuote = qQuote.Where("qi.item_id = ?", *itemID)
	}
	if from != nil {
		qQuote = qQuote.Where("q.bill_date >= ?", *from)
	}
	if to != nil {
		qQuote = qQuote.Where("q.bill_date <= ?", *to)
	}
	var quoteRows []quoteRow
	if err := qQuote.Order("q.bill_date ASC").Limit(500).Scan(&quoteRows).Error; err != nil {
		return nil, err
	}
	// 查询报价行是否中标
	winnerSet := make(map[uuid.UUID]bool)
	if len(quoteRows) > 0 {
		qiIDs := make([]uuid.UUID, 0, len(quoteRows))
		for _, r := range quoteRows {
			qiIDs = append(qiIDs, r.QuoteItemID)
		}
		var wonIDs []uuid.UUID
		_ = db.Table("pur_compare_item ci").
			Joins("JOIN pur_compare c ON c.id = ci.compare_id AND c.deleted_at IS NULL").
			Where("c.doc_status = ? AND ci.quote_item_id IN ?", docstate.Approved, qiIDs).
			Pluck("ci.quote_item_id", &wonIDs).Error
		for _, id := range wonIDs {
			winnerSet[id] = true
		}
	}
	for _, r := range quoteRows {
		rows = append(rows, SupplierPriceHistoryItem{
			Date:         r.BillDate.Format("2006-01-02"),
			SourceType:   billtype.PurQuote,
			BillID:       r.BillID,
			BillNo:       r.BillNo,
			SupplierID:   r.SupplierID,
			ItemID:       r.ItemID,
			Qty:          r.Qty,
			CurrencyCode: r.CurrencyCode,
			Price:        decPtr(r.Price),
			TaxRate:      decPtr(r.TaxRate),
			PriceWithTax: decPtr(r.PriceWithTax),
			LeadTimeDays: r.LeadTimeDays,
			IsWinner:     winnerSet[r.QuoteItemID],
		})
	}

	// 2. 生效采购价目表（已审核）
	type plRow struct {
		BillID        uuid.UUID
		BillNo        string
		EffectiveFrom time.Time
		SupplierID    uuid.UUID
		CurrencyCode  string
		ItemID        uuid.UUID
		MinQty        decimal.Decimal
		Price         decimal.Decimal
		TaxRate       decimal.Decimal
		PriceWithTax  decimal.Decimal
		LeadTimeDays  int
	}
	qPL := db.Table("pur_price_list_item pi").
		Select("p.id AS bill_id, p.bill_no, p.effective_from, p.supplier_id, p.currency_code, pi.item_id, pi.min_qty, pi.price, pi.tax_rate, pi.price_with_tax, pi.lead_time_days").
		Joins("JOIN pur_price_list p ON p.id = pi.price_list_id AND p.deleted_at IS NULL").
		Where("p.supplier_id = ? AND p.doc_status = ?", supplierID, docstate.Approved)
	if itemID != nil && *itemID != uuid.Nil {
		qPL = qPL.Where("pi.item_id = ?", *itemID)
	}
	if from != nil {
		qPL = qPL.Where("p.effective_from >= ?", *from)
	}
	if to != nil {
		qPL = qPL.Where("p.effective_from <= ?", *to)
	}
	var plRows []plRow
	if err := qPL.Order("p.effective_from ASC").Limit(500).Scan(&plRows).Error; err != nil {
		return nil, err
	}
	for _, r := range plRows {
		rows = append(rows, SupplierPriceHistoryItem{
			Date:         r.EffectiveFrom.Format("2006-01-02"),
			SourceType:   billtype.PurPriceList,
			BillID:       r.BillID,
			BillNo:       r.BillNo,
			SupplierID:   r.SupplierID,
			ItemID:       r.ItemID,
			Qty:          r.MinQty,
			CurrencyCode: r.CurrencyCode,
			Price:        decPtr(r.Price),
			TaxRate:      decPtr(r.TaxRate),
			PriceWithTax: decPtr(r.PriceWithTax),
			LeadTimeDays: r.LeadTimeDays,
			IsWinner:     true,
		})
	}

	// 3. 已审核采购订单
	type poRow struct {
		BillID       uuid.UUID
		BillNo       string
		BillDate     time.Time
		SupplierID   uuid.UUID
		CurrencyCode string
		ItemID       uuid.UUID
		Qty          decimal.Decimal
		Price        decimal.Decimal
		TaxRate      decimal.Decimal
		PriceWithTax decimal.Decimal
	}
	qPO := db.Table("pur_order_item oi").
		Select("o.id AS bill_id, o.bill_no, o.bill_date, o.supplier_id, o.currency_code, oi.item_id, oi.qty, oi.price, oi.tax_rate, oi.price_with_tax").
		Joins("JOIN pur_order o ON o.id = oi.order_id AND o.deleted_at IS NULL").
		Where("o.supplier_id = ? AND o.doc_status = ?", supplierID, docstate.Approved)
	if itemID != nil && *itemID != uuid.Nil {
		qPO = qPO.Where("oi.item_id = ?", *itemID)
	}
	if from != nil {
		qPO = qPO.Where("o.bill_date >= ?", *from)
	}
	if to != nil {
		qPO = qPO.Where("o.bill_date <= ?", *to)
	}
	var poRows []poRow
	if err := qPO.Order("o.bill_date ASC").Limit(500).Scan(&poRows).Error; err != nil {
		return nil, err
	}
	for _, r := range poRows {
		rows = append(rows, SupplierPriceHistoryItem{
			Date:         r.BillDate.Format("2006-01-02"),
			SourceType:   billtype.PurOrder,
			BillID:       r.BillID,
			BillNo:       r.BillNo,
			SupplierID:   r.SupplierID,
			ItemID:       r.ItemID,
			Qty:          r.Qty,
			CurrencyCode: r.CurrencyCode,
			Price:        decPtr(r.Price),
			TaxRate:      decPtr(r.TaxRate),
			PriceWithTax: decPtr(r.PriceWithTax),
			IsWinner:     true,
		})
	}

	return s.finalizePriceHistory(ctx, rows), nil
}

// ItemSupplierPriceHistory 查询指定物料所有供应商近 12 个月的报价/成交对比（供采购录单/比价弹窗）。
func (s *Service) ItemSupplierPriceHistory(ctx context.Context, itemID uuid.UUID, months int) (*SupplierPriceHistoryResp, error) {
	if itemID == uuid.Nil {
		return nil, httpx.BadRequest("itemId 不能为空")
	}
	if months <= 0 || months > 36 {
		months = 12
	}
	since := time.Now().AddDate(0, -months, 0)
	db := pgdb.DB(ctx)
	var rows []SupplierPriceHistoryItem

	type recRow struct {
		BillID       uuid.UUID
		BillNo       string
		BillDate     time.Time
		SupplierID   uuid.UUID
		CurrencyCode string
		ItemID       uuid.UUID
		Qty          decimal.Decimal
		Price        decimal.Decimal
		TaxRate      decimal.Decimal
		PriceWithTax decimal.Decimal
		LeadTimeDays int
	}

	var poRows []recRow
	_ = db.Table("pur_order_item oi").
		Select("o.id AS bill_id, o.bill_no, o.bill_date, o.supplier_id, o.currency_code, oi.item_id, oi.qty, oi.price, oi.tax_rate, oi.price_with_tax, 0 AS lead_time_days").
		Joins("JOIN pur_order o ON o.id = oi.order_id AND o.deleted_at IS NULL").
		Where("oi.item_id = ? AND o.doc_status = ? AND o.bill_date >= ?", itemID, docstate.Approved, since).
		Order("o.bill_date ASC").Limit(200).Scan(&poRows).Error
	for _, r := range poRows {
		rows = append(rows, SupplierPriceHistoryItem{
			Date: r.BillDate.Format("2006-01-02"), SourceType: billtype.PurOrder, BillID: r.BillID, BillNo: r.BillNo,
			SupplierID: r.SupplierID, ItemID: r.ItemID, Qty: r.Qty, CurrencyCode: r.CurrencyCode,
			Price: decPtr(r.Price), TaxRate: decPtr(r.TaxRate), PriceWithTax: decPtr(r.PriceWithTax), IsWinner: true,
		})
	}

	var qtRows []recRow
	_ = db.Table("pur_quote_item qi").
		Select("q.id AS bill_id, q.bill_no, q.bill_date, q.supplier_id, q.currency_code, qi.item_id, qi.qty, qi.price, qi.tax_rate, qi.price_with_tax, qi.lead_time_days").
		Joins("JOIN pur_quote q ON q.id = qi.quote_id AND q.deleted_at IS NULL").
		Where("qi.item_id = ? AND q.quote_status = ? AND q.bill_date >= ?", itemID, "confirmed", since).
		Order("q.bill_date ASC").Limit(200).Scan(&qtRows).Error
	for _, r := range qtRows {
		rows = append(rows, SupplierPriceHistoryItem{
			Date: r.BillDate.Format("2006-01-02"), SourceType: billtype.PurQuote, BillID: r.BillID, BillNo: r.BillNo,
			SupplierID: r.SupplierID, ItemID: r.ItemID, Qty: r.Qty, CurrencyCode: r.CurrencyCode,
			Price: decPtr(r.Price), TaxRate: decPtr(r.TaxRate), PriceWithTax: decPtr(r.PriceWithTax), LeadTimeDays: r.LeadTimeDays,
		})
	}

	return s.finalizePriceHistory(ctx, rows), nil
}

func (s *Service) finalizePriceHistory(ctx context.Context, rows []SupplierPriceHistoryItem) *SupplierPriceHistoryResp {
	// 按日期升序排序以便计算环比涨跌幅
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Date != rows[j].Date {
			return rows[i].Date < rows[j].Date
		}
		return rows[i].BillNo < rows[j].BillNo
	})

	// 补齐物料与供应商信息
	itemIDs := make([]uuid.UUID, 0, len(rows))
	supSet := make(map[uuid.UUID]struct{})
	for _, r := range rows {
		itemIDs = append(itemIDs, r.ItemID)
		supSet[r.SupplierID] = struct{}{}
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	supMap := make(map[uuid.UUID]*mdmapi.PartnerInfo)
	if s.mdm != nil {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
		for sid := range supSet {
			if p, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, sid); err == nil && p != nil {
				supMap[sid] = p
			}
		}
	}

	// 计算同 (supplierId, itemId) 较上一次的涨跌幅 + 统计摘要
	lastPriceByKey := make(map[string]decimal.Decimal)
	cutoff90 := time.Now().AddDate(0, 0, -90).Format("2006-01-02")
	var minP, maxP, sum90P, minPT, maxPT, sum90PT decimal.Decimal
	var cnt90 int
	hasStats := false

	for i := range rows {
		r := &rows[i]
		if info, ok := itemMap[r.ItemID]; ok {
			r.ItemCode = info.ItemCode
			r.ItemName = info.ItemName
			r.Spec = info.Spec
			r.UnitName = info.BaseUnitName
		}
		if p, ok := supMap[r.SupplierID]; ok {
			r.SupplierCode = p.Code
			r.SupplierName = p.Name
		}
		if r.PriceWithTax != nil {
			key := r.SupplierID.String() + ":" + r.ItemID.String()
			if prev, ok := lastPriceByKey[key]; ok && prev.IsPositive() {
				pct := r.PriceWithTax.Sub(prev).Div(prev).Mul(decimal.NewFromInt(100)).Round(2)
				r.ChangePct = &pct
			}
			lastPriceByKey[key] = *r.PriceWithTax
		}
		if r.Price != nil && r.PriceWithTax != nil {
			if !hasStats {
				minP, maxP = *r.Price, *r.Price
				minPT, maxPT = *r.PriceWithTax, *r.PriceWithTax
				hasStats = true
			} else {
				if r.Price.LessThan(minP) {
					minP = *r.Price
				}
				if r.Price.GreaterThan(maxP) {
					maxP = *r.Price
				}
				if r.PriceWithTax.LessThan(minPT) {
					minPT = *r.PriceWithTax
				}
				if r.PriceWithTax.GreaterThan(maxPT) {
					maxPT = *r.PriceWithTax
				}
			}
			if r.Date >= cutoff90 {
				sum90P = sum90P.Add(*r.Price)
				sum90PT = sum90PT.Add(*r.PriceWithTax)
				cnt90++
			}
		}
	}

	stats := PriceHistoryStats{RecordCount: len(rows)}
	if hasStats {
		stats.MinPrice = decPtr(minP)
		stats.MaxPrice = decPtr(maxP)
		stats.MinPriceWithTax = decPtr(minPT)
		stats.MaxPriceWithTax = decPtr(maxPT)
		if cnt90 > 0 {
			c := decimal.NewFromInt(int64(cnt90))
			stats.Avg90dPrice = decPtr(sum90P.Div(c).Round(6))
			stats.Avg90dWithTax = decPtr(sum90PT.Div(c).Round(6))
		}
	}

	// 按日期降序返回给表格展示（前端折线图可按日期升序排列）
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}

	resp := &SupplierPriceHistoryResp{Items: rows, Stats: stats}
	mask.Apply(ctx, resp)
	return resp
}

// ============================================================================
// 供应商信誉度评分模型（docs/27 §3.1，纯函数可复算 + 月度快照）
// ============================================================================

// SupplierScoreWeights 供应商信誉度各维度权重（默认 30 / 25 / 15 / 30）。
type SupplierScoreWeights struct {
	OnTime  decimal.Decimal
	Quality decimal.Decimal
	Price   decimal.Decimal
	Eval    decimal.Decimal
}

func DefaultSupplierScoreWeights() SupplierScoreWeights {
	return SupplierScoreWeights{
		OnTime:  decimal.NewFromInt(30),
		Quality: decimal.NewFromInt(25),
		Price:   decimal.NewFromInt(15),
		Eval:    decimal.NewFromInt(30),
	}
}

// SupplierScoreInput 客观业务统计 + 主观考评 + 异常扣分输入。
type SupplierScoreInput struct {
	ReceiptLines     int
	OnTimeLines      int
	ReceiptQty       decimal.Decimal
	QualityReturnQty decimal.Decimal
	QuoteCount       int
	WinCount         int
	EvalAvg          *decimal.Decimal // 近 180 天已审核考评单均分（0~100）；nil 表示无考评记录（默认 80）
	EvalCount        int
	IncidentDeduct   decimal.Decimal
	IncidentCount    int
}

// SupplierScoreOutput 供应商评分输出。
type SupplierScoreOutput struct {
	OnTimeRate     decimal.Decimal
	OnTimeScore    decimal.Decimal
	QualityRate    decimal.Decimal
	QualityScore   decimal.Decimal
	PriceWinRate   decimal.Decimal
	PriceScore     decimal.Decimal
	EvalRawAvg     decimal.Decimal
	EvalScore      decimal.Decimal
	IncidentDeduct decimal.Decimal
	TotalScore     decimal.Decimal
	Grade          string
}

// GradeFromScore 根据总分映射伙伴等级：A(≥90)、B(75~89)、C(60~74)、D(<60)。
func GradeFromScore(score decimal.Decimal) string {
	switch {
	case score.GreaterThanOrEqual(decimal.NewFromInt(90)):
		return "A"
	case score.GreaterThanOrEqual(decimal.NewFromInt(75)):
		return "B"
	case score.GreaterThanOrEqual(decimal.NewFromInt(60)):
		return "C"
	default:
		return "D"
	}
}

// CalculateSupplierScore 纯函数：同输入同结果计算供应商信誉度总分与各维度得分。
func CalculateSupplierScore(in SupplierScoreInput, w SupplierScoreWeights) SupplierScoreOutput {
	hundred := decimal.NewFromInt(100)
	zero := decimal.Zero

	// 1. 交期准时率（无入库记录时默认 80%）
	onTimeRate := decimal.NewFromInt(80)
	if in.ReceiptLines > 0 {
		onTimeRate = decimal.NewFromInt(int64(in.OnTimeLines)).
			Div(decimal.NewFromInt(int64(in.ReceiptLines))).
			Mul(hundred).Round(2)
	}
	onTimeScore := onTimeRate.Mul(w.OnTime).Div(hundred).Round(2)

	// 2. 质量合格率（无入库量时默认 100%）
	qualityRate := hundred
	if in.ReceiptQty.IsPositive() {
		ratio := decimal.NewFromInt(1).Sub(in.QualityReturnQty.Div(in.ReceiptQty))
		if ratio.IsNegative() {
			ratio = zero
		}
		if ratio.GreaterThan(decimal.NewFromInt(1)) {
			ratio = decimal.NewFromInt(1)
		}
		qualityRate = ratio.Mul(hundred).Round(2)
	}
	qualityScore := qualityRate.Mul(w.Quality).Div(hundred).Round(2)

	// 3. 价格竞争力（中标率；未参与比价时默认 80%）
	priceWinRate := decimal.NewFromInt(80)
	if in.QuoteCount > 0 {
		priceWinRate = decimal.NewFromInt(int64(in.WinCount)).
			Div(decimal.NewFromInt(int64(in.QuoteCount))).
			Mul(hundred).Round(2)
	}
	priceScore := priceWinRate.Mul(w.Price).Div(hundred).Round(2)

	// 4. 人工综合考评（无考评单时默认 80 分）
	evalRaw := decimal.NewFromInt(80)
	if in.EvalAvg != nil {
		evalRaw = in.EvalAvg.Round(2)
		if evalRaw.IsNegative() {
			evalRaw = zero
		}
		if evalRaw.GreaterThan(hundred) {
			evalRaw = hundred
		}
	}
	evalScore := evalRaw.Mul(w.Eval).Div(hundred).Round(2)

	// 5. 异常事件扣分
	deduct := in.IncidentDeduct.Round(2)
	if deduct.IsNegative() {
		deduct = zero
	}

	total := onTimeScore.Add(qualityScore).Add(priceScore).Add(evalScore).Sub(deduct).Round(2)
	if total.IsNegative() {
		total = zero
	}
	if total.GreaterThan(hundred) {
		total = hundred
	}

	return SupplierScoreOutput{
		OnTimeRate:     onTimeRate,
		OnTimeScore:    onTimeScore,
		QualityRate:    qualityRate,
		QualityScore:   qualityScore,
		PriceWinRate:   priceWinRate,
		PriceScore:     priceScore,
		EvalRawAvg:     evalRaw,
		EvalScore:      evalScore,
		IncidentDeduct: deduct,
		TotalScore:     total,
		Grade:          GradeFromScore(total),
	}
}

func (s *Service) supplierScoreWeights(ctx context.Context) SupplierScoreWeights {
	w := DefaultSupplierScoreWeights()
	if s.bill != nil {
		w.OnTime = s.bill.GetDecimal(ctx, "pur.score.weight.on_time", w.OnTime)
		w.Quality = s.bill.GetDecimal(ctx, "pur.score.weight.quality", w.Quality)
		w.Price = s.bill.GetDecimal(ctx, "pur.score.weight.price", w.Price)
		w.Eval = s.bill.GetDecimal(ctx, "pur.score.weight.eval", w.Eval)
	}
	return w
}

// ComputeSupplierScore 基于近 180 天已审核业务单据、考评单与异常记录计算供应商评分快照，并回写 mdm_supplier。
func (s *Service) ComputeSupplierScore(ctx context.Context, supplierID uuid.UUID, periodMonth string) (*model.PurSupplierScore, error) {
	if supplierID == uuid.Nil {
		return nil, httpx.BadRequest("supplierId 不能为空")
	}
	now := time.Now()
	if strings.TrimSpace(periodMonth) == "" {
		periodMonth = now.Format("2006-01")
	}
	since := now.AddDate(0, 0, -180)
	db := pgdb.DB(ctx)

	// 1. 近 180 天已审核采购入库行统计（准时行数 + 总入库量）
	type rcptStat struct {
		TotalLines  int
		OnTimeLines int
		TotalQty    decimal.Decimal
	}
	var rs rcptStat
	_ = db.Table("pur_receipt_item ri").
		Select("COUNT(*) AS total_lines, SUM(CASE WHEN ri.on_time THEN 1 ELSE 0 END) AS on_time_lines, COALESCE(SUM(ri.base_qty), 0) AS total_qty").
		Joins("JOIN pur_receipt r ON r.id = ri.receipt_id AND r.deleted_at IS NULL").
		Where("r.supplier_id = ? AND r.doc_status = ? AND r.bill_date >= ?", supplierID, docstate.Approved, since).
		Scan(&rs).Error

	// 2. 近 180 天质量原因采购退料量
	type retStat struct {
		QualityReturnQty decimal.Decimal
	}
	var qrs retStat
	_ = db.Table("pur_return_item ri").
		Select("COALESCE(SUM(ri.base_qty), 0) AS quality_return_qty").
		Joins("JOIN pur_return r ON r.id = ri.return_id AND r.deleted_at IS NULL").
		Where("r.supplier_id = ? AND r.doc_status = ? AND r.is_quality_issue = TRUE AND r.bill_date >= ?", supplierID, docstate.Approved, since).
		Scan(&qrs).Error

	// 3. 近 180 天报价与中标统计
	var quoteCnt int64
	_ = db.Table("pur_quote_item qi").
		Joins("JOIN pur_quote q ON q.id = qi.quote_id AND q.deleted_at IS NULL").
		Where("q.supplier_id = ? AND q.quote_status = ? AND q.bill_date >= ?", supplierID, "confirmed", since).
		Count(&quoteCnt).Error

	var winCnt int64
	_ = db.Table("pur_compare_item ci").
		Joins("JOIN pur_compare c ON c.id = ci.compare_id AND c.deleted_at IS NULL").
		Where("ci.award_supplier_id = ? AND c.doc_status = ? AND c.bill_date >= ?", supplierID, docstate.Approved, since).
		Count(&winCnt).Error

	// 4. 近 180 天已审核考评单均分
	type evalStat struct {
		Cnt int
		Avg decimal.Decimal
	}
	var es evalStat
	_ = db.Table("pur_supplier_eval").
		Select("COUNT(*) AS cnt, COALESCE(AVG(total_score), 0) AS avg").
		Where("deleted_at IS NULL AND supplier_id = ? AND doc_status = ? AND bill_date >= ?", supplierID, docstate.Approved, since).
		Scan(&es).Error

	// 5. 近 180 天异常事件扣分
	type incStat struct {
		Cnt    int
		Deduct decimal.Decimal
	}
	var is incStat
	_ = db.Table("pur_supplier_incident").
		Select("COUNT(*) AS cnt, COALESCE(SUM(deduct_score), 0) AS deduct").
		Where("deleted_at IS NULL AND supplier_id = ? AND incident_date >= ?", supplierID, since).
		Scan(&is).Error

	in := SupplierScoreInput{
		ReceiptLines:     rs.TotalLines,
		OnTimeLines:      rs.OnTimeLines,
		ReceiptQty:       rs.TotalQty,
		QualityReturnQty: qrs.QualityReturnQty,
		QuoteCount:       int(quoteCnt),
		WinCount:         int(winCnt),
		EvalCount:        es.Cnt,
		IncidentDeduct:   is.Deduct,
		IncidentCount:    is.Cnt,
	}
	if es.Cnt > 0 {
		avg := es.Avg
		in.EvalAvg = &avg
	}

	out := CalculateSupplierScore(in, s.supplierScoreWeights(ctx))

	var snap model.PurSupplierScore
	err := s.inTx(ctx, func(txCtx context.Context) error {
		tx := pgdb.DB(txCtx)
		var existing model.PurSupplierScore
		findErr := tx.Where("supplier_id = ? AND period_month = ?", supplierID, periodMonth).First(&existing).Error
		snap = model.PurSupplierScore{
			ID:               pgdb.NewID(),
			SupplierID:       supplierID,
			PeriodMonth:      periodMonth,
			OnTimeRate:       out.OnTimeRate,
			OnTimeScore:      out.OnTimeScore,
			QualityRate:      out.QualityRate,
			QualityScore:     out.QualityScore,
			PriceWinRate:     out.PriceWinRate,
			PriceScore:       out.PriceScore,
			EvalScore:        out.EvalScore,
			EvalRawAvg:       out.EvalRawAvg,
			IncidentDeduct:   out.IncidentDeduct,
			TotalScore:       out.TotalScore,
			Grade:            out.Grade,
			ReceiptLines:     in.ReceiptLines,
			OnTimeLines:      in.OnTimeLines,
			ReceiptQty:       in.ReceiptQty,
			QualityReturnQty: in.QualityReturnQty,
			QuoteCount:       in.QuoteCount,
			WinCount:         in.WinCount,
			EvalCount:        in.EvalCount,
			IncidentCount:    in.IncidentCount,
			CalculatedAt:     now,
		}
		if findErr == nil {
			snap.ID = existing.ID
			snap.CreatedAt = existing.CreatedAt
			if err := tx.Save(&snap).Error; err != nil {
				return err
			}
		} else if errors.Is(findErr, gorm.ErrRecordNotFound) {
			if err := tx.Create(&snap).Error; err != nil {
				return err
			}
		} else {
			return findErr
		}
		if s.mdm != nil {
			if err := s.mdm.UpdatePartnerScore(txCtx, mdmapi.PartnerTypeSupplier, supplierID, out.TotalScore, out.Grade); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &snap, nil
}

// RecalcAllSupplierScores 遍历当前租户全部活跃供应商重算月度评分。
func (s *Service) RecalcAllSupplierScores(ctx context.Context, periodMonth string) (int, error) {
	if s.mdm == nil {
		return 0, nil
	}
	ids, err := s.mdm.ListActivePartnerIDs(ctx, mdmapi.PartnerTypeSupplier)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, id := range ids {
		if _, err := s.ComputeSupplierScore(ctx, id, periodMonth); err == nil {
			count++
		}
	}
	return count, nil
}

// RecalcAllSupplierScoresAllTenants 供 scheduler 每月初定时任务遍历全部租户执行。
func (s *Service) RecalcAllSupplierScoresAllTenants(ctx context.Context) error {
	periodMonth := time.Now().Format("2006-01")
	return tenant.Each(ctx, func(tCtx context.Context) error {
		_, err := s.RecalcAllSupplierScores(tCtx, periodMonth)
		return err
	})
}

// SupplierScoreResp 供应商评分详情（最新快照 + 历史月度趋势）。
type SupplierScoreResp struct {
	Latest  *model.PurSupplierScore  `json:"latest"`
	History []model.PurSupplierScore `json:"history"`
}

// GetSupplierScore 获取供应商最新评分快照与近 12 个月趋势。
func (s *Service) GetSupplierScore(ctx context.Context, supplierID uuid.UUID) (*SupplierScoreResp, error) {
	if supplierID == uuid.Nil {
		return nil, httpx.BadRequest("supplierId 不能为空")
	}
	var history []model.PurSupplierScore
	if err := pgdb.DB(ctx).Where("supplier_id = ?", supplierID).
		Order("period_month DESC").Limit(12).Find(&history).Error; err != nil {
		return nil, err
	}
	var latest *model.PurSupplierScore
	if len(history) > 0 {
		h := history[0]
		latest = &h
	}
	// 趋势图按月份升序排列
	for i, j := 0, len(history)-1; i < j; i, j = i+1, j-1 {
		history[i], history[j] = history[j], history[i]
	}
	return &SupplierScoreResp{Latest: latest, History: history}, nil
}

// ============================================================================
// 供应商 360 综合摘要（交易单据汇总 + 评分）
// ============================================================================

type Supplier360Summary struct {
	SupplierID          uuid.UUID               `json:"supplierId"`
	Score               *model.PurSupplierScore `json:"score"`
	OrderCount          int64                   `json:"orderCount"`
	OpenOrderCount      int64                   `json:"openOrderCount"`
	TotalOrderAmount    *decimal.Decimal        `json:"totalOrderAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ReceiptCount        int64                   `json:"receiptCount"`
	TotalReceiptAmount  *decimal.Decimal        `json:"totalReceiptAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ReturnCount         int64                   `json:"returnCount"`
	TotalReturnAmount   *decimal.Decimal        `json:"totalReturnAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ActivePriceListCnt  int64                   `json:"activePriceListCount"`
	RecentEvalCount     int64                   `json:"recentEvalCount"`
	OpenIncidentCount   int64                   `json:"openIncidentCount"`
}

func (s *Service) GetSupplier360Summary(ctx context.Context, supplierID uuid.UUID) (*Supplier360Summary, error) {
	if supplierID == uuid.Nil {
		return nil, httpx.BadRequest("supplierId 不能为空")
	}
	db := pgdb.DB(ctx)
	res := &Supplier360Summary{SupplierID: supplierID}

	if scoreResp, err := s.GetSupplierScore(ctx, supplierID); err == nil {
		res.Score = scoreResp.Latest
	}

	type agg struct {
		Cnt int64
		Amt decimal.Decimal
	}
	var poAgg, rcptAgg, retAgg agg
	_ = db.Table("pur_order").
		Select("COUNT(*) AS cnt, COALESCE(SUM(base_amount_with_tax), 0) AS amt").
		Where("deleted_at IS NULL AND supplier_id = ? AND doc_status = ?", supplierID, docstate.Approved).
		Scan(&poAgg).Error
	_ = db.Table("pur_order").
		Where("deleted_at IS NULL AND supplier_id = ? AND doc_status = ? AND closed = FALSE AND exec_status <> ?", supplierID, docstate.Approved, docstate.ExecDone).
		Count(&res.OpenOrderCount).Error

	_ = db.Table("pur_receipt").
		Select("COUNT(*) AS cnt, COALESCE(SUM(base_amount_with_tax), 0) AS amt").
		Where("deleted_at IS NULL AND supplier_id = ? AND doc_status = ?", supplierID, docstate.Approved).
		Scan(&rcptAgg).Error

	_ = db.Table("pur_return").
		Select("COUNT(*) AS cnt, COALESCE(SUM(base_amount_with_tax), 0) AS amt").
		Where("deleted_at IS NULL AND supplier_id = ? AND doc_status = ?", supplierID, docstate.Approved).
		Scan(&retAgg).Error

	_ = db.Table("pur_price_list").
		Where("deleted_at IS NULL AND supplier_id = ? AND doc_status = ?", supplierID, docstate.Approved).
		Count(&res.ActivePriceListCnt).Error
	_ = db.Table("pur_supplier_eval").
		Where("deleted_at IS NULL AND supplier_id = ?", supplierID).
		Count(&res.RecentEvalCount).Error
	_ = db.Table("pur_supplier_incident").
		Where("deleted_at IS NULL AND supplier_id = ? AND status = ?", supplierID, "open").
		Count(&res.OpenIncidentCount).Error

	res.OrderCount = poAgg.Cnt
	res.TotalOrderAmount = decPtr(poAgg.Amt)
	res.ReceiptCount = rcptAgg.Cnt
	res.TotalReceiptAmount = decPtr(rcptAgg.Amt)
	res.ReturnCount = retAgg.Cnt
	res.TotalReturnAmount = decPtr(retAgg.Amt)

	mask.Apply(ctx, res)
	return res, nil
}

// ============================================================================
// 供应商考评单（pur_supplier_eval）CRUD + 审核
// ============================================================================

type SupplierEvalListReq struct {
	SupplierID *uuid.UUID
	EvalMode   string
	DocStatus  string
	Page       int
	PageSize   int
}

type SupplierEvalSaveReq struct {
	SupplierID       uuid.UUID        `json:"supplierId" binding:"required"`
	BillDate         string           `json:"billDate"`
	EvalMode         string           `json:"evalMode"` // order / periodic
	EvalPeriod       string           `json:"evalPeriod"`
	SourceBillType   string           `json:"sourceBillType"`
	SourceBillID     *uuid.UUID       `json:"sourceBillId"`
	SourceBillNo     string           `json:"sourceBillNo"`
	StarRating       int              `json:"starRating"`
	ResponseScore    *decimal.Decimal `json:"responseScore"`
	CooperationScore *decimal.Decimal `json:"cooperationScore"`
	ServiceScore     *decimal.Decimal `json:"serviceScore"`
	PaymentTermScore *decimal.Decimal `json:"paymentTermScore"`
	Tags             string           `json:"tags"`
	Comment          string           `json:"comment"`
	AutoAudit        bool             `json:"autoAudit"` // 按单即评支持提交即生效
}

type SupplierEvalRow struct {
	model.PurSupplierEval
	SupplierCode string `json:"supplierCode"`
	SupplierName string `json:"supplierName"`
}

func computeEvalTotalScore(mode string, star int, resp, coop, svc, pay decimal.Decimal) decimal.Decimal {
	if mode == "order" && star >= 1 && star <= 5 {
		return decimal.NewFromInt(int64(star * 20)).Round(2)
	}
	return resp.Add(coop).Add(svc).Add(pay).Div(decimal.NewFromInt(4)).Round(2)
}

func (s *Service) ListSupplierEvals(ctx context.Context, req SupplierEvalListReq) ([]SupplierEvalRow, int64, error) {
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 || req.PageSize > 200 {
		req.PageSize = 20
	}
	q := pgdb.DB(ctx).Model(&model.PurSupplierEval{})
	if req.SupplierID != nil && *req.SupplierID != uuid.Nil {
		q = q.Where("supplier_id = ?", *req.SupplierID)
	}
	if strings.TrimSpace(req.EvalMode) != "" {
		q = q.Where("eval_mode = ?", strings.TrimSpace(req.EvalMode))
	}
	if strings.TrimSpace(req.DocStatus) != "" {
		q = q.Where("doc_status = ?", strings.TrimSpace(req.DocStatus))
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.PurSupplierEval
	if err := q.Order("bill_date DESC, created_at DESC").
		Offset((req.Page - 1) * req.PageSize).Limit(req.PageSize).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	out := make([]SupplierEvalRow, 0, len(list))
	for _, it := range list {
		row := SupplierEvalRow{PurSupplierEval: it}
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

func (s *Service) CreateSupplierEval(ctx context.Context, req SupplierEvalSaveReq) (*model.PurSupplierEval, error) {
	billDate := time.Now()
	if strings.TrimSpace(req.BillDate) != "" {
		if t, err := time.Parse("2006-01-02", strings.TrimSpace(req.BillDate)); err == nil {
			billDate = t
		}
	}
	mode := strings.TrimSpace(req.EvalMode)
	if mode != "periodic" {
		mode = "order"
	}
	star := req.StarRating
	if star < 1 || star > 5 {
		star = 5
	}
	defScore := decimal.NewFromInt(int64(star * 20))
	resp := defScore
	if req.ResponseScore != nil {
		resp = *req.ResponseScore
	}
	coop := defScore
	if req.CooperationScore != nil {
		coop = *req.CooperationScore
	}
	svc := defScore
	if req.ServiceScore != nil {
		svc = *req.ServiceScore
	}
	pay := defScore
	if req.PaymentTermScore != nil {
		pay = *req.PaymentTermScore
	}

	billNo, err := s.nextCode(ctx, billtype.PurSupplierEval, "SEV")
	if err != nil {
		return nil, err
	}
	uid := currentUserID(ctx)
	status := docstate.Draft
	var approvedBy *uuid.UUID
	var approvedAt *time.Time
	if mode == "order" && req.AutoAudit {
		status = docstate.Approved
		approvedBy = uid
		now := time.Now()
		approvedAt = &now
	}

	rec := model.PurSupplierEval{
		BillNo:           billNo,
		BillDate:         billDate,
		SupplierID:       req.SupplierID,
		EvalMode:         mode,
		EvalPeriod:       strings.TrimSpace(req.EvalPeriod),
		SourceBillType:   strings.TrimSpace(req.SourceBillType),
		SourceBillID:     req.SourceBillID,
		SourceBillNo:     strings.TrimSpace(req.SourceBillNo),
		StarRating:       star,
		ResponseScore:    resp.Round(2),
		CooperationScore: coop.Round(2),
		ServiceScore:     svc.Round(2),
		PaymentTermScore: pay.Round(2),
		TotalScore:       computeEvalTotalScore(mode, star, resp, coop, svc, pay),
		Tags:             strings.TrimSpace(req.Tags),
		Comment:          strings.TrimSpace(req.Comment),
		DocStatus:        status,
		EvaluatorID:      uid,
		ApprovedBy:       approvedBy,
		ApprovedAt:       approvedAt,
		Version:          1,
	}
	if err := pgdb.DB(ctx).Create(&rec).Error; err != nil {
		return nil, err
	}
	if status == docstate.Approved {
		_, _ = s.ComputeSupplierScore(ctx, rec.SupplierID, billDate.Format("2006-01"))
	}
	return &rec, nil
}

func (s *Service) UpdateSupplierEval(ctx context.Context, id uuid.UUID, req SupplierEvalSaveReq) (*model.PurSupplierEval, error) {
	var rec model.PurSupplierEval
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&rec).Error; err != nil {
		return nil, err
	}
	if rec.DocStatus != docstate.Draft && rec.DocStatus != docstate.Rejected {
		return nil, httpx.BadRequest("仅草稿或已驳回的考评单可编辑")
	}
	if strings.TrimSpace(req.BillDate) != "" {
		if t, err := time.Parse("2006-01-02", strings.TrimSpace(req.BillDate)); err == nil {
			rec.BillDate = t
		}
	}
	if strings.TrimSpace(req.EvalMode) == "periodic" || strings.TrimSpace(req.EvalMode) == "order" {
		rec.EvalMode = strings.TrimSpace(req.EvalMode)
	}
	rec.EvalPeriod = strings.TrimSpace(req.EvalPeriod)
	if req.StarRating >= 1 && req.StarRating <= 5 {
		rec.StarRating = req.StarRating
	}
	if req.ResponseScore != nil {
		rec.ResponseScore = req.ResponseScore.Round(2)
	}
	if req.CooperationScore != nil {
		rec.CooperationScore = req.CooperationScore.Round(2)
	}
	if req.ServiceScore != nil {
		rec.ServiceScore = req.ServiceScore.Round(2)
	}
	if req.PaymentTermScore != nil {
		rec.PaymentTermScore = req.PaymentTermScore.Round(2)
	}
	rec.TotalScore = computeEvalTotalScore(rec.EvalMode, rec.StarRating, rec.ResponseScore, rec.CooperationScore, rec.ServiceScore, rec.PaymentTermScore)
	rec.Tags = strings.TrimSpace(req.Tags)
	rec.Comment = strings.TrimSpace(req.Comment)
	rec.Version++

	if err := pgdb.DB(ctx).Save(&rec).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

func (s *Service) DeleteSupplierEval(ctx context.Context, id uuid.UUID) error {
	var rec model.PurSupplierEval
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&rec).Error; err != nil {
		return err
	}
	if rec.DocStatus != docstate.Draft && rec.DocStatus != docstate.Rejected {
		return httpx.BadRequest("仅草稿或已驳回的考评单可删除")
	}
	return pgdb.DB(ctx).Delete(&rec).Error
}

func (s *Service) AuditSupplierEval(ctx context.Context, id uuid.UUID) (*model.PurSupplierEval, error) {
	var rec model.PurSupplierEval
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
	rec.ApprovedBy = uid
	rec.ApprovedAt = &now
	_, _ = s.ComputeSupplierScore(ctx, rec.SupplierID, time.Now().Format("2006-01"))
	return &rec, nil
}

// ============================================================================
// 供应商异常事件记录（pur_supplier_incident）CRUD
// ============================================================================

type SupplierIncidentListReq struct {
	SupplierID   *uuid.UUID
	IncidentType string
	Status       string
	Page         int
	PageSize     int
}

type SupplierIncidentSaveReq struct {
	SupplierID     uuid.UUID       `json:"supplierId" binding:"required"`
	IncidentDate   string          `json:"incidentDate"`
	IncidentType   string          `json:"incidentType"`
	Severity       string          `json:"severity"`
	Title          string          `json:"title" binding:"required"`
	Description    string          `json:"description"`
	DeductScore    decimal.Decimal `json:"deductScore"`
	SourceBillType string          `json:"sourceBillType"`
	SourceBillID   *uuid.UUID      `json:"sourceBillId"`
	SourceBillNo   string          `json:"sourceBillNo"`
	AttachmentIDs  []string        `json:"attachmentIds"`
	Status         string          `json:"status"`
	ResolutionNote string          `json:"resolutionNote"`
}

func (s *Service) ListSupplierIncidents(ctx context.Context, req SupplierIncidentListReq) ([]model.PurSupplierIncident, int64, error) {
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 || req.PageSize > 200 {
		req.PageSize = 20
	}
	q := pgdb.DB(ctx).Model(&model.PurSupplierIncident{})
	if req.SupplierID != nil && *req.SupplierID != uuid.Nil {
		q = q.Where("supplier_id = ?", *req.SupplierID)
	}
	if strings.TrimSpace(req.IncidentType) != "" {
		q = q.Where("incident_type = ?", strings.TrimSpace(req.IncidentType))
	}
	if strings.TrimSpace(req.Status) != "" {
		q = q.Where("status = ?", strings.TrimSpace(req.Status))
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.PurSupplierIncident
	if err := q.Order("incident_date DESC, created_at DESC").
		Offset((req.Page - 1) * req.PageSize).Limit(req.PageSize).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func (s *Service) CreateSupplierIncident(ctx context.Context, req SupplierIncidentSaveReq) (*model.PurSupplierIncident, error) {
	incDate := time.Now()
	if strings.TrimSpace(req.IncidentDate) != "" {
		if t, err := time.Parse("2006-01-02", strings.TrimSpace(req.IncidentDate)); err == nil {
			incDate = t
		}
	}
	incType := strings.TrimSpace(req.IncidentType)
	if incType == "" {
		incType = "quality"
	}
	sev := strings.TrimSpace(req.Severity)
	if sev == "" {
		sev = "medium"
	}
	attJSON := "[]"
	if len(req.AttachmentIDs) > 0 {
		if b, err := json.Marshal(req.AttachmentIDs); err == nil {
			attJSON = string(b)
		}
	}
	deduct := req.DeductScore
	if deduct.IsNegative() {
		deduct = decimal.Zero
	}
	rec := model.PurSupplierIncident{
		SupplierID:     req.SupplierID,
		IncidentDate:   incDate,
		IncidentType:   incType,
		Severity:       sev,
		Title:          strings.TrimSpace(req.Title),
		Description:    strings.TrimSpace(req.Description),
		DeductScore:    deduct.Round(2),
		SourceBillType: strings.TrimSpace(req.SourceBillType),
		SourceBillID:   req.SourceBillID,
		SourceBillNo:   strings.TrimSpace(req.SourceBillNo),
		AttachmentIDs:  attJSON,
		Status:         "open",
		RecordedBy:     currentUserID(ctx),
	}
	if err := pgdb.DB(ctx).Create(&rec).Error; err != nil {
		return nil, err
	}
	_, _ = s.ComputeSupplierScore(ctx, rec.SupplierID, time.Now().Format("2006-01"))
	return &rec, nil
}

func (s *Service) UpdateSupplierIncident(ctx context.Context, id uuid.UUID, req SupplierIncidentSaveReq) (*model.PurSupplierIncident, error) {
	var rec model.PurSupplierIncident
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&rec).Error; err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.IncidentDate) != "" {
		if t, err := time.Parse("2006-01-02", strings.TrimSpace(req.IncidentDate)); err == nil {
			rec.IncidentDate = t
		}
	}
	if strings.TrimSpace(req.IncidentType) != "" {
		rec.IncidentType = strings.TrimSpace(req.IncidentType)
	}
	if strings.TrimSpace(req.Severity) != "" {
		rec.Severity = strings.TrimSpace(req.Severity)
	}
	if strings.TrimSpace(req.Title) != "" {
		rec.Title = strings.TrimSpace(req.Title)
	}
	rec.Description = strings.TrimSpace(req.Description)
	if !req.DeductScore.IsNegative() {
		rec.DeductScore = req.DeductScore.Round(2)
	}
	if req.AttachmentIDs != nil {
		if b, err := json.Marshal(req.AttachmentIDs); err == nil {
			rec.AttachmentIDs = string(b)
		}
	}
	if strings.TrimSpace(req.Status) != "" {
		rec.Status = strings.TrimSpace(req.Status)
		if (rec.Status == "resolved" || rec.Status == "closed") && rec.ResolvedAt == nil {
			now := time.Now()
			rec.ResolvedAt = &now
		}
	}
	rec.ResolutionNote = strings.TrimSpace(req.ResolutionNote)
	if err := pgdb.DB(ctx).Save(&rec).Error; err != nil {
		return nil, err
	}
	_, _ = s.ComputeSupplierScore(ctx, rec.SupplierID, time.Now().Format("2006-01"))
	return &rec, nil
}

func (s *Service) DeleteSupplierIncident(ctx context.Context, id uuid.UUID) error {
	var rec model.PurSupplierIncident
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&rec).Error; err != nil {
		return err
	}
	if err := pgdb.DB(ctx).Delete(&rec).Error; err != nil {
		return err
	}
	_, _ = s.ComputeSupplierScore(ctx, rec.SupplierID, time.Now().Format("2006-01"))
	return nil
}
