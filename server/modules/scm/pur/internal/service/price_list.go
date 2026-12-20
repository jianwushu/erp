package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mdmapi "base-admin/modules/mdm/api"
	purapi "base-admin/modules/scm/pur/api"
	"base-admin/modules/scm/pur/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/auditmeta"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"base-admin/pkg/erpkit/pricing"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 采购价目表适用范围、价格类型与生效状态枚举。
const (
	PriceScopeSupplier = "supplier"
	PriceScopeGeneral  = "general"

	PriceTypePurchase  = "purchase"
	PriceTypeOutsource = "outsource"
	PriceTypeVMI       = "vmi"

	PriceListEffPending = "pending_effective"
	PriceListEffActive  = "active"
	PriceListEffExpired = "expired"
	PriceListEffClosed  = "closed"
)

// ============================================================================
// 综合评分纯函数与候选供应商价格聚合
// ============================================================================

// CalcCompositeScore 计算货比三家综合推荐分（0~100，默认权重 价格60 / 交期20 / 信誉20）。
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

	priceScore := decimal.Zero
	if price.GreaterThan(decimal.Zero) && minPrice.GreaterThan(decimal.Zero) {
		priceScore = minPrice.Div(price).Mul(money.Hundred)
		if priceScore.GreaterThan(money.Hundred) {
			priceScore = money.Hundred
		}
	}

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

type generalPriceQuote struct {
	BillNo      string
	TaxIncluded bool
	InputPrice  decimal.Decimal
	TaxRate     decimal.Decimal
}

type candidateItemInput struct {
	ItemID       uuid.UUID
	ItemCode     string
	ItemName     string
	Spec         string
	UnitName     string
	Qty          decimal.Decimal
	RefPurPrice  decimal.Decimal
	RefTaxRate   decimal.Decimal
	GeneralQuote *generalPriceQuote
	Candidates   []rawCandidate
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

		// 参考采购价方案（仅作参考对照，不参与报价带入）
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

		// 通用价目表参考价（若命中则随行返回供计划/缺料兜底参考）
		if in.GeneralQuote != nil {
			li := pricing.LineInput{Qty: money.One, TaxRate: in.GeneralQuote.TaxRate}
			if in.GeneralQuote.TaxIncluded {
				li.PriceWithTax = in.GeneralQuote.InputPrice
			} else {
				li.Price = in.GeneralQuote.InputPrice
			}
			if gCalc, err := pricing.CalcLine(li, in.GeneralQuote.TaxIncluded, money.One); err == nil {
				itemOut.GeneralBillNo = in.GeneralQuote.BillNo
				itemOut.GeneralPrice = decPtr(gCalc.Price)
				itemOut.GeneralPriceWithTax = decPtr(gCalc.PriceWithTax)
			}
		}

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
		Scope         string
		SupplierID    *uuid.UUID
		BillNo        string
		PriceType     string
		IsDefault     bool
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
			Select("h.scope, h.supplier_id, h.bill_no, h.price_type, h.is_default, h.currency_code, h.tax_included, h.effective_from, h.effective_to, i.item_id, i.min_qty, i.price, i.tax_rate, i.price_with_tax, i.lead_time_days").
			Joins("JOIN pur_price_list AS h ON h.id = i.price_list_id").
			Where("h.deleted_at IS NULL AND h.doc_status = ? AND h.closed = false AND i.closed = false AND i.item_id IN ?", docstate.Approved, itemIDs).
			Order("h.is_default DESC, i.min_qty DESC, h.effective_from DESC, h.approved_at DESC").
			Scan(&plRows).Error; err != nil {
			return nil, err
		}
	}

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

		bySupplier := make(map[uuid.UUID]rawCandidate)
		supplierOrder := make([]uuid.UUID, 0)
		var generalQuote *generalPriceQuote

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

			// 通用价目表：不挂到具体供应商名下，作为通用参考价记录
			if r.Scope == PriceScopeGeneral || r.SupplierID == nil || *r.SupplierID == uuid.Nil {
				if generalQuote == nil {
					inp := r.Price
					if r.TaxIncluded {
						inp = r.PriceWithTax
					}
					generalQuote = &generalPriceQuote{
						BillNo:      r.BillNo,
						TaxIncluded: r.TaxIncluded,
						InputPrice:  inp,
						TaxRate:     r.TaxRate,
					}
				}
				continue
			}

			supID := *r.SupplierID
			if _, exists := bySupplier[supID]; exists {
				continue
			}
			sup := loadSupplier(supID)
			if sup != nil && (sup.Status == mdmapi.PartnerStatusFrozen || sup.Status == mdmapi.PartnerStatusBlacklist) {
				continue
			}
			rc := rawCandidate{
				SupplierID:   supID,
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
			bySupplier[supID] = rc
			supplierOrder = append(supplierOrder, supID)
		}

		cands := make([]rawCandidate, 0, len(supplierOrder))
		for _, sid := range supplierOrder {
			cands = append(cands, bySupplier[sid])
		}
		sort.SliceStable(cands, func(i, j int) bool {
			return cands[i].SupplierCode < cands[j].SupplierCode
		})

		inputs = append(inputs, candidateItemInput{
			ItemID:       line.ItemID,
			ItemCode:     info.ItemCode,
			ItemName:     info.ItemName,
			Spec:         info.Spec,
			UnitName:     info.BaseUnitName,
			Qty:          line.Qty,
			RefPurPrice:  info.RefPurPrice,
			RefTaxRate:   refTaxRate,
			GeneralQuote: generalQuote,
			Candidates:   cands,
		})
	}

	wPrice, wLead, wCredit := s.getCompareWeights(ctx)
	resp := AggregatePriceCandidates(inputs, wPrice, wLead, wCredit)
	mask.Apply(ctx, resp)
	return resp, nil
}

// ============================================================================
// 采购取价引擎（供应商价目表 -> 通用价目表 -> 历史采购订单价；不再从基础资料带入）
// ============================================================================

type priceListHitRow struct {
	BillNo       string
	Scope        string
	PriceType    string
	CurrencyCode string
	TaxIncluded  bool
	Price        decimal.Decimal
	TaxRate      decimal.Decimal
	PriceWithTax decimal.Decimal
	LeadTimeDays int
}

func buildBestPriceFromHit(hit priceListHitRow, source string) (*purapi.BestPriceResult, error) {
	li := pricing.LineInput{Qty: money.One, TaxRate: hit.TaxRate}
	if hit.TaxIncluded {
		li.PriceWithTax = hit.PriceWithTax
	} else {
		li.Price = hit.Price
	}
	calc, err := pricing.CalcLine(li, hit.TaxIncluded, money.One)
	if err != nil {
		return nil, err
	}
	return &purapi.BestPriceResult{
		PriceSource:  source,
		PriceScope:   hit.Scope,
		PriceType:    hit.PriceType,
		SourceBillNo: hit.BillNo,
		Price:        calc.Price,
		TaxRate:      calc.TaxRate,
		PriceWithTax: calc.PriceWithTax,
		LeadTimeDays: hit.LeadTimeDays,
		CurrencyCode: hit.CurrencyCode,
	}, nil
}

// LookupBestPrice 按优先级（有效供应商价目表 -> 有效通用价目表 -> 历史采购订单价）取价，不再从基础资料带入参考采购价。
func (s *Service) LookupBestPrice(ctx context.Context, supplierID, itemID uuid.UUID, qty decimal.Decimal, billDate time.Time) (*purapi.BestPriceResult, error) {
	return s.LookupBestPriceWithType(ctx, supplierID, itemID, qty, billDate, "")
}

// LookupBestPriceWithType 支持按价格类型（purchase/outsource/vmi）查询最优取价。
func (s *Service) LookupBestPriceWithType(ctx context.Context, supplierID, itemID uuid.UUID, qty decimal.Decimal, billDate time.Time, priceType string) (*purapi.BestPriceResult, error) {
	if itemID == uuid.Nil {
		return nil, httpx.BadRequest("itemId 不能为空")
	}
	if billDate.IsZero() {
		billDate = time.Now()
	}
	if qty.LessThanOrEqual(decimal.Zero) {
		qty = money.One
	}
	pt := strings.TrimSpace(priceType)
	if pt == "" {
		pt = PriceTypePurchase
	}
	dateOnly := billDate.Truncate(24 * time.Hour)
	db := pgdb.DB(ctx)

	baseQuery := func() *gorm.DB {
		return db.Table("pur_price_list_item AS i").
			Select("h.bill_no, h.scope, h.price_type, h.currency_code, h.tax_included, i.price, i.tax_rate, i.price_with_tax, i.lead_time_days").
			Joins("JOIN pur_price_list AS h ON h.id = i.price_list_id").
			Where("h.deleted_at IS NULL AND h.doc_status = ? AND h.closed = false AND i.closed = false AND h.price_type = ? AND i.item_id = ? AND i.min_qty <= ? AND h.effective_from <= ? AND (h.effective_to IS NULL OR h.effective_to >= ?)",
				docstate.Approved, pt, itemID, qty, dateOnly, dateOnly).
			Order("h.is_default DESC, i.min_qty DESC, h.effective_from DESC, h.approved_at DESC").
			Limit(1)
	}

	// 1. 有效供应商专属价目表
	if supplierID != uuid.Nil {
		var hit priceListHitRow
		err := baseQuery().
			Where("h.scope = ? AND h.supplier_id = ?", PriceScopeSupplier, supplierID).
			Take(&hit).Error
		if err == nil {
			return buildBestPriceFromHit(hit, purapi.PriceSourcePriceList)
		}
		if err != gorm.ErrRecordNotFound {
			return nil, err
		}
	}

	// 2. 有效通用价目表（不限供应商，适用于所有供应商或未定供应商场景）
	{
		var hit priceListHitRow
		err := baseQuery().
			Where("h.scope = ? AND h.supplier_id IS NULL", PriceScopeGeneral).
			Take(&hit).Error
		if err == nil {
			return buildBestPriceFromHit(hit, purapi.PriceSourceGeneralPriceList)
		}
		if err != gorm.ErrRecordNotFound {
			return nil, err
		}
	}

	// 3. 历史采购订单价（同供应商同物料最近一次已审核 PO）
	if supplierID != uuid.Nil {
		type poHit struct {
			BillNo       string
			CurrencyCode string
			TaxIncluded  bool
			Price        decimal.Decimal
			TaxRate      decimal.Decimal
			PriceWithTax decimal.Decimal
		}
		var phit poHit
		err := db.Table("pur_order_item AS i").
			Select("h.bill_no, h.currency_code, h.tax_included, i.price, i.tax_rate, i.price_with_tax").
			Joins("JOIN pur_order AS h ON h.id = i.order_id").
			Where("h.deleted_at IS NULL AND h.doc_status = ? AND h.supplier_id = ? AND i.item_id = ? AND i.closed = false",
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

	// 不再回退 mdm_item.ref_pur_price（基础资料仅作参考，不作为报价带入）
	return nil, nil
}

// BestPriceView 前端选料取价接口响应：报价来自价目表/通用价目表/历史订单，基础资料参考价仅只读返回作参考。
type BestPriceView struct {
	Matched      bool             `json:"matched"`
	PriceSource  string           `json:"priceSource"`
	PriceScope   string           `json:"priceScope,omitempty"`
	PriceType    string           `json:"priceType,omitempty"`
	SourceBillNo string           `json:"sourceBillNo,omitempty"`
	Price        *decimal.Decimal `json:"price,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TaxRate      decimal.Decimal  `json:"taxRate"`
	PriceWithTax *decimal.Decimal `json:"priceWithTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LeadTimeDays int              `json:"leadTimeDays"`
	CurrencyCode string           `json:"currencyCode"`
	RefPurPrice  *decimal.Decimal `json:"refPurPrice,omitempty" mask:"erp:field:pur_price" sens:"S2"`
}

// LookupBestPriceView 查询最优报价（供前端采购申请/订单/订单变更选料自动带入价目表报价，基础资料参考价仅作只读参考）。
func (s *Service) LookupBestPriceView(ctx context.Context, supplierID, itemID uuid.UUID, qty decimal.Decimal, billDate time.Time, priceType string) (*BestPriceView, error) {
	best, err := s.LookupBestPriceWithType(ctx, supplierID, itemID, qty, billDate, priceType)
	if err != nil {
		return nil, err
	}
	view := &BestPriceView{
		PriceSource: purapi.PriceSourceManual,
	}
	if best != nil {
		view.Matched = true
		view.PriceSource = best.PriceSource
		view.PriceScope = best.PriceScope
		view.PriceType = best.PriceType
		view.SourceBillNo = best.SourceBillNo
		view.Price = decPtr(best.Price)
		view.TaxRate = best.TaxRate
		view.PriceWithTax = decPtr(best.PriceWithTax)
		view.LeadTimeDays = best.LeadTimeDays
		view.CurrencyCode = best.CurrencyCode
	}
	if s.mdm != nil {
		if items, err := s.mdm.GetItems(ctx, []uuid.UUID{itemID}); err == nil {
			if info, ok := items[itemID]; ok && info.RefPurPrice.GreaterThan(decimal.Zero) {
				view.RefPurPrice = decPtr(info.RefPurPrice)
			}
		}
	}
	mask.Apply(ctx, view)
	return view, nil
}

// ============================================================================
// 采购价目表 CRUD + 审核 + 手动截止（已移除反审核）
// ============================================================================

type PriceListQuery struct {
	BillNo        string
	Scope         string
	PriceType     string
	SupplierID    *uuid.UUID
	DocStatus     string
	Status        string
	EffectiveDate *time.Time
	OnlyEffective bool
	Page          int
	PageSize      int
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
	Name           string             `json:"name"`
	Scope          string             `json:"scope"`
	SupplierID     *uuid.UUID         `json:"supplierId"`
	PriceType      string             `json:"priceType"`
	IsDefault      bool               `json:"isDefault"`
	CurrencyCode   string             `json:"currencyCode"`
	TaxIncluded    *bool              `json:"taxIncluded"`
	EffectiveFrom  time.Time          `json:"effectiveFrom"`
	EffectiveTo    *time.Time         `json:"effectiveTo"`
	ReplacedFromID *uuid.UUID         `json:"replacedFromId"`
	Remark         string             `json:"remark"`
	Items          []PriceListItemReq `json:"items" binding:"required,min=1"`
}

type ClosePriceListReq struct {
	EffectiveTo *time.Time `json:"effectiveTo"`
	Immediate   *bool      `json:"immediate"`
	Reason      string     `json:"reason"`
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
	Closed       bool             `json:"closed"`
	ChangeStatus string           `json:"changeStatus"`
	ChangeBillNo string           `json:"changeBillNo,omitempty"`
	ChangeSeq    int              `json:"changeSeq,omitempty"`
	ChangeAt     *time.Time       `json:"changeAt,omitempty"`
	ChangeCount  int              `json:"changeCount"`
	Remark       string           `json:"remark"`
}

type PriceListView struct {
	model.PurPriceList
	Status             string `json:"status"`
	StatusLabel        string `json:"statusLabel"`
	StatusTag          string `json:"statusTag"`
	SupplierCode       string `json:"supplierCode,omitempty"`
	SupplierName       string `json:"supplierName,omitempty"`
	ReplacedFromBillNo string `json:"replacedFromBillNo,omitempty"`
	EffectiveStatus    string `json:"effectiveStatus,omitempty"`
	ItemCount          int    `json:"itemCount,omitempty"`
	Changed            bool   `json:"changed"`
	LastChangeBillNo   string `json:"lastChangeBillNo,omitempty"`
	LastChangeType     string `json:"lastChangeType,omitempty"`
}

type PriceListDetailResp struct {
	PriceListView
	auditmeta.Names
	Items []PriceListItemView `json:"items"`
}

// CalcPriceListEffectiveStatus 计算已审核采购价目表的时效状态（生效中/待生效/已到期/已截止）。
func CalcPriceListEffectiveStatus(docStatus string, closed bool, effFrom time.Time, effTo *time.Time, today time.Time) string {
	if docStatus != docstate.Approved {
		return ""
	}
	if closed {
		return PriceListEffClosed
	}
	from := effFrom.Truncate(24 * time.Hour)
	if today.Before(from) {
		return PriceListEffPending
	}
	if effTo != nil && today.After(effTo.Truncate(24*time.Hour)) {
		return PriceListEffExpired
	}
	return PriceListEffActive
}

func calcPriceListEffectiveStatus(docStatus string, closed bool, effFrom time.Time, effTo *time.Time, today time.Time) string {
	return CalcPriceListEffectiveStatus(docStatus, closed, effFrom, effTo, today)
}

func normalizePriceListScopeAndType(scope string, supplierID *uuid.UUID, priceType string) (string, *uuid.UUID, string, error) {
	sc := strings.TrimSpace(scope)
	if sc == "" {
		if supplierID == nil || *supplierID == uuid.Nil {
			sc = PriceScopeGeneral
		} else {
			sc = PriceScopeSupplier
		}
	}
	switch sc {
	case PriceScopeGeneral:
		if supplierID != nil && *supplierID != uuid.Nil {
			return "", nil, "", httpx.BadRequest("通用价目表不能绑定供应商")
		}
		supplierID = nil
	case PriceScopeSupplier:
		if supplierID == nil || *supplierID == uuid.Nil {
			return "", nil, "", httpx.BadRequest("供应商价目表必须指定供应商")
		}
	default:
		return "", nil, "", httpx.BadRequest("适用范围仅支持 supplier / general")
	}

	pt := strings.TrimSpace(priceType)
	if pt == "" {
		pt = PriceTypePurchase
	}
	switch pt {
	case PriceTypePurchase, PriceTypeOutsource, PriceTypeVMI:
	default:
		return "", nil, "", httpx.BadRequest("价格类型仅支持 purchase / outsource / vmi")
	}
	return sc, supplierID, pt, nil
}

func loadPriceListBillNoMap(ctx context.Context, ids []uuid.UUID) map[uuid.UUID]string {
	out := make(map[uuid.UUID]string, len(ids))
	if len(ids) == 0 {
		return out
	}
	var rows []struct {
		ID     uuid.UUID `gorm:"column:id"`
		BillNo string    `gorm:"column:bill_no"`
	}
	if err := pgdb.DB(ctx).Model(&model.PurPriceList{}).
		Select("id, bill_no").
		Where("id IN ?", ids).
		Scan(&rows).Error; err == nil {
		for _, r := range rows {
			out[r.ID] = r.BillNo
		}
	}
	return out
}

func loadPriceListItemCounts(ctx context.Context, ids []uuid.UUID) map[uuid.UUID]int {
	out := make(map[uuid.UUID]int, len(ids))
	if len(ids) == 0 {
		return out
	}
	var rows []struct {
		PriceListID uuid.UUID `gorm:"column:price_list_id"`
		Cnt         int       `gorm:"column:cnt"`
	}
	if err := pgdb.DB(ctx).Model(&model.PurPriceListItem{}).
		Select("price_list_id, COUNT(*) AS cnt").
		Where("price_list_id IN ? AND closed = false", ids).
		Group("price_list_id").
		Scan(&rows).Error; err == nil {
		for _, r := range rows {
			out[r.PriceListID] = r.Cnt
		}
	}
	return out
}

func (s *Service) ListPriceLists(ctx context.Context, q PriceListQuery) ([]PriceListView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.PurPriceList{})
	if kw := strings.TrimSpace(q.BillNo); kw != "" {
		db = db.Where("bill_no ILIKE ? OR name ILIKE ?", "%"+kw+"%", "%"+kw+"%")
	}
	if sc := strings.TrimSpace(q.Scope); sc != "" {
		db = db.Where("scope = ?", sc)
	}
	if pt := strings.TrimSpace(q.PriceType); pt != "" {
		db = db.Where("price_type = ?", pt)
	}
	if q.SupplierID != nil && *q.SupplierID != uuid.Nil {
		db = db.Where("supplier_id = ?", *q.SupplierID)
	}
	if q.DocStatus != "" {
		db = db.Where("doc_status = ?", q.DocStatus)
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		cond, err := docstate.FilterCond(billtype.PurPriceList, docstate.Status(st))
		if err != nil {
			return nil, 0, httpx.BadRequest(err.Error())
		}
		db = db.Where(cond)
	}
	today := time.Now().Truncate(24 * time.Hour)
	if q.EffectiveDate != nil && !q.EffectiveDate.IsZero() {
		d := q.EffectiveDate.Truncate(24 * time.Hour)
		db = db.Where("effective_from <= ? AND (effective_to IS NULL OR effective_to >= ?)", d, d)
	}
	if q.OnlyEffective {
		db = db.Where("doc_status = ? AND closed = false AND effective_from <= ? AND (effective_to IS NULL OR effective_to >= ?)",
			docstate.Approved, today, today)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.PurPriceList
	if err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}

	ids := make([]uuid.UUID, 0, len(rows))
	replacedIDs := make([]uuid.UUID, 0)
	supplierIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
		if r.ReplacedFromID != nil && *r.ReplacedFromID != uuid.Nil {
			replacedIDs = append(replacedIDs, *r.ReplacedFromID)
		}
		if r.SupplierID != nil && *r.SupplierID != uuid.Nil {
			supplierIDs = append(supplierIDs, *r.SupplierID)
		}
	}
	replacedMap := loadPriceListBillNoMap(ctx, replacedIDs)
	itemCounts := loadPriceListItemCounts(ctx, ids)
	changeFlags, err := loadPriceListChangeFlags(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	supMap := s.prefetchSuppliers(ctx, supplierIDs)

	out := make([]PriceListView, 0, len(rows))
	for _, r := range rows {
		proj := docstate.Project(billtype.PurPriceList, docstate.Facts{
			DocStatus: r.DocStatus,
			Closed:    r.Closed,
		})
		v := PriceListView{
			PurPriceList:    r,
			Status:          string(proj.Status),
			StatusLabel:     proj.Label,
			StatusTag:       proj.Tag,
			EffectiveStatus: calcPriceListEffectiveStatus(r.DocStatus, r.Closed, r.EffectiveFrom, r.EffectiveTo, today),
			ItemCount:       itemCounts[r.ID],
		}
		if r.ReplacedFromID != nil {
			v.ReplacedFromBillNo = replacedMap[*r.ReplacedFromID]
		}
		if f, ok := changeFlags[r.ID]; ok {
			v.Changed = true
			v.LastChangeBillNo = f.BillNo
			v.LastChangeType = f.Status
		}
		if r.SupplierID != nil && *r.SupplierID != uuid.Nil {
			if sup, ok := supMap[*r.SupplierID]; ok {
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
	lineIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ItemID)
		lineIDs = append(lineIDs, it.ID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	changeMap, err := loadPriceListLineChanges(ctx, lineIDs)
	if err != nil {
		return nil, err
	}

	today := time.Now().Truncate(24 * time.Hour)
	proj := docstate.Project(billtype.PurPriceList, docstate.Facts{
		DocStatus: head.DocStatus,
		Closed:    head.Closed,
	})
	resp := &PriceListDetailResp{
		PriceListView: PriceListView{
			PurPriceList:    head,
			Status:          string(proj.Status),
			StatusLabel:     proj.Label,
			StatusTag:       proj.Tag,
			EffectiveStatus: calcPriceListEffectiveStatus(head.DocStatus, head.Closed, head.EffectiveFrom, head.EffectiveTo, today),
			ItemCount:       len(items),
		},
		Names: auditmeta.ResolveNames(ctx, nil, head.CreatedBy, head.UpdatedBy, head.ApprovedBy),
		Items: make([]PriceListItemView, 0, len(items)),
	}
	if head.ReplacedFromID != nil && *head.ReplacedFromID != uuid.Nil {
		resp.ReplacedFromBillNo = loadPriceListBillNoMap(ctx, []uuid.UUID{*head.ReplacedFromID})[*head.ReplacedFromID]
	}
	if head.SupplierID != nil && *head.SupplierID != uuid.Nil && s.mdm != nil {
		if sup, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, *head.SupplierID); err == nil && sup != nil {
			resp.SupplierCode = sup.Code
			resp.SupplierName = sup.Name
		}
	}
	for _, it := range items {
		info := itemMap[it.ItemID]
		summary := summarizeLineChanges(changeMap[it.ID])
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
			Closed:       it.Closed,
			ChangeStatus: summary.Status,
			ChangeBillNo: summary.BillNo,
			ChangeSeq:    summary.Seq,
			ChangeAt:     summary.ChangeAt,
			ChangeCount:  summary.Count,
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

	seenTier := make(map[string]struct{}, len(reqs))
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
		tierKey := fmt.Sprintf("%s|%s|%s", r.ItemID.String(), unitID.String(), r.MinQty.String())
		if _, dup := seenTier[tierKey]; dup {
			return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行同一物料存在重复的起订量阶梯 (%s)", i+1, r.MinQty.String()))
		}
		seenTier[tierKey] = struct{}{}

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
			Closed:       false,
			Remark:       strings.TrimSpace(r.Remark),
		})
	}
	return items, nil
}

func (s *Service) validateReplacedFrom(ctx context.Context, selfID uuid.UUID, replacedFromID *uuid.UUID) error {
	if replacedFromID == nil || *replacedFromID == uuid.Nil {
		return nil
	}
	if selfID != uuid.Nil && *replacedFromID == selfID {
		return httpx.BadRequest("来源旧价目表不能指向自身")
	}
	var old model.PurPriceList
	if err := pgdb.DB(ctx).Where("id = ?", *replacedFromID).First(&old).Error; err != nil {
		return httpx.NotFound("来源旧价目表不存在")
	}
	if old.DocStatus != docstate.Approved {
		return httpx.BadRequest("仅已审核的旧价目表允许作为到期替换来源")
	}
	return nil
}

func (s *Service) CreatePriceList(ctx context.Context, req SavePriceListReq) (*PriceListDetailResp, error) {
	scope, supplierID, priceType, err := normalizePriceListScopeAndType(req.Scope, req.SupplierID, req.PriceType)
	if err != nil {
		return nil, err
	}
	if scope == PriceScopeSupplier {
		if _, err := s.validateSupplierActive(ctx, *supplierID); err != nil {
			return nil, err
		}
	}
	if err := s.validateReplacedFrom(ctx, uuid.Nil, req.ReplacedFromID); err != nil {
		return nil, err
	}

	taxIncluded := true
	if req.TaxIncluded != nil {
		taxIncluded = *req.TaxIncluded
	}
	currency := strings.ToUpper(strings.TrimSpace(req.CurrencyCode))
	if currency == "" {
		currency = "CNY"
	}
	effFrom := req.EffectiveFrom
	if effFrom.IsZero() {
		effFrom = time.Now().Truncate(24 * time.Hour)
	} else {
		effFrom = effFrom.Truncate(24 * time.Hour)
	}
	var effTo *time.Time
	if req.EffectiveTo != nil && !req.EffectiveTo.IsZero() {
		t := req.EffectiveTo.Truncate(24 * time.Hour)
		if t.Before(effFrom) {
			return nil, httpx.BadRequest("失效日期不能早于生效日期")
		}
		effTo = &t
	}

	var id uuid.UUID
	err = s.inTx(ctx, func(txCtx context.Context) error {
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
			BillNo:         billNo,
			Name:           strings.TrimSpace(req.Name),
			Scope:          scope,
			SupplierID:     supplierID,
			PriceType:      priceType,
			IsDefault:      req.IsDefault,
			CurrencyCode:   currency,
			TaxIncluded:    taxIncluded,
			EffectiveFrom:  effFrom,
			EffectiveTo:    effTo,
			DocStatus:      docstate.Draft,
			ReplacedFromID: req.ReplacedFromID,
			Remark:         strings.TrimSpace(req.Remark),
			Version:        1,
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
	scope, supplierID, priceType, err := normalizePriceListScopeAndType(req.Scope, req.SupplierID, req.PriceType)
	if err != nil {
		return nil, err
	}
	if scope == PriceScopeSupplier {
		if _, err := s.validateSupplierActive(ctx, *supplierID); err != nil {
			return nil, err
		}
	}
	if err := s.validateReplacedFrom(ctx, id, req.ReplacedFromID); err != nil {
		return nil, err
	}

	taxIncluded := true
	if req.TaxIncluded != nil {
		taxIncluded = *req.TaxIncluded
	}
	currency := strings.ToUpper(strings.TrimSpace(req.CurrencyCode))
	if currency == "" {
		currency = "CNY"
	}
	effFrom := req.EffectiveFrom
	if effFrom.IsZero() {
		effFrom = time.Now().Truncate(24 * time.Hour)
	} else {
		effFrom = effFrom.Truncate(24 * time.Hour)
	}
	var effTo *time.Time
	if req.EffectiveTo != nil && !req.EffectiveTo.IsZero() {
		t := req.EffectiveTo.Truncate(24 * time.Hour)
		if t.Before(effFrom) {
			return nil, httpx.BadRequest("失效日期不能早于生效日期")
		}
		effTo = &t
	}

	err = s.inTx(ctx, func(txCtx context.Context) error {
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
			"name":             strings.TrimSpace(req.Name),
			"scope":            scope,
			"supplier_id":      supplierID,
			"price_type":       priceType,
			"is_default":       req.IsDefault,
			"currency_code":    currency,
			"tax_included":     taxIncluded,
			"effective_from":   effFrom,
			"effective_to":     effTo,
			"replaced_from_id": req.ReplacedFromID,
			"remark":           strings.TrimSpace(req.Remark),
			"updated_by":       uid,
			"updated_at":       time.Now(),
			"version":          gorm.Expr("version + 1"),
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
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.PurPriceList, id); err != nil {
				return err
			}
		}
		return db.Delete(&head).Error
	})
}

// SubmitPriceList 提交采购价目表审批：命中启用审批流则进入 pending，否则同事务直审。
func (s *Service) SubmitPriceList(ctx context.Context, id uuid.UUID, comment string) (*PriceListDetailResp, error) {
	if s.bill == nil {
		return nil, httpx.Internal("单据中台未就绪，无法提交审批", nil)
	}
	if _, err := s.bill.Submit(ctx, billapi.ActionReq{
		BillType: billtype.PurPriceList,
		BillID:   id,
		Comment:  comment,
	}); err != nil {
		return nil, err
	}
	return s.GetPriceList(ctx, id)
}

// ClosePriceList 手动截止已审核采购价目表（不回退草稿，保留已审核历史；支持立即终止或指定截止日期）。
func (s *Service) ClosePriceList(ctx context.Context, id uuid.UUID, req ClosePriceListReq) (*PriceListDetailResp, error) {
	immediate := true
	if req.Immediate != nil {
		immediate = *req.Immediate
	}
	if !immediate && (req.EffectiveTo == nil || req.EffectiveTo.IsZero()) {
		return nil, httpx.BadRequest("指定截止日期模式下，截止日期不能为空")
	}

	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var head model.PurPriceList
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&head).Error; err != nil {
			return purStateErr(err)
		}
		if head.DocStatus != docstate.Approved {
			return httpx.BadRequest("仅已审核的采购价目表允许截止")
		}
		if head.Closed {
			return httpx.BadRequest("该采购价目表已截止")
		}

		today := time.Now().Truncate(24 * time.Hour)
		now := time.Now()
		uid := currentUserID(txCtx)
		reason := strings.TrimSpace(req.Reason)

		upd := map[string]any{
			"updated_by": uid,
			"updated_at": now,
			"version":    gorm.Expr("version + 1"),
		}
		var newEffTo *time.Time
		if req.EffectiveTo != nil && !req.EffectiveTo.IsZero() {
			t := req.EffectiveTo.Truncate(24 * time.Hour)
			if t.Before(head.EffectiveFrom.Truncate(24 * time.Hour)) {
				return httpx.BadRequest("截止日期不能早于生效日期")
			}
			newEffTo = &t
			upd["effective_to"] = newEffTo
		}

		if immediate {
			upd["closed"] = true
			upd["closed_by"] = uid
			upd["closed_at"] = &now
			upd["close_reason"] = reason
			if newEffTo == nil && (head.EffectiveTo == nil || head.EffectiveTo.Truncate(24*time.Hour).After(today)) {
				if !today.Before(head.EffectiveFrom.Truncate(24 * time.Hour)) {
					upd["effective_to"] = &today
				}
			}
		} else if reason != "" {
			upd["close_reason"] = reason
		}

		if err := db.Model(&model.PurPriceList{}).Where("id = ?", head.ID).Updates(upd).Error; err != nil {
			return err
		}

		if s.bill != nil {
			comment := reason
			if comment == "" {
				if immediate {
					comment = "手动立即截止价目表"
				} else if newEffTo != nil {
					comment = "手动设置价目表截止日期为 " + newEffTo.Format("2006-01-02")
				}
			}
			if err := s.bill.LogAction(txCtx, billapi.DocLogInput{
				BillType:      billtype.PurPriceList,
				BillID:        head.ID,
				BillNo:        head.BillNo,
				Action:        docstate.ActionClose,
				FromStatus:    head.DocStatus,
				ToStatus:      head.DocStatus,
				SourceChannel: docstate.ChannelManual,
				Comment:       comment,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetPriceList(ctx, id)
}

// beforePriceListSubmit 提交/审核前校验供应商价目表的供应商仍为可用状态，且存在有效明细。
func (s *Service) beforePriceListSubmit(ctx context.Context, id uuid.UUID) error {
	var head model.PurPriceList
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&head).Error; err != nil {
		return purStateErr(err)
	}
	if head.Scope == PriceScopeSupplier || (head.SupplierID != nil && *head.SupplierID != uuid.Nil) {
		if head.SupplierID == nil || *head.SupplierID == uuid.Nil {
			return httpx.BadRequest("供应商价目表缺少供应商")
		}
		if _, err := s.validateSupplierActive(ctx, *head.SupplierID); err != nil {
			return err
		}
	}
	return nil
}

// onPriceListApprove 采购价目表审核生效：
// 1. 若勾选默认价目表，自动取消同适用范围/同供应商/同价格类型/同币种其他有效价目表的默认标记；
// 2. 若由旧价目表到期替换生成（replaced_from_id），写入 TraceOnly 追溯关系（不自动修改旧表截止日期，由人工手动截止）。
func (s *Service) onPriceListApprove(txCtx context.Context, id uuid.UUID) error {
	db := pgdb.DB(txCtx)
	var head model.PurPriceList
	if err := db.Where("id = ?", id).First(&head).Error; err != nil {
		return purStateErr(err)
	}
	if head.IsDefault {
		q := db.Model(&model.PurPriceList{}).
			Where("id <> ? AND scope = ? AND price_type = ? AND currency_code = ? AND doc_status = ? AND closed = false AND is_default = true",
				head.ID, head.Scope, head.PriceType, head.CurrencyCode, docstate.Approved)
		if head.Scope == PriceScopeSupplier && head.SupplierID != nil {
			q = q.Where("supplier_id = ?", *head.SupplierID)
		} else {
			q = q.Where("supplier_id IS NULL")
		}
		if err := q.Update("is_default", false).Error; err != nil {
			return err
		}
	}
	if s.bill != nil && head.ReplacedFromID != nil && *head.ReplacedFromID != uuid.Nil {
		links := []billapi.LinkInput{
			{
				SrcType:   billtype.PurPriceList,
				SrcID:     *head.ReplacedFromID,
				SrcLineID: *head.ReplacedFromID,
				TgtLineID: head.ID,
				Qty:       decimal.Zero,
				RuleCode:  "pur_price_list_replace",
				TraceOnly: true,
			},
		}
		if err := s.bill.Link(txCtx, billtype.PurPriceList, head.ID, docstate.Approved, links); err != nil {
			return err
		}
	}
	return nil
}

// ImportPriceListItems 向指定可编辑态采购价目表导入子项行项目。
// mergeMode: "upsert"（默认，按物料+单位+起订量覆盖更新并追加）| "append"（仅追加）| "replace"（清空重导）。
func (s *Service) ImportPriceListItems(ctx context.Context, priceListID uuid.UUID, mergeMode string, reqs []PriceListItemReq) error {
	if priceListID == uuid.Nil {
		return httpx.BadRequest("目标采购价目表 ID 不能为空")
	}
	if len(reqs) == 0 {
		return httpx.BadRequest("导入明细不能为空")
	}
	mode := strings.ToLower(strings.TrimSpace(mergeMode))
	if mode == "" {
		mode = "upsert"
	}
	if mode != "upsert" && mode != "append" && mode != "replace" {
		return httpx.BadRequest("不支持的导入合并模式，仅支持 upsert / append / replace")
	}

	return s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var pl model.PurPriceList
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", priceListID).First(&pl).Error; err != nil {
			return httpx.NotFound("采购价目表不存在")
		}
		if !docstate.CanEdit(pl.DocStatus) {
			return httpx.BadRequest("仅草稿或驳回状态的采购价目表允许导入子项明细")
		}

		// 补齐单位与精确价税换算
		itemIDs := make([]uuid.UUID, 0, len(reqs))
		for _, r := range reqs {
			itemIDs = append(itemIDs, r.ItemID)
		}
		var itemMap map[uuid.UUID]mdmapi.ItemInfo
		if s.mdm != nil && len(itemIDs) > 0 {
			m, err := s.mdm.GetItems(txCtx, itemIDs)
			if err != nil {
				return err
			}
			itemMap = m
		}

		var existing []model.PurPriceListItem
		if err := db.Where("price_list_id = ?", pl.ID).Order("line_no ASC").Find(&existing).Error; err != nil {
			return err
		}

		if mode == "replace" {
			if err := db.Where("price_list_id = ?", pl.ID).Delete(&model.PurPriceListItem{}).Error; err != nil {
				return err
			}
			existing = nil
		}

		tierKeyOf := func(itemID, unitID uuid.UUID, minQty decimal.Decimal) string {
			return fmt.Sprintf("%s|%s|%s", itemID.String(), unitID.String(), minQty.String())
		}
		existMap := make(map[string]*model.PurPriceListItem, len(existing))
		maxLineNo := 0
		for i := range existing {
			if existing[i].LineNo > maxLineNo {
				maxLineNo = existing[i].LineNo
			}
			if !existing[i].Closed {
				existMap[tierKeyOf(existing[i].ItemID, existing[i].UnitID, existing[i].MinQty)] = &existing[i]
			}
		}

		seenInBatch := make(map[string]struct{}, len(reqs))
		toCreate := make([]model.PurPriceListItem, 0, len(reqs))
		toUpdate := make([]*model.PurPriceListItem, 0)

		for i, r := range reqs {
			if r.MinQty.IsNegative() {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行起订量不能为负数", i+1))
			}
			unitID := r.UnitID
			if unitID == uuid.Nil {
				if info, ok := itemMap[r.ItemID]; ok {
					unitID = info.BaseUnitID
				}
			}
			if unitID == uuid.Nil {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行缺少计量单位", i+1))
			}
			tk := tierKeyOf(r.ItemID, unitID, r.MinQty)
			if _, dup := seenInBatch[tk]; dup {
				return httpx.BadRequest(fmt.Sprintf("导入文件中第 %d 行存在重复的物料起订量阶梯 (%s)", i+1, r.MinQty.String()))
			}
			seenInBatch[tk] = struct{}{}

			taxIncl := pl.TaxIncluded
			if taxIncl && !r.PriceWithTax.IsPositive() && r.Price.IsPositive() {
				taxIncl = false
			} else if !taxIncl && !r.Price.IsPositive() && r.PriceWithTax.IsPositive() {
				taxIncl = true
			}
			calc, err := pricing.CalcLine(pricing.LineInput{
				Qty:          money.One,
				Price:        r.Price,
				PriceWithTax: r.PriceWithTax,
				TaxRate:      r.TaxRate,
			}, taxIncl, money.One)
			if err != nil {
				return httpx.BadRequest(fmt.Sprintf("第 %d 行价税计算失败: %s", i+1, err.Error()))
			}
			leadDays := r.LeadTimeDays
			if leadDays < 0 {
				leadDays = 0
			}

			if old, exists := existMap[tk]; exists {
				if mode == "append" {
					return httpx.BadRequest(fmt.Sprintf("第 %d 行与价目表已有物料起订量阶梯重复（append 模式不允许覆盖）", i+1))
				}
				old.Price = calc.Price
				old.TaxRate = calc.TaxRate
				old.PriceWithTax = calc.PriceWithTax
				old.LeadTimeDays = leadDays
				old.Remark = strings.TrimSpace(r.Remark)
				toUpdate = append(toUpdate, old)
				continue
			}

			maxLineNo++
			toCreate = append(toCreate, model.PurPriceListItem{
				ID:           pgdb.NewID(),
				PriceListID:  pl.ID,
				LineNo:       maxLineNo,
				ItemID:       r.ItemID,
				UnitID:       unitID,
				MinQty:       r.MinQty,
				Price:        calc.Price,
				TaxRate:      calc.TaxRate,
				PriceWithTax: calc.PriceWithTax,
				LeadTimeDays: leadDays,
				Closed:       false,
				Remark:       strings.TrimSpace(r.Remark),
			})
		}

		for _, u := range toUpdate {
			if err := db.Save(u).Error; err != nil {
				return err
			}
		}
		if len(toCreate) > 0 {
			if err := db.Create(&toCreate).Error; err != nil {
				return err
			}
		}

		uid := currentUserID(txCtx)
		return db.Model(&model.PurPriceList{}).Where("id = ?", pl.ID).Updates(map[string]any{
			"updated_by": uid,
			"updated_at": time.Now(),
			"version":    gorm.Expr("version + 1"),
		}).Error
	})
}
