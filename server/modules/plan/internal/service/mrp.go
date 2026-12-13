package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	invapi "base-admin/modules/inv/api"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/plan/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ============================================================================
// 低层码（LLC）计算 + 批量规则 + 自顶向下 MRP 运算引擎（docs/25 §3）
// ============================================================================

type RunMRPReq struct {
	RunMode            string      `json:"runMode"` // mto | mts，默认 mts
	DemandIDs          []uuid.UUID `json:"demandIds"`
	IncludeSafetyStock bool        `json:"includeSafetyStock"`
	IncludeExpectedIn  bool        `json:"includeExpectedIn"`
	HorizonDays        int         `json:"horizonDays"`
	ScopeDesc          string      `json:"scopeDesc"`
}

type MrpDetailView struct {
	model.PlanMrpDetail
	ItemCode string `json:"itemCode,omitempty"`
	ItemName string `json:"itemName,omitempty"`
	Spec     string `json:"spec,omitempty"`
	UnitName string `json:"unitName,omitempty"`
}

type MrpRunDetailResp struct {
	Run     model.PlanMrpRun `json:"run"`
	Details []MrpDetailView  `json:"details"`
	Orders  []PlanOrderView  `json:"orders"`
}

// ComputeLowLevelCodes 基于 BOM 父子边计算每个物料的低层码（成品=0，子件=max(父级LLC)+1）。
func ComputeLowLevelCodes(edges []mdmapi.BomEdge) map[uuid.UUID]int {
	llc := make(map[uuid.UUID]int)
	for _, e := range edges {
		if _, ok := llc[e.ParentItemID]; !ok {
			llc[e.ParentItemID] = 0
		}
		if _, ok := llc[e.ChildItemID]; !ok {
			llc[e.ChildItemID] = 0
		}
	}
	const maxDepth = 20
	for iter := 0; iter < maxDepth; iter++ {
		changed := false
		for _, e := range edges {
			candidate := llc[e.ParentItemID] + 1
			if candidate > llc[e.ChildItemID] {
				llc[e.ChildItemID] = candidate
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	return llc
}

// ApplyLotSizing 按物料批量规则圆整净需求（lfl / fixed / min_mult）。
func ApplyLotSizing(netQty decimal.Decimal, lotRule string, minOrderQty, lotMultiple decimal.Decimal) decimal.Decimal {
	if !netQty.IsPositive() {
		return decimal.Zero
	}
	switch strings.TrimSpace(lotRule) {
	case model.LotRuleFixed:
		if minOrderQty.IsPositive() {
			n := netQty.Div(minOrderQty).Ceil()
			return money.RoundQty(n.Mul(minOrderQty), 6)
		}
		return money.RoundQty(netQty, 6)
	case model.LotRuleMinMult:
		q := netQty
		if minOrderQty.IsPositive() && q.LessThan(minOrderQty) {
			q = minOrderQty
		}
		if lotMultiple.IsPositive() {
			n := q.Div(lotMultiple).Ceil()
			q = n.Mul(lotMultiple)
		}
		return money.RoundQty(q, 6)
	default: // lfl
		return money.RoundQty(netQty, 6)
	}
}

type mrpBucketKey struct {
	ItemID   uuid.UUID
	Strategy string
	TrackNo  string
}

type mrpNeedBucket struct {
	ItemID   uuid.UUID
	Strategy string
	TrackNo  string
	GrossQty decimal.Decimal
	ReqDate  time.Time
	Priority int
	Sources  model.SourceDemandList
}

// RunMRP 执行 MRP 运算（MTO 按单模式 / MTS 全量模式，使用 pg_try_advisory_xact_lock 防并发）。
func (s *Service) RunMRP(ctx context.Context, req RunMRPReq) (*MrpRunDetailResp, error) {
	startedAt := time.Now()
	runMode := strings.TrimSpace(req.RunMode)
	if runMode == "" {
		if len(req.DemandIDs) > 0 {
			runMode = model.StrategyMTO
		} else {
			runMode = model.StrategyMTS
		}
	}
	if req.HorizonDays <= 0 && s.bill != nil {
		req.HorizonDays = s.bill.GetInt(ctx, "plan.mrp.horizon_days", 90)
	}
	if req.HorizonDays <= 0 {
		req.HorizonDays = 90
	}

	var run model.PlanMrpRun
	var details []model.PlanMrpDetail
	var orders []model.PlanOrder

	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)

		// 全量 MTS 模式使用 PG 事务级咨询锁防并发运算（docs/25 §3）
		if runMode == model.StrategyMTS {
			var locked bool
			if err := db.Raw("SELECT pg_try_advisory_xact_lock(hashtext('plan_mrp_run'))").Scan(&locked).Error; err == nil && !locked {
				return httpx.Conflict("当前已有正在执行的 MRP 运算，请稍后再试")
			}
		}

		// 1. 加载待运算需求池
		q := db.Model(&model.PlanDemand{}).Where("status = ? AND net_qty > 0", "open")
		if len(req.DemandIDs) > 0 {
			q = q.Where("id IN ?", req.DemandIDs)
		} else {
			deadline := time.Now().AddDate(0, 0, req.HorizonDays)
			q = q.Where("required_date <= ?", deadline)
		}
		var demands []model.PlanDemand
		if err := q.Order("required_date ASC, priority ASC").Find(&demands).Error; err != nil {
			return err
		}

		// 2. 构建低层码 LLC
		var edges []mdmapi.BomEdge
		if s.mdm != nil {
			edges, _ = s.mdm.ListActiveBomEdges(txCtx)
		}
		llcMap := ComputeLowLevelCodes(edges)

		// 3. 初始独立需求分组（按 item_id + strategy + plan_track_no）
		buckets := make(map[mrpBucketKey]*mrpNeedBucket)
		addNeed := func(itemID uuid.UUID, strategy, trackNo string, qty decimal.Decimal, reqDate time.Time, prio int, src model.SourceDemandRef) {
			if !qty.IsPositive() {
				return
			}
			if strategy != model.StrategyMTO {
				strategy = model.StrategyMTS
				trackNo = ""
			}
			key := mrpBucketKey{ItemID: itemID, Strategy: strategy, TrackNo: trackNo}
			b, ok := buckets[key]
			if !ok {
				b = &mrpNeedBucket{
					ItemID:   itemID,
					Strategy: strategy,
					TrackNo:  trackNo,
					ReqDate:  reqDate,
					Priority: prio,
				}
				buckets[key] = b
			}
			b.GrossQty = b.GrossQty.Add(qty)
			if reqDate.Before(b.ReqDate) {
				b.ReqDate = reqDate
			}
			if prio < b.Priority {
				b.Priority = prio
			}
			b.Sources = append(b.Sources, src)
		}

		for _, d := range demands {
			addNeed(d.ItemID, d.PlanStrategy, d.PlanTrackNo, d.NetQty, d.RequiredDate, d.Priority, model.SourceDemandRef{
				DemandID:     d.ID,
				DemandNo:     d.BillNo,
				DemandType:   d.DemandType,
				SourceBillNo: d.SourceBillNo,
				Qty:          d.NetQty,
			})
		}

		// 4. 创建 MRP 运行批次头
		paramsBytes, _ := json.Marshal(req)
		runNo, _ := s.nextCode(txCtx, "plan_mrp_run", "MRP")
		run = model.PlanMrpRun{
			RunNo:       runNo,
			RunMode:     runMode,
			ScopeDesc:   req.ScopeDesc,
			ParamsJSON:  string(paramsBytes),
			Status:      "running",
			DemandCount: len(demands),
			StartedAt:   startedAt,
			CreatedBy:   currentUserID(txCtx),
		}
		if run.ScopeDesc == "" {
			if runMode == model.StrategyMTO {
				run.ScopeDesc = fmt.Sprintf("MTO 按单运算（%d 条需求）", len(demands))
			} else {
				run.ScopeDesc = fmt.Sprintf("MTS 全量运算（未来 %d 天，%d 条需求）", req.HorizonDays, len(demands))
			}
		}
		if err := db.Create(&run).Error; err != nil {
			return err
		}

		// 5. 自顶向下按 LLC 逐层计算供需平衡并展开下层相依需求
		mrpWhIDs := s.resolveMrpWhIDs(txCtx)
		// 公共 MTS 剩余可用库存与预计入库缓存（防止同物料在多个桶被重复抵扣）
		mtsAvailLeft := make(map[uuid.UUID]decimal.Decimal)
		mtsExpInLeft := make(map[uuid.UUID]decimal.Decimal)
		loadedSupply := make(map[uuid.UUID]bool)

		ensureSupplyLoaded := func(itemIDs []uuid.UUID) {
			toLoad := make([]uuid.UUID, 0, len(itemIDs))
			for _, id := range itemIDs {
				if !loadedSupply[id] {
					loadedSupply[id] = true
					toLoad = append(toLoad, id)
				}
			}
			if len(toLoad) == 0 || s.inv == nil {
				return
			}
			sums, err := s.inv.QueryAvailable(txCtx, invapi.AvailableFilter{
				WarehouseIDs:        mrpWhIDs,
				ItemIDs:             toLoad,
				IncludeSupplyDemand: req.IncludeExpectedIn,
			})
			if err != nil {
				return
			}
			for _, sm := range sums {
				if sm.AvailableQty.IsPositive() {
					mtsAvailLeft[sm.ItemID] = mtsAvailLeft[sm.ItemID].Add(sm.AvailableQty)
				}
				if req.IncludeExpectedIn {
					exp := sm.ExpectedInQty.Add(sm.InTransitQty)
					if exp.IsPositive() {
						mtsExpInLeft[sm.ItemID] = mtsExpInLeft[sm.ItemID].Add(exp)
					}
				}
			}
		}

		// 找出最大低层码
		maxLLC := 0
		for _, v := range llcMap {
			if v > maxLLC {
				maxLLC = v
			}
		}
		if maxLLC > 15 {
			maxLLC = 15
		}

		processed := make(map[mrpBucketKey]bool)
		for level := 0; level <= maxLLC; level++ {
			levelKeys := make([]mrpBucketKey, 0)
			levelItemIDs := make([]uuid.UUID, 0)
			for k := range buckets {
				if processed[k] {
					continue
				}
				if llcMap[k.ItemID] == level {
					levelKeys = append(levelKeys, k)
					levelItemIDs = append(levelItemIDs, k.ItemID)
				}
			}
			if len(levelKeys) == 0 {
				continue
			}

			// 稳定排序（按需求日 + 优先级）
			sort.Slice(levelKeys, func(i, j int) bool {
				bi, bj := buckets[levelKeys[i]], buckets[levelKeys[j]]
				if !bi.ReqDate.Equal(bj.ReqDate) {
					return bi.ReqDate.Before(bj.ReqDate)
				}
				return bi.Priority < bj.Priority
			})

			var itemMap map[uuid.UUID]mdmapi.ItemInfo
			if s.mdm != nil {
				itemMap, _ = s.mdm.GetItems(txCtx, levelItemIDs)
			}
			ensureSupplyLoaded(levelItemIDs)

			for _, k := range levelKeys {
				processed[k] = true
				b := buckets[k]
				info := itemMap[k.ItemID]
				supplyType := info.SupplyType
				if supplyType == "" {
					supplyType = mdmapi.SupplyTypeBuy
				}

				var availUsed, expInUsed, safetyAdd decimal.Decimal
				// MTO 严格隔离：不挪用公共 MTS 库存（除非明确无跟踪号）
				if b.Strategy == model.StrategyMTS {
					avail := mtsAvailLeft[k.ItemID]
					if avail.IsPositive() {
						if avail.GreaterThanOrEqual(b.GrossQty) {
							availUsed = b.GrossQty
						} else {
							availUsed = avail
						}
						mtsAvailLeft[k.ItemID] = avail.Sub(availUsed)
					}
					remAfterStock := b.GrossQty.Sub(availUsed)
					if remAfterStock.IsPositive() && req.IncludeExpectedIn {
						exp := mtsExpInLeft[k.ItemID]
						if exp.IsPositive() {
							if exp.GreaterThanOrEqual(remAfterStock) {
								expInUsed = remAfterStock
							} else {
								expInUsed = exp
							}
							mtsExpInLeft[k.ItemID] = exp.Sub(expInUsed)
						}
					}
					if req.IncludeSafetyStock && info.SafetyStock.IsPositive() {
						if mtsAvailLeft[k.ItemID].LessThan(info.SafetyStock) {
							safetyAdd = info.SafetyStock.Sub(mtsAvailLeft[k.ItemID])
						}
					}
				}

				netQty := b.GrossQty.Sub(availUsed).Sub(expInUsed).Add(safetyAdd)
				if netQty.IsNegative() {
					netQty = decimal.Zero
				}
				plannedQty := ApplyLotSizing(netQty, info.LotRule, info.MinOrderQty, info.LotMultiple)

				detail := model.PlanMrpDetail{
					RunID:          run.ID,
					LLC:            level,
					ItemID:         k.ItemID,
					PlanStrategy:   b.Strategy,
					PlanTrackNo:    b.TrackNo,
					SupplyType:     supplyType,
					GrossQty:       money.RoundQty(b.GrossQty, 6),
					AvailStockQty:  money.RoundQty(availUsed, 6),
					ExpectedInQty:  money.RoundQty(expInUsed, 6),
					SafetyStockQty: money.RoundQty(safetyAdd, 6),
					NetQty:         money.RoundQty(netQty, 6),
					PlannedQty:     plannedQty,
					RequiredDate:   b.ReqDate,
					SourceDemands:  b.Sources,
				}
				details = append(details, detail)

				if !plannedQty.IsPositive() {
					continue
				}

				// 生成计划订单（自制 make 或外购 buy）
				leadDays := info.LeadTimeDays
				if leadDays < 0 {
					leadDays = 0
				}
				planEnd := b.ReqDate
				planStart := planEnd.AddDate(0, 0, -leadDays)
				if planStart.Before(time.Now().Truncate(24 * time.Hour)) {
					planStart = time.Now().Truncate(24 * time.Hour)
				}

				var bomID *uuid.UUID
				if supplyType == mdmapi.SupplyTypeMake && s.mdm != nil {
					if bomSum, err := s.mdm.GetDefaultBom(txCtx, k.ItemID); err == nil && bomSum != nil {
						idCopy := bomSum.ID
						bomID = &idCopy
						// 展开单层子件作为下层相依需求（含损耗率）
						if children, err := s.mdm.ExplodeBom(txCtx, bomSum.ID, plannedQty, mdmapi.BomExplodeOpts{
							MultiLevel:   false,
							MergeSame:    true,
							IncludeScrap: true,
						}); err == nil {
							for _, ch := range children {
								if _, ok := llcMap[ch.ChildItemID]; !ok || llcMap[ch.ChildItemID] <= level {
									llcMap[ch.ChildItemID] = level + 1
									if level+1 > maxLLC && level+1 <= 15 {
										maxLLC = level + 1
									}
								}
								for _, src := range b.Sources {
									// 将来源溯源透传给下层子件
									addNeed(ch.ChildItemID, b.Strategy, b.TrackNo, ch.NetQty, planStart, b.Priority, model.SourceDemandRef{
										DemandID:     src.DemandID,
										DemandNo:     src.DemandNo,
										DemandType:   src.DemandType,
										SourceBillNo: src.SourceBillNo,
										Qty:          ch.NetQty,
									})
									break
								}
								if len(b.Sources) == 0 {
									addNeed(ch.ChildItemID, b.Strategy, b.TrackNo, ch.NetQty, planStart, b.Priority, model.SourceDemandRef{
										DemandType: model.DemandTypeMfgComponent,
										Qty:        ch.NetQty,
									})
								}
							}
						}
					}
				}

				poNo, _ := s.nextCode(txCtx, billtype.PlanOrder, "PLO")
				orderSupply := mdmapi.SupplyTypeBuy
				if supplyType == mdmapi.SupplyTypeMake {
					orderSupply = mdmapi.SupplyTypeMake
				}
				runIDCopy := run.ID
				unitID := info.BaseUnitID
				orders = append(orders, model.PlanOrder{
					BillNo:        poNo,
					MrpRunID:      &runIDCopy,
					SupplyType:    orderSupply,
					ItemID:        k.ItemID,
					BomID:         bomID,
					UnitID:        unitID,
					Qty:           plannedQty,
					PlanStartDate: planStart,
					PlanEndDate:   planEnd,
					PlanStrategy:  b.Strategy,
					PlanTrackNo:   b.TrackNo,
					Priority:      b.Priority,
					Status:        model.PlanOrderSuggested,
					SourceDemands: b.Sources,
				})
			}
		}

		if len(details) > 0 {
			if err := db.Create(&details).Error; err != nil {
				return err
			}
		}
		if len(orders) > 0 {
			if err := db.Create(&orders).Error; err != nil {
				return err
			}
		}

		makeCnt, buyCnt := 0, 0
		for _, o := range orders {
			if o.SupplyType == mdmapi.SupplyTypeMake {
				makeCnt++
			} else {
				buyCnt++
			}
		}
		now := time.Now()
		run.Status = "done"
		run.OrderCount = len(orders)
		run.MakeCount = makeCnt
		run.BuyCount = buyCnt
		run.DurationMs = time.Since(startedAt).Milliseconds()
		run.FinishedAt = &now
		if err := db.Model(&model.PlanMrpRun{}).Where("id = ?", run.ID).Updates(map[string]any{
			"status":      run.Status,
			"order_count": run.OrderCount,
			"make_count":  run.MakeCount,
			"buy_count":   run.BuyCount,
			"duration_ms": run.DurationMs,
			"finished_at": run.FinishedAt,
		}).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &MrpRunDetailResp{
		Run:     run,
		Details: s.enrichMrpDetails(ctx, details),
		Orders:  s.enrichPlanOrders(ctx, orders),
	}, nil
}

func (s *Service) ListMrpRuns(ctx context.Context, page, pageSize int) ([]model.PlanMrpRun, int64, error) {
	page, pageSize = NormalizePage(page, pageSize)
	db := pgdb.DB(ctx).Model(&model.PlanMrpRun{})
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.PlanMrpRun
	if err := db.Order("started_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (s *Service) GetMrpRun(ctx context.Context, id uuid.UUID) (*MrpRunDetailResp, error) {
	db := pgdb.DB(ctx)
	var run model.PlanMrpRun
	if err := db.Where("id = ?", id).First(&run).Error; err != nil {
		return nil, httpx.NotFound("MRP 运算记录不存在")
	}
	var details []model.PlanMrpDetail
	if err := db.Where("run_id = ?", id).Order("llc ASC, required_date ASC").Find(&details).Error; err != nil {
		return nil, err
	}
	var orders []model.PlanOrder
	if err := db.Where("mrp_run_id = ?", id).Order("supply_type ASC, plan_start_date ASC").Find(&orders).Error; err != nil {
		return nil, err
	}
	return &MrpRunDetailResp{
		Run:     run,
		Details: s.enrichMrpDetails(ctx, details),
		Orders:  s.enrichPlanOrders(ctx, orders),
	}, nil
}

func (s *Service) enrichMrpDetails(ctx context.Context, rows []model.PlanMrpDetail) []MrpDetailView {
	itemIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		itemIDs = append(itemIDs, r.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	out := make([]MrpDetailView, 0, len(rows))
	for _, r := range rows {
		it := itemMap[r.ItemID]
		out = append(out, MrpDetailView{
			PlanMrpDetail: r,
			ItemCode:      it.ItemCode,
			ItemName:      it.ItemName,
			Spec:          it.Spec,
			UnitName:      it.BaseUnitName,
		})
	}
	return out
}
