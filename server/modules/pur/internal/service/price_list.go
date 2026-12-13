package service

import (
	"context"
	"sort"
	"strings"
	"time"

	mdmapi "base-admin/modules/mdm/api"
	purapi "base-admin/modules/pur/api"
	"base-admin/modules/pur/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"base-admin/pkg/erpkit/pricing"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ============================================================================
// 综合评分纯函数与候选供应商价格聚合
// ============================================================================

// CalcCompositeScore 计算货比三家综合推荐分（0~100，默认权重 价格60 / 交期20 / 信誉20）。
// price / minPrice 为未税单价（或同口径可比单价），leadDays / minLeadDays 为交期天数，creditScore 为供应商信誉分（0~100）。
func CalcCompositeScore(
	price, minPrice decimal.Decimal,
	leadDays, minLeadDays int,
	creditScore decimal.Decimal,
	wPrice, wLead, wCredit decimal.Decimal,
) decimal.Decimal {
	if wPrice.LessThanOrEqual(decimal.Zero) && wLead.LessThanOrEqual(decimal.Zero) && wCredit.LessThanOrEqual(decimal.Zero) {
		wPrice = defaultWeightPrice
		wLead = defaultWeightLead
		wCredit = defaultWeightCredit
	}
	wSum := wPrice.Add(wLead).Add(wCredit)
	if wSum.LessThanOrEqual(decimal.Zero) {
		return decimal.Zero
	}

	// 1. 价格分：最低价得 100，其余按 minPrice / price * 100
	priceScore := decimal.Zero
	if price.GreaterThan(decimal.Zero) && minPrice.GreaterThan(decimal.Zero) {
		priceScore = minPrice.Div(price).Mul(money.Hundred)
		if priceScore.GreaterThan(money.Hundred) {
			priceScore = money.Hundred
		}
	}

	// 2. 交期分：最短交期得 100，其余按 minLead / lead * 100
	leadScore := money.Hundred
	if leadDays > 0 {
		minLead := minLeadDays
		if minLead <= 0 {
			minLead = 1
		}
		leadScore = decimal.NewFromInt(int64(minLead)).Div(decimal.NewFromInt(int64(leadDays))).Mul(money.Hundred)
		if leadScore.GreaterThan(money.Hundred) {
			leadScore = money.Hundred
		}
	}

	// 3. 信誉分：钳制在 [0, 100]
	cScore := creditScore
	if cScore.IsNegative() {
		cScore = decimal.Zero
	}
	if cScore.GreaterThan(money.Hundred) {
		cScore = money.Hundred
	}

	weighted := priceScore.Mul(wPrice).Add(leadScore.Mul(wLead)).Add(cScore.Mul(wCredit))
	return weighted.Div(wSum).Round(2)
}

// rawCandidate 内部候选报价输入（便于纯函数聚合与单测）。
type rawCandidate struct {
	SupplierID   uuid.UUID
	SupplierCode string
	SupplierName string
	Grade        string
	CreditScore  decimal.Decimal
	PriceSource  string
	SourceBillNo string
	TaxIncluded  bool
	InputPrice   decimal.Decimal
	TaxRate      decimal.Decimal
	LeadTimeDays int
	CurrencyCode string
	QuoteDate    string
}

type candidateItemInput struct {
	ItemID      uuid.UUID
	ItemCode    string
	ItemName    string
	Spec        string
	UnitName    string
	Qty         decimal.Decimal
	RefPurPrice decimal.Decimal
	RefTaxRate  decimal.Decimal
	Candidates  []rawCandidate
}

// AggregatePriceCandidates 纯函数：对多物料的候选供应商执行价税计算、综合评分、最低/推荐标注与三套成本方案汇总。
func AggregatePriceCandidates(inputs []candidateItemInput, wPrice, wLead, wCredit decimal.Decimal) *purapi.PriceCandidatesResp {
	resp := &purapi.PriceCandidatesResp{
		Items: make([]purapi.ItemPriceCandidates, 0, len(inputs)),
	}

	var lowestAmt, lowestTax, lowestWithTax decimal.Decimal
	var recAmt, recTax, recWithTax decimal.Decimal
	var refAmt, refTax, refWithTax decimal.Decimal
	lowestCovered, recCovered, refCovered := 0, 0, 0

	for _, in := range inputs {
		itemOut := purapi.ItemPriceCandidates{
			ItemID:       in.ItemID,
			ItemCode:     in.ItemCode,
			ItemName:     in.ItemName,
			Spec:         in.Spec,
			UnitName:     in.UnitName,
			Qty:          in.Qty,
			Candidates:   make([]purapi.SupplierPriceCandidate, 0, len(in.Candidates)),
			LowestIdx:    -1,
			RecommendIdx: -1,
		}

		// 参考采购价方案（未税 + 含税）
		if in.RefPurPrice.GreaterThan(decimal.Zero) {
			refCalc, err := pricing.CalcLine(pricing.LineInput{
				Qty:     in.Qty,
				Price:   in.RefPurPrice,
				TaxRate: in.RefTaxRate,
			}, false, money.One)
			if err == nil {
				itemOut.RefPurPrice = decPtr(refCalc.Price)
				itemOut.RefAmount = decPtr(refCalc.Amount)
				itemOut.RefAmountTax = decPtr(refCalc.AmountWithTax)
				refAmt = refAmt.Add(refCalc.Amount)
				refTax = refTax.Add(refCalc.TaxAmount)
				refWithTax = refWithTax.Add(refCalc.AmountWithTax)
				refCovered++
			}
		}

		// 逐候选供应商通过 erpkit/pricing 计算未税/含税单价与小计
		type computedCand struct {
			cand   purapi.SupplierPriceCandidate
			price  decimal.Decimal
			amt    decimal.Decimal
			tax    decimal.Decimal
			amtTax decimal.Decimal
		}
		computed := make([]computedCand, 0, len(in.Candidates))
		var minPrice decimal.Decimal
		minLead := -1

		for _, rc := range in.Candidates {
			li := pricing.LineInput{
				Qty:     in.Qty,
				TaxRate: rc.TaxRate,
			}
			if rc.TaxIncluded {
				li.PriceWithTax = rc.InputPrice
			} else {
				li.Price = rc.InputPrice
			}
			calc, err := pricing.CalcLine(li, rc.TaxIncluded, money.One)
			if err != nil {
				continue
			}
			if calc.Price.GreaterThan(decimal.Zero) && (minPrice.IsZero() || calc.Price.LessThan(minPrice)) {
				minPrice = calc.Price
			}
			if rc.LeadTimeDays > 0 && (minLead < 0 || rc.LeadTimeDays < minLead) {
				minLead = rc.LeadTimeDays
			}
			computed = append(computed, computedCand{
				cand: purapi.SupplierPriceCandidate{
					SupplierID:    rc.SupplierID,
					SupplierCode:  rc.SupplierCode,
					SupplierName:  rc.SupplierName,
					Grade:         rc.Grade,
					CreditScore:   rc.CreditScore,
					PriceSource:   rc.PriceSource,
					SourceBillNo:  rc.SourceBillNo,
					Price:         decPtr(calc.Price),
					TaxRate:       calc.TaxRate,
					PriceWithTax:  decPtr(calc.PriceWithTax),
					Amount:        decPtr(calc.Amount),
					TaxAmount:     decPtr(calc.TaxAmount),
					AmountWithTax: decPtr(calc.AmountWithTax),
					LeadTimeDays:  rc.LeadTimeDays,
					CurrencyCode:  rc.CurrencyCode,
					QuoteDate:     rc.QuoteDate,
				},
				price:  calc.Price,
				amt:    calc.Amount,
				tax:    calc.TaxAmount,
				amtTax: calc.AmountWithTax,
			})
		}

		if minLead < 0 {
			minLead = 0
		}

		lowestIdx := -1
		recommendIdx := -1
		for i := range computed {
			score := CalcCompositeScore(
				computed[i].price, minPrice,
				computed[i].cand.LeadTimeDays, minLead,
				computed[i].cand.CreditScore,
				wPrice, wLead, wCredit,
			)
			computed[i].cand.CompositeScore = score

			if lowestIdx < 0 ||
				computed[i].amtTax.LessThan(computed[lowestIdx].amtTax) ||
				(computed[i].amtTax.Equal(computed[lowestIdx].amtTax) && computed[i].amt.LessThan(computed[lowestIdx].amt)) {
				lowestIdx = i
			}
			if recommendIdx < 0 ||
				score.GreaterThan(computed[recommendIdx].cand.CompositeScore) ||
				(score.Equal(computed[recommendIdx].cand.CompositeScore) && computed[i].amtTax.LessThan(computed[recommendIdx].amtTax)) {
				recommendIdx = i
			}
		}

		if lowestIdx >= 0 {
			computed[lowestIdx].cand.IsLowest = true
			itemOut.LowestIdx = lowestIdx
			lowestAmt = lowestAmt.Add(computed[lowestIdx].amt)
			lowestTax = lowestTax.Add(computed[lowestIdx].tax)
			lowestWithTax = lowestWithTax.Add(computed[lowestIdx].amtTax)
			lowestCovered++
		}
		if recommendIdx >= 0 {
			computed[recommendIdx].cand.IsRecommended = true
			itemOut.RecommendIdx = recommendIdx
			recAmt = recAmt.Add(computed[recommendIdx].amt)
			recTax = recTax.Add(computed[recommendIdx].tax)
			recWithTax = recWithTax.Add(computed[recommendIdx].amtTax)
			recCovered++
		}

		for _, c := range computed {
			itemOut.Candidates = append(itemOut.Candidates, c.cand)
		}
		resp.Items = append(resp.Items, itemOut)
	}

	resp.LowestPlan = purapi.CostPlanTotals{
		Amount:        decPtr(money.RoundAmount(lowestAmt)),
		TaxAmount:     decPtr(money.RoundAmount(lowestTax)),
		AmountWithTax: decPtr(money.RoundAmount(lowestWithTax)),
		CoveredLines:  lowestCovered,
	}
	resp.RecommendedPlan = purapi.CostPlanTotals{
		Amount:        decPtr(money.RoundAmount(recAmt)),
		TaxAmount:     decPtr(money.RoundAmount(recTax)),
		AmountWithTax: decPtr(money.RoundAmount(recWithTax)),
		CoveredLines:  recCovered,
	}
	resp.ReferenceAvgPlan = purapi.CostPlanTotals{
		Amount:        decPtr(money.RoundAmount(refAmt)),
		TaxAmount:     decPtr(money.RoundAmount(refTax)),
		AmountWithTax: decPtr(money.RoundAmount(refWithTax)),
		CoveredLines:  refCovered,
	}
	return resp
}

// PriceCandidates 批量查询物料候选供应商价格及未税/含税三套汇总方案（实现 purapi.Service）。
func (s *Service) PriceCandidates(ctx context.Context, req purapi.PriceCandidatesReq) (*purapi.PriceCandidatesResp, error) {
	if len(req.Lines) == 0 {
		resp := &purapi.PriceCandidatesResp{
			Items: []purapi.ItemPriceCandidates{},
		}
		mask.Apply(ctx, resp)
		return resp, nil
	}

	itemIDs := make([]uuid.UUID, 0, len(req.Lines))
	seenItem := make(map[uuid.UUID]struct{}, len(req.Lines))
	for _, l := range req.Lines {
		if l.ItemID == uuid.Nil {
			continue
		}
		if _, ok := seenItem[l.ItemID]; !ok {
			seenItem[l.ItemID] = struct{}{}
			itemIDs = append(itemIDs, l.ItemID)
		}
	}

	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		m, err := s.mdm.GetItems(ctx, itemIDs)
		if err != nil {
			return nil, err
		}
		itemMap = m
	}

	db := pgdb.DB(ctx)
	type plRow struct {
		SupplierID    uuid.UUID
		BillNo        string
		CurrencyCode  string
		TaxIncluded   bool
		EffectiveFrom time.Time
		EffectiveTo   *time.Time
		ItemID        uuid.UUID
		MinQty        decimal.Decimal
		Price         decimal.Decimal
		TaxRate       decimal.Decimal
		PriceWithTax  decimal.Decimal
		LeadTimeDays  int
	}
	var plRows []plRow
	if len(itemIDs) > 0 {
		if err := db.Table("pur_price_list_item AS i").
			Select("h.supplier_id, h.bill_no, h.currency_code, h.tax_included, h.effective_from, h.effective_to, i.item_id, i.min_qty, i.price, i.tax_rate, i.price_with_tax, i.lead_time_days").
			Joins("JOIN pur_price_list AS h ON h.id = i.price_list_id").
			Where("h.deleted_at IS NULL AND h.doc_status = ? AND i.item_id IN ?", docstate.Approved, itemIDs).
			Order("i.min_qty DESC, h.effective_from DESC").
			Scan(&plRows).Error; err != nil {
			return nil, err
		}
	}

	type qtRow struct {
		SupplierID   uuid.UUID
		BillNo       string
		BillDate     time.Time
		CurrencyCode string
		TaxIncluded  bool
		ValidFrom    *time.Time
		ValidTo      *time.Time
		ItemID       uuid.UUID
		Price        decimal.Decimal
		TaxRate      decimal.Decimal
		PriceWithTax decimal.Decimal
		LeadTimeDays int
	}
	var qtRows []qtRow
	if len(itemIDs) > 0 {
		if err := db.Table("pur_quote_item AS i").
			Select("h.supplier_id, h.bill_no, h.bill_date, h.currency_code, h.tax_included, h.valid_from, h.valid_to, i.item_id, i.price, i.tax_rate, i.price_with_tax, i.lead_time_days").
			Joins("JOIN pur_quote AS h ON h.id = i.quote_id").
			Where("h.deleted_at IS NULL AND h.quote_status = ? AND i.item_id IN ?", model.QuoteStatusConfirmed, itemIDs).
			Order("h.bill_date DESC, h.created_at DESC").
			Scan(&qtRows).Error; err != nil {
			return nil, err
		}
	}

	// 收集涉及到的供应商信息（跨模块经 mdm/api 获取）
	supplierCache := make(map[uuid.UUID]*mdmapi.PartnerInfo)
	loadSupplier := func(id uuid.UUID) *mdmapi.PartnerInfo {
		if p, ok := supplierCache[id]; ok {
			return p
		}
		if s.mdm == nil {
			return nil
		}
		p, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, id)
		if err != nil {
			supplierCache[id] = nil
			return nil
		}
		supplierCache[id] = p
		return p
	}

	nowDate := time.Now().Truncate(24 * time.Hour)
	inputs := make([]candidateItemInput, 0, len(req.Lines))

	for _, line := range req.Lines {
		billDate := nowDate
		if line.BillDate != nil && !line.BillDate.IsZero() {
			billDate = line.BillDate.Truncate(24 * time.Hour)
		}
		info := itemMap[line.ItemID]
		refTaxRate := s.resolveTaxRate(ctx, info.DefaultTaxRateID, defaultTaxRatePct)

		// 按供应商去重，优先级：有效价目表 > 有效报价
		bySupplier := make(map[uuid.UUID]rawCandidate)
		supplierOrder := make([]uuid.UUID, 0)

		for _, r := range plRows {
			if r.ItemID != line.ItemID {
				continue
			}
			if line.Qty.LessThan(r.MinQty) {
				continue
			}
			if billDate.Before(r.EffectiveFrom.Truncate(24 * time.Hour)) {
				continue
			}
			if r.EffectiveTo != nil && billDate.After(r.EffectiveTo.Truncate(24*time.Hour)) {
				continue
			}
			if _, exists := bySupplier[r.SupplierID]; exists {
				continue
			}
			sup := loadSupplier(r.SupplierID)
			if sup != nil && (sup.Status == mdmapi.PartnerStatusFrozen || sup.Status == mdmapi.PartnerStatusBlacklist) {
				continue
			}
			rc := rawCandidate{
				SupplierID:   r.SupplierID,
				PriceSource:  purapi.PriceSourcePriceList,
				SourceBillNo: r.BillNo,
				TaxIncluded:  r.TaxIncluded,
				InputPrice:   r.Price,
				TaxRate:      r.TaxRate,
				LeadTimeDays: r.LeadTimeDays,
				CurrencyCode: r.CurrencyCode,
				QuoteDate:    r.EffectiveFrom.Format("2006-01-02"),
			}
			if r.TaxIncluded {
				rc.InputPrice = r.PriceWithTax
			}
			if sup != nil {
				rc.SupplierCode = sup.Code
				rc.SupplierName = sup.Name
				rc.Grade = sup.Grade
				rc.CreditScore = sup.CreditScore
			}
			bySupplier[r.SupplierID] = rc
			supplierOrder = append(supplierOrder, r.SupplierID)
		}

		for _, r := range qtRows {
			if r.ItemID != line.ItemID {
				continue
			}
			if r.ValidFrom != nil && billDate.Before(r.ValidFrom.Truncate(24*time.Hour)) {
				continue
			}
			if r.ValidTo != nil && billDate.After(r.ValidTo.Truncate(24*time.Hour)) {
				continue
			}
			if _, exists := bySupplier[r.SupplierID]; exists {
				continue
			}
			sup := loadSupplier(r.SupplierID)
			if sup != nil && (sup.Status == mdmapi.PartnerStatusFrozen || sup.Status == mdmapi.PartnerStatusBlacklist) {
				continue
			}
			rc := rawCandidate{
				SupplierID:   r.SupplierID,
				PriceSource:  purapi.PriceSourceQuote,
				SourceBillNo: r.BillNo,
				TaxIncluded:  r.TaxIncluded,
				InputPrice:   r.Price,
				TaxRate:      r.TaxRate,
				LeadTimeDays: r.LeadTimeDays,
				CurrencyCode: r.CurrencyCode,
				QuoteDate:    r.BillDate.Format("2006-01-02"),
			}
			if r.TaxIncluded {
				rc.InputPrice = r.PriceWithTax
			}
			if sup != nil {
				rc.SupplierCode = sup.Code
				rc.SupplierName = sup.Name
				rc.Grade = sup.Grade
				rc.CreditScore = sup.CreditScore
			}
			bySupplier[r.SupplierID] = rc
			supplierOrder = append(supplierOrder, r.SupplierID)
		}

		cands := make([]rawCandidate, 0, len(supplierOrder))
		for _, sid := range supplierOrder {
			cands = append(cands, bySupplier[sid])
		}
		sort.SliceStable(cands, func(i, j int) bool {
			return cands[i].SupplierCode < cands[j].SupplierCode
		})

		inputs = append(inputs, candidateItemInput{
			ItemID:      line.ItemID,
			ItemCode:    info.ItemCode,
			ItemName:    info.ItemName,
			Spec:        info.Spec,
			UnitName:    info.BaseUnitName,
			Qty:         line.Qty,
			RefPurPrice: info.RefPurPrice,
			RefTaxRate:  refTaxRate,
			Candidates:  cands,
		})
	}

	wPrice, wLead, wCredit := s.getCompareWeights(ctx)
	resp := AggregatePriceCandidates(inputs, wPrice, wLead, wCredit)
	mask.Apply(ctx, resp)
	return resp, nil
}

// LookupBestPrice 严格按优先级（有效价目表 -> 有效报价 -> 物料参考采购价）为指定供应商+物料取价。
func (s *Service) LookupBestPrice(ctx context.Context, supplierID, itemID uuid.UUID, qty decimal.Decimal, billDate time.Time) (*purapi.BestPriceResult, error) {
	if itemID == uuid.Nil {
		return nil, httpx.BadRequest("itemId 不能为空")
	}
	if billDate.IsZero() {
		billDate = time.Now()
	}
	dateOnly := billDate.Truncate(24 * time.Hour)
	db := pgdb.DB(ctx)

	// 1. 有效采购价目表（doc_status = approved）
	if supplierID != uuid.Nil {
		type plHit struct {
			BillNo       string
			CurrencyCode string
			TaxIncluded  bool
			Price        decimal.Decimal
			TaxRate      decimal.Decimal
			PriceWithTax decimal.Decimal
			LeadTimeDays int
		}
		var hit plHit
		err := db.Table("pur_price_list_item AS i").
			Select("h.bill_no, h.currency_code, h.tax_included, i.price, i.tax_rate, i.price_with_tax, i.lead_time_days").
			Joins("JOIN pur_price_list AS h ON h.id = i.price_list_id").
			Where("h.deleted_at IS NULL AND h.doc_status = ? AND h.supplier_id = ? AND i.item_id = ? AND i.min_qty <= ? AND h.effective_from <= ? AND (h.effective_to IS NULL OR h.effective_to >= ?)",
				docstate.Approved, supplierID, itemID, qty, dateOnly, dateOnly).
			Order("i.min_qty DESC, h.effective_from DESC").
			Limit(1).
			Take(&hit).Error
		if err == nil {
			li := pricing.LineInput{Qty: money.One, TaxRate: hit.TaxRate}
			if hit.TaxIncluded {
				li.PriceWithTax = hit.PriceWithTax
			} else {
				li.Price = hit.Price
			}
			calc, calcErr := pricing.CalcLine(li, hit.TaxIncluded, money.One)
			if calcErr != nil {
				return nil, calcErr
			}
			return &purapi.BestPriceResult{
				PriceSource:  purapi.PriceSourcePriceList,
				SourceBillNo: hit.BillNo,
				Price:        calc.Price,
				TaxRate:      calc.TaxRate,
				PriceWithTax: calc.PriceWithTax,
				LeadTimeDays: hit.LeadTimeDays,
				CurrencyCode: hit.CurrencyCode,
			}, nil
		}
		if err != gorm.ErrRecordNotFound {
			return nil, err
		}

		// 2. 有效供应商报价（quote_status = confirmed）
		type qtHit struct {
			BillNo       string
			CurrencyCode string
			TaxIncluded  bool
			Price        decimal.Decimal
			TaxRate      decimal.Decimal
			PriceWithTax decimal.Decimal
			LeadTimeDays int
		}
		var qhit qtHit
		err = db.Table("pur_quote_item AS i").
			Select("h.bill_no, h.currency_code, h.tax_included, i.price, i.tax_rate, i.price_with_tax, i.lead_time_days").
			Joins("JOIN pur_quote AS h ON h.id = i.quote_id").
			Where("h.deleted_at IS NULL AND h.quote_status = ? AND h.supplier_id = ? AND i.item_id = ? AND (h.valid_from IS NULL OR h.valid_from <= ?) AND (h.valid_to IS NULL OR h.valid_to >= ?)",
				model.QuoteStatusConfirmed, supplierID, itemID, dateOnly, dateOnly).
			Order("h.bill_date DESC, h.created_at DESC").
			Limit(1).
			Take(&qhit).Error
		if err == nil {
			li := pricing.LineInput{Qty: money.One, TaxRate: qhit.TaxRate}
			if qhit.TaxIncluded {
				li.PriceWithTax = qhit.PriceWithTax
			} else {
				li.Price = qhit.Price
			}
			calc, calcErr := pricing.CalcLine(li, qhit.TaxIncluded, money.One)
			if calcErr != nil {
				return nil, calcErr
			}
			return &purapi.BestPriceResult{
				PriceSource:  purapi.PriceSourceQuote,
				SourceBillNo: qhit.BillNo,
				Price:        calc.Price,
				TaxRate:      calc.TaxRate,
				PriceWithTax: calc.PriceWithTax,
				LeadTimeDays: qhit.LeadTimeDays,
				CurrencyCode: qhit.CurrencyCode,
			}, nil
		}
		if err != gorm.ErrRecordNotFound {
			return nil, err
		}

		// 3. 历史采购订单价（同供应商同物料最近一次已审核 PO）
		type poHit struct {
			BillNo       string
			CurrencyCode string
			TaxIncluded  bool
			Price        decimal.Decimal
			TaxRate      decimal.Decimal
			PriceWithTax decimal.Decimal
		}
		var phit poHit
		err = db.Table("pur_order_item AS i").
			Select("h.bill_no, h.currency_code, h.tax_included, i.price, i.tax_rate, i.price_with_tax").
			Joins("JOIN pur_order AS h ON h.id = i.order_id").
			Where("h.deleted_at IS NULL AND h.doc_status = ? AND h.supplier_id = ? AND i.item_id = ?",
				docstate.Approved, supplierID, itemID).
			Order("h.bill_date DESC, h.created_at DESC").
			Limit(1).
			Take(&phit).Error
		if err == nil {
			li := pricing.LineInput{Qty: money.One, TaxRate: phit.TaxRate}
			if phit.TaxIncluded {
				li.PriceWithTax = phit.PriceWithTax
			} else {
				li.Price = phit.Price
			}
			calc, calcErr := pricing.CalcLine(li, phit.TaxIncluded, money.One)
			if calcErr != nil {
				return nil, calcErr
			}
			return &purapi.BestPriceResult{
				PriceSource:  purapi.PriceSourceLastPO,
				SourceBillNo: phit.BillNo,
				Price:        calc.Price,
				TaxRate:      calc.TaxRate,
				PriceWithTax: calc.PriceWithTax,
				CurrencyCode: phit.CurrencyCode,
			}, nil
		}
		if err != gorm.ErrRecordNotFound {
			return nil, err
		}
	}

	// 4. 物料参考采购价（mdm_item.ref_pur_price）
	if s.mdm != nil {
		items, err := s.mdm.GetItems(ctx, []uuid.UUID{itemID})
		if err != nil {
			return nil, err
		}
		if info, ok := items[itemID]; ok && info.RefPurPrice.GreaterThan(decimal.Zero) {
			taxRate := s.resolveTaxRate(ctx, info.DefaultTaxRateID, defaultTaxRatePct)
			calc, calcErr := pricing.CalcLine(pricing.LineInput{
				Qty:     money.One,
				Price:   info.RefPurPrice,
				TaxRate: taxRate,
			}, false, money.One)
			if calcErr != nil {
				return nil, calcErr
			}
			return &purapi.BestPriceResult{
				PriceSource:  purapi.PriceSourceRefPrice,
				Price:        calc.Price,
				TaxRate:      calc.TaxRate,
				PriceWithTax: calc.PriceWithTax,
				LeadTimeDays: info.LeadTimeDays,
				CurrencyCode: "CNY",
			}, nil
		}
	}

	return nil, nil
}

// ============================================================================
// 采购价目表 CRUD + 审核/反审核
// ============================================================================

type PriceListQuery struct {
	BillNo     string
	SupplierID *uuid.UUID
	DocStatus  string
	Page       int
	PageSize   int
}

type PriceListItemReq struct {
	ItemID       uuid.UUID       `json:"itemId" binding:"required"`
	UnitID       uuid.UUID       `json:"unitId"`
	MinQty       decimal.Decimal `json:"minQty"`
	Price        decimal.Decimal `json:"price"`
	TaxRate      decimal.Decimal `json:"taxRate"`
	PriceWithTax decimal.Decimal `json:"priceWithTax"`
	LeadTimeDays int             `json:"leadTimeDays"`
	Remark       string          `json:"remark"`
}

type SavePriceListReq struct {
	SupplierID    uuid.UUID          `json:"supplierId" binding:"required"`
	CurrencyCode  string             `json:"currencyCode"`
	TaxIncluded   *bool              `json:"taxIncluded"`
	EffectiveFrom time.Time          `json:"effectiveFrom"`
	EffectiveTo   *time.Time         `json:"effectiveTo"`
	Remark        string             `json:"remark"`
	Items         []PriceListItemReq `json:"items" binding:"required,min=1"`
}

type PriceListItemView struct {
	ID           uuid.UUID        `json:"id"`
	PriceListID  uuid.UUID        `json:"priceListId"`
	LineNo       int              `json:"lineNo"`
	ItemID       uuid.UUID        `json:"itemId"`
	ItemCode     string           `json:"itemCode,omitempty"`
	ItemName     string           `json:"itemName,omitempty"`
	Spec         string           `json:"spec,omitempty"`
	UnitID       uuid.UUID        `json:"unitId"`
	UnitName     string           `json:"unitName,omitempty"`
	MinQty       decimal.Decimal  `json:"minQty"`
	Price        *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate      decimal.Decimal  `json:"taxRate"`
	PriceWithTax *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LeadTimeDays int              `json:"leadTimeDays"`
	Remark       string           `json:"remark"`
}

type PriceListView struct {
	model.PurPriceList
	SupplierCode string `json:"supplierCode,omitempty"`
	SupplierName string `json:"supplierName,omitempty"`
	ItemCount    int    `json:"itemCount,omitempty"`
}

type PriceListDetailResp struct {
	PriceListView
	Items []PriceListItemView `json:"items"`
}

func (s *Service) ListPriceLists(ctx context.Context, q PriceListQuery) ([]PriceListView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.PurPriceList{})
	if q.BillNo != "" {
		db = db.Where("bill_no ILIKE ?", "%"+q.BillNo+"%")
	}
	if q.SupplierID != nil && *q.SupplierID != uuid.Nil {
		db = db.Where("supplier_id = ?", *q.SupplierID)
	}
	if q.DocStatus != "" {
		db = db.Where("doc_status = ?", q.DocStatus)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.PurPriceList
	if err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}

	out := make([]PriceListView, 0, len(rows))
	for _, r := range rows {
		v := PriceListView{PurPriceList: r}
		if s.mdm != nil {
			if sup, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, r.SupplierID); err == nil && sup != nil {
				v.SupplierCode = sup.Code
				v.SupplierName = sup.Name
			}
		}
		out = append(out, v)
	}
	mask.Apply(ctx, &out)
	return out, total, nil
}

func (s *Service) GetPriceList(ctx context.Context, id uuid.UUID) (*PriceListDetailResp, error) {
	db := pgdb.DB(ctx)
	var head model.PurPriceList
	if err := db.Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	var items []model.PurPriceListItem
	if err := db.Where("price_list_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}

	itemIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}

	resp := &PriceListDetailResp{
		PriceListView: PriceListView{
			PurPriceList: head,
			ItemCount:    len(items),
		},
		Items: make([]PriceListItemView, 0, len(items)),
	}
	if s.mdm != nil {
		if sup, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, head.SupplierID); err == nil && sup != nil {
			resp.SupplierCode = sup.Code
			resp.SupplierName = sup.Name
		}
	}
	for _, it := range items {
		info := itemMap[it.ItemID]
		resp.Items = append(resp.Items, PriceListItemView{
			ID:           it.ID,
			PriceListID:  it.PriceListID,
			LineNo:       it.LineNo,
			ItemID:       it.ItemID,
			ItemCode:     info.ItemCode,
			ItemName:     info.ItemName,
			Spec:         info.Spec,
			UnitID:       it.UnitID,
			UnitName:     info.BaseUnitName,
			MinQty:       it.MinQty,
			Price:        decPtr(it.Price),
			TaxRate:      it.TaxRate,
			PriceWithTax: decPtr(it.PriceWithTax),
			LeadTimeDays: it.LeadTimeDays,
			Remark:       it.Remark,
		})
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) buildPriceListItems(ctx context.Context, priceListID uuid.UUID, taxIncluded bool, reqs []PriceListItemReq) ([]model.PurPriceListItem, error) {
	itemIDs := make([]uuid.UUID, 0, len(reqs))
	for _, r := range reqs {
		itemIDs = append(itemIDs, r.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		m, err := s.mdm.GetItems(ctx, itemIDs)
		if err != nil {
			return nil, err
		}
		itemMap = m
	}

	items := make([]model.PurPriceListItem, 0, len(reqs))
	for i, r := range reqs {
		if r.MinQty.IsNegative() {
			return nil, httpx.BadRequest("起订量不能为负数")
		}
		unitID := r.UnitID
		if unitID == uuid.Nil {
			if info, ok := itemMap[r.ItemID]; ok {
				unitID = info.BaseUnitID
			}
		}
		calc, err := pricing.CalcLine(pricing.LineInput{
			Qty:          money.One,
			Price:        r.Price,
			PriceWithTax: r.PriceWithTax,
			TaxRate:      r.TaxRate,
		}, taxIncluded, money.One)
		if err != nil {
			return nil, httpx.BadRequest("价税计算失败: " + err.Error())
		}
		items = append(items, model.PurPriceListItem{
			ID:           pgdb.NewID(),
			PriceListID:  priceListID,
			LineNo:       i + 1,
			ItemID:       r.ItemID,
			UnitID:       unitID,
			MinQty:       r.MinQty,
			Price:        calc.Price,
			TaxRate:      calc.TaxRate,
			PriceWithTax: calc.PriceWithTax,
			LeadTimeDays: r.LeadTimeDays,
			Remark:       strings.TrimSpace(r.Remark),
		})
	}
	return items, nil
}

func (s *Service) CreatePriceList(ctx context.Context, req SavePriceListReq) (*PriceListDetailResp, error) {
	if _, err := s.validateSupplierActive(ctx, req.SupplierID); err != nil {
		return nil, err
	}
	taxIncluded := true
	if req.TaxIncluded != nil {
		taxIncluded = *req.TaxIncluded
	}
	currency := strings.TrimSpace(req.CurrencyCode)
	if currency == "" {
		currency = "CNY"
	}
	effFrom := req.EffectiveFrom
	if effFrom.IsZero() {
		effFrom = time.Now().Truncate(24 * time.Hour)
	}
	if req.EffectiveTo != nil && req.EffectiveTo.Before(effFrom) {
		return nil, httpx.BadRequest("失效日期不能早于生效日期")
	}

	var id uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		billNo, err := s.nextCode(txCtx, billtype.PurPriceList, "PPL")
		if err != nil {
			return err
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		head := model.PurPriceList{
			BaseModel: pgdb.BaseModel{
				ID:        pgdb.NewID(),
				CreatedBy: uid,
				UpdatedBy: uid,
				CreatedAt: now,
				UpdatedAt: now,
			},
			BillNo:        billNo,
			SupplierID:    req.SupplierID,
			CurrencyCode:  currency,
			TaxIncluded:   taxIncluded,
			EffectiveFrom: effFrom,
			EffectiveTo:   req.EffectiveTo,
			DocStatus:     docstate.Draft,
			Remark:        strings.TrimSpace(req.Remark),
			Version:       1,
		}
		items, err := s.buildPriceListItems(txCtx, head.ID, taxIncluded, req.Items)
		if err != nil {
			return err
		}
		db := pgdb.DB(txCtx)
		if err := db.Create(&head).Error; err != nil {
			return err
		}
		if err := db.Create(&items).Error; err != nil {
			return err
		}
		id = head.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetPriceList(ctx, id)
}

func (s *Service) UpdatePriceList(ctx context.Context, id uuid.UUID, req SavePriceListReq) (*PriceListDetailResp, error) {
	if _, err := s.validateSupplierActive(ctx, req.SupplierID); err != nil {
		return nil, err
	}
	taxIncluded := true
	if req.TaxIncluded != nil {
		taxIncluded = *req.TaxIncluded
	}
	currency := strings.TrimSpace(req.CurrencyCode)
	if currency == "" {
		currency = "CNY"
	}
	effFrom := req.EffectiveFrom
	if effFrom.IsZero() {
		effFrom = time.Now().Truncate(24 * time.Hour)
	}
	if req.EffectiveTo != nil && req.EffectiveTo.Before(effFrom) {
		return nil, httpx.BadRequest("失效日期不能早于生效日期")
	}

	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurPriceList
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return err
		}
		if !docstate.CanEdit(head.DocStatus) {
			return httpx.BadRequestKey("pur.error.doc_not_editable")
		}
		items, err := s.buildPriceListItems(txCtx, head.ID, taxIncluded, req.Items)
		if err != nil {
			return err
		}
		uid := currentUserID(txCtx)
		if err := db.Model(&head).Updates(map[string]any{
			"supplier_id":    req.SupplierID,
			"currency_code":  currency,
			"tax_included":   taxIncluded,
			"effective_from": effFrom,
			"effective_to":   req.EffectiveTo,
			"remark":         strings.TrimSpace(req.Remark),
			"updated_by":     uid,
			"updated_at":     time.Now(),
			"version":        gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if err := db.Where("price_list_id = ?", head.ID).Delete(&model.PurPriceListItem{}).Error; err != nil {
			return err
		}
		return db.Create(&items).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetPriceList(ctx, id)
}

func (s *Service) DeletePriceList(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurPriceList
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return err
		}
		if !docstate.CanDelete(head.DocStatus) {
			return httpx.BadRequestKey("pur.error.doc_not_editable")
		}
		return db.Delete(&head).Error
	})
}

func (s *Service) AuditPriceList(ctx context.Context, id uuid.UUID) (*PriceListDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurPriceList
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return err
		}
		if head.DocStatus != docstate.Draft && head.DocStatus != docstate.Pending {
			return httpx.BadRequestKey("pur.error.doc_not_auditable")
		}
		if _, err := s.validateSupplierActive(txCtx, head.SupplierID); err != nil {
			return err
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		return db.Model(&head).Updates(map[string]any{
			"doc_status":  docstate.Approved,
			"approved_by": uid,
			"approved_at": &now,
			"updated_by":  uid,
			"updated_at":  now,
			"version":     gorm.Expr("version + 1"),
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetPriceList(ctx, id)
}

func (s *Service) UnauditPriceList(ctx context.Context, id uuid.UUID) (*PriceListDetailResp, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurPriceList
		if err := db.Where("id = ?", id).First(&head).Error; err != nil {
			return err
		}
		if !docstate.CanUnaudit(head.DocStatus) {
			return httpx.BadRequestKey("pur.error.doc_not_unauditable")
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		return db.Model(&head).Updates(map[string]any{
			"doc_status":  docstate.Draft,
			"approved_by": nil,
			"approved_at": nil,
			"updated_by":  uid,
			"updated_at":  now,
			"version":     gorm.Expr("version + 1"),
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetPriceList(ctx, id)
}
