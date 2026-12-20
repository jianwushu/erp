package service

import (
	"context"
	"sort"
	"strings"
	"time"

	mdmapi "base-admin/modules/mdm/api"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ============================================================================
// 销售分析报表（对标 pur/analytics）：售价趋势 / 客户价格对比 / 销售毛利分析
// ============================================================================

type SalPriceTrendQuery struct {
	ItemID      uuid.UUID
	CustomerIDs []uuid.UUID
	DateFrom    time.Time
	DateTo      time.Time
	Granularity string // month | week
	TaxIncluded bool
}

type SalPriceTrendPoint struct {
	Period       string           `json:"period"`
	AvgPrice     *decimal.Decimal `json:"avgPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	MinPrice     *decimal.Decimal `json:"minPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	MaxPrice     *decimal.Decimal `json:"maxPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalQty     decimal.Decimal  `json:"totalQty"`
	TotalAmount  *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	OrderCount   int64            `json:"orderCount"`
}

type SalPriceTrendResp struct {
	ItemID      uuid.UUID            `json:"itemId"`
	ItemCode    string               `json:"itemCode,omitempty"`
	ItemName    string               `json:"itemName,omitempty"`
	TaxIncluded bool                 `json:"taxIncluded"`
	Granularity string               `json:"granularity"`
	Points      []SalPriceTrendPoint `json:"points"`
}

type SalPriceCompareQuery struct {
	ItemID      *uuid.UUID
	CustomerID  *uuid.UUID
	DateFrom    time.Time
	DateTo      time.Time
	TaxIncluded bool
}

type SalPriceCompareRow struct {
	ItemID        uuid.UUID        `json:"itemId"`
	ItemCode      string           `json:"itemCode,omitempty"`
	ItemName      string           `json:"itemName,omitempty"`
	Spec          string           `json:"spec,omitempty"`
	CustomerID    uuid.UUID        `json:"customerId"`
	CustomerCode  string           `json:"customerCode,omitempty"`
	CustomerName  string           `json:"customerName,omitempty"`
	OrderCount    int64            `json:"orderCount"`
	TotalQty      decimal.Decimal  `json:"totalQty"`
	TotalAmount   *decimal.Decimal `json:"totalAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	AvgPrice      *decimal.Decimal `json:"avgPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	MinPrice      *decimal.Decimal `json:"minPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	MaxPrice      *decimal.Decimal `json:"maxPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	LastPrice     *decimal.Decimal `json:"lastPrice,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	LastBillDate  string           `json:"lastBillDate,omitempty"`
}

type SalMarginAnalysisQuery struct {
	DateFrom    time.Time
	DateTo      time.Time
	Basis       string // outbound_net | order
	GroupBy     string // customer | item
	TaxIncluded bool
}

type SalMarginAnalysisRow struct {
	KeyID      uuid.UUID        `json:"keyId"`
	KeyCode    string           `json:"keyCode,omitempty"`
	KeyName    string           `json:"keyName,omitempty"`
	DocCount   int64            `json:"docCount"`
	TotalQty   decimal.Decimal  `json:"totalQty"`
	Revenue    *decimal.Decimal `json:"revenue,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	Cost       *decimal.Decimal `json:"cost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	Profit     *decimal.Decimal `json:"profit,omitempty" mask:"erp:field:margin" sens:"S2"`
	MarginRate *decimal.Decimal `json:"marginRate,omitempty" mask:"erp:field:margin" sens:"S2"`
	SharePct   decimal.Decimal  `json:"sharePct"`
}

type SalMarginAnalysisResp struct {
	Basis        string                 `json:"basis"`
	GroupBy      string                 `json:"groupBy"`
	TaxIncluded  bool                   `json:"taxIncluded"`
	TotalRevenue *decimal.Decimal       `json:"totalRevenue,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	TotalCost    *decimal.Decimal       `json:"totalCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	TotalProfit  *decimal.Decimal       `json:"totalProfit,omitempty" mask:"erp:field:margin" sens:"S2"`
	MarginRate   *decimal.Decimal       `json:"marginRate,omitempty" mask:"erp:field:margin" sens:"S2"`
	Rows         []SalMarginAnalysisRow `json:"rows"`
}

// GetSalPriceTrend 销售价格趋势分析（已审核销售订单口径，关闭订单仅按实际已执行数量折算）。
func (s *Service) GetSalPriceTrend(ctx context.Context, q SalPriceTrendQuery) (*SalPriceTrendResp, error) {
	if q.ItemID == uuid.Nil {
		return nil, httpx.BadRequest("请选择物料")
	}
	gran := strings.ToLower(strings.TrimSpace(q.Granularity))
	if gran != "week" {
		gran = "month"
	}
	periodExpr := "TO_CHAR(o.bill_date, 'YYYY-MM')"
	if gran == "week" {
		periodExpr = "TO_CHAR(o.bill_date, 'IYYY-\"W\"IW')"
	}
	priceCol := "i.price"
	if q.TaxIncluded {
		priceCol = "i.price_with_tax"
	}

	type rawRow struct {
		Period     string          `gorm:"column:period"`
		Qty        decimal.Decimal `gorm:"column:qty"`
		Price      decimal.Decimal `gorm:"column:unit_price"`
		OrderID    uuid.UUID       `gorm:"column:order_id"`
	}
	db := applyDataScope(ctx, pgdb.DB(ctx).Table("sal_order_item AS i").
		Joins("JOIN sal_order AS o ON o.id = i.order_id"), "o.dept_id", "o.owner_id").
		Select(periodExpr+` AS period,
			CASE WHEN o.closed THEN i.executed_qty ELSE i.qty END AS qty,
			`+priceCol+` * o.exchange_rate AS unit_price,
			o.id AS order_id`).
		Where("o.doc_status = ? AND o.deleted_at IS NULL AND i.item_id = ?", docstate.Approved, q.ItemID)

	if len(q.CustomerIDs) > 0 {
		db = db.Where("o.customer_id IN ?", q.CustomerIDs)
	}
	if !q.DateFrom.IsZero() {
		db = db.Where("o.bill_date >= ?", q.DateFrom)
	}
	if !q.DateTo.IsZero() {
		db = db.Where("o.bill_date <= ?", q.DateTo)
	}

	var rows []rawRow
	if err := db.Scan(&rows).Error; err != nil {
		return nil, err
	}

	type bucket struct {
		qty    decimal.Decimal
		amount decimal.Decimal
		minP   decimal.Decimal
		maxP   decimal.Decimal
		orders map[uuid.UUID]struct{}
	}
	buckets := make(map[string]*bucket)
	for _, r := range rows {
		if !r.Qty.IsPositive() {
			continue
		}
		b := buckets[r.Period]
		if b == nil {
			b = &bucket{minP: r.Price, maxP: r.Price, orders: make(map[uuid.UUID]struct{})}
			buckets[r.Period] = b
		}
		b.qty = b.qty.Add(r.Qty)
		b.amount = b.amount.Add(r.Qty.Mul(r.Price))
		if r.Price.LessThan(b.minP) {
			b.minP = r.Price
		}
		if r.Price.GreaterThan(b.maxP) {
			b.maxP = r.Price
		}
		b.orders[r.OrderID] = struct{}{}
	}

	periods := make([]string, 0, len(buckets))
	for p := range buckets {
		periods = append(periods, p)
	}
	sort.Strings(periods)

	points := make([]SalPriceTrendPoint, 0, len(periods))
	for _, p := range periods {
		b := buckets[p]
		avg := decimal.Zero
		if b.qty.IsPositive() {
			avg = money.RoundPrice(b.amount.Div(b.qty))
		}
		amt := money.RoundAmount(b.amount)
		minP := money.RoundPrice(b.minP)
		maxP := money.RoundPrice(b.maxP)
		points = append(points, SalPriceTrendPoint{
			Period:      p,
			AvgPrice:    decPtr(avg),
			MinPrice:    decPtr(minP),
			MaxPrice:    decPtr(maxP),
			TotalQty:    b.qty,
			TotalAmount: decPtr(amt),
			OrderCount:  int64(len(b.orders)),
		})
	}

	resp := &SalPriceTrendResp{
		ItemID:      q.ItemID,
		TaxIncluded: q.TaxIncluded,
		Granularity: gran,
		Points:      points,
	}
	if s.mdm != nil {
		if im, err := s.mdm.GetItems(ctx, []uuid.UUID{q.ItemID}); err == nil {
			if info, ok := im[q.ItemID]; ok {
				resp.ItemCode = info.ItemCode
				resp.ItemName = info.ItemName
			}
		}
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

// GetSalPriceCompare 历史客户售价对比（按物料+客户维度聚合已审核销售订单）。
func (s *Service) GetSalPriceCompare(ctx context.Context, q SalPriceCompareQuery) ([]SalPriceCompareRow, error) {
	priceCol := "i.price"
	if q.TaxIncluded {
		priceCol = "i.price_with_tax"
	}
	type rawRow struct {
		ItemID     uuid.UUID       `gorm:"column:item_id"`
		CustomerID uuid.UUID       `gorm:"column:customer_id"`
		OrderID    uuid.UUID       `gorm:"column:order_id"`
		BillDate   time.Time       `gorm:"column:bill_date"`
		Qty        decimal.Decimal `gorm:"column:qty"`
		Price      decimal.Decimal `gorm:"column:unit_price"`
	}
	db := applyDataScope(ctx, pgdb.DB(ctx).Table("sal_order_item AS i").
		Joins("JOIN sal_order AS o ON o.id = i.order_id"), "o.dept_id", "o.owner_id").
		Select(`i.item_id, o.customer_id, o.id AS order_id, o.bill_date,
			CASE WHEN o.closed THEN i.executed_qty ELSE i.qty END AS qty,
			`+priceCol+` * o.exchange_rate AS unit_price`).
		Where("o.doc_status = ? AND o.deleted_at IS NULL", docstate.Approved)

	if q.ItemID != nil && *q.ItemID != uuid.Nil {
		db = db.Where("i.item_id = ?", *q.ItemID)
	}
	if q.CustomerID != nil && *q.CustomerID != uuid.Nil {
		db = db.Where("o.customer_id = ?", *q.CustomerID)
	}
	if !q.DateFrom.IsZero() {
		db = db.Where("o.bill_date >= ?", q.DateFrom)
	}
	if !q.DateTo.IsZero() {
		db = db.Where("o.bill_date <= ?", q.DateTo)
	}

	var rows []rawRow
	if err := db.Order("o.bill_date DESC, o.created_at DESC").Limit(5000).Scan(&rows).Error; err != nil {
		return nil, err
	}

	type key struct {
		itemID uuid.UUID
		custID uuid.UUID
	}
	type agg struct {
		itemID     uuid.UUID
		custID     uuid.UUID
		qty        decimal.Decimal
		amt        decimal.Decimal
		minP       decimal.Decimal
		maxP       decimal.Decimal
		lastP      decimal.Decimal
		lastDate   time.Time
		orders     map[uuid.UUID]struct{}
	}
	aggMap := make(map[key]*agg)
	itemSet := make(map[uuid.UUID]struct{})
	custSet := make(map[uuid.UUID]struct{})
	for _, r := range rows {
		if !r.Qty.IsPositive() {
			continue
		}
		k := key{itemID: r.ItemID, custID: r.CustomerID}
		a := aggMap[k]
		if a == nil {
			a = &agg{
				itemID:   r.ItemID,
				custID:   r.CustomerID,
				minP:     r.Price,
				maxP:     r.Price,
				lastP:    r.Price,
				lastDate: r.BillDate,
				orders:   make(map[uuid.UUID]struct{}),
			}
			aggMap[k] = a
		}
		a.qty = a.qty.Add(r.Qty)
		a.amt = a.amt.Add(r.Qty.Mul(r.Price))
		if r.Price.LessThan(a.minP) {
			a.minP = r.Price
		}
		if r.Price.GreaterThan(a.maxP) {
			a.maxP = r.Price
		}
		if r.BillDate.After(a.lastDate) {
			a.lastDate = r.BillDate
			a.lastP = r.Price
		}
		a.orders[r.OrderID] = struct{}{}
		itemSet[r.ItemID] = struct{}{}
		custSet[r.CustomerID] = struct{}{}
	}

	itemIDs := make([]uuid.UUID, 0, len(itemSet))
	for id := range itemSet {
		itemIDs = append(itemIDs, id)
	}
	custIDs := make([]uuid.UUID, 0, len(custSet))
	for id := range custSet {
		custIDs = append(custIDs, id)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	var custMap map[uuid.UUID]mdmapi.PartnerInfo
	if s.mdm != nil {
		if len(itemIDs) > 0 {
			itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
		}
		if len(custIDs) > 0 {
			custMap, _ = s.mdm.GetPartners(ctx, mdmapi.PartnerTypeCustomer, custIDs)
		}
	}

	out := make([]SalPriceCompareRow, 0, len(aggMap))
	for _, a := range aggMap {
		avg := decimal.Zero
		if a.qty.IsPositive() {
			avg = money.RoundPrice(a.amt.Div(a.qty))
		}
		amt := money.RoundAmount(a.amt)
		minP := money.RoundPrice(a.minP)
		maxP := money.RoundPrice(a.maxP)
		lastP := money.RoundPrice(a.lastP)
		info := itemMap[a.itemID]
		cust := custMap[a.custID]
		out = append(out, SalPriceCompareRow{
			ItemID:       a.itemID,
			ItemCode:     info.ItemCode,
			ItemName:     info.ItemName,
			Spec:         info.Spec,
			CustomerID:   a.custID,
			CustomerCode: cust.Code,
			CustomerName: cust.Name,
			OrderCount:   int64(len(a.orders)),
			TotalQty:     a.qty,
			TotalAmount:  decPtr(amt),
			AvgPrice:     decPtr(avg),
			MinPrice:     decPtr(minP),
			MaxPrice:     decPtr(maxP),
			LastPrice:    decPtr(lastP),
			LastBillDate: a.lastDate.Format("2006-01-02"),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ItemCode != out[j].ItemCode {
			return out[i].ItemCode < out[j].ItemCode
		}
		return out[i].CustomerCode < out[j].CustomerCode
	})
	mask.Apply(ctx, &out)
	return out, nil
}

// GetSalMarginAnalysis 销售毛利与业绩分析（支持实际出库净额口径 outbound_net 与订单口径 order，按客户/物料分组）。
func (s *Service) GetSalMarginAnalysis(ctx context.Context, q SalMarginAnalysisQuery) (*SalMarginAnalysisResp, error) {
	basis := strings.ToLower(strings.TrimSpace(q.Basis))
	if basis != "order" {
		basis = "outbound_net"
	}
	groupBy := strings.ToLower(strings.TrimSpace(q.GroupBy))
	if groupBy != "item" {
		groupBy = "customer"
	}

	type agg struct {
		keyID   uuid.UUID
		docs    map[uuid.UUID]struct{}
		qty     decimal.Decimal
		revenue decimal.Decimal
		cost    decimal.Decimal
	}
	aggMap := make(map[uuid.UUID]*agg)
	addRec := func(keyID, docID uuid.UUID, qty, rev, cost decimal.Decimal) {
		a := aggMap[keyID]
		if a == nil {
			a = &agg{keyID: keyID, docs: make(map[uuid.UUID]struct{})}
			aggMap[keyID] = a
		}
		a.docs[docID] = struct{}{}
		a.qty = a.qty.Add(qty)
		a.revenue = a.revenue.Add(rev)
		a.cost = a.cost.Add(cost)
	}

	if basis == "order" {
		revCol := "i.base_amount"
		if q.TaxIncluded {
			revCol = "i.base_amount_with_tax"
		}
		type ordRow struct {
			KeyID   uuid.UUID       `gorm:"column:key_id"`
			DocID   uuid.UUID       `gorm:"column:doc_id"`
			Qty     decimal.Decimal `gorm:"column:qty"`
			Rev     decimal.Decimal `gorm:"column:rev"`
		}
		keyCol := "o.customer_id"
		if groupBy == "item" {
			keyCol = "i.item_id"
		}
		db := applyDataScope(ctx, pgdb.DB(ctx).Table("sal_order_item AS i").
			Joins("JOIN sal_order AS o ON o.id = i.order_id"), "o.dept_id", "o.owner_id").
			Select(keyCol+` AS key_id, o.id AS doc_id,
				CASE WHEN o.closed THEN i.executed_qty ELSE i.qty END AS qty,
				CASE WHEN o.closed AND i.qty > 0 THEN `+revCol+` * (i.executed_qty / i.qty) ELSE `+revCol+` END AS rev`).
			Where("o.doc_status = ? AND o.deleted_at IS NULL", docstate.Approved)
		if !q.DateFrom.IsZero() {
			db = db.Where("o.bill_date >= ?", q.DateFrom)
		}
		if !q.DateTo.IsZero() {
			db = db.Where("o.bill_date <= ?", q.DateTo)
		}
		var rows []ordRow
		if err := db.Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			if !r.Qty.IsPositive() {
				continue
			}
			addRec(r.KeyID, r.DocID, r.Qty, r.Rev, decimal.Zero)
		}
	} else {
		revCol := "i.base_amount"
		if q.TaxIncluded {
			revCol = "i.base_amount_with_tax"
		}
		keyCol := "h.customer_id"
		if groupBy == "item" {
			keyCol = "i.item_id"
		}
		type outRow struct {
			KeyID uuid.UUID       `gorm:"column:key_id"`
			DocID uuid.UUID       `gorm:"column:doc_id"`
			Qty   decimal.Decimal `gorm:"column:qty"`
			Rev   decimal.Decimal `gorm:"column:rev"`
			Cost  decimal.Decimal `gorm:"column:cost"`
		}
		// 已审核出库
		outDB := pgdb.DB(ctx).Table("sal_outbound_item AS i").
			Joins("JOIN sal_outbound AS h ON h.id = i.outbound_id").
			Select(keyCol+" AS key_id, h.id AS doc_id, i.qty AS qty, "+revCol+" AS rev, i.cost_amount AS cost").
			Where("h.doc_status = ? AND h.deleted_at IS NULL", docstate.Approved)
		if s.mdm != nil {
			var err error
			outDB, err = s.mdm.ApplyWarehouseScope(ctx, outDB, "h.warehouse_id")
			if err != nil {
				return nil, err
			}
		}
		if !q.DateFrom.IsZero() {
			outDB = outDB.Where("h.bill_date >= ?", q.DateFrom)
		}
		if !q.DateTo.IsZero() {
			outDB = outDB.Where("h.bill_date <= ?", q.DateTo)
		}
		var outRows []outRow
		if err := outDB.Scan(&outRows).Error; err != nil {
			return nil, err
		}
		for _, r := range outRows {
			addRec(r.KeyID, r.DocID, r.Qty, r.Rev, r.Cost)
		}
		// 扣减已审核退货
		retDB := pgdb.DB(ctx).Table("sal_return_item AS i").
			Joins("JOIN sal_return AS h ON h.id = i.return_id").
			Select(keyCol+" AS key_id, h.id AS doc_id, i.qty AS qty, "+revCol+" AS rev, i.cost_amount AS cost").
			Where("h.doc_status = ? AND h.deleted_at IS NULL", docstate.Approved)
		if s.mdm != nil {
			var err error
			retDB, err = s.mdm.ApplyWarehouseScope(ctx, retDB, "h.warehouse_id")
			if err != nil {
				return nil, err
			}
		}
		if !q.DateFrom.IsZero() {
			retDB = retDB.Where("h.bill_date >= ?", q.DateFrom)
		}
		if !q.DateTo.IsZero() {
			retDB = retDB.Where("h.bill_date <= ?", q.DateTo)
		}
		var retRows []outRow
		if err := retDB.Scan(&retRows).Error; err != nil {
			return nil, err
		}
		for _, r := range retRows {
			addRec(r.KeyID, r.DocID, r.Qty.Neg(), r.Rev.Neg(), r.Cost.Neg())
		}
	}

	keys := make([]uuid.UUID, 0, len(aggMap))
	totalRev := decimal.Zero
	totalCost := decimal.Zero
	for k, a := range aggMap {
		keys = append(keys, k)
		totalRev = totalRev.Add(a.revenue)
		totalCost = totalCost.Add(a.cost)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	var custMap map[uuid.UUID]mdmapi.PartnerInfo
	if s.mdm != nil && len(keys) > 0 {
		if groupBy == "item" {
			itemMap, _ = s.mdm.GetItems(ctx, keys)
		} else {
			custMap, _ = s.mdm.GetPartners(ctx, mdmapi.PartnerTypeCustomer, keys)
		}
	}

	resultRows := make([]SalMarginAnalysisRow, 0, len(aggMap))
	for _, a := range aggMap {
		rev := money.RoundAmount(a.revenue)
		cost := money.RoundAmount(a.cost)
		profit := money.RoundAmount(rev.Sub(cost))
		marginRate := decimal.Zero
		if rev.IsPositive() {
			marginRate = profit.Div(rev).Mul(hundred).Round(2)
		}
		sharePct := decimal.Zero
		if totalRev.IsPositive() {
			sharePct = rev.Div(totalRev).Mul(hundred).Round(2)
		}
		var code, name string
		if groupBy == "item" {
			code = itemMap[a.keyID].ItemCode
			name = itemMap[a.keyID].ItemName
		} else {
			code = custMap[a.keyID].Code
			name = custMap[a.keyID].Name
		}
		resultRows = append(resultRows, SalMarginAnalysisRow{
			KeyID:      a.keyID,
			KeyCode:    code,
			KeyName:    name,
			DocCount:   int64(len(a.docs)),
			TotalQty:   a.qty,
			Revenue:    decPtr(rev),
			Cost:       decPtr(cost),
			Profit:     decPtr(profit),
			MarginRate: decPtr(marginRate),
			SharePct:   sharePct,
		})
	}
	sort.Slice(resultRows, func(i, j int) bool {
		return resultRows[i].SharePct.GreaterThan(resultRows[j].SharePct)
	})

	totalRevR := money.RoundAmount(totalRev)
	totalCostR := money.RoundAmount(totalCost)
	totalProfitR := money.RoundAmount(totalRevR.Sub(totalCostR))
	totalMargin := decimal.Zero
	if totalRevR.IsPositive() {
		totalMargin = totalProfitR.Div(totalRevR).Mul(hundred).Round(2)
	}
	resp := &SalMarginAnalysisResp{
		Basis:        basis,
		GroupBy:      groupBy,
		TaxIncluded:  q.TaxIncluded,
		TotalRevenue: decPtr(totalRevR),
		TotalCost:    decPtr(totalCostR),
		TotalProfit:  decPtr(totalProfitR),
		MarginRate:   decPtr(totalMargin),
		Rows:         resultRows,
	}
	mask.Apply(ctx, resp)
	return resp, nil
}
