package service

import (
	"context"
	"fmt"
	"time"

	invapi "base-admin/modules/inv/api"
	mdmapi "base-admin/modules/mdm/api"
	mfgapi "base-admin/modules/mfg/api"
	purapi "base-admin/modules/pur/api"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Preview 生产任务动态预览（POST /api/v1/mfg/preview，纯读不落库，对齐 docs/15 §2.3）。
func (s *Service) Preview(ctx context.Context, req mfgapi.PreviewReq) (*mfgapi.PreviewResp, error) {
	resp, err := s.computePreviewRaw(ctx, req)
	if err != nil {
		return nil, err
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) computePreviewRaw(ctx context.Context, req mfgapi.PreviewReq) (*mfgapi.PreviewResp, error) {
	if !req.PlanQty.IsPositive() {
		return nil, httpx.BadRequest("计划生产数量必须大于 0")
	}

	var parentItem mdmapi.ItemInfo
	if s.mdm != nil {
		items, err := s.mdm.GetItems(ctx, []uuid.UUID{req.ItemID})
		if err != nil {
			return nil, err
		}
		var ok bool
		parentItem, ok = items[req.ItemID]
		if !ok {
			return nil, httpx.BadRequest("产成品物料不存在")
		}
	}

	var bomSum *mdmapi.BomSummary
	if s.mdm != nil {
		if req.BomID != nil && *req.BomID != uuid.Nil {
			bomSum, _ = s.mdm.GetBomSummary(ctx, *req.BomID)
		} else {
			bomSum, _ = s.mdm.GetDefaultBom(ctx, req.ItemID)
		}
	}

	resp := &mfgapi.PreviewResp{
		ItemID:       req.ItemID,
		ItemCode:     parentItem.ItemCode,
		ItemName:     parentItem.ItemName,
		PlanQty:      req.PlanQty,
		ProdLeadDays: parentItem.LeadTimeDays,
		Lines:        make([]mfgapi.PreviewMaterialLine, 0),
		Alerts:       make([]mfgapi.PreviewAlert, 0),
	}
	if bomSum != nil {
		idCopy := bomSum.ID
		resp.BomID = &idCopy
		resp.BomCode = bomSum.BomCode
		resp.BomVersion = bomSum.Version
		resp.BomCoverFileID = bomSum.CoverFileID
	}

	var exploded []mdmapi.BomExplodeLine
	if s.mdm != nil && bomSum != nil {
		var err error
		exploded, err = s.mdm.ExplodeBom(ctx, bomSum.ID, req.PlanQty, mdmapi.BomExplodeOpts{
			MultiLevel:   true,
			MergeSame:    true,
			IncludeScrap: true,
		})
		if err != nil {
			return nil, err
		}
	} else {
		resp.Alerts = append(resp.Alerts, mfgapi.PreviewAlert{
			Level:   "warning",
			Message: "该成品尚未配置已审核 BOM，无法展开原料需求",
		})
	}

	childIDs := make([]uuid.UUID, 0, len(exploded))
	for _, ln := range exploded {
		childIDs = append(childIDs, ln.ChildItemID)
	}

	var childMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(childIDs) > 0 {
		childMap, _ = s.mdm.GetItems(ctx, childIDs)
	}

	// 批量查询 MRP 仓库可用量与预计入库
	mrpWhIDs := s.resolveMrpWhIDs(ctx, nil)
	availMap := make(map[uuid.UUID]decimal.Decimal, len(childIDs))
	expInMap := make(map[uuid.UUID]decimal.Decimal, len(childIDs))
	if s.inv != nil && len(childIDs) > 0 {
		sums, _ := s.inv.QueryAvailable(ctx, invapi.AvailableFilter{
			WarehouseIDs:        mrpWhIDs,
			ItemIDs:             childIDs,
			IncludeSupplyDemand: true,
		})
		for _, sm := range sums {
			availMap[sm.ItemID] = availMap[sm.ItemID].Add(sm.AvailableQty)
			expInMap[sm.ItemID] = expInMap[sm.ItemID].Add(sm.ExpectedInQty).Add(sm.InTransitQty)
		}
	}

	// 计算缺口并一次性批量调用 pur.API.PriceCandidates
	shortageReqs := make([]purapi.PriceCandidateLineReq, 0)
	shortageByItem := make(map[uuid.UUID]decimal.Decimal, len(exploded))
	for _, ln := range exploded {
		avail := availMap[ln.ChildItemID]
		if avail.IsNegative() {
			avail = decimal.Zero
		}
		sh := ln.NetQty.Sub(avail)
		if sh.IsPositive() {
			shortageByItem[ln.ChildItemID] = sh
			shortageReqs = append(shortageReqs, purapi.PriceCandidateLineReq{
				ItemID: ln.ChildItemID,
				Qty:    sh,
			})
		}
	}

	var purResp *purapi.PriceCandidatesResp
	purByItem := make(map[uuid.UUID]purapi.ItemPriceCandidates)
	if s.pur != nil && len(shortageReqs) > 0 {
		purResp, _ = s.pur.PriceCandidates(ctx, purapi.PriceCandidatesReq{Lines: shortageReqs})
		if purResp != nil {
			for _, it := range purResp.Items {
				purByItem[it.ItemID] = it
			}
		}
	}

	readyCnt := 0
	shortageCnt := 0
	maxBuildable := req.PlanQty
	matExclTotal := decimal.Zero
	matInclTotal := decimal.Zero
	maxPurLead := 0

	for _, ln := range exploded {
		ci := childMap[ln.ChildItemID]
		avail := availMap[ln.ChildItemID]
		if avail.IsNegative() {
			avail = decimal.Zero
		}
		expIn := expInMap[ln.ChildItemID]
		sh := shortageByItem[ln.ChildItemID]

		if !sh.IsPositive() {
			readyCnt++
		} else {
			shortageCnt++
			// 计算最大可开工套数（按瓶颈料）
			if ln.NetQty.IsPositive() {
				ratio := avail.Div(ln.NetQty)
				buildable := req.PlanQty.Mul(ratio).Floor()
				if buildable.LessThan(maxBuildable) {
					maxBuildable = buildable
				}
			}
			if ci.LeadTimeDays > maxPurLead {
				maxPurLead = ci.LeadTimeDays
			}
		}

		// 现货部分按库存均价，缺口部分按采购推荐候选价（未税/含税）
		stockQty := ln.NetQty.Sub(sh)
		var stockUnitCost decimal.Decimal
		if s.inv != nil {
			if avg, err := s.inv.GetAvgCost(ctx, uuid.Nil, ln.ChildItemID); err == nil && avg.IsPositive() {
				stockUnitCost = avg
			}
		}
		if !stockUnitCost.IsPositive() {
			if ci.RefPurPrice.IsPositive() {
				stockUnitCost = ci.RefPurPrice
			} else {
				stockUnitCost = ci.StdCost
			}
		}

		taxRate := decimal.NewFromInt(13)
		purPrice := ci.RefPurPrice
		purPriceTax := money.RoundPrice(purPrice.Mul(decimal.NewFromInt(1).Add(taxRate.Div(hundred))))
		leadDays := ci.LeadTimeDays
		if pc, ok := purByItem[ln.ChildItemID]; ok && pc.RecommendIdx >= 0 && pc.RecommendIdx < len(pc.Candidates) {
			c := pc.Candidates[pc.RecommendIdx]
			if c.Price != nil {
				purPrice = *c.Price
			}
			taxRate = c.TaxRate
			if c.PriceWithTax != nil {
				purPriceTax = *c.PriceWithTax
			}
			if c.LeadTimeDays > 0 {
				leadDays = c.LeadTimeDays
				if sh.IsPositive() && leadDays > maxPurLead {
					maxPurLead = leadDays
				}
			}
		}

		stockAmt := money.RoundAmount(stockQty.Mul(stockUnitCost))
		shExcl := money.RoundAmount(sh.Mul(purPrice))
		shIncl := money.RoundAmount(sh.Mul(purPriceTax))
		lineExcl := money.RoundAmount(stockAmt.Add(shExcl))
		lineIncl := money.RoundAmount(stockAmt.Add(shIncl))
		matExclTotal = matExclTotal.Add(lineExcl)
		matInclTotal = matInclTotal.Add(lineIncl)

		resp.Lines = append(resp.Lines, mfgapi.PreviewMaterialLine{
			BomItemID:           ln.BomItemID,
			ChildItemID:         ln.ChildItemID,
			ItemCode:            ln.ItemCode,
			ItemName:            ln.ItemName,
			Spec:                ln.Spec,
			UnitName:            ln.UnitName,
			SupplyType:          ln.SupplyType,
			CoverFileID:         ln.CoverFileID,
			IsKey:               ln.IsKey,
			RequiredQty:         ln.NetQty,
			AvailableQty:        avail,
			ExpectedInQty:       expIn,
			ShortageQty:         sh,
			StockUnitCost:       decPtr(stockUnitCost),
			PurUnitPrice:        decPtr(purPrice),
			TaxRate:             taxRate,
			PurUnitPriceWithTax: decPtr(purPriceTax),
			LineCostExclTax:     decPtr(lineExcl),
			LineCostInclTax:     decPtr(lineIncl),
			ShortagePurExclTax:  decPtr(shExcl),
			ShortagePurInclTax:  decPtr(shIncl),
			LeadTimeDays:        leadDays,
		})
	}

	resp.TotalMaterialCount = len(exploded)
	resp.ReadyMaterialCount = readyCnt
	resp.ShortageCount = shortageCnt
	if len(exploded) == 0 {
		resp.KittingRate = hundred
	} else {
		resp.KittingRate = decimal.NewFromInt(int64(readyCnt)).Mul(hundred).Div(decimal.NewFromInt(int64(len(exploded)))).Round(2)
	}
	resp.MaxBuildableQty = maxBuildable

	estLabor := money.RoundAmount(parentItem.StdLaborCost.Mul(req.PlanQty))
	estOverhead := money.RoundAmount(parentItem.StdOverheadCost.Mul(req.PlanQty))
	estTotal := money.RoundAmount(matExclTotal.Add(estLabor).Add(estOverhead))
	estUnit := decimal.Zero
	if req.PlanQty.IsPositive() {
		estUnit = estTotal.Div(req.PlanQty).Round(6)
	}

	resp.MaterialCostExclTax = decPtr(matExclTotal)
	resp.MaterialCostInclTax = decPtr(matInclTotal)
	resp.EstLaborCost = decPtr(estLabor)
	resp.EstOverheadCost = decPtr(estOverhead)
	resp.EstTotalCost = decPtr(estTotal)
	resp.EstUnitCost = decPtr(estUnit)

	if purResp != nil {
		resp.LowestPurPlan = mfgapi.PreviewCostPlan{
			Amount:        purResp.LowestPlan.Amount,
			TaxAmount:     purResp.LowestPlan.TaxAmount,
			AmountWithTax: purResp.LowestPlan.AmountWithTax,
		}
		resp.RecommendedPurPlan = mfgapi.PreviewCostPlan{
			Amount:        purResp.RecommendedPlan.Amount,
			TaxAmount:     purResp.RecommendedPlan.TaxAmount,
			AmountWithTax: purResp.RecommendedPlan.AmountWithTax,
		}
		resp.ReferencePurPlan = mfgapi.PreviewCostPlan{
			Amount:        purResp.ReferenceAvgPlan.Amount,
			TaxAmount:     purResp.ReferenceAvgPlan.TaxAmount,
			AmountWithTax: purResp.ReferenceAvgPlan.AmountWithTax,
		}
	}

	resp.MaxPurLeadDays = maxPurLead
	estDeliv := time.Now().AddDate(0, 0, maxPurLead+parentItem.LeadTimeDays)
	resp.EstDeliveryDate = estDeliv.Format("2006-01-02")

	if shortageCnt > 0 {
		resp.Alerts = append(resp.Alerts, mfgapi.PreviewAlert{
			Level:   "warning",
			Message: fmt.Sprintf("当前存在 %d 种缺料（齐套率 %s%%），最大可先开工 %s 套", shortageCnt, resp.KittingRate.StringFixed(1), maxBuildable.String()),
		})
	}
	if req.PlanEndDate != nil && estDeliv.After(*req.PlanEndDate) {
		resp.Alerts = append(resp.Alerts, mfgapi.PreviewAlert{
			Level:   "error",
			Message: fmt.Sprintf("预计可交货日期 %s 晚于计划完工日期 %s，存在延期风险", resp.EstDeliveryDate, req.PlanEndDate.Format("2006-01-02")),
		})
	}

	return resp, nil
}
