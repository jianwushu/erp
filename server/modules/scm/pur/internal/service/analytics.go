package service

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/scm/pur/model"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ============================================================================
// 1. 供应商价格趋势分析
// ============================================================================

type PriceTrendQuery struct {
	ItemID      uuid.UUID
	SupplierIDs []uuid.UUID
	DateFrom    time.Time
	DateTo      time.Time
	Granularity string // day | week | month
	TaxIncluded bool
	Sources     []string // price_list | order | quote
}

type PriceTrendPoint struct {
	Date     string           `json:"date"`
	Price    *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BillNo   string           `json:"billNo,omitempty"`
	BillType string           `json:"billType,omitempty"`
	BillID   string           `json:"billId,omitempty"`
}

type PriceTrendSeries struct {
	Key          string            `json:"key"`
	SupplierID   string            `json:"supplierId"`
	SupplierName string            `json:"supplierName"`
	Source       string            `json:"source"`
	SourceLabel  string            `json:"sourceLabel"`
	Points       []PriceTrendPoint `json:"points"`
}

type PriceTrendRecord struct {
	Date         string           `json:"date"`
	SupplierID   string           `json:"supplierId"`
	SupplierName string           `json:"supplierName"`
	Source       string           `json:"source"`
	SourceLabel  string           `json:"sourceLabel"`
	BillNo       string           `json:"billNo"`
	BillType     string           `json:"billType"`
	BillID       string           `json:"billId"`
	Price        *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	MomPct       string           `json:"momPct,omitempty"`
}

type PriceTrendSummary struct {
	LatestPrice *decimal.Decimal `json:"latestPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	AvgPrice    *decimal.Decimal `json:"avgPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	MinPrice    *decimal.Decimal `json:"minPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	MaxPrice    *decimal.Decimal `json:"maxPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ChangePct   string           `json:"changePct"`
	SampleCount int              `json:"sampleCount"`
}

type PriceTrendResp struct {
	ItemID   string             `json:"itemId"`
	ItemCode string             `json:"itemCode"`
	ItemName string             `json:"itemName"`
	Spec     string             `json:"spec"`
	UnitName string             `json:"unitName"`
	Dates    []string           `json:"dates"`
	Summary  PriceTrendSummary  `json:"summary"`
	Series   []PriceTrendSeries `json:"series"`
	Records  []PriceTrendRecord `json:"records"`
}

type rawPriceEvent struct {
	Date       time.Time
	SupplierID uuid.UUID
	Source     string
	BillNo     string
	BillType   string
	BillID     uuid.UUID
	Price      decimal.Decimal
}

func requirePurPricePerm(ctx context.Context) error {
	if sc, ok := authz.FromCtx(ctx); ok && sc != nil && !sc.HasPerm(mask.PermPurPrice) {
		return httpx.Forbidden("缺少查看采购价格字段权限（erp:field:pur_price）")
	}
	return nil
}

func (s *Service) GetPriceTrend(ctx context.Context, q PriceTrendQuery) (*PriceTrendResp, error) {
	if err := requirePurPricePerm(ctx); err != nil {
		return nil, err
	}
	if q.ItemID == uuid.Nil {
		return &PriceTrendResp{Dates: []string{}, Series: []PriceTrendSeries{}, Records: []PriceTrendRecord{}}, nil
	}
	now := time.Now().Truncate(24 * time.Hour)
	if q.DateTo.IsZero() {
		q.DateTo = now
	}
	if q.DateFrom.IsZero() {
		q.DateFrom = q.DateTo.AddDate(-1, 0, 0)
	}
	gran := strings.ToLower(strings.TrimSpace(q.Granularity))
	if gran != "day" && gran != "week" && gran != "month" {
		gran = "month"
	}
	srcSet := map[string]bool{"price_list": true, "order": true, "quote": true}
	if len(q.Sources) > 0 {
		srcSet = make(map[string]bool, len(q.Sources))
		for _, src := range q.Sources {
			srcSet[strings.TrimSpace(src)] = true
		}
	}

	db := pgdb.DB(ctx)
	events := make([]rawPriceEvent, 0)

	// 1. 采购订单成交价（折算本位币）
	if srcSet["order"] {
		var rows []struct {
			BillDate     time.Time       `gorm:"column:bill_date"`
			SupplierID   uuid.UUID       `gorm:"column:supplier_id"`
			BillNo       string          `gorm:"column:bill_no"`
			BillID       uuid.UUID       `gorm:"column:bill_id"`
			ExchangeRate decimal.Decimal `gorm:"column:exchange_rate"`
			Price        decimal.Decimal `gorm:"column:price"`
			PriceWithTax decimal.Decimal `gorm:"column:price_with_tax"`
		}
		odb := applyDataScope(ctx, db.Table("pur_order_item AS i").
			Joins("JOIN pur_order AS h ON h.id = i.order_id"), "h.dept_id", "h.buyer_id")
		odb = odb.Select("h.bill_date, h.supplier_id, h.bill_no, h.id AS bill_id, h.exchange_rate, i.price, i.price_with_tax").
			Where("h.deleted_at IS NULL AND h.doc_status = ? AND i.item_id = ? AND h.bill_date BETWEEN ? AND ? AND (h.closed = false OR i.executed_qty > 0)",
				docstate.Approved, q.ItemID, q.DateFrom, q.DateTo)
		if len(q.SupplierIDs) > 0 {
			odb = odb.Where("h.supplier_id IN ?", q.SupplierIDs)
		}
		if err := odb.Order("h.bill_date ASC").Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			rate := r.ExchangeRate
			if !rate.IsPositive() {
				rate = decimal.NewFromInt(1)
			}
			p := r.Price
			if q.TaxIncluded {
				p = r.PriceWithTax
			}
			if p.IsPositive() {
				events = append(events, rawPriceEvent{
					Date: r.BillDate, SupplierID: r.SupplierID, Source: "order",
					BillNo: r.BillNo, BillType: billtype.PurOrder, BillID: r.BillID,
					Price: p.Mul(rate).Round(4),
				})
			}
		}
	}

	// 2. 价目表与价目变更轨迹
	if srcSet["price_list"] {
		var plRows []struct {
			EffDate      time.Time       `gorm:"column:effective_from"`
			SupplierID   *uuid.UUID      `gorm:"column:supplier_id"`
			BillNo       string          `gorm:"column:bill_no"`
			BillID       uuid.UUID       `gorm:"column:bill_id"`
			Price        decimal.Decimal `gorm:"column:price"`
			PriceWithTax decimal.Decimal `gorm:"column:price_with_tax"`
		}
		pdb := db.Table("pur_price_list_item AS i").
			Joins("JOIN pur_price_list AS h ON h.id = i.price_list_id").
			Select("h.effective_from, h.supplier_id, h.bill_no, h.id AS bill_id, i.price, i.price_with_tax").
			Where("h.deleted_at IS NULL AND h.doc_status = ? AND i.item_id = ? AND h.effective_from BETWEEN ? AND ?",
				docstate.Approved, q.ItemID, q.DateFrom, q.DateTo)
		if len(q.SupplierIDs) > 0 {
			pdb = pdb.Where("h.supplier_id IN ?", q.SupplierIDs)
		}
		_ = pdb.Order("h.effective_from ASC").Scan(&plRows).Error
		for _, r := range plRows {
			sid := uuid.Nil
			if r.SupplierID != nil {
				sid = *r.SupplierID
			}
			p := r.Price
			if q.TaxIncluded {
				p = r.PriceWithTax
			}
			if p.IsPositive() {
				events = append(events, rawPriceEvent{
					Date: r.EffDate, SupplierID: sid, Source: "price_list",
					BillNo: r.BillNo, BillType: billtype.PurPriceList, BillID: r.BillID,
					Price: p.Round(4),
				})
			}
		}

		var chgRows []struct {
			BillDate        time.Time       `gorm:"column:bill_date"`
			SupplierID      *uuid.UUID      `gorm:"column:supplier_id"`
			BillNo          string          `gorm:"column:bill_no"`
			BillID          uuid.UUID       `gorm:"column:bill_id"`
			NewPrice        decimal.Decimal `gorm:"column:new_price"`
			NewPriceWithTax decimal.Decimal `gorm:"column:new_price_with_tax"`
		}
		cdb := db.Table("pur_price_change_item AS i").
			Joins("JOIN pur_price_change AS h ON h.id = i.change_id").
			Select("h.bill_date, h.supplier_id, h.bill_no, h.id AS bill_id, i.new_price, i.new_price_with_tax").
			Where("h.deleted_at IS NULL AND h.doc_status = ? AND i.change_type <> 'cancel' AND i.item_id = ? AND h.bill_date BETWEEN ? AND ?",
				docstate.Approved, q.ItemID, q.DateFrom, q.DateTo)
		if len(q.SupplierIDs) > 0 {
			cdb = cdb.Where("h.supplier_id IN ?", q.SupplierIDs)
		}
		_ = cdb.Order("h.bill_date ASC").Scan(&chgRows).Error
		for _, r := range chgRows {
			sid := uuid.Nil
			if r.SupplierID != nil {
				sid = *r.SupplierID
			}
			p := r.NewPrice
			if q.TaxIncluded {
				p = r.NewPriceWithTax
			}
			if p.IsPositive() {
				events = append(events, rawPriceEvent{
					Date: r.BillDate, SupplierID: sid, Source: "price_list",
					BillNo: r.BillNo, BillType: billtype.PurPriceChange, BillID: r.BillID,
					Price: p.Round(4),
				})
			}
		}
	}

	// 3. 供应商报价单
	if srcSet["quote"] {
		var qRows []struct {
			QuoteDate    time.Time       `gorm:"column:quote_date"`
			SupplierID   uuid.UUID       `gorm:"column:supplier_id"`
			BillNo       string          `gorm:"column:bill_no"`
			BillID       uuid.UUID       `gorm:"column:bill_id"`
			ExchangeRate decimal.Decimal `gorm:"column:exchange_rate"`
			Price        decimal.Decimal `gorm:"column:price"`
			PriceWithTax decimal.Decimal `gorm:"column:price_with_tax"`
		}
		qdb := db.Table("pur_quote_item AS i").
			Joins("JOIN pur_quote AS h ON h.id = i.quote_id").
			Select("h.quote_date, h.supplier_id, h.bill_no, h.id AS bill_id, h.exchange_rate, i.price, i.price_with_tax").
			Where("h.deleted_at IS NULL AND h.quote_status IN ? AND i.item_id = ? AND h.quote_date BETWEEN ? AND ?",
				[]string{QuoteStatusConfirmed, QuoteStatusAwarded}, q.ItemID, q.DateFrom, q.DateTo)
		if len(q.SupplierIDs) > 0 {
			qdb = qdb.Where("h.supplier_id IN ?", q.SupplierIDs)
		}
		_ = qdb.Order("h.quote_date ASC").Scan(&qRows).Error
		for _, r := range qRows {
			rate := r.ExchangeRate
			if !rate.IsPositive() {
				rate = decimal.NewFromInt(1)
			}
			p := r.Price
			if q.TaxIncluded {
				p = r.PriceWithTax
			}
			if p.IsPositive() {
				events = append(events, rawPriceEvent{
					Date: r.QuoteDate, SupplierID: r.SupplierID, Source: "quote",
					BillNo: r.BillNo, BillType: billtype.PurQuote, BillID: r.BillID,
					Price: p.Mul(rate).Round(4),
				})
			}
		}
	}

	sort.Slice(events, func(i, j int) bool { return events[i].Date.Before(events[j].Date) })

	supIDs := make([]uuid.UUID, 0)
	seenSup := make(map[uuid.UUID]struct{})
	for _, ev := range events {
		if ev.SupplierID != uuid.Nil {
			if _, ok := seenSup[ev.SupplierID]; !ok {
				seenSup[ev.SupplierID] = struct{}{}
				supIDs = append(supIDs, ev.SupplierID)
			}
		}
	}
	supMap := s.prefetchSuppliers(ctx, supIDs)

	var itemInfo mdmapi.ItemInfo
	if s.mdm != nil {
		if m, err := s.mdm.GetItems(ctx, []uuid.UUID{q.ItemID}); err == nil {
			itemInfo = m[q.ItemID]
		}
	}

	bucketOf := func(t time.Time) string {
		switch gran {
		case "day":
			return t.Format("2006-01-02")
		case "week":
			y, w := t.ISOWeek()
			return t.Format("2006") + "-W" + pad2(w) + " (" + pad2(y%100) + ")"
		default:
			return t.Format("2006-01")
		}
	}
	sourceLabelOf := func(src string) string {
		switch src {
		case "order":
			return "采购订单"
		case "price_list":
			return "价目表/调价"
		case "quote":
			return "供应商报价"
		default:
			return src
		}
	}

	dateSet := make(map[string]struct{})
	type seriesAgg struct {
		supID   uuid.UUID
		supName string
		source  string
		byDate  map[string]PriceTrendPoint
	}
	seriesMap := make(map[string]*seriesAgg)
	seriesOrder := make([]string, 0)

	var sumPrice, minP, maxP, firstP, latestP decimal.Decimal
	records := make([]PriceTrendRecord, 0, len(events))
	lastByKey := make(map[string]decimal.Decimal)

	for idx, ev := range events {
		supName := "全供应商通用"
		if ev.SupplierID != uuid.Nil {
			if p, ok := supMap[ev.SupplierID]; ok {
				supName = p.Name
			} else {
				supName = ev.SupplierID.String()[:8]
			}
		}
		bk := bucketOf(ev.Date)
		dateSet[bk] = struct{}{}

		sk := ev.SupplierID.String() + "|" + ev.Source
		sa, ok := seriesMap[sk]
		if !ok {
			sa = &seriesAgg{
				supID:   ev.SupplierID,
				supName: supName,
				source:  ev.Source,
				byDate:  make(map[string]PriceTrendPoint),
			}
			seriesMap[sk] = sa
			seriesOrder = append(seriesOrder, sk)
		}
		sa.byDate[bk] = PriceTrendPoint{
			Date:     bk,
			Price:    decPtr(ev.Price),
			BillNo:   ev.BillNo,
			BillType: ev.BillType,
			BillID:   ev.BillID.String(),
		}

		if idx == 0 {
			firstP, minP, maxP = ev.Price, ev.Price, ev.Price
		} else {
			if ev.Price.LessThan(minP) {
				minP = ev.Price
			}
			if ev.Price.GreaterThan(maxP) {
				maxP = ev.Price
			}
		}
		latestP = ev.Price
		sumPrice = sumPrice.Add(ev.Price)

		momPct := ""
		if prev, ok := lastByKey[sk]; ok && prev.IsPositive() {
			momPct = ev.Price.Sub(prev).Div(prev).Mul(decimal.NewFromInt(100)).StringFixed(2)
		}
		lastByKey[sk] = ev.Price

		records = append(records, PriceTrendRecord{
			Date:         ev.Date.Format("2006-01-02"),
			SupplierID:   ev.SupplierID.String(),
			SupplierName: supName,
			Source:       ev.Source,
			SourceLabel:  sourceLabelOf(ev.Source),
			BillNo:       ev.BillNo,
			BillType:     ev.BillType,
			BillID:       ev.BillID.String(),
			Price:        decPtr(ev.Price),
			MomPct:       momPct,
		})
	}

	dates := make([]string, 0, len(dateSet))
	for d := range dateSet {
		dates = append(dates, d)
	}
	sort.Strings(dates)

	series := make([]PriceTrendSeries, 0, len(seriesOrder))
	for _, sk := range seriesOrder {
		sa := seriesMap[sk]
		pts := make([]PriceTrendPoint, 0, len(dates))
		for _, d := range dates {
			if pt, ok := sa.byDate[d]; ok {
				pts = append(pts, pt)
			} else {
				pts = append(pts, PriceTrendPoint{Date: d})
			}
		}
		series = append(series, PriceTrendSeries{
			Key:          sk,
			SupplierID:   sa.supID.String(),
			SupplierName: sa.supName,
			Source:       sa.source,
			SourceLabel:  sourceLabelOf(sa.source),
			Points:       pts,
		})
	}

	// 明细台账按日期倒序展示
	for i, j := 0, len(records)-1; i < j; i, j = i+1, j-1 {
		records[i], records[j] = records[j], records[i]
	}

	summary := PriceTrendSummary{SampleCount: len(events)}
	if len(events) > 0 {
		avg := sumPrice.Div(decimal.NewFromInt(int64(len(events)))).Round(4)
		summary.LatestPrice = decPtr(latestP)
		summary.AvgPrice = decPtr(avg)
		summary.MinPrice = decPtr(minP)
		summary.MaxPrice = decPtr(maxP)
		if firstP.IsPositive() {
			summary.ChangePct = latestP.Sub(firstP).Div(firstP).Mul(decimal.NewFromInt(100)).StringFixed(2)
		}
	}

	resp := &PriceTrendResp{
		ItemID:   q.ItemID.String(),
		ItemCode: itemInfo.ItemCode,
		ItemName: itemInfo.ItemName,
		Spec:     itemInfo.Spec,
		UnitName: itemInfo.BaseUnitName,
		Dates:    dates,
		Summary:  summary,
		Series:   series,
		Records:  records,
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

// ============================================================================
// 2. 历史采购价格对比
// ============================================================================

type PriceCompareQuery struct {
	ItemID      *uuid.UUID
	SupplierID  *uuid.UUID
	DateFrom    time.Time
	DateTo      time.Time
	TaxIncluded bool
}

type PriceCompareRow struct {
	ItemID               string           `json:"itemId"`
	ItemCode             string           `json:"itemCode"`
	ItemName             string           `json:"itemName"`
	Spec                 string           `json:"spec"`
	UnitName             string           `json:"unitName"`
	SupplierID           string           `json:"supplierId"`
	SupplierCode         string           `json:"supplierCode"`
	SupplierName         string           `json:"supplierName"`
	CurrentListPrice     *decimal.Decimal `json:"currentListPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LastPoPrice          *decimal.Decimal `json:"lastPoPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LastPoDate           string           `json:"lastPoDate,omitempty"`
	LastPoBillNo         string           `json:"lastPoBillNo,omitempty"`
	WeightedAvgPrice     *decimal.Decimal `json:"weightedAvgPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	MinPoPrice           *decimal.Decimal `json:"minPoPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	MaxPoPrice           *decimal.Decimal `json:"maxPoPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LatestQuotePrice     *decimal.Decimal `json:"latestQuotePrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	PoCount              int              `json:"poCount"`
	TotalQty             decimal.Decimal  `json:"totalQty"`
	BenchmarkLowestPrice *decimal.Decimal `json:"benchmarkLowestPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	DiffAmount           *decimal.Decimal `json:"diffAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	DiffPct              string           `json:"diffPct,omitempty"`
	IsHighWarning        bool             `json:"isHighWarning"`
}

func (s *Service) GetPriceCompare(ctx context.Context, q PriceCompareQuery) ([]PriceCompareRow, error) {
	if err := requirePurPricePerm(ctx); err != nil {
		return nil, err
	}
	now := time.Now().Truncate(24 * time.Hour)
	if q.DateTo.IsZero() {
		q.DateTo = now
	}
	if q.DateFrom.IsZero() {
		q.DateFrom = q.DateTo.AddDate(0, -6, 0)
	}

	db := pgdb.DB(ctx)
	type pairKey struct {
		itemID uuid.UUID
		supID  uuid.UUID
	}
	type pairAcc struct {
		listPrice   *decimal.Decimal
		lastPoPrice *decimal.Decimal
		lastPoDate  time.Time
		lastPoNo    string
		sumAmt      decimal.Decimal
		sumQty      decimal.Decimal
		minPo       *decimal.Decimal
		maxPo       *decimal.Decimal
		poCount     int
		quotePrice  *decimal.Decimal
	}
	accMap := make(map[pairKey]*pairAcc)
	getAcc := func(itemID, supID uuid.UUID) *pairAcc {
		k := pairKey{itemID: itemID, supID: supID}
		if a, ok := accMap[k]; ok {
			return a
		}
		a := &pairAcc{}
		accMap[k] = a
		return a
	}

	// 1. 采购订单历史统计（已关闭订单仅按实际收货数量计入，剔除关闭未执行量）
	var poRows []struct {
		ItemID       uuid.UUID       `gorm:"column:item_id"`
		SupplierID   uuid.UUID       `gorm:"column:supplier_id"`
		BillDate     time.Time       `gorm:"column:bill_date"`
		BillNo       string          `gorm:"column:bill_no"`
		Qty          decimal.Decimal `gorm:"column:qty"`
		ExecutedQty  decimal.Decimal `gorm:"column:executed_qty"`
		Closed       bool            `gorm:"column:closed"`
		ExchangeRate decimal.Decimal `gorm:"column:exchange_rate"`
		Price        decimal.Decimal `gorm:"column:price"`
		PriceWithTax decimal.Decimal `gorm:"column:price_with_tax"`
	}
	odb := applyDataScope(ctx, db.Table("pur_order_item AS i").
		Joins("JOIN pur_order AS h ON h.id = i.order_id"), "h.dept_id", "h.buyer_id")
	odb = odb.Select("i.item_id, h.supplier_id, h.bill_date, h.bill_no, i.qty, i.executed_qty, h.closed, h.exchange_rate, i.price, i.price_with_tax").
		Where("h.deleted_at IS NULL AND h.doc_status = ? AND h.bill_date BETWEEN ? AND ?", docstate.Approved, q.DateFrom, q.DateTo)
	if q.ItemID != nil && *q.ItemID != uuid.Nil {
		odb = odb.Where("i.item_id = ?", *q.ItemID)
	}
	if q.SupplierID != nil && *q.SupplierID != uuid.Nil {
		odb = odb.Where("h.supplier_id = ?", *q.SupplierID)
	}
	if err := odb.Order("h.bill_date DESC, h.created_at DESC").Scan(&poRows).Error; err != nil {
		return nil, err
	}
	for _, r := range poRows {
		rate := r.ExchangeRate
		if !rate.IsPositive() {
			rate = decimal.NewFromInt(1)
		}
		p := r.Price
		if q.TaxIncluded {
			p = r.PriceWithTax
		}
		if !p.IsPositive() {
			continue
		}
		effQty := r.Qty
		if r.Closed {
			effQty = r.ExecutedQty
		}
		if !effQty.IsPositive() {
			continue
		}
		lp := p.Mul(rate).Round(4)
		a := getAcc(r.ItemID, r.SupplierID)
		a.poCount++
		a.sumQty = a.sumQty.Add(effQty)
		a.sumAmt = a.sumAmt.Add(lp.Mul(effQty))
		if a.lastPoPrice == nil || r.BillDate.After(a.lastPoDate) {
			a.lastPoPrice = decPtr(lp)
			a.lastPoDate = r.BillDate
			a.lastPoNo = r.BillNo
		}
		if a.minPo == nil || lp.LessThan(*a.minPo) {
			a.minPo = decPtr(lp)
		}
		if a.maxPo == nil || lp.GreaterThan(*a.maxPo) {
			a.maxPo = decPtr(lp)
		}
	}

	// 2. 当前有效供应商价目表
	var plRows []struct {
		ItemID       uuid.UUID       `gorm:"column:item_id"`
		SupplierID   uuid.UUID       `gorm:"column:supplier_id"`
		Price        decimal.Decimal `gorm:"column:price"`
		PriceWithTax decimal.Decimal `gorm:"column:price_with_tax"`
	}
	pdb := db.Table("pur_price_list_item AS i").
		Joins("JOIN pur_price_list AS h ON h.id = i.price_list_id").
		Select("i.item_id, h.supplier_id, i.price, i.price_with_tax").
		Where("h.deleted_at IS NULL AND h.scope = ? AND h.supplier_id IS NOT NULL AND h.doc_status = ? AND h.closed = false AND i.closed = false AND h.effective_from <= ? AND (h.effective_to IS NULL OR h.effective_to >= ?)",
			PriceScopeSupplier, docstate.Approved, now, now)
	if q.ItemID != nil && *q.ItemID != uuid.Nil {
		pdb = pdb.Where("i.item_id = ?", *q.ItemID)
	}
	if q.SupplierID != nil && *q.SupplierID != uuid.Nil {
		pdb = pdb.Where("h.supplier_id = ?", *q.SupplierID)
	}
	_ = pdb.Order("h.is_default DESC, h.effective_from DESC, i.min_qty ASC").Scan(&plRows).Error
	for _, r := range plRows {
		p := r.Price
		if q.TaxIncluded {
			p = r.PriceWithTax
		}
		if !p.IsPositive() {
			continue
		}
		a := getAcc(r.ItemID, r.SupplierID)
		if a.listPrice == nil {
			a.listPrice = decPtr(p.Round(4))
		}
	}

	// 3. 最新确认供应商报价
	var qtRows []struct {
		ItemID       uuid.UUID       `gorm:"column:item_id"`
		SupplierID   uuid.UUID       `gorm:"column:supplier_id"`
		ExchangeRate decimal.Decimal `gorm:"column:exchange_rate"`
		Price        decimal.Decimal `gorm:"column:price"`
		PriceWithTax decimal.Decimal `gorm:"column:price_with_tax"`
	}
	qdb := db.Table("pur_quote_item AS i").
		Joins("JOIN pur_quote AS h ON h.id = i.quote_id").
		Select("i.item_id, h.supplier_id, h.exchange_rate, i.price, i.price_with_tax").
		Where("h.deleted_at IS NULL AND h.quote_status IN ? AND h.quote_date BETWEEN ? AND ?",
			[]string{QuoteStatusConfirmed, QuoteStatusAwarded}, q.DateFrom, q.DateTo)
	if q.ItemID != nil && *q.ItemID != uuid.Nil {
		qdb = qdb.Where("i.item_id = ?", *q.ItemID)
	}
	if q.SupplierID != nil && *q.SupplierID != uuid.Nil {
		qdb = qdb.Where("h.supplier_id = ?", *q.SupplierID)
	}
	_ = qdb.Order("h.quote_date DESC, h.created_at DESC").Scan(&qtRows).Error
	for _, r := range qtRows {
		rate := r.ExchangeRate
		if !rate.IsPositive() {
			rate = decimal.NewFromInt(1)
		}
		p := r.Price
		if q.TaxIncluded {
			p = r.PriceWithTax
		}
		if !p.IsPositive() {
			continue
		}
		a := getAcc(r.ItemID, r.SupplierID)
		if a.quotePrice == nil {
			a.quotePrice = decPtr(p.Mul(rate).Round(4))
		}
	}

	itemIDs := make([]uuid.UUID, 0, len(accMap))
	supIDs := make([]uuid.UUID, 0, len(accMap))
	seenItem := make(map[uuid.UUID]struct{})
	seenSup := make(map[uuid.UUID]struct{})
	lowestByItem := make(map[uuid.UUID]decimal.Decimal)

	for k, a := range accMap {
		if _, ok := seenItem[k.itemID]; !ok {
			seenItem[k.itemID] = struct{}{}
			itemIDs = append(itemIDs, k.itemID)
		}
		if _, ok := seenSup[k.supID]; !ok {
			seenSup[k.supID] = struct{}{}
			supIDs = append(supIDs, k.supID)
		}
		var rep *decimal.Decimal
		if a.sumQty.IsPositive() {
			v := a.sumAmt.Div(a.sumQty).Round(4)
			rep = &v
		} else if a.listPrice != nil {
			rep = a.listPrice
		} else if a.quotePrice != nil {
			rep = a.quotePrice
		}
		if rep != nil && rep.IsPositive() {
			if cur, ok := lowestByItem[k.itemID]; !ok || rep.LessThan(cur) {
				lowestByItem[k.itemID] = *rep
			}
		}
	}

	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	supMap := s.prefetchSuppliers(ctx, supIDs)

	out := make([]PriceCompareRow, 0, len(accMap))
	for k, a := range accMap {
		info := itemMap[k.itemID]
		supCode, supName := "", ""
		if p, ok := supMap[k.supID]; ok {
			supCode, supName = p.Code, p.Name
		}
		var weightedAvg *decimal.Decimal
		if a.sumQty.IsPositive() {
			v := a.sumAmt.Div(a.sumQty).Round(4)
			weightedAvg = &v
		}
		rep := weightedAvg
		if rep == nil {
			rep = a.listPrice
		}
		if rep == nil {
			rep = a.quotePrice
		}

		var benchPtr, diffPtr *decimal.Decimal
		diffPct := ""
		highWarn := false
		if low, ok := lowestByItem[k.itemID]; ok && low.IsPositive() {
			benchPtr = decPtr(low)
			if rep != nil {
				diff := rep.Sub(low).Round(4)
				diffPtr = &diff
				pct := diff.Div(low).Mul(decimal.NewFromInt(100))
				diffPct = pct.StringFixed(2)
				if pct.GreaterThan(decimal.NewFromInt(5)) {
					highWarn = true
				}
			}
		}

		lastPoDate := ""
		if !a.lastPoDate.IsZero() {
			lastPoDate = a.lastPoDate.Format("2006-01-02")
		}
		out = append(out, PriceCompareRow{
			ItemID:               k.itemID.String(),
			ItemCode:             info.ItemCode,
			ItemName:             info.ItemName,
			Spec:                 info.Spec,
			UnitName:             info.BaseUnitName,
			SupplierID:           k.supID.String(),
			SupplierCode:         supCode,
			SupplierName:         supName,
			CurrentListPrice:     a.listPrice,
			LastPoPrice:          a.lastPoPrice,
			LastPoDate:           lastPoDate,
			LastPoBillNo:         a.lastPoNo,
			WeightedAvgPrice:     weightedAvg,
			MinPoPrice:           a.minPo,
			MaxPoPrice:           a.maxPo,
			LatestQuotePrice:     a.quotePrice,
			PoCount:              a.poCount,
			TotalQty:             a.sumQty,
			BenchmarkLowestPrice: benchPtr,
			DiffAmount:           diffPtr,
			DiffPct:              diffPct,
			IsHighWarning:        highWarn,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].ItemCode != out[j].ItemCode {
			return out[i].ItemCode < out[j].ItemCode
		}
		return out[i].SupplierCode < out[j].SupplierCode
	})
	mask.Apply(ctx, &out)
	return out, nil
}

// ============================================================================
// 3. 采购成本分析（默认口径：实际入库净额 = 入库 - 退料；支持切换采购订单金额）
// ============================================================================

type CostAnalysisQuery struct {
	DateFrom    time.Time
	DateTo      time.Time
	Basis       string // receipt_net (default) | order
	GroupBy     string // supplier (default) | item
	TaxIncluded bool
}

type CostKPI struct {
	TotalCost     *decimal.Decimal `json:"totalCost,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	GrossAmount   *decimal.Decimal `json:"grossAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ReturnAmount  *decimal.Decimal `json:"returnAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	PrevTotalCost *decimal.Decimal `json:"prevTotalCost,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	MomPct        string           `json:"momPct"`
	YoyTotalCost  *decimal.Decimal `json:"yoyTotalCost,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	YoyPct        string           `json:"yoyPct"`
	TotalPPV      *decimal.Decimal `json:"totalPpv,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	DocCount      int              `json:"docCount"`
}

type CostMonthlyPoint struct {
	Month        string           `json:"month"`
	GrossAmount  *decimal.Decimal `json:"grossAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	ReturnAmount *decimal.Decimal `json:"returnAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	NetAmount    *decimal.Decimal `json:"netAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	MomPct       string           `json:"momPct,omitempty"`
}

type CostBreakdownRow struct {
	ID          string           `json:"id"`
	Code        string           `json:"code"`
	Name        string           `json:"name"`
	Amount      *decimal.Decimal `json:"amount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	SharePct    string           `json:"sharePct"`
	CumSharePct string           `json:"cumSharePct"`
	ABCClass    string           `json:"abcClass"`
}

type CostPPVRow struct {
	ItemID          string           `json:"itemId"`
	ItemCode        string           `json:"itemCode"`
	ItemName        string           `json:"itemName"`
	Spec            string           `json:"spec"`
	UnitName        string           `json:"unitName"`
	Qty             decimal.Decimal  `json:"qty"`
	CurrentAvgPrice *decimal.Decimal `json:"currentAvgPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaselinePrice   *decimal.Decimal `json:"baselinePrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	BaselineSource  string           `json:"baselineSource"` // price_list | prev_period
	PriceDiff       *decimal.Decimal `json:"priceDiff,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	CostImpact      *decimal.Decimal `json:"costImpact,omitempty" mask:"erp:field:pur_price" sens:"S2"`
}

type CostAnalysisResp struct {
	Basis        string             `json:"basis"`
	GroupBy      string             `json:"groupBy"`
	TaxIncluded  bool               `json:"taxIncluded"`
	DateFrom     string             `json:"dateFrom"`
	DateTo       string             `json:"dateTo"`
	KPI          CostKPI            `json:"kpi"`
	MonthlyTrend []CostMonthlyPoint `json:"monthlyTrend"`
	Breakdown    []CostBreakdownRow `json:"breakdown"`
	PPVItems     []CostPPVRow       `json:"ppvItems"`
}

type costLineFact struct {
	BillDate   time.Time
	SupplierID uuid.UUID
	ItemID     uuid.UUID
	Qty        decimal.Decimal
	Amount     decimal.Decimal
	IsReturn   bool
}

// effectiveOrderCostQtyAmount 订单口径成本事实：未关闭订单按全量；已关闭订单仅按实际收货数量，
// 剔除关闭未执行部分并同比例折算金额；已关闭且未收货返回 ok=false。
func effectiveOrderCostQtyAmount(qty, executed, amount decimal.Decimal, closed bool) (decimal.Decimal, decimal.Decimal, bool) {
	if !closed {
		return qty, amount, true
	}
	if !executed.IsPositive() {
		return decimal.Zero, decimal.Zero, false
	}
	effAmt := amount
	if qty.IsPositive() {
		effAmt = amount.Mul(executed).Div(qty).Round(2)
	}
	return executed, effAmt, true
}

func (s *Service) loadCostFacts(ctx context.Context, basis string, taxIncl bool, from, to time.Time) ([]costLineFact, int, error) {
	db := pgdb.DB(ctx)
	amtCol := "i.base_amount"
	if taxIncl {
		amtCol = "i.base_amount_with_tax"
	}

	facts := make([]costLineFact, 0)
	docSet := make(map[uuid.UUID]struct{})

	if basis == "order" {
		var rows []struct {
			DocID       uuid.UUID       `gorm:"column:doc_id"`
			BillDate    time.Time       `gorm:"column:bill_date"`
			SupplierID  uuid.UUID       `gorm:"column:supplier_id"`
			ItemID      uuid.UUID       `gorm:"column:item_id"`
			Qty         decimal.Decimal `gorm:"column:qty"`
			ExecutedQty decimal.Decimal `gorm:"column:executed_qty"`
			Closed      bool            `gorm:"column:closed"`
			Amount      decimal.Decimal `gorm:"column:amount"`
		}
		odb := applyDataScope(ctx, db.Table("pur_order_item AS i").
			Joins("JOIN pur_order AS h ON h.id = i.order_id"), "h.dept_id", "h.buyer_id")
		if err := odb.Select("h.id AS doc_id, h.bill_date, h.supplier_id, i.item_id, i.qty, i.executed_qty, h.closed, "+amtCol+" AS amount").
			Where("h.deleted_at IS NULL AND h.doc_status = ? AND h.bill_date BETWEEN ? AND ?", docstate.Approved, from, to).
			Scan(&rows).Error; err != nil {
			return nil, 0, err
		}
		for _, r := range rows {
			// 已关闭订单仅计实际收货数量对应的金额，剔除关闭未执行部分；未关闭订单按订单全量计入
			effQty, amt, ok := effectiveOrderCostQtyAmount(r.Qty, r.ExecutedQty, r.Amount, r.Closed)
			if !ok {
				continue
			}
			docSet[r.DocID] = struct{}{}
			facts = append(facts, costLineFact{
				BillDate: r.BillDate, SupplierID: r.SupplierID, ItemID: r.ItemID, Qty: effQty, Amount: amt,
			})
		}
		return facts, len(docSet), nil
	}

	// 默认：实际收货净额（已审收料单 + 未经收料单直推的已审入库单 - 退料）
	var rcvRows []struct {
		DocID      uuid.UUID       `gorm:"column:doc_id"`
		BillDate   time.Time       `gorm:"column:bill_date"`
		SupplierID *uuid.UUID      `gorm:"column:supplier_id"`
		ItemID     uuid.UUID       `gorm:"column:item_id"`
		Qty        decimal.Decimal `gorm:"column:qty"`
		Amount     decimal.Decimal `gorm:"column:amount"`
	}
	if err := db.Table("pur_receive_item AS i").
		Joins("JOIN pur_receive AS h ON h.id = i.receive_id").
		Select("h.id AS doc_id, h.bill_date, h.supplier_id, i.item_id, i.qty, "+amtCol+" AS amount").
		Where("h.deleted_at IS NULL AND h.doc_status = ? AND h.bill_date BETWEEN ? AND ?", docstate.Approved, from, to).
		Scan(&rcvRows).Error; err != nil {
		return nil, 0, err
	}
	for _, r := range rcvRows {
		docSet[r.DocID] = struct{}{}
		sid := uuid.Nil
		if r.SupplierID != nil {
			sid = *r.SupplierID
		}
		facts = append(facts, costLineFact{
			BillDate: r.BillDate, SupplierID: sid, ItemID: r.ItemID, Qty: r.Qty, Amount: r.Amount,
		})
	}

	var recRows []struct {
		DocID      uuid.UUID       `gorm:"column:doc_id"`
		BillDate   time.Time       `gorm:"column:bill_date"`
		SupplierID *uuid.UUID      `gorm:"column:supplier_id"`
		ItemID     uuid.UUID       `gorm:"column:item_id"`
		Qty        decimal.Decimal `gorm:"column:qty"`
		Amount     decimal.Decimal `gorm:"column:amount"`
	}
	if err := db.Table("pur_receipt_item AS i").
		Joins("JOIN pur_receipt AS h ON h.id = i.receipt_id").
		Select("h.id AS doc_id, h.bill_date, h.supplier_id, i.item_id, i.qty, "+amtCol+" AS amount").
		Where("h.deleted_at IS NULL AND h.doc_status = ? AND i.receive_item_id IS NULL AND h.bill_date BETWEEN ? AND ?", docstate.Approved, from, to).
		Scan(&recRows).Error; err != nil {
		return nil, 0, err
	}
	for _, r := range recRows {
		docSet[r.DocID] = struct{}{}
		sid := uuid.Nil
		if r.SupplierID != nil {
			sid = *r.SupplierID
		}
		facts = append(facts, costLineFact{
			BillDate: r.BillDate, SupplierID: sid, ItemID: r.ItemID, Qty: r.Qty, Amount: r.Amount,
		})
	}

	var retRows []struct {
		DocID      uuid.UUID       `gorm:"column:doc_id"`
		BillDate   time.Time       `gorm:"column:bill_date"`
		SupplierID *uuid.UUID      `gorm:"column:supplier_id"`
		ItemID     uuid.UUID       `gorm:"column:item_id"`
		Qty        decimal.Decimal `gorm:"column:qty"`
		Amount     decimal.Decimal `gorm:"column:amount"`
	}
	if err := db.Table("pur_return_item AS i").
		Joins("JOIN pur_return AS h ON h.id = i.return_id").
		Select("h.id AS doc_id, h.bill_date, h.supplier_id, i.item_id, i.qty, "+amtCol+" AS amount").
		Where("h.deleted_at IS NULL AND h.doc_status = ? AND h.bill_date BETWEEN ? AND ?", docstate.Approved, from, to).
		Scan(&retRows).Error; err != nil {
		return nil, 0, err
	}
	for _, r := range retRows {
		sid := uuid.Nil
		if r.SupplierID != nil {
			sid = *r.SupplierID
		}
		facts = append(facts, costLineFact{
			BillDate: r.BillDate, SupplierID: sid, ItemID: r.ItemID, Qty: r.Qty, Amount: r.Amount, IsReturn: true,
		})
	}
	return facts, len(docSet), nil
}

func (s *Service) GetCostAnalysis(ctx context.Context, q CostAnalysisQuery) (*CostAnalysisResp, error) {
	if err := requirePurPricePerm(ctx); err != nil {
		return nil, err
	}
	now := time.Now().Truncate(24 * time.Hour)
	if q.DateTo.IsZero() {
		q.DateTo = now
	}
	if q.DateFrom.IsZero() {
		q.DateFrom = time.Date(q.DateTo.Year(), 1, 1, 0, 0, 0, 0, q.DateTo.Location())
	}
	basis := strings.ToLower(strings.TrimSpace(q.Basis))
	if basis != "order" {
		basis = "receipt_net"
	}
	groupBy := strings.ToLower(strings.TrimSpace(q.GroupBy))
	if groupBy != "item" {
		groupBy = "supplier"
	}

	span := q.DateTo.Sub(q.DateFrom)
	prevTo := q.DateFrom.AddDate(0, 0, -1)
	prevFrom := prevTo.Add(-span)
	yoyFrom := q.DateFrom.AddDate(-1, 0, 0)
	yoyTo := q.DateTo.AddDate(-1, 0, 0)

	curFacts, docCnt, err := s.loadCostFacts(ctx, basis, q.TaxIncluded, q.DateFrom, q.DateTo)
	if err != nil {
		return nil, err
	}
	prevFacts, _, _ := s.loadCostFacts(ctx, basis, q.TaxIncluded, prevFrom, prevTo)
	yoyFacts, _, _ := s.loadCostFacts(ctx, basis, q.TaxIncluded, yoyFrom, yoyTo)

	var grossAmt, retAmt decimal.Decimal
	monthGross := make(map[string]decimal.Decimal)
	monthRet := make(map[string]decimal.Decimal)
	groupAmt := make(map[uuid.UUID]decimal.Decimal)
	type itemQtyAmt struct {
		qty decimal.Decimal
		amt decimal.Decimal
	}
	curByItem := make(map[uuid.UUID]*itemQtyAmt)
	prevByItem := make(map[uuid.UUID]*itemQtyAmt)

	for _, f := range curFacts {
		m := f.BillDate.Format("2006-01")
		gid := f.SupplierID
		if groupBy == "item" {
			gid = f.ItemID
		}
		if f.IsReturn {
			retAmt = retAmt.Add(f.Amount)
			monthRet[m] = monthRet[m].Add(f.Amount)
			groupAmt[gid] = groupAmt[gid].Sub(f.Amount)
			ia := curByItem[f.ItemID]
			if ia == nil {
				ia = &itemQtyAmt{}
				curByItem[f.ItemID] = ia
			}
			ia.qty = ia.qty.Sub(f.Qty)
			ia.amt = ia.amt.Sub(f.Amount)
		} else {
			grossAmt = grossAmt.Add(f.Amount)
			monthGross[m] = monthGross[m].Add(f.Amount)
			groupAmt[gid] = groupAmt[gid].Add(f.Amount)
			ia := curByItem[f.ItemID]
			if ia == nil {
				ia = &itemQtyAmt{}
				curByItem[f.ItemID] = ia
			}
			ia.qty = ia.qty.Add(f.Qty)
			ia.amt = ia.amt.Add(f.Amount)
		}
	}
	totalCost := grossAmt.Sub(retAmt).Round(2)

	var prevTotal, yoyTotal decimal.Decimal
	for _, f := range prevFacts {
		if f.IsReturn {
			prevTotal = prevTotal.Sub(f.Amount)
		} else {
			prevTotal = prevTotal.Add(f.Amount)
			ia := prevByItem[f.ItemID]
			if ia == nil {
				ia = &itemQtyAmt{}
				prevByItem[f.ItemID] = ia
			}
			ia.qty = ia.qty.Add(f.Qty)
			ia.amt = ia.amt.Add(f.Amount)
		}
	}
	for _, f := range yoyFacts {
		if f.IsReturn {
			yoyTotal = yoyTotal.Sub(f.Amount)
		} else {
			yoyTotal = yoyTotal.Add(f.Amount)
		}
	}

	// 月度趋势
	monthSet := make(map[string]struct{})
	for m := range monthGross {
		monthSet[m] = struct{}{}
	}
	for m := range monthRet {
		monthSet[m] = struct{}{}
	}
	months := make([]string, 0, len(monthSet))
	for m := range monthSet {
		months = append(months, m)
	}
	sort.Strings(months)
	monthly := make([]CostMonthlyPoint, 0, len(months))
	var prevMonthNet decimal.Decimal
	for i, m := range months {
		g := monthGross[m].Round(2)
		r := monthRet[m].Round(2)
		n := g.Sub(r).Round(2)
		mom := ""
		if i > 0 && prevMonthNet.IsPositive() {
			mom = n.Sub(prevMonthNet).Div(prevMonthNet).Mul(decimal.NewFromInt(100)).StringFixed(2)
		}
		prevMonthNet = n
		monthly = append(monthly, CostMonthlyPoint{
			Month:        m,
			GrossAmount:  decPtr(g),
			ReturnAmount: decPtr(r),
			NetAmount:    decPtr(n),
			MomPct:       mom,
		})
	}

	// 结构占比 + ABC
	type kv struct {
		id  uuid.UUID
		amt decimal.Decimal
	}
	kvs := make([]kv, 0, len(groupAmt))
	for id, a := range groupAmt {
		if a.IsPositive() {
			kvs = append(kvs, kv{id: id, amt: a.Round(2)})
		}
	}
	sort.Slice(kvs, func(i, j int) bool { return kvs[i].amt.GreaterThan(kvs[j].amt) })

	groupIDs := make([]uuid.UUID, 0, len(kvs))
	for _, x := range kvs {
		groupIDs = append(groupIDs, x.id)
	}
	var supMap map[uuid.UUID]mdmapi.PartnerInfo
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if groupBy == "supplier" {
		supMap = s.prefetchSuppliers(ctx, groupIDs)
	}

	allItemIDs := make([]uuid.UUID, 0, len(curByItem))
	for id := range curByItem {
		allItemIDs = append(allItemIDs, id)
	}
	if s.mdm != nil && len(allItemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, allItemIDs)
	}

	breakdown := make([]CostBreakdownRow, 0, min(len(kvs), 20))
	cumPct := decimal.Zero
	for i, x := range kvs {
		if i >= 20 {
			break
		}
		code, name := "", ""
		if groupBy == "supplier" {
			if x.id == uuid.Nil {
				code, name = "SPORADIC", "零散采购（无供应商）"
			} else if p, ok := supMap[x.id]; ok {
				code, name = p.Code, p.Name
			}
		} else {
			if it, ok := itemMap[x.id]; ok {
				code, name = it.ItemCode, it.ItemName
			}
		}
		share := decimal.Zero
		if totalCost.IsPositive() {
			share = x.amt.Div(totalCost).Mul(decimal.NewFromInt(100))
		}
		cumPct = cumPct.Add(share)
		abc := "C"
		if cumPct.LessThanOrEqual(decimal.NewFromInt(70)) {
			abc = "A"
		} else if cumPct.LessThanOrEqual(decimal.NewFromInt(90)) {
			abc = "B"
		}
		breakdown = append(breakdown, CostBreakdownRow{
			ID:          x.id.String(),
			Code:        code,
			Name:        name,
			Amount:      decPtr(x.amt),
			SharePct:    share.StringFixed(2),
			CumSharePct: cumPct.StringFixed(2),
			ABCClass:    abc,
		})
	}

	// PPV 采购价差归因（优先对比上期均价，无上期则对比当前有效价目表基准价）
	listBaseByItem := make(map[uuid.UUID]decimal.Decimal)
	if len(allItemIDs) > 0 {
		var plRows []struct {
			ItemID       uuid.UUID       `gorm:"column:item_id"`
			Price        decimal.Decimal `gorm:"column:price"`
			PriceWithTax decimal.Decimal `gorm:"column:price_with_tax"`
		}
		_ = pgdb.DB(ctx).Table("pur_price_list_item AS i").
			Joins("JOIN pur_price_list AS h ON h.id = i.price_list_id").
			Select("i.item_id, i.price, i.price_with_tax").
			Where("h.deleted_at IS NULL AND h.doc_status = ? AND h.closed = false AND i.closed = false AND i.item_id IN ? AND h.effective_from <= ? AND (h.effective_to IS NULL OR h.effective_to >= ?)",
				docstate.Approved, allItemIDs, now, now).
			Order("h.is_default DESC, h.effective_from DESC").Scan(&plRows).Error
		for _, r := range plRows {
			if _, exists := listBaseByItem[r.ItemID]; exists {
				continue
			}
			p := r.Price
			if q.TaxIncluded {
				p = r.PriceWithTax
			}
			if p.IsPositive() {
				listBaseByItem[r.ItemID] = p.Round(4)
			}
		}
	}

	ppvItems := make([]CostPPVRow, 0, len(curByItem))
	totalPPV := decimal.Zero
	for itemID, cur := range curByItem {
		if !cur.qty.IsPositive() {
			continue
		}
		curAvg := cur.amt.Div(cur.qty).Round(4)
		var basePrice decimal.Decimal
		baseSrc := ""
		if prev, ok := prevByItem[itemID]; ok && prev.qty.IsPositive() {
			basePrice = prev.amt.Div(prev.qty).Round(4)
			baseSrc = "prev_period"
		} else if lp, ok := listBaseByItem[itemID]; ok && lp.IsPositive() {
			basePrice = lp
			baseSrc = "price_list"
		}
		if !basePrice.IsPositive() {
			continue
		}
		diff := curAvg.Sub(basePrice).Round(4)
		impact := diff.Mul(cur.qty).Round(2)
		totalPPV = totalPPV.Add(impact)
		info := itemMap[itemID]
		ppvItems = append(ppvItems, CostPPVRow{
			ItemID:          itemID.String(),
			ItemCode:        info.ItemCode,
			ItemName:        info.ItemName,
			Spec:            info.Spec,
			UnitName:        info.BaseUnitName,
			Qty:             cur.qty,
			CurrentAvgPrice: decPtr(curAvg),
			BaselinePrice:   decPtr(basePrice),
			BaselineSource:  baseSrc,
			PriceDiff:       decPtr(diff),
			CostImpact:      decPtr(impact),
		})
	}
	sort.Slice(ppvItems, func(i, j int) bool {
		ai, _ := ppvItems[i].CostImpact.Float64()
		aj, _ := ppvItems[j].CostImpact.Float64()
		return math.Abs(ai) > math.Abs(aj)
	})
	if len(ppvItems) > 50 {
		ppvItems = ppvItems[:50]
	}

	momPct := ""
	if prevTotal.IsPositive() {
		momPct = totalCost.Sub(prevTotal).Div(prevTotal).Mul(decimal.NewFromInt(100)).StringFixed(2)
	}
	yoyPct := ""
	if yoyTotal.IsPositive() {
		yoyPct = totalCost.Sub(yoyTotal).Div(yoyTotal).Mul(decimal.NewFromInt(100)).StringFixed(2)
	}

	resp := &CostAnalysisResp{
		Basis:       basis,
		GroupBy:     groupBy,
		TaxIncluded: q.TaxIncluded,
		DateFrom:    q.DateFrom.Format("2006-01-02"),
		DateTo:      q.DateTo.Format("2006-01-02"),
		KPI: CostKPI{
			TotalCost:     decPtr(totalCost),
			GrossAmount:   decPtr(grossAmt.Round(2)),
			ReturnAmount:  decPtr(retAmt.Round(2)),
			PrevTotalCost: decPtr(prevTotal.Round(2)),
			MomPct:        momPct,
			YoyTotalCost:  decPtr(yoyTotal.Round(2)),
			YoyPct:        yoyPct,
			TotalPPV:      decPtr(totalPPV.Round(2)),
			DocCount:      docCnt,
		},
		MonthlyTrend: monthly,
		Breakdown:    breakdown,
		PPVItems:     ppvItems,
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func pad2(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	return decimal.NewFromInt(int64(n)).String()
}

var _ = model.PurOrder{}
