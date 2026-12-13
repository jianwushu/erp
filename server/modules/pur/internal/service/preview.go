package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	invapi "base-admin/modules/inv/api"
	mdmapi "base-admin/modules/mdm/api"
	purapi "base-admin/modules/pur/api"
	"base-admin/modules/pur/model"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"base-admin/pkg/erpkit/pricing"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ============================================================================
// 采购任务动态预览引擎（POST /api/v1/pur/preview，纯读、批量 IN 查询、无落库）
// ============================================================================

var priceSpikeThresholdPct = decimal.NewFromInt(5)

// Preview 计算采购任务动态预览并按当前用户权限脱敏（实现 purapi.Service）。
func (s *Service) Preview(ctx context.Context, req purapi.PreviewReq) (*purapi.PreviewResp, error) {
	resp, err := s.computePreviewRaw(ctx, req)
	if err != nil {
		return nil, err
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

// computePreviewRaw 内部未脱敏计算，供 Preview 接口与 PO 审核固化快照复用。
func (s *Service) computePreviewRaw(ctx context.Context, req purapi.PreviewReq) (*purapi.PreviewResp, error) {
	resp := &purapi.PreviewResp{
		TotalAmount:  decPtr(decimal.Zero),
		TotalTax:     decPtr(decimal.Zero),
		TotalWithTax: decPtr(decimal.Zero),
		ExtraFee:     decPtr(money.RoundAmount(req.ExtraFee)),
		Lines:        make([]purapi.PreviewLineResp, 0, len(req.Lines)),
		Alerts:       make([]purapi.PreviewAlert, 0),
	}
	if len(req.Lines) == 0 {
		return resp, nil
	}

	billDate := time.Now().Truncate(24 * time.Hour)
	if req.BillDate != nil && !req.BillDate.IsZero() {
		billDate = req.BillDate.Truncate(24 * time.Hour)
	}
	_, exchangeRate := s.resolveExchangeRate(ctx, req.CurrencyCode, req.ExchangeRate)

	// 1. 收集唯一 itemIDs & warehouseIDs（单次 IN 查询防 N+1）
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
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}

	// 2. 批量查近 90 天已审核采购订单加权均价 & 当前有效最低报价/价目表未税单价
	avg90Map, lowestQuoteMap := s.loadPreviewPriceRefs(ctx, itemIDs, billDate)

	// 4. 批量查当前库存可用量与已有在途（经 inv.QueryAvailable）
	availByItem := make(map[uuid.UUID]decimal.Decimal)
	transitByItem := make(map[uuid.UUID]decimal.Decimal)
	if s.inv != nil && len(itemIDs) > 0 {
		var whIDs []uuid.UUID
		if req.WarehouseID != nil && *req.WarehouseID != uuid.Nil {
			whIDs = []uuid.UUID{*req.WarehouseID}
		}
		if summaries, err := s.inv.QueryAvailable(ctx, invapi.AvailableFilter{
			WarehouseIDs:        whIDs,
			ItemIDs:             itemIDs,
			IncludeSupplyDemand: true,
		}); err == nil {
			for _, sm := range summaries {
				availByItem[sm.ItemID] = availByItem[sm.ItemID].Add(sm.AvailableQty)
				transitByItem[sm.ItemID] = transitByItem[sm.ItemID].Add(sm.InTransitQty).Add(sm.ExpectedInQty)
			}
		}
	}

	return s.computePreviewCore(ctx, req, billDate, exchangeRate, itemMap, avg90Map, lowestQuoteMap, availByItem, transitByItem), nil
}

func (s *Service) loadPreviewPriceRefs(ctx context.Context, itemIDs []uuid.UUID, billDate time.Time) (avg90Map, lowestQuoteMap map[uuid.UUID]decimal.Decimal) {
	avg90Map = make(map[uuid.UUID]decimal.Decimal)
	lowestQuoteMap = make(map[uuid.UUID]decimal.Decimal)
	if len(itemIDs) == 0 {
		return avg90Map, lowestQuoteMap
	}
	// 无 DB 上下文（纯单测）时优雅跳过历史库查询
	defer func() {
		_ = recover()
	}()
	db := pgdb.DB(ctx)
	if db == nil {
		return avg90Map, lowestQuoteMap
	}

	since90 := billDate.AddDate(0, 0, -90)
	type avgRow struct {
		ItemID     uuid.UUID
		SumBaseAmt decimal.Decimal
		SumBaseQty decimal.Decimal
	}
	var avgRows []avgRow
	if err := db.Table("pur_order_item AS i").
		Select("i.item_id, COALESCE(SUM(i.base_amount), 0) AS sum_base_amt, COALESCE(SUM(i.base_qty), 0) AS sum_base_qty").
		Joins("JOIN pur_order AS h ON h.id = i.order_id").
		Where("h.deleted_at IS NULL AND h.doc_status = ? AND h.bill_date >= ? AND i.item_id IN ?", docstate.Approved, since90, itemIDs).
		Group("i.item_id").
		Scan(&avgRows).Error; err == nil {
		for _, r := range avgRows {
			if r.SumBaseQty.GreaterThan(decimal.Zero) {
				avg90Map[r.ItemID] = money.RoundPrice(r.SumBaseAmt.Div(r.SumBaseQty))
			}
		}
	}

	type minRow struct {
		ItemID   uuid.UUID
		MinPrice decimal.Decimal
	}
	var plMin []minRow
	if err := db.Table("pur_price_list_item AS i").
		Select("i.item_id, MIN(i.price) AS min_price").
		Joins("JOIN pur_price_list AS h ON h.id = i.price_list_id").
		Where("h.deleted_at IS NULL AND h.doc_status = ? AND h.effective_from <= ? AND (h.effective_to IS NULL OR h.effective_to >= ?) AND i.item_id IN ? AND i.price > 0",
			docstate.Approved, billDate, billDate, itemIDs).
		Group("i.item_id").
		Scan(&plMin).Error; err == nil {
		for _, r := range plMin {
			if r.MinPrice.GreaterThan(decimal.Zero) {
				lowestQuoteMap[r.ItemID] = r.MinPrice
			}
		}
	}
	var qtMin []minRow
	if err := db.Table("pur_quote_item AS i").
		Select("i.item_id, MIN(i.price) AS min_price").
		Joins("JOIN pur_quote AS h ON h.id = i.quote_id").
		Where("h.deleted_at IS NULL AND h.quote_status = ? AND (h.valid_from IS NULL OR h.valid_from <= ?) AND (h.valid_to IS NULL OR h.valid_to >= ?) AND i.item_id IN ? AND i.price > 0",
			model.QuoteStatusConfirmed, billDate, billDate, itemIDs).
		Group("i.item_id").
		Scan(&qtMin).Error; err == nil {
		for _, r := range qtMin {
			if r.MinPrice.GreaterThan(decimal.Zero) {
				if cur, ok := lowestQuoteMap[r.ItemID]; !ok || r.MinPrice.LessThan(cur) {
					lowestQuoteMap[r.ItemID] = r.MinPrice
				}
			}
		}
	}
	return avg90Map, lowestQuoteMap
}

func (s *Service) computePreviewCore(
	ctx context.Context,
	req purapi.PreviewReq,
	billDate time.Time,
	exchangeRate decimal.Decimal,
	itemMap map[uuid.UUID]mdmapi.ItemInfo,
	avg90Map map[uuid.UUID]decimal.Decimal,
	lowestQuoteMap map[uuid.UUID]decimal.Decimal,
	availByItem map[uuid.UUID]decimal.Decimal,
	transitByItem map[uuid.UUID]decimal.Decimal,
) *purapi.PreviewResp {
	resp := &purapi.PreviewResp{
		TotalAmount:  decPtr(decimal.Zero),
		TotalTax:     decPtr(decimal.Zero),
		TotalWithTax: decPtr(decimal.Zero),
		ExtraFee:     decPtr(money.RoundAmount(req.ExtraFee)),
		Lines:        make([]purapi.PreviewLineResp, 0, len(req.Lines)),
		Alerts:       make([]purapi.PreviewAlert, 0),
	}

	// 5. 逐行计算金额、节约/超支、距最低价差距、超储诊断
	calcs := make([]pricing.LineResult, 0, len(req.Lines))
	var savingVsAvg decimal.Decimal
	hasSaving := false
	var gapVsLowest decimal.Decimal
	hasGap := false

	for idx, l := range req.Lines {
		if l.Qty.LessThanOrEqual(decimal.Zero) {
			continue
		}
		info := itemMap[l.ItemID]
		unitID := l.UnitID
		if unitID == uuid.Nil {
			unitID = info.BaseUnitID
		}
		baseQty := s.resolveBaseQty(ctx, l.ItemID, unitID, l.Qty, info)

		calc, err := pricing.CalcLine(pricing.LineInput{
			Qty:          l.Qty,
			Price:        l.Price,
			PriceWithTax: l.PriceWithTax,
			TaxRate:      l.TaxRate,
			DiscountRate: l.DiscountRate,
		}, req.TaxIncluded, exchangeRate)
		if err != nil {
			continue
		}
		calcs = append(calcs, calc)

		// 本位币折算后未税单价（按基本单位）
		baseUnitPrice := decimal.Zero
		if baseQty.GreaterThan(decimal.Zero) {
			baseUnitPrice = money.RoundPrice(calc.AmountLocal.Div(baseQty))
		}

		pSource := strings.TrimSpace(l.PriceSource)
		if pSource == "" {
			pSource = purapi.PriceSourceManual
		}

		lineOut := purapi.PreviewLineResp{
			LineNo:           idx + 1,
			ItemID:           l.ItemID,
			ItemCode:         info.ItemCode,
			ItemName:         info.ItemName,
			Spec:             info.Spec,
			UnitName:         info.BaseUnitName,
			Qty:              l.Qty,
			BaseQty:          baseQty,
			Price:            decPtr(calc.Price),
			TaxRate:          calc.TaxRate,
			PriceWithTax:     decPtr(calc.PriceWithTax),
			Amount:           decPtr(calc.Amount),
			TaxAmount:        decPtr(calc.TaxAmount),
			AmountWithTax:    decPtr(calc.AmountWithTax),
			BaseAmount:       decPtr(calc.AmountLocal),
			BaseAmountTax:    decPtr(calc.AmountWithTaxLocal),
			PriceSource:      pSource,
			CurrentAvailable: availByItem[l.ItemID],
			InTransitQty:     transitByItem[l.ItemID],
			ProjectedStock:   availByItem[l.ItemID].Add(transitByItem[l.ItemID]).Add(baseQty),
			MaxStock:         info.MaxStock,
		}

		// 相对近 90 天均价节约/超支 + 涨跌幅预警
		if avg90, ok := avg90Map[l.ItemID]; ok && avg90.GreaterThan(decimal.Zero) {
			lineOut.AvgPrice90d = decPtr(avg90)
			diff := avg90.Sub(baseUnitPrice).Mul(baseQty)
			savingVsAvg = savingVsAvg.Add(diff)
			hasSaving = true

			diffPct := baseUnitPrice.Sub(avg90).Div(avg90).Mul(money.Hundred).Round(2)
			lineOut.PriceDiffPct = decPtr(diffPct)
			if diffPct.GreaterThan(priceSpikeThresholdPct) {
				label := info.ItemName
				if label == "" {
					label = fmt.Sprintf("第 %d 行", idx+1)
				}
				resp.Alerts = append(resp.Alerts, purapi.PreviewAlert{
					Level:   "warning",
					Message: fmt.Sprintf("物料「%s」本次未税单价较近90天均价上涨 %s%%", label, diffPct.StringFixed(2)),
				})
			}
		}

		// 相对有效最低报价差距
		if lowPrice, ok := lowestQuoteMap[l.ItemID]; ok && lowPrice.GreaterThan(decimal.Zero) {
			lineOut.LowestQuotePrice = decPtr(lowPrice)
			gapVsLowest = gapVsLowest.Add(baseUnitPrice.Sub(lowPrice).Mul(baseQty))
			hasGap = true
		}

		// 超储检查
		if info.MaxStock.GreaterThan(decimal.Zero) && lineOut.ProjectedStock.GreaterThan(info.MaxStock) {
			lineOut.OverStock = true
			label := info.ItemName
			if label == "" {
				label = fmt.Sprintf("第 %d 行", idx+1)
			}
			resp.Alerts = append(resp.Alerts, purapi.PreviewAlert{
				Level:   "warning",
				Message: fmt.Sprintf("物料「%s」到货后预计库存 %s 将超过库存上限 %s", label, lineOut.ProjectedStock.String(), info.MaxStock.String()),
			})
		}

		resp.Lines = append(resp.Lines, lineOut)
	}

	totals := sumPricingLines(calcs)
	extraFee := money.RoundAmount(req.ExtraFee)
	totalWithTax := money.RoundAmount(totals.AmountWithTaxLocal.Add(extraFee))
	resp.TotalAmount = decPtr(totals.AmountLocal)
	resp.TotalTax = decPtr(totals.TaxAmountLocal)
	resp.TotalWithTax = decPtr(totalWithTax)
	resp.ExtraFee = decPtr(extraFee)

	if hasSaving {
		resp.SavingVsAvg = decPtr(money.RoundAmount(savingVsAvg))
	}
	if hasGap {
		resp.GapVsLowest = decPtr(money.RoundAmount(gapVsLowest))
	}

	// 6. 货比三家金额门槛提示
	if s.bill != nil {
		threshold := s.bill.GetDecimal(ctx, "pur.compare.amount_threshold", decimal.NewFromInt(10000))
		if !req.HasCompare && totalWithTax.GreaterThan(threshold) {
			resp.Alerts = append(resp.Alerts, purapi.PreviewAlert{
				Level:   "warning",
				Message: fmt.Sprintf("预计含税总花费 %s 超过强制比价阈值 %s，建议先走货比三家比价定标", totalWithTax.StringFixed(2), threshold.StringFixed(2)),
			})
		}
	}

	// 7. 预计付款计划推算（按供应商账期推算）
	if totalWithTax.GreaterThan(decimal.Zero) {
		creditDays := 30
		if req.SupplierID != nil && *req.SupplierID != uuid.Nil && s.mdm != nil {
			if sup, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, *req.SupplierID); err == nil && sup != nil {
				creditDays = sup.CreditDays
			}
		}
		if creditDays <= 0 {
			resp.PaymentSchedule = []purapi.PaymentScheduleItem{
				{
					Stage:   "现款/货到付款",
					DueDate: billDate.Format("2006-01-02"),
					Ratio:   money.Hundred,
					Amount:  decPtr(totalWithTax),
				},
			}
		} else {
			resp.PaymentSchedule = []purapi.PaymentScheduleItem{
				{
					Stage:   fmt.Sprintf("账期 %d 天结算", creditDays),
					DueDate: billDate.AddDate(0, 0, creditDays).Format("2006-01-02"),
					Ratio:   money.Hundred,
					Amount:  decPtr(totalWithTax),
				},
			}
		}
	}

	return resp
}
