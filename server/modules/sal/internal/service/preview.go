package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	invapi "base-admin/modules/inv/api"
	mdmapi "base-admin/modules/mdm/api"
	purapi "base-admin/modules/pur/api"
	salapi "base-admin/modules/sal/api"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ============================================================================
// 销售任务动态预览引擎（POST /api/v1/sal/preview，纯读无落库，docs/15 §2.2 & §3）
// ============================================================================

// Preview 计算销售任务动态预览（赚多少钱、毛利率、成本回退链、库存缺口、信用影响）并脱敏。
func (s *Service) Preview(ctx context.Context, req salapi.PreviewReq) (*salapi.PreviewResp, error) {
	resp, err := s.computePreviewRaw(ctx, req)
	if err != nil {
		return nil, err
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

// computePreviewRaw 内部未脱敏计算，供 Preview 接口与报价/订单快照复用。
func (s *Service) computePreviewRaw(ctx context.Context, req salapi.PreviewReq) (*salapi.PreviewResp, error) {
	costBasis := strings.TrimSpace(req.CostBasis)
	if costBasis == "" && s.bill != nil {
		if v, err := s.bill.GetParam(ctx, "sal.preview.cost_basis"); err == nil && strings.TrimSpace(v) != "" {
			costBasis = strings.TrimSpace(v)
		}
	}
	if costBasis == "" {
		costBasis = salapi.CostBasisAvg
	}
	minMargin := s.getMinMarginRate(ctx)

	resp := &salapi.PreviewResp{
		CostBasis:      costBasis,
		Revenue:        decPtr(decimal.Zero),
		TaxAmount:      decPtr(decimal.Zero),
		RevenueWithTax: decPtr(decimal.Zero),
		EstCost:        decPtr(decimal.Zero),
		EstGrossProfit: decPtr(decimal.Zero),
		EstGrossMargin: decPtr(decimal.Zero),
		MinMarginRate:  minMargin,
		Lines:          make([]salapi.PreviewLineResp, 0, len(req.Lines)),
		Alerts:         make([]salapi.PreviewAlert, 0),
	}
	if len(req.Lines) == 0 {
		return resp, nil
	}

	billDate := time.Now().Truncate(24 * time.Hour)
	if req.BillDate != nil && !req.BillDate.IsZero() {
		billDate = req.BillDate.Truncate(24 * time.Hour)
	}
	_, exchangeRate := s.resolveExchangeRate(ctx, req.CurrencyCode, req.ExchangeRate)

	// 1. 收集唯一 itemIDs（批量查询防 N+1）
	itemIDs := make([]uuid.UUID, 0, len(req.Lines))
	seen := make(map[uuid.UUID]struct{}, len(req.Lines))
	for _, l := range req.Lines {
		if l.ItemID == uuid.Nil {
			continue
		}
		if _, ok := seen[l.ItemID]; !ok {
			seen[l.ItemID] = struct{}{}
			itemIDs = append(itemIDs, l.ItemID)
		}
	}

	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}

	// 2. 批量查底价
	floorMap := s.loadFloorPricesBatch(ctx, req.CustomerID, itemIDs, billDate)

	// 3. 批量查可用库存
	availByItem := make(map[uuid.UUID]decimal.Decimal)
	if s.inv != nil && len(itemIDs) > 0 {
		var whIDs []uuid.UUID
		if req.WarehouseID != nil && *req.WarehouseID != uuid.Nil {
			whIDs = []uuid.UUID{*req.WarehouseID}
		}
		if summaries, err := s.inv.QueryAvailable(ctx, invapi.AvailableFilter{
			WarehouseIDs: whIDs,
			ItemIDs:      itemIDs,
		}); err == nil {
			for _, sm := range summaries {
				availByItem[sm.ItemID] = availByItem[sm.ItemID].Add(sm.AvailableQty)
			}
		}
	}

	// 4. 批量查采购候选价（用于 price_list / latest_pur 成本回退）
	purPriceListMap := make(map[uuid.UUID]decimal.Decimal)
	purLatestMap := make(map[uuid.UUID]decimal.Decimal)
	if s.pur != nil && len(itemIDs) > 0 {
		candLines := make([]purapi.PriceCandidateLineReq, 0, len(itemIDs))
		for _, id := range itemIDs {
			candLines = append(candLines, purapi.PriceCandidateLineReq{ItemID: id, Qty: decimal.NewFromInt(1), BillDate: &billDate})
		}
		if candResp, err := s.pur.PriceCandidates(ctx, purapi.PriceCandidatesReq{Lines: candLines}); err == nil && candResp != nil {
			for _, it := range candResp.Items {
				for _, c := range it.Candidates {
					if c.Price == nil || !c.Price.IsPositive() {
						continue
					}
					if c.PriceSource == purapi.PriceSourcePriceList {
						if prev, ok := purPriceListMap[it.ItemID]; !ok || c.Price.LessThan(prev) {
							purPriceListMap[it.ItemID] = *c.Price
						}
					} else if c.PriceSource == purapi.PriceSourceLastPO {
						if _, ok := purLatestMap[it.ItemID]; !ok {
							purLatestMap[it.ItemID] = *c.Price
						}
					}
				}
			}
		}
	}

	// 5. 按成本口径与回退链解析每个物料单位成本
	avgCostMap := make(map[uuid.UUID]decimal.Decimal)
	if s.inv != nil {
		whID := invapi.ZeroUUID
		if req.WarehouseID != nil && *req.WarehouseID != uuid.Nil {
			whID = *req.WarehouseID
		}
		for _, id := range itemIDs {
			if c, err := s.inv.GetAvgCost(ctx, whID, id); err == nil && c.IsPositive() {
				avgCostMap[id] = c
			}
		}
	}

	totalRev := decimal.Zero
	totalTax := decimal.Zero
	totalRevTax := decimal.Zero
	totalCost := decimal.Zero

	for i, l := range req.Lines {
		if l.ItemID == uuid.Nil || !l.Qty.IsPositive() {
			continue
		}
		baseQty, err := s.convertBaseQty(ctx, l.ItemID, l.UnitID, l.Qty)
		if err != nil {
			baseQty = l.Qty
		}
		lr := calcPricingLine(l.Qty, l.Price, l.PriceWithTax, l.TaxRate, l.DiscountRate, req.TaxIncluded, exchangeRate)

		info := itemMap[l.ItemID]
		unitCost, costSrc, costMissing := ResolveItemCostWithFallback(costBasis, CostLookupBundle{
			AvgCost:        avgCostMap[l.ItemID],
			BomRollupCost:  info.StdCost.Add(info.StdLaborCost).Add(info.StdOverheadCost),
			PurPriceList:   purPriceListMap[l.ItemID],
			PurLatestPrice: purLatestMap[l.ItemID],
			RefPurPrice:    info.RefPurPrice,
			IsMakeItem:     info.SupplyType == mdmapi.SupplyTypeMake,
		})
		lineCost := money.RoundAmount(baseQty.Mul(unitCost))
		lineProfit := money.RoundAmount(lr.AmountLocal.Sub(lineCost))
		lineMargin := decimal.Zero
		if lr.AmountLocal.IsPositive() {
			lineMargin = lineProfit.Div(lr.AmountLocal).Mul(hundred).Round(2)
		}

		floorPrice := floorMap[l.ItemID]
		effPrice := lr.Price
		if l.DiscountRate.IsPositive() {
			effPrice = effPrice.Mul(hundred.Sub(l.DiscountRate)).Div(hundred)
		}
		belowFloor := floorPrice.IsPositive() && effPrice.LessThan(floorPrice)
		if belowFloor {
			resp.BelowFloorPrice = true
		}
		if costMissing {
			resp.CostMissingCnt++
		}

		avail := availByItem[l.ItemID]
		shortage := decimal.Zero
		stockStatus := "sufficient"
		if avail.LessThan(baseQty) {
			shortage = baseQty.Sub(avail)
			resp.ShortageLineCnt++
			if avail.IsPositive() {
				stockStatus = "partial"
			} else {
				stockStatus = "shortage"
			}
		}

		totalRev = totalRev.Add(lr.AmountLocal)
		totalTax = totalTax.Add(lr.TaxAmountLocal)
		totalRevTax = totalRevTax.Add(lr.AmountWithTaxLocal)
		totalCost = totalCost.Add(lineCost)

		resp.Lines = append(resp.Lines, salapi.PreviewLineResp{
			LineNo:         i + 1,
			ItemID:         l.ItemID,
			ItemCode:       info.ItemCode,
			ItemName:       info.ItemName,
			Spec:           info.Spec,
			UnitName:       info.BaseUnitName,
			Qty:            l.Qty,
			BaseQty:        baseQty,
			Price:          decPtr(lr.Price),
			TaxRate:        l.TaxRate,
			PriceWithTax:   decPtr(lr.PriceWithTax),
			Revenue:        decPtr(lr.AmountLocal),
			TaxAmount:      decPtr(lr.TaxAmountLocal),
			RevenueWithTax: decPtr(lr.AmountWithTaxLocal),
			FloorPrice:     decPtr(floorPrice),
			BelowFloor:     belowFloor,
			UnitCost:       decPtr(unitCost),
			EstCost:        decPtr(lineCost),
			CostSource:     costSrc,
			CostMissing:    costMissing,
			EstGrossProfit: decPtr(lineProfit),
			EstGrossMargin: decPtr(lineMargin),
			AvailableQty:   avail,
			ShortageQty:    shortage,
			StockStatus:    stockStatus,
		})
	}

	totalProfit := money.RoundAmount(totalRev.Sub(totalCost))
	totalMargin := decimal.Zero
	if totalRev.IsPositive() {
		totalMargin = totalProfit.Div(totalRev).Mul(hundred).Round(2)
	}
	resp.Revenue = decPtr(totalRev)
	resp.TaxAmount = decPtr(totalTax)
	resp.RevenueWithTax = decPtr(totalRevTax)
	resp.EstCost = decPtr(totalCost)
	resp.EstGrossProfit = decPtr(totalProfit)
	resp.EstGrossMargin = decPtr(totalMargin)
	resp.LowMargin = totalRev.IsPositive() && totalMargin.LessThan(minMargin)

	// 6. 客户信用影响
	if req.CustomerID != nil && *req.CustomerID != uuid.Nil {
		if credit, err := s.CheckCredit(ctx, *req.CustomerID, totalRevTax, req.ExcludeSOID); err == nil && credit != nil {
			resp.Credit = credit
			if credit.Exceeded {
				lvl := "warning"
				if credit.ControlMode == "block" {
					lvl = "error"
				}
				resp.Alerts = append(resp.Alerts, salapi.PreviewAlert{Level: lvl, Message: credit.Message})
			}
		}
	}

	// 7. 汇总预警诊断
	if resp.BelowFloorPrice {
		resp.Alerts = append(resp.Alerts, salapi.PreviewAlert{
			Level:   "error",
			Message: "存在低于销售底价的明细行，提交后将触发特批审批",
		})
	}
	if resp.LowMargin {
		resp.Alerts = append(resp.Alerts, salapi.PreviewAlert{
			Level:   "warning",
			Message: fmt.Sprintf("整单预计毛利率 %s%% 低于红线 %s%%，将触发毛利特批", totalMargin.StringFixed(2), minMargin.StringFixed(2)),
		})
	}
	if resp.ShortageLineCnt > 0 {
		resp.Alerts = append(resp.Alerts, salapi.PreviewAlert{
			Level:   "warning",
			Message: fmt.Sprintf("有 %d 行现货库存不足，审核后可转生产或采购补货", resp.ShortageLineCnt),
		})
	}
	if resp.CostMissingCnt > 0 {
		resp.Alerts = append(resp.Alerts, salapi.PreviewAlert{
			Level:   "info",
			Message: fmt.Sprintf("有 %d 行缺少成本参考，毛利数据仅供参考", resp.CostMissingCnt),
		})
	}

	return resp, nil
}

// CostLookupBundle 单物料各来源候选成本包（纯函数输入，便于单测）。
type CostLookupBundle struct {
	AvgCost        decimal.Decimal
	BomRollupCost  decimal.Decimal
	PurPriceList   decimal.Decimal
	PurLatestPrice decimal.Decimal
	RefPurPrice    decimal.Decimal
	IsMakeItem     bool
}

// ResolveItemCostWithFallback 按 docs/15 §3 统一成本取价回退链解析单位成本。
func ResolveItemCostWithFallback(preferred string, b CostLookupBundle) (unitCost decimal.Decimal, source string, missing bool) {
	order := []string{
		salapi.CostBasisAvg,
		salapi.CostBasisBomRollup,
		salapi.CostBasisPriceList,
		salapi.CostBasisLatestPur,
		salapi.CostBasisStandard,
	}
	if preferred != "" {
		ordered := make([]string, 0, len(order))
		ordered = append(ordered, preferred)
		for _, k := range order {
			if k != preferred {
				ordered = append(ordered, k)
			}
		}
		order = ordered
	}
	for _, k := range order {
		switch k {
		case salapi.CostBasisAvg:
			if b.AvgCost.IsPositive() {
				return money.RoundPrice(b.AvgCost), salapi.CostBasisAvg, false
			}
		case salapi.CostBasisBomRollup:
			if b.IsMakeItem && b.BomRollupCost.IsPositive() {
				return money.RoundPrice(b.BomRollupCost), salapi.CostBasisBomRollup, false
			}
		case salapi.CostBasisPriceList:
			if b.PurPriceList.IsPositive() {
				return money.RoundPrice(b.PurPriceList), salapi.CostBasisPriceList, false
			}
		case salapi.CostBasisLatestPur:
			if b.PurLatestPrice.IsPositive() {
				return money.RoundPrice(b.PurLatestPrice), salapi.CostBasisLatestPur, false
			}
		case salapi.CostBasisStandard:
			if b.RefPurPrice.IsPositive() {
				return money.RoundPrice(b.RefPurPrice), salapi.CostBasisStandard, false
			}
		}
	}
	return decimal.Zero, "missing", true
}
