package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/plan/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ============================================================================
// 需求池（plan_demand）CRUD、同步销售需求与预测冲减（docs/25 §2）
// ============================================================================

type DemandQuery struct {
	Keyword      string
	DemandType   string
	PlanStrategy string
	Status       string
	PlanTrackNo  string
	Page         int
	PageSize     int
}

type SaveDemandReq struct {
	DemandType   string          `json:"demandType"`
	ItemID       uuid.UUID       `json:"itemId" binding:"required"`
	UnitID       uuid.UUID       `json:"unitId"`
	Qty          decimal.Decimal `json:"qty" binding:"required"`
	RequiredDate time.Time       `json:"requiredDate" binding:"required"`
	PlanStrategy string          `json:"planStrategy"`
	PlanTrackNo  string          `json:"planTrackNo"`
	Priority     int             `json:"priority"`
	Remark       string          `json:"remark"`
}

type DemandView struct {
	model.PlanDemand
	ItemCode   string `json:"itemCode,omitempty"`
	ItemName   string `json:"itemName,omitempty"`
	Spec       string `json:"spec,omitempty"`
	UnitName   string `json:"unitName,omitempty"`
	SupplyType string `json:"supplyType,omitempty"`
}

type SyncSalesDemandsResp struct {
	SyncedCount   int `json:"syncedCount"`
	ConsumedCount int `json:"consumedCount"`
}

func (s *Service) ListDemands(ctx context.Context, q DemandQuery) ([]DemandView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.PlanDemand{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("bill_no ILIKE ? OR source_bill_no ILIKE ? OR plan_track_no ILIKE ?", like, like, like)
	}
	if q.DemandType != "" {
		db = db.Where("demand_type = ?", q.DemandType)
	}
	if q.PlanStrategy != "" {
		db = db.Where("plan_strategy = ?", q.PlanStrategy)
	}
	if q.Status != "" {
		db = db.Where("status = ?", q.Status)
	}
	if trk := strings.TrimSpace(q.PlanTrackNo); trk != "" {
		db = db.Where("plan_track_no ILIKE ?", "%"+trk+"%")
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.PlanDemand
	if err := db.Order("required_date ASC, priority ASC, created_at DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return s.enrichDemandViews(ctx, rows), total, nil
}

func (s *Service) CreateDemand(ctx context.Context, req SaveDemandReq) (*DemandView, error) {
	if !req.Qty.IsPositive() {
		return nil, httpx.BadRequest("需求数量必须大于 0")
	}
	dType := strings.TrimSpace(req.DemandType)
	if dType == "" {
		dType = model.DemandTypeManual
	}
	strategy := strings.TrimSpace(req.PlanStrategy)
	if strategy == "" {
		strategy = model.StrategyMTS
	}
	unitID := req.UnitID
	if unitID == uuid.Nil && s.mdm != nil {
		if items, err := s.mdm.GetItems(ctx, []uuid.UUID{req.ItemID}); err == nil {
			unitID = items[req.ItemID].BaseUnitID
		}
	}
	priority := req.Priority
	if priority <= 0 {
		priority = 5
	}
	billNo, err := s.nextCode(ctx, billtype.PlanDemand, "DMD")
	if err != nil {
		return nil, err
	}
	uid := currentUserID(ctx)
	row := &model.PlanDemand{
		BillNo:       billNo,
		DemandType:   dType,
		ItemID:       req.ItemID,
		UnitID:       unitID,
		Qty:          req.Qty,
		ConsumedQty:  decimal.Zero,
		NetQty:       req.Qty,
		RequiredDate: req.RequiredDate,
		PlanStrategy: strategy,
		PlanTrackNo:  strings.TrimSpace(req.PlanTrackNo),
		Priority:     priority,
		Status:       "open",
		Remark:       strings.TrimSpace(req.Remark),
	}
	row.CreatedBy = uid
	row.UpdatedBy = uid
	if err := pgdb.DB(ctx).Create(row).Error; err != nil {
		return nil, err
	}
	if dType == model.DemandTypeSalOrder || dType == model.DemandTypeSalForecast {
		_, _ = s.RecalcForecastConsumption(ctx)
		_ = pgdb.DB(ctx).Where("id = ?", row.ID).First(row).Error
	}
	views := s.enrichDemandViews(ctx, []model.PlanDemand{*row})
	return &views[0], nil
}

func (s *Service) UpdateDemand(ctx context.Context, id uuid.UUID, req SaveDemandReq) (*DemandView, error) {
	if !req.Qty.IsPositive() {
		return nil, httpx.BadRequest("需求数量必须大于 0")
	}
	db := pgdb.DB(ctx)
	var row model.PlanDemand
	if err := db.Where("id = ?", id).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("plan.err.demandNotFound")
		}
		return nil, err
	}
	netQty := req.Qty.Sub(row.ConsumedQty)
	if netQty.IsNegative() {
		netQty = decimal.Zero
	}
	strategy := strings.TrimSpace(req.PlanStrategy)
	if strategy == "" {
		strategy = row.PlanStrategy
	}
	priority := req.Priority
	if priority <= 0 {
		priority = row.Priority
	}
	if err := db.Model(&row).Updates(map[string]any{
		"item_id":       req.ItemID,
		"qty":           req.Qty,
		"net_qty":       netQty,
		"required_date": req.RequiredDate,
		"plan_strategy": strategy,
		"plan_track_no": strings.TrimSpace(req.PlanTrackNo),
		"priority":      priority,
		"remark":        strings.TrimSpace(req.Remark),
		"updated_by":    currentUserID(ctx),
		"updated_at":    time.Now(),
	}).Error; err != nil {
		return nil, err
	}
	_ = db.Where("id = ?", id).First(&row).Error
	views := s.enrichDemandViews(ctx, []model.PlanDemand{row})
	return &views[0], nil
}

func (s *Service) DeleteDemand(ctx context.Context, id uuid.UUID) error {
	res := pgdb.DB(ctx).Where("id = ?", id).Delete(&model.PlanDemand{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return httpx.NotFoundKey("plan.err.demandNotFound")
	}
	return nil
}

// SyncDemandsFromSales 从销售模块拉取已审核未关闭 SO / 销售计划 / 高概率商机并执行同月预测冲减。
func (s *Service) SyncDemandsFromSales(ctx context.Context, sourceType string) (*SyncSalesDemandsResp, error) {
	if s.sal == nil {
		return &SyncSalesDemandsResp{}, nil
	}
	docs, err := s.sal.ListDemandSources(ctx, sourceType)
	if err != nil {
		return nil, err
	}
	synced := 0
	err = s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		for _, doc := range docs {
			for _, ln := range doc.Lines {
				remain := ln.BaseQty.Sub(ln.DeliveredQty)
				if !remain.IsPositive() {
					continue
				}
				reqDate := doc.BillDate.AddDate(0, 0, 7)
				if ln.ExpectedDate != nil {
					reqDate = *ln.ExpectedDate
				}
				strategy := model.StrategyMTS
				trackNo := strings.TrimSpace(doc.PlanTrackNo)
				if doc.SourceType == billtype.SalOrder || doc.SourceType == billtype.SalOpportunity {
					if trackNo != "" {
						strategy = model.StrategyMTO
					}
				}
				var existing model.PlanDemand
				findErr := db.Where("source_type = ? AND source_line_id = ?", doc.SourceType, ln.LineID).First(&existing).Error
				if findErr == nil {
					net := remain.Sub(existing.ConsumedQty)
					if net.IsNegative() {
						net = decimal.Zero
					}
					if err := db.Model(&existing).Updates(map[string]any{
						"qty":           remain,
						"net_qty":       net,
						"required_date": reqDate,
						"plan_track_no": trackNo,
						"updated_at":    time.Now(),
					}).Error; err != nil {
						return err
					}
					synced++
					continue
				}
				billNo, err := s.nextCode(txCtx, billtype.PlanDemand, "DMD")
				if err != nil {
					return err
				}
				srcID := doc.SourceID
				srcLineID := ln.LineID
				row := model.PlanDemand{
					BillNo:       billNo,
					DemandType:   doc.SourceType,
					SourceType:   doc.SourceType,
					SourceID:     &srcID,
					SourceLineID: &srcLineID,
					SourceBillNo: doc.BillNo,
					CustomerID:   doc.CustomerID,
					ItemID:       ln.ItemID,
					UnitID:       ln.UnitID,
					Qty:          remain,
					ConsumedQty:  decimal.Zero,
					NetQty:       remain,
					RequiredDate: reqDate,
					PlanStrategy: strategy,
					PlanTrackNo:  trackNo,
					Priority:     5,
					Status:       "open",
					Remark:       fmt.Sprintf("来自 %s %s", doc.SourceType, doc.BillNo),
				}
				if err := db.Create(&row).Error; err != nil {
					return err
				}
				synced++
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	consumedCnt, err := s.RecalcForecastConsumption(ctx)
	if err != nil {
		return nil, err
	}
	return &SyncSalesDemandsResp{SyncedCount: synced, ConsumedCount: consumedCnt}, nil
}

// RecalcForecastConsumption 按策略（默认同月同物料）用 sal_order 确定需求冲减 sal_forecast 剩余预测数量。
func (s *Service) RecalcForecastConsumption(ctx context.Context) (int, error) {
	mode := "month"
	if s.bill != nil {
		if v, err := s.bill.GetParam(ctx, "plan.forecast.consume_mode"); err == nil && v != "" {
			mode = v
		}
	}
	if mode == "none" {
		return 0, nil
	}
	db := pgdb.DB(ctx)
	var rows []model.PlanDemand
	if err := db.Where("status <> ? AND demand_type IN ?", "closed", []string{model.DemandTypeSalOrder, model.DemandTypeSalForecast}).
		Find(&rows).Error; err != nil {
		return 0, err
	}
	updated := ApplyForecastConsumption(rows)
	cnt := 0
	for _, d := range updated {
		if d.DemandType != model.DemandTypeSalForecast {
			continue
		}
		if err := db.Model(&model.PlanDemand{}).Where("id = ?", d.ID).Updates(map[string]any{
			"consumed_qty": d.ConsumedQty,
			"net_qty":      d.NetQty,
			"updated_at":   time.Now(),
		}).Error; err == nil {
			cnt++
		}
	}
	return cnt, nil
}

// ApplyForecastConsumption 纯函数实现同月同物料预测冲减（便于单元测试验证）。
// 规则：同一物料同一 YYYY-MM 周期内，sal_order 汇总确定量依次冲减 sal_forecast，使总净需求 = max(SO, Forecast)。
func ApplyForecastConsumption(demands []model.PlanDemand) []model.PlanDemand {
	out := make([]model.PlanDemand, len(demands))
	copy(out, demands)

	// 统计每个 (item_id, YYYY-MM) 的 sal_order 确定需求总量
	soByBucket := make(map[string]decimal.Decimal)
	for i := range out {
		d := &out[i]
		if d.DemandType == model.DemandTypeSalOrder {
			d.ConsumedQty = decimal.Zero
			d.NetQty = d.Qty
			key := d.ItemID.String() + ":" + d.RequiredDate.Format("2006-01")
			soByBucket[key] = soByBucket[key].Add(d.Qty)
		}
	}

	// 按需求日期排序依次冲减同月同物料的 sal_forecast
	fcIdxs := make([]int, 0)
	for i := range out {
		if out[i].DemandType == model.DemandTypeSalForecast {
			fcIdxs = append(fcIdxs, i)
		}
	}
	sort.Slice(fcIdxs, func(i, j int) bool {
		return out[fcIdxs[i]].RequiredDate.Before(out[fcIdxs[j]].RequiredDate)
	})

	for _, idx := range fcIdxs {
		fc := &out[idx]
		key := fc.ItemID.String() + ":" + fc.RequiredDate.Format("2006-01")
		remSO := soByBucket[key]
		if remSO.IsPositive() {
			consume := remSO
			if fc.Qty.LessThan(consume) {
				consume = fc.Qty
			}
			fc.ConsumedQty = consume
			fc.NetQty = fc.Qty.Sub(consume)
			soByBucket[key] = remSO.Sub(consume)
		} else {
			fc.ConsumedQty = decimal.Zero
			fc.NetQty = fc.Qty
		}
	}
	return out
}

// ReleaseTrackNo 跟踪号调剂：将指定 MTO plan_track_no 的未投放计划订单和需求释放为公共 MTS。
func (s *Service) ReleaseTrackNo(ctx context.Context, trackNo string) (int64, error) {
	trk := strings.TrimSpace(trackNo)
	if trk == "" {
		return 0, httpx.BadRequest("跟踪号不能为空")
	}
	var affected int64
	err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		r1 := db.Model(&model.PlanDemand{}).
			Where("plan_track_no = ? AND status <> ?", trk, "closed").
			Updates(map[string]any{"plan_strategy": model.StrategyMTS, "plan_track_no": "", "updated_at": time.Now()})
		if r1.Error != nil {
			return r1.Error
		}
		r2 := db.Model(&model.PlanOrder{}).
			Where("plan_track_no = ? AND status IN ?", trk, []string{model.PlanOrderSuggested, model.PlanOrderConfirmed}).
			Updates(map[string]any{"plan_strategy": model.StrategyMTS, "plan_track_no": "", "updated_at": time.Now()})
		if r2.Error != nil {
			return r2.Error
		}
		affected = r1.RowsAffected + r2.RowsAffected
		return nil
	})
	return affected, err
}

func (s *Service) enrichDemandViews(ctx context.Context, rows []model.PlanDemand) []DemandView {
	itemIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		itemIDs = append(itemIDs, r.ItemID)
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	out := make([]DemandView, 0, len(rows))
	for _, r := range rows {
		it := itemMap[r.ItemID]
		out = append(out, DemandView{
			PlanDemand: r,
			ItemCode:   it.ItemCode,
			ItemName:   it.ItemName,
			Spec:       it.Spec,
			UnitName:   it.BaseUnitName,
			SupplyType: it.SupplyType,
		})
	}
	return out
}
