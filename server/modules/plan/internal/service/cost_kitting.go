package service

import (
	"context"
	"fmt"
	"sort"
	"time"

	invapi "base-admin/modules/inv/api"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/plan/model"
	purapi "base-admin/modules/pur/api"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ============================================================================
// 1. 计划采购成本视图（未税与含税，docs/25 §6 + docs/15 §2.3）
// ============================================================================

type CostAnalysisLineReq struct {
	ItemID uuid.UUID       `json:"itemId" binding:"required"`
	Qty    decimal.Decimal `json:"qty" binding:"required"`
}

type CostAnalysisReq struct {
	MrpRunID     *uuid.UUID            `json:"mrpRunId,omitempty"`
	PlanOrderIDs []uuid.UUID           `json:"planOrderIds,omitempty"`
	Lines        []CostAnalysisLineReq `json:"lines,omitempty"`
}

type CostAnalysisResp struct {
	TotalItems      int                          `json:"totalItems"`
	LowestPlan      purapi.CostPlanTotals        `json:"lowestPlan"`
	RecommendedPlan purapi.CostPlanTotals        `json:"recommendedPlan"`
	ReferencePlan   purapi.CostPlanTotals        `json:"referencePlan"`
	Items           []purapi.ItemPriceCandidates `json:"items"`
}

// CostAnalysis 按计划（MRP 批次 / 计划订单 / 手工物料列表）查看原料与外购半成品采购成本（未税与含税三套预算）。
func (s *Service) CostAnalysis(ctx context.Context, req CostAnalysisReq) (*CostAnalysisResp, error) {
	qtyByItem := make(map[uuid.UUID]decimal.Decimal)
	order := make([]uuid.UUID, 0)
	addQty := func(itemID uuid.UUID, q decimal.Decimal) {
		if itemID == uuid.Nil || !q.IsPositive() {
			return
		}
		if _, exists := qtyByItem[itemID]; !exists {
			order = append(order, itemID)
		}
		qtyByItem[itemID] = qtyByItem[itemID].Add(q)
	}

	if len(req.Lines) > 0 {
		for _, ln := range req.Lines {
			addQty(ln.ItemID, ln.Qty)
		}
	} else {
		db := pgdb.DB(ctx)
		var orders []model.PlanOrder
		q := db.Model(&model.PlanOrder{}).Where("supply_type = ? AND status <> ?", mdmapi.SupplyTypeBuy, model.PlanOrderCancelled)
		if req.MrpRunID != nil && *req.MrpRunID != uuid.Nil {
			q = q.Where("mrp_run_id = ?", *req.MrpRunID)
		} else if len(req.PlanOrderIDs) > 0 {
			q = q.Where("id IN ?", req.PlanOrderIDs)
		} else {
			q = q.Where("status IN ?", []string{model.PlanOrderSuggested, model.PlanOrderConfirmed})
		}
		if err := q.Find(&orders).Error; err != nil {
			return nil, err
		}
		for _, o := range orders {
			addQty(o.ItemID, o.Qty)
		}
	}

	if len(order) == 0 {
		return &CostAnalysisResp{Items: []purapi.ItemPriceCandidates{}}, nil
	}
	if s.pur == nil {
		return nil, httpx.BadRequest("采购模块未启用，无法拉取候选供应商报价")
	}

	priceReqs := make([]purapi.PriceCandidateLineReq, 0, len(order))
	for _, id := range order {
		priceReqs = append(priceReqs, purapi.PriceCandidateLineReq{
			ItemID: id,
			Qty:    qtyByItem[id],
		})
	}
	pc, err := s.pur.PriceCandidates(ctx, purapi.PriceCandidatesReq{Lines: priceReqs})
	if err != nil {
		return nil, err
	}

	resp := &CostAnalysisResp{
		TotalItems:      len(pc.Items),
		LowestPlan:      pc.LowestPlan,
		RecommendedPlan: pc.RecommendedPlan,
		ReferencePlan:   pc.ReferenceAvgPlan,
		Items:           pc.Items,
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

// ============================================================================
// 2. 齐套分析（POST /api/v1/plan/kitting-check，docs/25 §7）
// ============================================================================

type KittingTargetReq struct {
	Label    string          `json:"label,omitempty"`
	ItemID   uuid.UUID       `json:"itemId" binding:"required"`
	BomID    *uuid.UUID      `json:"bomId,omitempty"`
	PlanQty  decimal.Decimal `json:"planQty" binding:"required"`
	Priority int             `json:"priority"`
}

type KittingCheckReq struct {
	IncludeExpectedIn     bool               `json:"includeExpectedIn"`
	ExpectedInHorizonDays int                `json:"expectedInHorizonDays"`
	Targets               []KittingTargetReq `json:"targets" binding:"required,min=1"`
}

type KittingShortageLine struct {
	ChildItemID        uuid.UUID        `json:"childItemId"`
	ItemCode           string           `json:"itemCode"`
	ItemName           string           `json:"itemName"`
	Spec               string           `json:"spec"`
	UnitID             uuid.UUID        `json:"unitId"`
	UnitName           string           `json:"unitName"`
	RequiredQty        decimal.Decimal  `json:"requiredQty"`
	AvailableQty       decimal.Decimal  `json:"availableQty"`
	ExpectedInQty      decimal.Decimal  `json:"expectedInQty"`
	ShortageQty        decimal.Decimal  `json:"shortageQty"`
	EstPurExclTax      *decimal.Decimal `json:"estPurExclTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	EstPurInclTax      *decimal.Decimal `json:"estPurInclTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	LeadTimeDays       int              `json:"leadTimeDays"`
}

type KittingTargetResult struct {
	Label              string                `json:"label"`
	ItemID             uuid.UUID             `json:"itemId"`
	ItemCode           string                `json:"itemCode"`
	ItemName           string                `json:"itemName"`
	BomID              *uuid.UUID            `json:"bomId,omitempty"`
	PlanQty            decimal.Decimal       `json:"planQty"`
	Priority           int                   `json:"priority"`
	TotalMaterialCount int                   `json:"totalMaterialCount"`
	ReadyMaterialCount int                   `json:"readyMaterialCount"`
	KittingRate        decimal.Decimal       `json:"kittingRate"`
	MaxBuildableQty    decimal.Decimal       `json:"maxBuildableQty"`
	Shortages          []KittingShortageLine `json:"shortages"`
}

type KittingCheckResp struct {
	Results              []KittingTargetResult `json:"results"`
	AggregatedShortages  []KittingShortageLine `json:"aggregatedShortages"`
	TotalShortageExclTax *decimal.Decimal      `json:"totalShortageExclTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	TotalShortageInclTax *decimal.Decimal      `json:"totalShortageInclTax,omitempty" mask:"erp:field:pur_price" sens:"S2"`
}

// KittingCheck 按优先级依次扣减共享可用库存池，逐单输出齐套率、最大可开工套数与缺料明细。
func (s *Service) KittingCheck(ctx context.Context, req KittingCheckReq) (*KittingCheckResp, error) {
	resp, err := s.computeKittingRaw(ctx, req)
	if err != nil {
		return nil, err
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

func (s *Service) computeKittingRaw(ctx context.Context, req KittingCheckReq) (*KittingCheckResp, error) {
	targets := make([]KittingTargetReq, len(req.Targets))
	copy(targets, req.Targets)
	// 优先级数值越小越优先（默认 5）
	for i := range targets {
		if targets[i].Priority <= 0 {
			targets[i].Priority = 5
		}
	}
	sort.SliceStable(targets, func(i, j int) bool {
		return targets[i].Priority < targets[j].Priority
	})

	// 1. 预展开每个目标成品的 BOM
	type targetPlan struct {
		req      KittingTargetReq
		bomID    *uuid.UUID
		exploded []mdmapi.BomExplodeLine
	}
	plans := make([]targetPlan, 0, len(targets))
	allItemIDs := make([]uuid.UUID, 0)
	childIDSet := make(map[uuid.UUID]bool)

	for _, tg := range targets {
		allItemIDs = append(allItemIDs, tg.ItemID)
		var bomID *uuid.UUID
		var exploded []mdmapi.BomExplodeLine
		if s.mdm != nil {
			if tg.BomID != nil && *tg.BomID != uuid.Nil {
				bomID = tg.BomID
			} else if bs, err := s.mdm.GetDefaultBom(ctx, tg.ItemID); err == nil && bs != nil {
				idCopy := bs.ID
				bomID = &idCopy
			}
			if bomID != nil {
				exploded, _ = s.mdm.ExplodeBom(ctx, *bomID, tg.PlanQty, mdmapi.BomExplodeOpts{
					MultiLevel:   true,
					MergeSame:    true,
					IncludeScrap: true,
				})
				for _, ex := range exploded {
					if !childIDSet[ex.ChildItemID] {
						childIDSet[ex.ChildItemID] = true
						allItemIDs = append(allItemIDs, ex.ChildItemID)
					}
				}
			}
		}
		plans = append(plans, targetPlan{req: tg, bomID: bomID, exploded: exploded})
	}

	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(allItemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, allItemIDs)
	}

	// 2. 初始化共享模拟库存池
	childIDs := make([]uuid.UUID, 0, len(childIDSet))
	for id := range childIDSet {
		childIDs = append(childIDs, id)
	}
	availPool := make(map[uuid.UUID]decimal.Decimal, len(childIDs))
	expInPool := make(map[uuid.UUID]decimal.Decimal, len(childIDs))
	if s.inv != nil && len(childIDs) > 0 {
		mrpWhIDs := s.resolveMrpWhIDs(ctx)
		sums, _ := s.inv.QueryAvailable(ctx, invapi.AvailableFilter{
			WarehouseIDs:        mrpWhIDs,
			ItemIDs:             childIDs,
			IncludeSupplyDemand: req.IncludeExpectedIn,
		})
		for _, sm := range sums {
			if sm.AvailableQty.IsPositive() {
				availPool[sm.ItemID] = availPool[sm.ItemID].Add(sm.AvailableQty)
			}
			if req.IncludeExpectedIn {
				exp := sm.ExpectedInQty.Add(sm.InTransitQty)
				if exp.IsPositive() {
					expInPool[sm.ItemID] = expInPool[sm.ItemID].Add(exp)
				}
			}
		}
	}

	// 3. 按优先级顺序扣减模拟池，统计每单齐套率、最大可开工套数与缺口
	results := make([]KittingTargetResult, 0, len(plans))
	aggShortage := make(map[uuid.UUID]*KittingShortageLine)
	aggOrder := make([]uuid.UUID, 0)

	for _, pl := range plans {
		parentInfo := itemMap[pl.req.ItemID]
		readyCnt := 0
		maxBuildable := pl.req.PlanQty
		shortages := make([]KittingShortageLine, 0)

		for _, ex := range pl.exploded {
			avail := availPool[ex.ChildItemID]
			expIn := decimal.Zero
			if req.IncludeExpectedIn {
				expIn = expInPool[ex.ChildItemID]
			}
			totalSupply := avail.Add(expIn)

			if totalSupply.GreaterThanOrEqual(ex.NetQty) {
				readyCnt++
				// 优先扣现货，再扣预计入库
				if avail.GreaterThanOrEqual(ex.NetQty) {
					availPool[ex.ChildItemID] = avail.Sub(ex.NetQty)
				} else {
					availPool[ex.ChildItemID] = decimal.Zero
					expInPool[ex.ChildItemID] = expIn.Sub(ex.NetQty.Sub(avail))
				}
			} else {
				// 瓶颈料计算最大可开工套数
				if ex.NetQty.IsPositive() {
					buildable := pl.req.PlanQty.Mul(totalSupply.Div(ex.NetQty)).Floor()
					if buildable.LessThan(maxBuildable) {
						maxBuildable = buildable
					}
				}
				shQty := ex.NetQty.Sub(totalSupply)
				availPool[ex.ChildItemID] = decimal.Zero
				if req.IncludeExpectedIn {
					expInPool[ex.ChildItemID] = decimal.Zero
				}
				ci := itemMap[ex.ChildItemID]
				line := KittingShortageLine{
					ChildItemID:   ex.ChildItemID,
					ItemCode:      ex.ItemCode,
					ItemName:      ex.ItemName,
					Spec:          ex.Spec,
					UnitID:        ex.UnitID,
					UnitName:      ex.UnitName,
					RequiredQty:   ex.NetQty,
					AvailableQty:  avail,
					ExpectedInQty: expIn,
					ShortageQty:   shQty,
					LeadTimeDays:  ci.LeadTimeDays,
				}
				shortages = append(shortages, line)

				if ag, ok := aggShortage[ex.ChildItemID]; ok {
					ag.RequiredQty = ag.RequiredQty.Add(ex.NetQty)
					ag.ShortageQty = ag.ShortageQty.Add(shQty)
				} else {
					copyLine := line
					aggShortage[ex.ChildItemID] = &copyLine
					aggOrder = append(aggOrder, ex.ChildItemID)
				}
			}
		}

		rate := hundred
		if len(pl.exploded) > 0 {
			rate = decimal.NewFromInt(int64(readyCnt)).Mul(hundred).Div(decimal.NewFromInt(int64(len(pl.exploded)))).Round(2)
		}
		label := pl.req.Label
		if label == "" {
			label = parentInfo.ItemName
		}
		results = append(results, KittingTargetResult{
			Label:              label,
			ItemID:             pl.req.ItemID,
			ItemCode:           parentInfo.ItemCode,
			ItemName:           parentInfo.ItemName,
			BomID:              pl.bomID,
			PlanQty:            pl.req.PlanQty,
			Priority:           pl.req.Priority,
			TotalMaterialCount: len(pl.exploded),
			ReadyMaterialCount: readyCnt,
			KittingRate:        rate,
			MaxBuildableQty:    maxBuildable,
			Shortages:          shortages,
		})
	}

	// 4. 一次性批量查缺料采购预估价（未税与含税）
	priceReqs := make([]purapi.PriceCandidateLineReq, 0, len(aggOrder))
	for _, id := range aggOrder {
		priceReqs = append(priceReqs, purapi.PriceCandidateLineReq{
			ItemID: id,
			Qty:    aggShortage[id].ShortageQty,
		})
	}
	unitExclByItem := make(map[uuid.UUID]decimal.Decimal)
	unitInclByItem := make(map[uuid.UUID]decimal.Decimal)
	if s.pur != nil && len(priceReqs) > 0 {
		if pc, err := s.pur.PriceCandidates(ctx, purapi.PriceCandidatesReq{Lines: priceReqs}); err == nil && pc != nil {
			for _, it := range pc.Items {
				if it.RecommendIdx >= 0 && it.RecommendIdx < len(it.Candidates) {
					c := it.Candidates[it.RecommendIdx]
					if c.Price != nil {
						unitExclByItem[it.ItemID] = *c.Price
					}
					if c.PriceWithTax != nil {
						unitInclByItem[it.ItemID] = *c.PriceWithTax
					}
				} else if it.RefPurPrice != nil {
					unitExclByItem[it.ItemID] = *it.RefPurPrice
					unitInclByItem[it.ItemID] = money.RoundPrice(it.RefPurPrice.Mul(decimal.NewFromFloat(1.13)))
				}
			}
		}
	}

	totalExcl := decimal.Zero
	totalIncl := decimal.Zero
	aggList := make([]KittingShortageLine, 0, len(aggOrder))
	for _, id := range aggOrder {
		ag := aggShortage[id]
		excl := money.RoundAmount(ag.ShortageQty.Mul(unitExclByItem[id]))
		incl := money.RoundAmount(ag.ShortageQty.Mul(unitInclByItem[id]))
		ag.EstPurExclTax = decPtr(excl)
		ag.EstPurInclTax = decPtr(incl)
		totalExcl = totalExcl.Add(excl)
		totalIncl = totalIncl.Add(incl)
		aggList = append(aggList, *ag)
	}
	for i := range results {
		for j := range results[i].Shortages {
			sh := &results[i].Shortages[j]
			sh.EstPurExclTax = decPtr(money.RoundAmount(sh.ShortageQty.Mul(unitExclByItem[sh.ChildItemID])))
			sh.EstPurInclTax = decPtr(money.RoundAmount(sh.ShortageQty.Mul(unitInclByItem[sh.ChildItemID])))
		}
	}

	return &KittingCheckResp{
		Results:              results,
		AggregatedShortages:  aggList,
		TotalShortageExclTax: decPtr(totalExcl),
		TotalShortageInclTax: decPtr(totalIncl),
	}, nil
}

// KittingToPurReq 一键将齐套分析的全部缺料汇总生成采购申请草稿或询价单。
type KittingToPurReq struct {
	Target string `json:"target"` // pr (默认) | rfq
	Lines  []struct {
		ItemID              uuid.UUID       `json:"itemId" binding:"required"`
		UnitID              uuid.UUID       `json:"unitId"`
		Qty                 decimal.Decimal `json:"qty" binding:"required"`
		SuggestedSupplierID *uuid.UUID      `json:"suggestedSupplierId,omitempty"`
	} `json:"lines" binding:"required,min=1"`
	Remark string `json:"remark"`
}

func (s *Service) KittingShortageToPur(ctx context.Context, req KittingToPurReq) (*purapi.DraftBillResult, error) {
	if s.pur == nil {
		return nil, httpx.BadRequest("采购模块未启用")
	}
	if req.Target == "rfq" {
		lines := make([]purapi.DraftRfqLineReq, 0, len(req.Lines))
		for _, ln := range req.Lines {
			lines = append(lines, purapi.DraftRfqLineReq{
				ItemID: ln.ItemID,
				UnitID: ln.UnitID,
				Qty:    ln.Qty,
			})
		}
		return s.pur.CreateRfqDraft(ctx, purapi.CreateRfqDraftReq{
			BillDate: time.Now(),
			Title:    fmt.Sprintf("齐套分析缺料询价（%d 项物料）", len(lines)),
			Remark:   req.Remark,
			Lines:    lines,
		})
	}
	lines := make([]purapi.DraftRequisitionLineReq, 0, len(req.Lines))
	for _, ln := range req.Lines {
		lines = append(lines, purapi.DraftRequisitionLineReq{
			ItemID:              ln.ItemID,
			UnitID:              ln.UnitID,
			Qty:                 ln.Qty,
			SuggestedSupplierID: ln.SuggestedSupplierID,
			TaxRate:             decimal.NewFromInt(13),
		})
	}
	return s.pur.CreateRequisitionDraft(ctx, purapi.CreateRequisitionDraftReq{
		BillDate:      time.Now(),
		SourceChannel: docstate.ChannelSystem,
		Remark:        req.Remark,
		Lines:         lines,
	})
}
