package service

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	mdmapi "base-admin/modules/mdm/api"
	salapi "base-admin/modules/sal/api"
	"base-admin/modules/sal/model"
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
// WP-18 客户 360：历史售价走势、信誉度评分模型、评价单、异常事件、交易摘要
// ============================================================================

// FinArProvider 由 WP-19 fin 模块可选注入的应收余额与回款准时率查询接口。
type FinArProvider interface {
	CustomerArBalance(ctx context.Context, customerID uuid.UUID) (balance decimal.Decimal, overdue decimal.Decimal, err error)
	CustomerOnTimePaymentRate(ctx context.Context, customerID uuid.UUID, since time.Time) (rate decimal.Decimal, hasData bool, err error)
}

// CustomerPriceHistoryItem 客户历史售价/报价记录（对齐 docs/27 §2）。
type CustomerPriceHistoryItem struct {
	Date         string           `json:"date"`
	SourceType   string           `json:"sourceType"` // sal_quotation / sal_price_list / sal_order
	BillID       uuid.UUID        `json:"billId"`
	BillNo       string           `json:"billNo"`
	CustomerID   uuid.UUID        `json:"customerId"`
	ItemID       uuid.UUID        `json:"itemId"`
	ItemCode     string           `json:"itemCode"`
	ItemName     string           `json:"itemName"`
	Spec         string           `json:"spec"`
	Qty          decimal.Decimal  `json:"qty"`
	UnitName     string           `json:"unitName"`
	CurrencyCode string           `json:"currencyCode"`
	Price        *decimal.Decimal `json:"price,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TaxRate      *decimal.Decimal `json:"taxRate,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	PriceWithTax *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	DiscountRate decimal.Decimal  `json:"discountRate"`
	DealStatus   string           `json:"dealStatus"` // quoted / active / ordered
	MarginRate   *decimal.Decimal `json:"marginRate,omitempty" mask:"erp:field:margin" sens:"S3"`
	ChangePct    *decimal.Decimal `json:"changePct,omitempty" mask:"erp:field:sal_price" sens:"S2"`
}

// CustomerPriceStats 客户历史售价统计摘要。
type CustomerPriceStats struct {
	MinPrice        *decimal.Decimal `json:"minPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	MaxPrice        *decimal.Decimal `json:"maxPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	Avg90dPrice     *decimal.Decimal `json:"avg90dPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	MinPriceWithTax *decimal.Decimal `json:"minPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	MaxPriceWithTax *decimal.Decimal `json:"maxPriceWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	Avg90dWithTax   *decimal.Decimal `json:"avg90dWithTax,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	RecordCount     int              `json:"recordCount"`
}

// CustomerPriceHistoryResp 客户历史售价响应。
type CustomerPriceHistoryResp struct {
	Items []CustomerPriceHistoryItem `json:"items"`
	Stats CustomerPriceStats         `json:"stats"`
}

// CustomerPriceHistory 汇总 sal_quotation_item / sal_price_list_item / sal_order_item 历史记录（docs/27 §2）。
func (s *Service) CustomerPriceHistory(ctx context.Context, customerID uuid.UUID, itemID *uuid.UUID, from, to *time.Time) (*CustomerPriceHistoryResp, error) {
	if customerID == uuid.Nil {
		return nil, httpx.BadRequest("customerId 不能为空")
	}
	db := pgdb.DB(ctx)
	var rows []CustomerPriceHistoryItem

	// 1. 销售报价单（已审核）
	type sqRow struct {
		BillID       uuid.UUID
		BillNo       string
		BillDate     time.Time
		CustomerID   uuid.UUID
		CurrencyCode string
		EstMargin    decimal.Decimal
		ItemID       uuid.UUID
		Qty          decimal.Decimal
		Price        decimal.Decimal
		TaxRate      decimal.Decimal
		PriceWithTax decimal.Decimal
		DiscountRate decimal.Decimal
	}
	qSQ := db.Table("sal_quotation_item qi").
		Select("q.id AS bill_id, q.bill_no, q.bill_date, q.customer_id, q.currency_code, q.est_margin_rate AS est_margin, qi.item_id, qi.qty, qi.price, qi.tax_rate, qi.price_with_tax, qi.discount_rate").
		Joins("JOIN sal_quotation q ON q.id = qi.quotation_id AND q.deleted_at IS NULL").
		Where("q.customer_id = ? AND q.doc_status = ?", customerID, docstate.Approved)
	if itemID != nil && *itemID != uuid.Nil {
		qSQ = qSQ.Where("qi.item_id = ?", *itemID)
	}
	if from != nil {
		qSQ = qSQ.Where("q.bill_date >= ?", *from)
	}
	if to != nil {
		qSQ = qSQ.Where("q.bill_date <= ?", *to)
	}
	var sqRows []sqRow
	if err := qSQ.Order("q.bill_date ASC").Limit(500).Scan(&sqRows).Error; err != nil {
		return nil, err
	}
	for _, r := range sqRows {
		rows = append(rows, CustomerPriceHistoryItem{
			Date: r.BillDate.Format("2006-01-02"), SourceType: billtype.SalQuotation,
			BillID: r.BillID, BillNo: r.BillNo, CustomerID: r.CustomerID, ItemID: r.ItemID,
			Qty: r.Qty, CurrencyCode: r.CurrencyCode,
			Price: decPtr(r.Price), TaxRate: decPtr(r.TaxRate), PriceWithTax: decPtr(r.PriceWithTax),
			DiscountRate: r.DiscountRate, DealStatus: "quoted", MarginRate: decPtr(r.EstMargin),
		})
	}

	// 2. 销售价目表（客户专属，已审核）
	type plRow struct {
		BillID        uuid.UUID
		BillNo        string
		EffectiveFrom time.Time
		CustomerID    uuid.UUID
		CurrencyCode  string
		ItemID        uuid.UUID
		MinQty        decimal.Decimal
		Price         decimal.Decimal
		TaxRate       decimal.Decimal
		PriceWithTax  decimal.Decimal
	}
	qPL := db.Table("sal_price_list_item pi").
		Select("p.id AS bill_id, p.bill_no, p.effective_from, p.customer_id, p.currency_code, pi.item_id, pi.min_qty, pi.price, pi.tax_rate, pi.price_with_tax").
		Joins("JOIN sal_price_list p ON p.id = pi.price_list_id AND p.deleted_at IS NULL").
		Where("p.customer_id = ? AND p.doc_status = ?", customerID, docstate.Approved)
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
		rows = append(rows, CustomerPriceHistoryItem{
			Date: r.EffectiveFrom.Format("2006-01-02"), SourceType: billtype.SalPriceList,
			BillID: r.BillID, BillNo: r.BillNo, CustomerID: r.CustomerID, ItemID: r.ItemID,
			Qty: r.MinQty, CurrencyCode: r.CurrencyCode,
			Price: decPtr(r.Price), TaxRate: decPtr(r.TaxRate), PriceWithTax: decPtr(r.PriceWithTax),
			DealStatus: "active",
		})
	}

	// 3. 销售订单（已审核）
	type soRow struct {
		BillID       uuid.UUID
		BillNo       string
		BillDate     time.Time
		CustomerID   uuid.UUID
		CurrencyCode string
		EstMargin    decimal.Decimal
		ItemID       uuid.UUID
		Qty          decimal.Decimal
		Price        decimal.Decimal
		TaxRate      decimal.Decimal
		PriceWithTax decimal.Decimal
		DiscountRate decimal.Decimal
	}
	qSO := db.Table("sal_order_item oi").
		Select("o.id AS bill_id, o.bill_no, o.bill_date, o.customer_id, o.currency_code, o.est_margin_rate AS est_margin, oi.item_id, oi.qty, oi.price, oi.tax_rate, oi.price_with_tax, oi.discount_rate").
		Joins("JOIN sal_order o ON o.id = oi.order_id AND o.deleted_at IS NULL").
		Where("o.customer_id = ? AND o.doc_status = ?", customerID, docstate.Approved)
	if itemID != nil && *itemID != uuid.Nil {
		qSO = qSO.Where("oi.item_id = ?", *itemID)
	}
	if from != nil {
		qSO = qSO.Where("o.bill_date >= ?", *from)
	}
	if to != nil {
		qSO = qSO.Where("o.bill_date <= ?", *to)
	}
	var soRows []soRow
	if err := qSO.Order("o.bill_date ASC").Limit(500).Scan(&soRows).Error; err != nil {
		return nil, err
	}
	for _, r := range soRows {
		rows = append(rows, CustomerPriceHistoryItem{
			Date: r.BillDate.Format("2006-01-02"), SourceType: billtype.SalOrder,
			BillID: r.BillID, BillNo: r.BillNo, CustomerID: r.CustomerID, ItemID: r.ItemID,
			Qty: r.Qty, CurrencyCode: r.CurrencyCode,
			Price: decPtr(r.Price), TaxRate: decPtr(r.TaxRate), PriceWithTax: decPtr(r.PriceWithTax),
			DiscountRate: r.DiscountRate, DealStatus: "ordered", MarginRate: decPtr(r.EstMargin),
		})
	}

	// 按日期升序排序计算环比涨跌幅
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Date != rows[j].Date {
			return rows[i].Date < rows[j].Date
		}
		return rows[i].BillNo < rows[j].BillNo
	})

	itemIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		itemIDs = append(itemIDs, r.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}

	lastPriceByItem := make(map[uuid.UUID]decimal.Decimal)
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
		if r.PriceWithTax != nil {
			if prev, ok := lastPriceByItem[r.ItemID]; ok && prev.IsPositive() {
				pct := r.PriceWithTax.Sub(prev).Div(prev).Mul(hundred).Round(2)
				r.ChangePct = &pct
			}
			lastPriceByItem[r.ItemID] = *r.PriceWithTax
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

	stats := CustomerPriceStats{RecordCount: len(rows)}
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

	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}

	resp := &CustomerPriceHistoryResp{Items: rows, Stats: stats}
	mask.Apply(ctx, resp)
	return resp, nil
}

// ============================================================================
// 客户信誉度评分模型（docs/27 §3.2，纯函数可复算 + 月度快照）
// ============================================================================

type CustomerScoreWeights struct {
	Payment decimal.Decimal
	Return  decimal.Decimal
	Fulfill decimal.Decimal
	Eval    decimal.Decimal
}

func DefaultCustomerScoreWeights() CustomerScoreWeights {
	return CustomerScoreWeights{
		Payment: decimal.NewFromInt(35),
		Return:  decimal.NewFromInt(20),
		Fulfill: decimal.NewFromInt(15),
		Eval:    decimal.NewFromInt(30),
	}
}

type CustomerScoreInput struct {
	HasFinData          bool
	PaymentOnTimeRate   decimal.Decimal // 0~100
	OutboundQty         decimal.Decimal
	NonQualityReturnQty decimal.Decimal
	OrderCount          int
	CancelledCount      int
	EvalAvg             *decimal.Decimal // 0~100，nil 默认 80
	EvalCount           int
	IncidentDeduct      decimal.Decimal
	IncidentCount       int
}

type CustomerScoreOutput struct {
	PaymentOnTimeRate decimal.Decimal
	PaymentScore      decimal.Decimal
	ReturnRate        decimal.Decimal
	ReturnScore       decimal.Decimal
	FulfillRate       decimal.Decimal
	FulfillScore      decimal.Decimal
	EvalRawAvg        decimal.Decimal
	EvalScore         decimal.Decimal
	IncidentDeduct    decimal.Decimal
	TotalScore        decimal.Decimal
	Grade             string
}

func gradeFromScore(score decimal.Decimal) string {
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

// CalculateCustomerScore 纯函数：按 docs/27 §3.2 计算客户信誉度；未启用 fin 时将回款权重自动并入履约与人工评价。
func CalculateCustomerScore(in CustomerScoreInput, w CustomerScoreWeights) CustomerScoreOutput {
	zero := decimal.Zero

	effPaymentW := w.Payment
	effReturnW := w.Return
	effFulfillW := w.Fulfill
	effEvalW := w.Eval
	if !in.HasFinData && effPaymentW.IsPositive() {
		// 未启用 fin 时，将回款准时率权重按 1:2 并入合作履约与人工评价
		addFulfill := effPaymentW.Div(decimal.NewFromInt(3)).Round(2)
		addEval := effPaymentW.Sub(addFulfill)
		effFulfillW = effFulfillW.Add(addFulfill)
		effEvalW = effEvalW.Add(addEval)
		effPaymentW = zero
	}

	payRate := decimal.NewFromInt(100)
	if in.HasFinData {
		payRate = in.PaymentOnTimeRate.Round(2)
		if payRate.IsNegative() {
			payRate = zero
		}
		if payRate.GreaterThan(hundred) {
			payRate = hundred
		}
	}
	payScore := payRate.Mul(effPaymentW).Div(hundred).Round(2)

	// 退货/拒收率（非质量原因退货越少越高分）
	retRate := hundred
	if in.OutboundQty.IsPositive() {
		ratio := decimal.NewFromInt(1).Sub(in.NonQualityReturnQty.Div(in.OutboundQty))
		if ratio.IsNegative() {
			ratio = zero
		}
		if ratio.GreaterThan(decimal.NewFromInt(1)) {
			ratio = decimal.NewFromInt(1)
		}
		retRate = ratio.Mul(hundred).Round(2)
	}
	retScore := retRate.Mul(effReturnW).Div(hundred).Round(2)

	// 合作频次与履约率（取消/关闭率越低越高分；复购频次加权）
	fulfillRate := decimal.NewFromInt(80)
	if in.OrderCount > 0 {
		validOrders := in.OrderCount - in.CancelledCount
		if validOrders < 0 {
			validOrders = 0
		}
		fulfillRate = decimal.NewFromInt(int64(validOrders)).
			Div(decimal.NewFromInt(int64(in.OrderCount))).
			Mul(hundred).Round(2)
	}
	fulfillScore := fulfillRate.Mul(effFulfillW).Div(hundred).Round(2)

	// 人工综合评价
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
	evalScore := evalRaw.Mul(effEvalW).Div(hundred).Round(2)

	deduct := in.IncidentDeduct.Round(2)
	if deduct.IsNegative() {
		deduct = zero
	}

	total := payScore.Add(retScore).Add(fulfillScore).Add(evalScore).Sub(deduct).Round(2)
	if total.IsNegative() {
		total = zero
	}
	if total.GreaterThan(hundred) {
		total = hundred
	}

	return CustomerScoreOutput{
		PaymentOnTimeRate: payRate,
		PaymentScore:      payScore,
		ReturnRate:        retRate,
		ReturnScore:       retScore,
		FulfillRate:       fulfillRate,
		FulfillScore:      fulfillScore,
		EvalRawAvg:        evalRaw,
		EvalScore:         evalScore,
		IncidentDeduct:    deduct,
		TotalScore:        total,
		Grade:             gradeFromScore(total),
	}
}

func (s *Service) customerScoreWeights(ctx context.Context) CustomerScoreWeights {
	w := DefaultCustomerScoreWeights()
	if s.bill != nil {
		w.Payment = s.bill.GetDecimal(ctx, "sal.score.weight.payment", w.Payment)
		w.Return = s.bill.GetDecimal(ctx, "sal.score.weight.return", w.Return)
		w.Fulfill = s.bill.GetDecimal(ctx, "sal.score.weight.fulfill", w.Fulfill)
		w.Eval = s.bill.GetDecimal(ctx, "sal.score.weight.eval", w.Eval)
	}
	return w
}

// ComputeCustomerScore 计算客户近 180 天信誉度快照，并回写 mdm_customer。
func (s *Service) ComputeCustomerScore(ctx context.Context, customerID uuid.UUID, periodMonth string) (*model.SalCustomerScore, error) {
	if customerID == uuid.Nil {
		return nil, httpx.BadRequest("customerId 不能为空")
	}
	now := time.Now()
	if strings.TrimSpace(periodMonth) == "" {
		periodMonth = now.Format("2006-01")
	}
	since := now.AddDate(0, 0, -180)
	db := pgdb.DB(ctx)

	// 1. 回款准时率（如 fin 已注入）
	hasFin := false
	payRate := decimal.NewFromInt(100)
	if s.finAr != nil {
		if rate, ok, err := s.finAr.CustomerOnTimePaymentRate(ctx, customerID, since); err == nil && ok {
			hasFin = true
			payRate = rate
		}
	}

	// 2. 近 180 天出库量与非质量原因退货量
	type qtyAgg struct {
		Qty decimal.Decimal
	}
	var outAgg, retAgg qtyAgg
	_ = db.Table("sal_outbound_item oi").
		Select("COALESCE(SUM(oi.base_qty), 0) AS qty").
		Joins("JOIN sal_outbound o ON o.id = oi.outbound_id AND o.deleted_at IS NULL").
		Where("o.customer_id = ? AND o.doc_status = ? AND o.bill_date >= ?", customerID, docstate.Approved, since).
		Scan(&outAgg).Error

	_ = db.Table("sal_return_item ri").
		Select("COALESCE(SUM(ri.base_qty), 0) AS qty").
		Joins("JOIN sal_return r ON r.id = ri.return_id AND r.deleted_at IS NULL").
		Where("r.customer_id = ? AND r.doc_status = ? AND r.is_quality_issue = FALSE AND r.bill_date >= ?", customerID, docstate.Approved, since).
		Scan(&retAgg).Error

	// 3. 近 180 天订单数与取消/未执行关闭数
	var orderCnt, cancelCnt int64
	_ = db.Table("sal_order").
		Where("deleted_at IS NULL AND customer_id = ? AND doc_status IN ? AND bill_date >= ?",
			customerID, []string{docstate.Approved, docstate.Voided}, since).
		Count(&orderCnt).Error
	_ = db.Table("sal_order").
		Where("deleted_at IS NULL AND customer_id = ? AND bill_date >= ? AND (doc_status = ? OR (closed = TRUE AND exec_status = ?))",
			customerID, since, docstate.Voided, docstate.ExecNone).
		Count(&cancelCnt).Error

	// 4. 近 180 天已审核客户评价单
	type evalAgg struct {
		Cnt int
		Avg decimal.Decimal
	}
	var ea evalAgg
	_ = db.Table("sal_customer_eval").
		Select("COUNT(*) AS cnt, COALESCE(AVG(total_score), 0) AS avg").
		Where("deleted_at IS NULL AND customer_id = ? AND doc_status = ? AND bill_date >= ?", customerID, docstate.Approved, since).
		Scan(&ea).Error

	// 5. 近 180 天异常事件扣分
	type incAgg struct {
		Cnt    int
		Deduct decimal.Decimal
	}
	var ia incAgg
	_ = db.Table("sal_customer_incident").
		Select("COUNT(*) AS cnt, COALESCE(SUM(deduct_score), 0) AS deduct").
		Where("deleted_at IS NULL AND customer_id = ? AND incident_date >= ?", customerID, since).
		Scan(&ia).Error

	in := CustomerScoreInput{
		HasFinData:          hasFin,
		PaymentOnTimeRate:   payRate,
		OutboundQty:         outAgg.Qty,
		NonQualityReturnQty: retAgg.Qty,
		OrderCount:          int(orderCnt),
		CancelledCount:      int(cancelCnt),
		EvalCount:           ea.Cnt,
		IncidentDeduct:      ia.Deduct,
		IncidentCount:       ia.Cnt,
	}
	if ea.Cnt > 0 {
		avg := ea.Avg
		in.EvalAvg = &avg
	}

	out := CalculateCustomerScore(in, s.customerScoreWeights(ctx))

	var snap model.SalCustomerScore
	err := s.inTx(ctx, func(txCtx context.Context) error {
		tx := pgdb.DB(txCtx)
		var existing model.SalCustomerScore
		findErr := tx.Where("customer_id = ? AND period_month = ?", customerID, periodMonth).First(&existing).Error
		snap = model.SalCustomerScore{
			ID:                  pgdb.NewID(),
			CustomerID:          customerID,
			PeriodMonth:         periodMonth,
			PaymentOnTimeRate:   out.PaymentOnTimeRate,
			PaymentScore:        out.PaymentScore,
			ReturnRate:          out.ReturnRate,
			ReturnScore:         out.ReturnScore,
			FulfillRate:         out.FulfillRate,
			FulfillScore:        out.FulfillScore,
			EvalRawAvg:          out.EvalRawAvg,
			EvalScore:           out.EvalScore,
			IncidentDeduct:      out.IncidentDeduct,
			TotalScore:          out.TotalScore,
			Grade:               out.Grade,
			OutboundQty:         in.OutboundQty,
			NonQualityReturnQty: in.NonQualityReturnQty,
			OrderCount:          in.OrderCount,
			CancelledCount:      in.CancelledCount,
			EvalCount:           in.EvalCount,
			IncidentCount:       in.IncidentCount,
			HasFinData:          hasFin,
			CalculatedAt:        now,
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
			if err := s.mdm.UpdatePartnerScore(txCtx, mdmapi.PartnerTypeCustomer, customerID, out.TotalScore, out.Grade); err != nil {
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

func (s *Service) RecalcAllCustomerScores(ctx context.Context, periodMonth string) (int, error) {
	if s.mdm == nil {
		return 0, nil
	}
	ids, err := s.mdm.ListActivePartnerIDs(ctx, mdmapi.PartnerTypeCustomer)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, id := range ids {
		if _, err := s.ComputeCustomerScore(ctx, id, periodMonth); err == nil {
			count++
		}
	}
	return count, nil
}

func (s *Service) RecalcAllCustomerScoresAllTenants(ctx context.Context) error {
	periodMonth := time.Now().Format("2006-01")
	return tenant.Each(ctx, func(tCtx context.Context) error {
		_, err := s.RecalcAllCustomerScores(tCtx, periodMonth)
		return err
	})
}

type CustomerScoreResp struct {
	Latest  *model.SalCustomerScore  `json:"latest"`
	History []model.SalCustomerScore `json:"history"`
}

func (s *Service) GetCustomerScore(ctx context.Context, customerID uuid.UUID) (*CustomerScoreResp, error) {
	if customerID == uuid.Nil {
		return nil, httpx.BadRequest("customerId 不能为空")
	}
	var history []model.SalCustomerScore
	if err := pgdb.DB(ctx).Where("customer_id = ?", customerID).
		Order("period_month DESC").Limit(12).Find(&history).Error; err != nil {
		return nil, err
	}
	var latest *model.SalCustomerScore
	if len(history) > 0 {
		h := history[0]
		latest = &h
	}
	for i, j := 0, len(history)-1; i < j; i, j = i+1, j-1 {
		history[i], history[j] = history[j], history[i]
	}
	return &CustomerScoreResp{Latest: latest, History: history}, nil
}

// ============================================================================
// 客户 360 综合摘要
// ============================================================================

type Customer360Summary struct {
	CustomerID          uuid.UUID               `json:"customerId"`
	Score               *model.SalCustomerScore `json:"score"`
	Credit              *salapi.CreditCheckResp `json:"credit"`
	OrderCount          int64                   `json:"orderCount"`
	OpenOrderCount      int64                   `json:"openOrderCount"`
	TotalOrderAmount    *decimal.Decimal        `json:"totalOrderAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OutboundCount       int64                   `json:"outboundCount"`
	TotalOutboundAmount *decimal.Decimal        `json:"totalOutboundAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	ReturnCount         int64                   `json:"returnCount"`
	TotalReturnAmount   *decimal.Decimal        `json:"totalReturnAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	ActivePriceListCnt  int64                   `json:"activePriceListCount"`
	RecentEvalCount     int64                   `json:"recentEvalCount"`
	OpenIncidentCount   int64                   `json:"openIncidentCount"`
}

func (s *Service) GetCustomer360Summary(ctx context.Context, customerID uuid.UUID) (*Customer360Summary, error) {
	if customerID == uuid.Nil {
		return nil, httpx.BadRequest("customerId 不能为空")
	}
	db := pgdb.DB(ctx)
	res := &Customer360Summary{CustomerID: customerID}

	if scoreResp, err := s.GetCustomerScore(ctx, customerID); err == nil {
		res.Score = scoreResp.Latest
	}
	if credit, err := s.CheckCredit(ctx, customerID, decimal.Zero, nil); err == nil {
		res.Credit = credit
	}

	type agg struct {
		Cnt int64
		Amt decimal.Decimal
	}
	var soAgg, outAgg, retAgg agg
	_ = db.Table("sal_order").
		Select("COUNT(*) AS cnt, COALESCE(SUM(base_amount_with_tax), 0) AS amt").
		Where("deleted_at IS NULL AND customer_id = ? AND doc_status = ?", customerID, docstate.Approved).
		Scan(&soAgg).Error
	_ = db.Table("sal_order").
		Where("deleted_at IS NULL AND customer_id = ? AND doc_status = ? AND closed = FALSE AND exec_status <> ?", customerID, docstate.Approved, docstate.ExecDone).
		Count(&res.OpenOrderCount).Error

	_ = db.Table("sal_outbound").
		Select("COUNT(*) AS cnt, COALESCE(SUM(base_amount_with_tax), 0) AS amt").
		Where("deleted_at IS NULL AND customer_id = ? AND doc_status = ?", customerID, docstate.Approved).
		Scan(&outAgg).Error

	_ = db.Table("sal_return").
		Select("COUNT(*) AS cnt, COALESCE(SUM(base_amount_with_tax), 0) AS amt").
		Where("deleted_at IS NULL AND customer_id = ? AND doc_status = ?", customerID, docstate.Approved).
		Scan(&retAgg).Error

	_ = db.Table("sal_price_list").
		Where("deleted_at IS NULL AND customer_id = ? AND doc_status = ?", customerID, docstate.Approved).
		Count(&res.ActivePriceListCnt).Error
	_ = db.Table("sal_customer_eval").
		Where("deleted_at IS NULL AND customer_id = ?", customerID).
		Count(&res.RecentEvalCount).Error
	_ = db.Table("sal_customer_incident").
		Where("deleted_at IS NULL AND customer_id = ? AND status = ?", customerID, "open").
		Count(&res.OpenIncidentCount).Error

	res.OrderCount = soAgg.Cnt
	res.TotalOrderAmount = decPtr(soAgg.Amt)
	res.OutboundCount = outAgg.Cnt
	res.TotalOutboundAmount = decPtr(outAgg.Amt)
	res.ReturnCount = retAgg.Cnt
	res.TotalReturnAmount = decPtr(retAgg.Amt)

	mask.Apply(ctx, res)
	return res, nil
}

// ============================================================================
// 客户评价单（sal_customer_eval）CRUD + 审核
// ============================================================================

type CustomerEvalListReq struct {
	CustomerID *uuid.UUID
	EvalMode   string
	DocStatus  string
	Page       int
	PageSize   int
}

type CustomerEvalSaveReq struct {
	CustomerID              uuid.UUID        `json:"customerId" binding:"required"`
	BillDate                string           `json:"billDate"`
	EvalMode                string           `json:"evalMode"`
	EvalPeriod              string           `json:"evalPeriod"`
	SourceBillType          string           `json:"sourceBillType"`
	SourceBillID            *uuid.UUID       `json:"sourceBillId"`
	SourceBillNo            string           `json:"sourceBillNo"`
	StarRating              int              `json:"starRating"`
	CommunicationScore      *decimal.Decimal `json:"communicationScore"`
	PaymentWillingnessScore *decimal.Decimal `json:"paymentWillingnessScore"`
	PotentialScore          *decimal.Decimal `json:"potentialScore"`
	CooperationScore        *decimal.Decimal `json:"cooperationScore"`
	Tags                    string           `json:"tags"`
	Comment                 string           `json:"comment"`
	AutoAudit               bool             `json:"autoAudit"`
}

type CustomerEvalRow struct {
	model.SalCustomerEval
	CustomerCode string `json:"customerCode"`
	CustomerName string `json:"customerName"`
}

func computeCustEvalTotal(mode string, star int, comm, payWill, pot, coop decimal.Decimal) decimal.Decimal {
	if mode == "order" && star >= 1 && star <= 5 {
		return decimal.NewFromInt(int64(star * 20)).Round(2)
	}
	return comm.Add(payWill).Add(pot).Add(coop).Div(decimal.NewFromInt(4)).Round(2)
}

func (s *Service) ListCustomerEvals(ctx context.Context, req CustomerEvalListReq) ([]CustomerEvalRow, int64, error) {
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 || req.PageSize > 200 {
		req.PageSize = 20
	}
	q := pgdb.DB(ctx).Model(&model.SalCustomerEval{})
	if req.CustomerID != nil && *req.CustomerID != uuid.Nil {
		q = q.Where("customer_id = ?", *req.CustomerID)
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
	var list []model.SalCustomerEval
	if err := q.Order("bill_date DESC, created_at DESC").
		Offset((req.Page - 1) * req.PageSize).Limit(req.PageSize).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	out := make([]CustomerEvalRow, 0, len(list))
	for _, it := range list {
		row := CustomerEvalRow{SalCustomerEval: it}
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

func (s *Service) CreateCustomerEval(ctx context.Context, req CustomerEvalSaveReq) (*model.SalCustomerEval, error) {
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
	comm := defScore
	if req.CommunicationScore != nil {
		comm = *req.CommunicationScore
	}
	payWill := defScore
	if req.PaymentWillingnessScore != nil {
		payWill = *req.PaymentWillingnessScore
	}
	pot := defScore
	if req.PotentialScore != nil {
		pot = *req.PotentialScore
	}
	coop := defScore
	if req.CooperationScore != nil {
		coop = *req.CooperationScore
	}

	billNo, err := s.nextCode(ctx, billtype.SalCustomerEval, "CEV")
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

	rec := model.SalCustomerEval{
		BillNo:                  billNo,
		BillDate:                billDate,
		CustomerID:              req.CustomerID,
		EvalMode:                mode,
		EvalPeriod:              strings.TrimSpace(req.EvalPeriod),
		SourceBillType:          strings.TrimSpace(req.SourceBillType),
		SourceBillID:            req.SourceBillID,
		SourceBillNo:            strings.TrimSpace(req.SourceBillNo),
		StarRating:              star,
		CommunicationScore:      comm.Round(2),
		PaymentWillingnessScore: payWill.Round(2),
		PotentialScore:          pot.Round(2),
		CooperationScore:        coop.Round(2),
		TotalScore:              computeCustEvalTotal(mode, star, comm, payWill, pot, coop),
		Tags:                    strings.TrimSpace(req.Tags),
		Comment:                 strings.TrimSpace(req.Comment),
		DocStatus:               status,
		EvaluatorID:             uid,
		ApprovedBy:              approvedBy,
		ApprovedAt:              approvedAt,
		Version:                 1,
	}
	if err := pgdb.DB(ctx).Create(&rec).Error; err != nil {
		return nil, err
	}
	if status == docstate.Approved {
		_, _ = s.ComputeCustomerScore(ctx, rec.CustomerID, billDate.Format("2006-01"))
	}
	return &rec, nil
}

func (s *Service) UpdateCustomerEval(ctx context.Context, id uuid.UUID, req CustomerEvalSaveReq) (*model.SalCustomerEval, error) {
	var rec model.SalCustomerEval
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&rec).Error; err != nil {
		return nil, err
	}
	if rec.DocStatus != docstate.Draft && rec.DocStatus != docstate.Rejected {
		return nil, httpx.BadRequest("仅草稿或已驳回的评价单可编辑")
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
	if req.CommunicationScore != nil {
		rec.CommunicationScore = req.CommunicationScore.Round(2)
	}
	if req.PaymentWillingnessScore != nil {
		rec.PaymentWillingnessScore = req.PaymentWillingnessScore.Round(2)
	}
	if req.PotentialScore != nil {
		rec.PotentialScore = req.PotentialScore.Round(2)
	}
	if req.CooperationScore != nil {
		rec.CooperationScore = req.CooperationScore.Round(2)
	}
	rec.TotalScore = computeCustEvalTotal(rec.EvalMode, rec.StarRating, rec.CommunicationScore, rec.PaymentWillingnessScore, rec.PotentialScore, rec.CooperationScore)
	rec.Tags = strings.TrimSpace(req.Tags)
	rec.Comment = strings.TrimSpace(req.Comment)
	rec.Version++

	if err := pgdb.DB(ctx).Save(&rec).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

func (s *Service) DeleteCustomerEval(ctx context.Context, id uuid.UUID) error {
	var rec model.SalCustomerEval
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&rec).Error; err != nil {
		return err
	}
	if rec.DocStatus != docstate.Draft && rec.DocStatus != docstate.Rejected {
		return httpx.BadRequest("仅草稿或已驳回的评价单可删除")
	}
	return pgdb.DB(ctx).Delete(&rec).Error
}

func (s *Service) AuditCustomerEval(ctx context.Context, id uuid.UUID) (*model.SalCustomerEval, error) {
	var rec model.SalCustomerEval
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
	_, _ = s.ComputeCustomerScore(ctx, rec.CustomerID, time.Now().Format("2006-01"))
	return &rec, nil
}

// ============================================================================
// 客户异常事件记录（sal_customer_incident）CRUD
// ============================================================================

type CustomerIncidentListReq struct {
	CustomerID   *uuid.UUID
	IncidentType string
	Status       string
	Page         int
	PageSize     int
}

type CustomerIncidentSaveReq struct {
	CustomerID     uuid.UUID       `json:"customerId" binding:"required"`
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

func (s *Service) ListCustomerIncidents(ctx context.Context, req CustomerIncidentListReq) ([]model.SalCustomerIncident, int64, error) {
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 || req.PageSize > 200 {
		req.PageSize = 20
	}
	q := pgdb.DB(ctx).Model(&model.SalCustomerIncident{})
	if req.CustomerID != nil && *req.CustomerID != uuid.Nil {
		q = q.Where("customer_id = ?", *req.CustomerID)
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
	var list []model.SalCustomerIncident
	if err := q.Order("incident_date DESC, created_at DESC").
		Offset((req.Page - 1) * req.PageSize).Limit(req.PageSize).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func (s *Service) CreateCustomerIncident(ctx context.Context, req CustomerIncidentSaveReq) (*model.SalCustomerIncident, error) {
	incDate := time.Now()
	if strings.TrimSpace(req.IncidentDate) != "" {
		if t, err := time.Parse("2006-01-02", strings.TrimSpace(req.IncidentDate)); err == nil {
			incDate = t
		}
	}
	incType := strings.TrimSpace(req.IncidentType)
	if incType == "" {
		incType = "overdue"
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
	rec := model.SalCustomerIncident{
		CustomerID:     req.CustomerID,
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
	_, _ = s.ComputeCustomerScore(ctx, rec.CustomerID, time.Now().Format("2006-01"))
	return &rec, nil
}

func (s *Service) UpdateCustomerIncident(ctx context.Context, id uuid.UUID, req CustomerIncidentSaveReq) (*model.SalCustomerIncident, error) {
	var rec model.SalCustomerIncident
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
	_, _ = s.ComputeCustomerScore(ctx, rec.CustomerID, time.Now().Format("2006-01"))
	return &rec, nil
}

func (s *Service) DeleteCustomerIncident(ctx context.Context, id uuid.UUID) error {
	var rec model.SalCustomerIncident
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&rec).Error; err != nil {
		return err
	}
	if err := pgdb.DB(ctx).Delete(&rec).Error; err != nil {
		return err
	}
	_, _ = s.ComputeCustomerScore(ctx, rec.CustomerID, time.Now().Format("2006-01"))
	return nil
}
