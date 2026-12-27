package service

import (
	"context"
	"errors"
	"strings"
	"time"

	invapi "base-admin/modules/scm/inv/api"
	"base-admin/modules/scm/inv/model"
	mdmapi "base-admin/modules/mdm/api"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/auditmeta"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// --- 纯函数：盘点差异计算、复盘判定与盲盘隐藏（可独立单测） ---

type CountLineEval struct {
	FinalQty    decimal.Decimal
	DiffQty     decimal.Decimal
	DiffRate    decimal.Decimal
	DiffAmount  decimal.Decimal
	NeedRecount bool
}

// EvaluateCountLine 根据账面数、一盘数、复盘数与阈值计算差异及是否需要复盘。
func EvaluateCountLine(bookQty decimal.Decimal, firstQty, recountQty *decimal.Decimal, unitCost, rateThreshold, amtThreshold decimal.Decimal) CountLineEval {
	finalQty := bookQty
	if recountQty != nil {
		finalQty = *recountQty
	} else if firstQty != nil {
		finalQty = *firstQty
	}
	diffQty := finalQty.Sub(bookQty)
	absDiff := diffQty.Abs()

	var diffRate decimal.Decimal
	if bookQty.IsPositive() {
		diffRate = absDiff.Div(bookQty).Round(4)
	} else if !diffQty.IsZero() {
		diffRate = decimal.NewFromInt(1)
	}

	diffAmt := money.RoundAmount(diffQty.Mul(unitCost))

	needRecount := false
	if recountQty == nil && firstQty != nil && !diffQty.IsZero() {
		if (rateThreshold.IsPositive() && diffRate.GreaterThan(rateThreshold)) ||
			(amtThreshold.IsPositive() && diffAmt.Abs().GreaterThan(amtThreshold)) {
			needRecount = true
		}
	}

	return CountLineEval{
		FinalQty:    finalQty,
		DiffQty:     diffQty,
		DiffRate:    diffRate,
		DiffAmount:  diffAmt,
		NeedRecount: needRecount,
	}
}

// IsValidCountType 校验 6 类盘点类型。
func IsValidCountType(t string) bool {
	switch t {
	case model.CountTypeFull, model.CountTypeCycle, model.CountTypeSpot, model.CountTypeMoved, model.CountTypeLocation, model.CountTypeCategory:
		return true
	default:
		return false
	}
}

// CountItemView 盘点单明细返回视图（支持盲盘隐藏账面数与差异数）。
type CountItemView struct {
	ID          uuid.UUID        `json:"id"`
	CountID     uuid.UUID        `json:"countId"`
	LineNo      int              `json:"lineNo"`
	ItemID      uuid.UUID        `json:"itemId"`
	ItemCode    string           `json:"itemCode,omitempty"`
	ItemName    string           `json:"itemName,omitempty"`
	Spec        string           `json:"spec,omitempty"`
	LocationID  uuid.UUID        `json:"locationId"`
	LocCode     string           `json:"locCode,omitempty"`
	LocName     string           `json:"locName,omitempty"`
	BatchID     uuid.UUID        `json:"batchId"`
	StockStatus string           `json:"stockStatus"`
	BookQty     *decimal.Decimal `json:"bookQty,omitempty"`
	FirstQty    *decimal.Decimal `json:"firstQty,omitempty"`
	RecountQty  *decimal.Decimal `json:"recountQty,omitempty"`
	FinalQty    *decimal.Decimal `json:"finalQty,omitempty"`
	DiffQty     *decimal.Decimal `json:"diffQty,omitempty"`
	DiffRate    *decimal.Decimal `json:"diffRate,omitempty"`
	UnitCost    *decimal.Decimal `json:"unitCost,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	DiffAmount  *decimal.Decimal `json:"diffAmount,omitempty" mask:"erp:field:inv_cost" sens:"S2"`
	NeedRecount   bool             `json:"needRecount"`
	SerialNos     []string         `json:"serialNos,omitempty"`
	SerialPoolID  *uuid.UUID       `json:"serialPoolId,omitempty"`
	SerialCount   int              `json:"serialCount"`
	SerialPreview []string         `json:"serialPreview,omitempty"`
	Remark        string           `json:"remark"`
}

// normalizeSerialNos 去空格、去空值并去重，避免重复序列号触发过账校验失败。
func normalizeSerialNos(raw []string) []string {
	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, item := range raw {
		sn := strings.TrimSpace(item)
		if sn == "" {
			continue
		}
		if _, ok := seen[sn]; ok {
			continue
		}
		seen[sn] = struct{}{}
		out = append(out, sn)
	}
	return out
}

// splitSerialNos 将逗号分隔的序列号文本还原为切片。
func splitSerialNos(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	return normalizeSerialNos(strings.Split(raw, ","))
}

// ApplyBlindMode 盲盘模式下在录入/复盘阶段隐藏账面数量与差异数，避免抄数。
func ApplyBlindMode(items []CountItemView, blindMode bool, status string) []CountItemView {
	if !blindMode {
		return items
	}
	if status != model.CountStatusCounting && status != model.CountStatusRecounting {
		return items
	}
	out := make([]CountItemView, len(items))
	for i, it := range items {
		it.BookQty = nil
		it.DiffQty = nil
		it.DiffRate = nil
		it.DiffAmount = nil
		out[i] = it
	}
	return out
}

// --- DTO ---

type CreateCountPlanReq struct {
	PlanName             string                  `json:"planName" binding:"required"`
	WarehouseID          uuid.UUID               `json:"warehouseId" binding:"required"`
	CountType            string                  `json:"countType" binding:"required"`
	BlindMode            bool                    `json:"blindMode"`
	FreezeStock          *bool                   `json:"freezeStock"`
	FilterConfig         model.CountFilterConfig `json:"filterConfig"`
	RecountRateThreshold *decimal.Decimal        `json:"recountRateThreshold"`
	RecountAmtThreshold  *decimal.Decimal        `json:"recountAmtThreshold"`
	Remark               string                  `json:"remark"`
}

type CountItemInput struct {
	ID         uuid.UUID        `json:"id" binding:"required"`
	FirstQty   *decimal.Decimal `json:"firstQty"`
	RecountQty   *decimal.Decimal `json:"recountQty"`
	SerialNos    []string         `json:"serialNos"`
	SerialPoolID *uuid.UUID       `json:"serialPoolId"`
	Remark       string           `json:"remark"`
}

type UpdateCountItemsReq struct {
	Items []CountItemInput `json:"items" binding:"required,min=1"`
}

type CountDetailResp struct {
	model.InvCount
	auditmeta.Names
	WhName string          `json:"whName,omitempty"`
	Items  []CountItemView `json:"items"`
}

type CountDiffDetailResp struct {
	model.InvCountDiff
	auditmeta.Names
	WhName string                   `json:"whName,omitempty"`
	Items  []model.InvCountDiffItem `json:"items"`
}

// --- Service 方法 ---

func (s *Service) ListCountPlans(ctx context.Context, whID *uuid.UUID, countType, status string, page, pageSize int) ([]model.InvCountPlan, int64, error) {
	page, pageSize = NormalizePage(page, pageSize)
	db := pgdb.DB(ctx).Model(&model.InvCountPlan{})
	if s.mdm != nil {
		var err error
		db, err = s.mdm.ApplyWarehouseScope(ctx, db, "warehouse_id")
		if err != nil {
			return nil, 0, err
		}
	}
	if whID != nil {
		db = db.Where("warehouse_id = ?", *whID)
	}
	if countType != "" {
		db = db.Where("count_type = ?", countType)
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, httpx.Internal("统计盘点方案失败", err)
	}
	var rows []model.InvCountPlan
	if err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, httpx.Internal("查询盘点方案失败", err)
	}
	return rows, total, nil
}

func (s *Service) GetCountPlan(ctx context.Context, id uuid.UUID) (*model.InvCountPlan, error) {
	var plan model.InvCountPlan
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&plan).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("盘点方案不存在")
		}
		return nil, httpx.Internal("查询盘点方案失败", err)
	}
	if err := s.checkWarehousePerm(ctx, plan.WarehouseID); err != nil {
		return nil, err
	}
	return &plan, nil
}

func (s *Service) CreateCountPlan(ctx context.Context, req CreateCountPlanReq) (*model.InvCountPlan, error) {
	if !IsValidCountType(req.CountType) {
		return nil, httpx.BadRequest("无效的盘点类型: " + req.CountType)
	}
	if err := s.checkWarehousePerm(ctx, req.WarehouseID); err != nil {
		return nil, err
	}
	planNo, err := s.nextBillNo(ctx, billtype.InvCountPlan, "CNP")
	if err != nil {
		return nil, err
	}
	freeze := true
	if req.FreezeStock != nil {
		freeze = *req.FreezeStock
	}
	rateTh := decimal.NewFromFloat(0.05)
	if req.RecountRateThreshold != nil && !req.RecountRateThreshold.IsNegative() {
		rateTh = *req.RecountRateThreshold
	}
	amtTh := decimal.NewFromInt(1000)
	if req.RecountAmtThreshold != nil && !req.RecountAmtThreshold.IsNegative() {
		amtTh = *req.RecountAmtThreshold
	}
	uid := currentUserID(ctx)
	now := time.Now()
	plan := model.InvCountPlan{
		BaseModel: pgdb.BaseModel{
			ID:        pgdb.NewID(),
			CreatedBy: uid,
			UpdatedBy: uid,
			CreatedAt: now,
			UpdatedAt: now,
		},
		PlanNo:               planNo,
		PlanName:             strings.TrimSpace(req.PlanName),
		WarehouseID:          req.WarehouseID,
		CountType:            req.CountType,
		BlindMode:            req.BlindMode,
		FreezeStock:          freeze,
		FilterConfig:         req.FilterConfig,
		RecountRateThreshold: rateTh,
		RecountAmtThreshold:  amtTh,
		Status:               model.CountStatusDraft,
		Remark:               strings.TrimSpace(req.Remark),
		Version:              1,
	}
	if err := pgdb.DB(ctx).Create(&plan).Error; err != nil {
		return nil, httpx.Internal("创建盘点方案失败", err)
	}
	return &plan, nil
}

// StartCountPlan 启动盘点方案：按 6 类盘点类型筛选库存快照生成盘点单，开启冻结时调用 Freeze。
func (s *Service) StartCountPlan(ctx context.Context, planID uuid.UUID) (*CountDetailResp, error) {
	uid := currentUserID(ctx)
	now := time.Now()
	var createdCountID uuid.UUID

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var plan model.InvCountPlan
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", planID).First(&plan).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("盘点方案不存在")
			}
			return httpx.Internal("查询盘点方案失败", err)
		}
		if err := s.checkWarehousePerm(txCtx, plan.WarehouseID); err != nil {
			return err
		}
		if plan.Status != model.CountStatusDraft {
			return httpx.Conflict("只有草稿状态的盘点方案允许启动")
		}

		// 按 6 类盘点类型筛选库存维度
		q := db.Model(&model.InvStock{}).Where("warehouse_id = ?", plan.WarehouseID)
		switch plan.CountType {
		case model.CountTypeSpot, model.CountTypeCycle:
			if len(plan.FilterConfig.ItemIDs) > 0 {
				q = q.Where("item_id IN ?", plan.FilterConfig.ItemIDs)
			}
		case model.CountTypeLocation:
			if len(plan.FilterConfig.LocationIDs) > 0 {
				q = q.Where("location_id IN ?", plan.FilterConfig.LocationIDs)
			}
		case model.CountTypeMoved:
			days := plan.FilterConfig.MovedDays
			if days <= 0 {
				days = 30
			}
			since := now.AddDate(0, 0, -days)
			var movedItemIDs []uuid.UUID
			if err := db.Model(&model.InvLedger{}).
				Distinct("item_id").
				Where("warehouse_id = ? AND posted_at >= ?", plan.WarehouseID, since).
				Pluck("item_id", &movedItemIDs).Error; err != nil {
				return httpx.Internal("筛选动碰物料失败", err)
			}
			if len(movedItemIDs) == 0 {
				return httpx.BadRequest("近指定天数内无发生流水的动碰物料")
			}
			q = q.Where("item_id IN ?", movedItemIDs)
		case model.CountTypeCategory:
			// 先查仓内全部库存再按 mdm 物料分类过滤
		case model.CountTypeFull:
			// 整仓全部库存
		}

		var stocks []model.InvStock
		if err := q.Order("item_id ASC, location_id ASC, batch_id ASC").Find(&stocks).Error; err != nil {
			return httpx.Internal("查询盘点范围库存失败", err)
		}

		// category 过滤（通过 mdm.GetItems 检查 CategoryID）
		if plan.CountType == model.CountTypeCategory && len(plan.FilterConfig.CategoryIDs) > 0 && s.mdm != nil && len(stocks) > 0 {
			catSet := uuidSet(plan.FilterConfig.CategoryIDs)
			itemIDs := make([]uuid.UUID, 0, len(stocks))
			for _, st := range stocks {
				itemIDs = append(itemIDs, st.ItemID)
			}
			itemMap, err := s.mdm.GetItems(txCtx, itemIDs)
			if err != nil {
				return err
			}
			filtered := make([]model.InvStock, 0, len(stocks))
			for _, st := range stocks {
				if it, ok := itemMap[st.ItemID]; ok && it.CategoryID != nil && hasUUID(catSet, *it.CategoryID) {
					filtered = append(filtered, st)
				}
			}
			stocks = filtered
		}

		countNo, err := s.nextBillNo(txCtx, billtype.InvCount, "CNT")
		if err != nil {
			return err
		}
		countID := pgdb.NewID()
		createdCountID = countID

		countItems := make([]model.InvCountItem, 0, len(stocks))
		for i, st := range stocks {
			uc, _ := s.GetAvgCost(txCtx, st.WarehouseID, st.ItemID)
			countItems = append(countItems, model.InvCountItem{
				ID:          pgdb.NewID(),
				CountID:     countID,
				LineNo:      i + 1,
				ItemID:      st.ItemID,
				LocationID:  st.LocationID,
				BatchID:     st.BatchID,
				StockStatus: st.StockStatus,
				BookQty:     st.OnHandQty,
				DiffQty:     decimal.Zero,
				DiffRate:    decimal.Zero,
				UnitCost:    uc,
				DiffAmount:  decimal.Zero,
				NeedRecount: false,
			})
		}

		cnt := model.InvCount{
			BaseModel: pgdb.BaseModel{
				ID:        countID,
				CreatedBy: uid,
				UpdatedBy: uid,
				CreatedAt: now,
				UpdatedAt: now,
			},
			CountNo:      countNo,
			PlanID:       plan.ID,
			WarehouseID:  plan.WarehouseID,
			CountType:    plan.CountType,
			BlindMode:    plan.BlindMode,
			FreezeStock:  plan.FreezeStock,
			SnapshotAt:   now,
			Status:       model.CountStatusCounting,
			TotalItems:   len(countItems),
			DiffItems:    0,
			RecountItems: 0,
			Remark:       plan.Remark,
			Version:      1,
		}
		if err := db.Create(&cnt).Error; err != nil {
			return httpx.Internal("生成盘点单失败", err)
		}
		if len(countItems) > 0 {
			if err := db.Create(&countItems).Error; err != nil {
				return httpx.Internal("生成盘点单明细失败", err)
			}
		}

		// 若开启冻结库存，向 inv_freeze 写入冻结记录
		if plan.FreezeStock {
			targets := buildFreezeTargets(plan, stocks)
			if err := s.Freeze(txCtx, plan.ID, targets); err != nil {
				return err
			}
		}

		return db.Model(&plan).Updates(map[string]any{
			"status":      model.CountStatusCounting,
			"snapshot_at": now,
			"version":     gorm.Expr("version + 1"),
			"updated_by":  uid,
			"updated_at":  now,
		}).Error
	}); err != nil {
		return nil, err
	}
	return s.GetCount(ctx, createdCountID)
}

// CancelCountPlan 取消未完成的盘点方案，并同事务解冻对应库存冻结记录（防止盘点中途放弃导致库存永久锁死）。
func (s *Service) CancelCountPlan(ctx context.Context, planID uuid.UUID) (*model.InvCountPlan, error) {
	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var plan model.InvCountPlan
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", planID).First(&plan).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("盘点方案不存在")
			}
			return err
		}
		if err := s.checkWarehousePerm(txCtx, plan.WarehouseID); err != nil {
			return err
		}
		if plan.Status == model.CountStatusCompleted || plan.Status == model.CountStatusCancelled {
			return httpx.BadRequest("已完成或已取消的盘点方案不允许再次取消")
		}
		var approvedDiffCnt int64
		if err := db.Model(&model.InvCountDiff{}).
			Joins("JOIN inv_count c ON c.id = inv_count_diff.count_id AND c.deleted_at IS NULL").
			Where("c.plan_id = ? AND inv_count_diff.doc_status = ?", plan.ID, docstate.Approved).
			Count(&approvedDiffCnt).Error; err != nil {
			return err
		}
		if approvedDiffCnt > 0 {
			return httpx.BadRequest("该盘点方案存在已审核过账的盘盈盘亏单，不允许取消")
		}
		if err := s.Unfreeze(txCtx, plan.ID); err != nil {
			return err
		}
		now := time.Now()
		uid := currentUserID(txCtx)
		if err := db.Model(&model.InvCount{}).
			Where("plan_id = ? AND status <> ?", plan.ID, model.CountStatusCompleted).
			Updates(map[string]any{
				"status":     model.CountStatusCancelled,
				"updated_by": uid,
				"updated_at": now,
			}).Error; err != nil {
			return err
		}
		if err := db.Model(&model.InvCountDiff{}).
			Where("count_id IN (SELECT id FROM inv_count WHERE plan_id = ?) AND doc_status <> ?", plan.ID, docstate.Approved).
			Updates(map[string]any{
				"doc_status": docstate.Voided,
				"updated_by": uid,
				"updated_at": now,
			}).Error; err != nil {
			return err
		}
		return db.Model(&model.InvCountPlan{}).Where("id = ?", plan.ID).Updates(map[string]any{
			"status":     model.CountStatusCancelled,
			"version":    gorm.Expr("version + 1"),
			"updated_by": uid,
			"updated_at": now,
		}).Error
	}); err != nil {
		return nil, err
	}
	return s.GetCountPlan(ctx, planID)
}

func buildFreezeTargets(plan model.InvCountPlan, stocks []model.InvStock) []invapi.FreezeTarget {
	if plan.CountType == model.CountTypeFull {
		return []invapi.FreezeTarget{{
			WarehouseID: plan.WarehouseID,
			LocationID:  invapi.ZeroUUID,
			ItemID:      invapi.ZeroUUID,
		}}
	}
	if plan.CountType == model.CountTypeLocation && len(plan.FilterConfig.LocationIDs) > 0 {
		out := make([]invapi.FreezeTarget, 0, len(plan.FilterConfig.LocationIDs))
		for _, locID := range plan.FilterConfig.LocationIDs {
			out = append(out, invapi.FreezeTarget{
				WarehouseID: plan.WarehouseID,
				LocationID:  locID,
				ItemID:      invapi.ZeroUUID,
			})
		}
		return out
	}
	if len(stocks) == 0 {
		return []invapi.FreezeTarget{{
			WarehouseID: plan.WarehouseID,
			LocationID:  invapi.ZeroUUID,
			ItemID:      invapi.ZeroUUID,
		}}
	}
	out := make([]invapi.FreezeTarget, 0, len(stocks))
	for _, st := range stocks {
		out = append(out, invapi.FreezeTarget{
			WarehouseID: st.WarehouseID,
			LocationID:  st.LocationID,
			ItemID:      st.ItemID,
		})
	}
	return out
}

func (s *Service) ListCounts(ctx context.Context, whID *uuid.UUID, countType, status string, page, pageSize int) ([]model.InvCount, int64, error) {
	page, pageSize = NormalizePage(page, pageSize)
	db := pgdb.DB(ctx).Model(&model.InvCount{})
	if s.mdm != nil {
		var err error
		db, err = s.mdm.ApplyWarehouseScope(ctx, db, "warehouse_id")
		if err != nil {
			return nil, 0, err
		}
	}
	if whID != nil {
		db = db.Where("warehouse_id = ?", *whID)
	}
	if countType != "" {
		db = db.Where("count_type = ?", countType)
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, httpx.Internal("统计盘点单失败", err)
	}
	var rows []model.InvCount
	if err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, httpx.Internal("查询盘点单失败", err)
	}
	if len(rows) > 0 {
		planIDs := make([]uuid.UUID, 0, len(rows))
		seen := make(map[uuid.UUID]struct{}, len(rows))
		for _, r := range rows {
			if _, ok := seen[r.PlanID]; !ok {
				seen[r.PlanID] = struct{}{}
				planIDs = append(planIDs, r.PlanID)
			}
		}
		var plans []model.InvCountPlan
		if err := pgdb.DB(ctx).Select("id, plan_no").Where("id IN ?", planIDs).Find(&plans).Error; err == nil {
			planMap := make(map[uuid.UUID]string, len(plans))
			for _, p := range plans {
				planMap[p.ID] = p.PlanNo
			}
			for i := range rows {
				rows[i].PlanNo = planMap[rows[i].PlanID]
			}
		}
	}
	return rows, total, nil
}

func (s *Service) GetCount(ctx context.Context, id uuid.UUID) (*CountDetailResp, error) {
	var cnt model.InvCount
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&cnt).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("盘点单不存在")
		}
		return nil, httpx.Internal("查询盘点单失败", err)
	}
	if err := s.checkWarehousePerm(ctx, cnt.WarehouseID); err != nil {
		return nil, err
	}
	var rawItems []model.InvCountItem
	if err := pgdb.DB(ctx).Where("count_id = ?", id).Order("line_no ASC").Find(&rawItems).Error; err != nil {
		return nil, httpx.Internal("查询盘点明细失败", err)
	}

	itemIDs := make([]uuid.UUID, 0, len(rawItems))
	for _, it := range rawItems {
		itemIDs = append(itemIDs, it.ItemID)
	}
	itemMap := make(map[uuid.UUID]mdmapi.ItemInfo)
	var whName string
	locIDs := make([]uuid.UUID, 0, len(rawItems))
	locSeen := make(map[uuid.UUID]struct{})
	for _, r := range rawItems {
		if r.LocationID != invapi.ZeroUUID {
			if _, ok := locSeen[r.LocationID]; !ok {
				locSeen[r.LocationID] = struct{}{}
				locIDs = append(locIDs, r.LocationID)
			}
		}
	}
	locMap := make(map[uuid.UUID]mdmapi.LocationInfo)
	if s.mdm != nil {
		if wh, err := s.mdm.GetWarehouse(ctx, cnt.WarehouseID); err == nil && wh != nil {
			whName = wh.WhName
		}
		if len(itemIDs) > 0 {
			if m, err := s.mdm.GetItems(ctx, itemIDs); err == nil {
				itemMap = m
			}
		}
		if len(locIDs) > 0 {
			if m, err := s.mdm.GetLocations(ctx, locIDs); err == nil {
				locMap = m
			}
		}
	}

	var poolIDs []uuid.UUID
	for _, r := range rawItems {
		if r.SerialPoolID != nil && *r.SerialPoolID != uuid.Nil {
			poolIDs = append(poolIDs, *r.SerialPoolID)
		}
	}
	var poolSums map[uuid.UUID]invapi.SerialPoolSummary
	if len(poolIDs) > 0 {
		var sErr error
		poolSums, sErr = s.GetSerialPoolSummaries(ctx, poolIDs)
		if sErr != nil {
			return nil, sErr
		}
	}

	views := make([]CountItemView, 0, len(rawItems))
	for _, r := range rawItems {
		bq, dq, dr, uc, da := r.BookQty, r.DiffQty, r.DiffRate, r.UnitCost, r.DiffAmount
		it := itemMap[r.ItemID]
		loc := locMap[r.LocationID]
		snCnt := r.SerialCount
		var snPreview []string
		if r.SerialPoolID != nil && *r.SerialPoolID != uuid.Nil {
			if sum, ok := poolSums[*r.SerialPoolID]; ok {
				snCnt = sum.Count
				snPreview = sum.Preview
			}
		}
		views = append(views, CountItemView{
			ID:            r.ID,
			CountID:       r.CountID,
			LineNo:        r.LineNo,
			ItemID:        r.ItemID,
			ItemCode:      it.ItemCode,
			ItemName:      it.ItemName,
			Spec:          it.Spec,
			LocationID:    r.LocationID,
			LocCode:       loc.LocCode,
			LocName:       loc.LocName,
			BatchID:       r.BatchID,
			StockStatus:   r.StockStatus,
			BookQty:       &bq,
			FirstQty:      r.FirstQty,
			RecountQty:    r.RecountQty,
			FinalQty:      r.FinalQty,
			DiffQty:       &dq,
			DiffRate:      &dr,
			UnitCost:      &uc,
			DiffAmount:    &da,
			NeedRecount:   r.NeedRecount,
			SerialPoolID:  r.SerialPoolID,
			SerialCount:   snCnt,
			SerialPreview: snPreview,
			Remark:        r.Remark,
		})
	}
	views = ApplyBlindMode(views, cnt.BlindMode, cnt.Status)
	resp := &CountDetailResp{
		InvCount: cnt,
		Names:    auditmeta.ResolveNames(ctx, nil, cnt.CreatedBy, cnt.UpdatedBy, nil),
		WhName:   whName,
		Items:    views,
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

// UpdateCountItems 录入一盘数/复盘数并自动判定差异与复盘标志。
func (s *Service) UpdateCountItems(ctx context.Context, countID uuid.UUID, req UpdateCountItemsReq) (*CountDetailResp, error) {
	uid := currentUserID(ctx)
	now := time.Now()

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var cnt model.InvCount
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", countID).First(&cnt).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("盘点单不存在")
			}
			return httpx.Internal("查询盘点单失败", err)
		}
		if err := s.checkWarehousePerm(txCtx, cnt.WarehouseID); err != nil {
			return err
		}
		if cnt.Status != model.CountStatusCounting && cnt.Status != model.CountStatusRecounting {
			return httpx.Conflict("当前盘点单状态不允许录入实盘数")
		}

		var plan model.InvCountPlan
		rateTh := decimal.NewFromFloat(0.05)
		amtTh := decimal.NewFromInt(1000)
		if err := db.Where("id = ?", cnt.PlanID).First(&plan).Error; err == nil {
			rateTh = plan.RecountRateThreshold
			amtTh = plan.RecountAmtThreshold
		}

		var items []model.InvCountItem
		if err := db.Where("count_id = ?", countID).Find(&items).Error; err != nil {
			return httpx.Internal("查询盘点明细失败", err)
		}
		itemMap := make(map[uuid.UUID]*model.InvCountItem, len(items))
		for i := range items {
			itemMap[items[i].ID] = &items[i]
		}

		for _, in := range req.Items {
			row, ok := itemMap[in.ID]
			if !ok {
				return httpx.NotFound("盘点明细行不存在")
			}
			if in.FirstQty != nil {
				if in.FirstQty.IsNegative() {
					return httpx.BadRequest("一盘数量不能为负")
				}
				v := *in.FirstQty
				row.FirstQty = &v
			}
			if in.RecountQty != nil {
				if in.RecountQty.IsNegative() {
					return httpx.BadRequest("复盘数量不能为负")
				}
				v := *in.RecountQty
				row.RecountQty = &v
			}
			if in.SerialPoolID != nil || in.SerialNos != nil {
				pid, cnt, sErr := s.SyncSerialPool(txCtx, in.SerialPoolID, in.SerialNos)
				if sErr != nil {
					return sErr
				}
				row.SerialPoolID = pid
				row.SerialCount = cnt
			}
			if strings.TrimSpace(in.Remark) != "" {
				row.Remark = strings.TrimSpace(in.Remark)
			}

			ev := EvaluateCountLine(row.BookQty, row.FirstQty, row.RecountQty, row.UnitCost, rateTh, amtTh)
			fq := ev.FinalQty
			row.FinalQty = &fq
			row.DiffQty = ev.DiffQty
			row.DiffRate = ev.DiffRate
			row.DiffAmount = ev.DiffAmount
			row.NeedRecount = ev.NeedRecount

			if err := db.Model(row).Updates(map[string]any{
				"first_qty":      row.FirstQty,
				"recount_qty":    row.RecountQty,
				"final_qty":      row.FinalQty,
				"diff_qty":       row.DiffQty,
				"diff_rate":      row.DiffRate,
				"diff_amount":    row.DiffAmount,
				"need_recount":   row.NeedRecount,
				"serial_pool_id": row.SerialPoolID,
				"serial_count":   row.SerialCount,
				"remark":         row.Remark,
			}).Error; err != nil {
				return httpx.Internal("更新盘点明细失败", err)
			}
		}

		diffCount := 0
		recountCount := 0
		for _, r := range items {
			if !r.DiffQty.IsZero() {
				diffCount++
			}
			if r.NeedRecount {
				recountCount++
			}
		}
		nextStatus := model.CountStatusCounting
		if recountCount > 0 {
			nextStatus = model.CountStatusRecounting
		}
		return db.Model(&cnt).Updates(map[string]any{
			"diff_items":    diffCount,
			"recount_items": recountCount,
			"status":        nextStatus,
			"version":       gorm.Expr("version + 1"),
			"updated_by":    uid,
			"updated_at":    now,
		}).Error
	}); err != nil {
		return nil, err
	}
	return s.GetCount(ctx, countID)
}

// GenerateCountDiff 一键生成盘盈盘亏单（若无差异则直接完成盘点并自动解冻）。
func (s *Service) GenerateCountDiff(ctx context.Context, countID uuid.UUID) (*CountDiffDetailResp, error) {
	uid := currentUserID(ctx)
	now := time.Now()
	var createdDiffID uuid.UUID

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var cnt model.InvCount
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", countID).First(&cnt).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("盘点单不存在")
			}
			return httpx.Internal("查询盘点单失败", err)
		}
		if err := s.checkWarehousePerm(txCtx, cnt.WarehouseID); err != nil {
			return err
		}
		if cnt.Status != model.CountStatusCounting && cnt.Status != model.CountStatusRecounting {
			return httpx.Conflict("当前盘点单状态不允许生成盘盈盘亏单")
		}

		var items []model.InvCountItem
		if err := db.Where("count_id = ?", countID).Order("line_no ASC").Find(&items).Error; err != nil {
			return httpx.Internal("查询盘点明细失败", err)
		}

		diffItems := make([]model.InvCountDiffItem, 0)
		profitQty, profitAmt := decimal.Zero, decimal.Zero
		lossQty, lossAmt := decimal.Zero, decimal.Zero
		diffID := pgdb.NewID()
		lineNo := 0

		for _, it := range items {
			if it.DiffQty.IsZero() {
				continue
			}
			lineNo++
			dir := invapi.DirectionIn
			qty := it.DiffQty
			amt := money.RoundAmount(qty.Mul(it.UnitCost))
			if it.DiffQty.IsNegative() {
				dir = invapi.DirectionOut
				qty = it.DiffQty.Abs()
				amt = money.RoundAmount(qty.Mul(it.UnitCost))
				lossQty = lossQty.Add(qty)
				lossAmt = lossAmt.Add(amt)
			} else {
				profitQty = profitQty.Add(qty)
				profitAmt = profitAmt.Add(amt)
			}
			diffItems = append(diffItems, model.InvCountDiffItem{
				ID:          pgdb.NewID(),
				DiffID:      diffID,
				CountItemID: it.ID,
				LineNo:      lineNo,
				ItemID:      it.ItemID,
				LocationID:  it.LocationID,
				BatchID:     it.BatchID,
				StockStatus: it.StockStatus,
				Direction:   dir,
				Qty:         qty,
				UnitCost:     it.UnitCost,
				Amount:       amt,
				SerialPoolID: it.SerialPoolID,
				SerialCount:  it.SerialCount,
				Remark:       it.Remark,
			})
		}

		// 无任何差异：直接完成盘点并解冻
		if len(diffItems) == 0 {
			if cnt.FreezeStock {
				if err := s.Unfreeze(txCtx, cnt.PlanID); err != nil {
					return err
				}
			}
			if err := db.Model(&cnt).Updates(map[string]any{
				"status":     model.CountStatusCompleted,
				"version":    gorm.Expr("version + 1"),
				"updated_by": uid,
				"updated_at": now,
			}).Error; err != nil {
				return httpx.Internal("更新盘点单状态失败", err)
			}
			return db.Model(&model.InvCountPlan{}).Where("id = ?", cnt.PlanID).Updates(map[string]any{
				"status":     model.CountStatusCompleted,
				"version":    gorm.Expr("version + 1"),
				"updated_by": uid,
				"updated_at": now,
			}).Error
		}

		billNo, err := s.nextBillNo(txCtx, billtype.InvCountDiff, "CND")
		if err != nil {
			return err
		}
		diffDoc := model.InvCountDiff{
			BaseModel: pgdb.BaseModel{
				ID:        diffID,
				CreatedBy: uid,
				UpdatedBy: uid,
				CreatedAt: now,
				UpdatedAt: now,
			},
			BillNo:       billNo,
			BillDate:     now,
			PlanID:       cnt.PlanID,
			CountID:      cnt.ID,
			WarehouseID:  cnt.WarehouseID,
			DocStatus:    docstate.Draft,
			PostSeq:      0,
			ProfitQty:    profitQty,
			ProfitAmount: money.RoundAmount(profitAmt),
			LossQty:      lossQty,
			LossAmount:   money.RoundAmount(lossAmt),
			Remark:       cnt.Remark,
			Version:      1,
		}
		if err := db.Create(&diffDoc).Error; err != nil {
			return httpx.Internal("创建盘盈盘亏单失败", err)
		}
		if err := db.Create(&diffItems).Error; err != nil {
			return httpx.Internal("创建盘盈盘亏明细失败", err)
		}
		createdDiffID = diffID

		if err := db.Model(&cnt).Updates(map[string]any{
			"status":     model.CountStatusDiffGenerated,
			"version":    gorm.Expr("version + 1"),
			"updated_by": uid,
			"updated_at": now,
		}).Error; err != nil {
			return httpx.Internal("更新盘点单状态失败", err)
		}
		return db.Model(&model.InvCountPlan{}).Where("id = ?", cnt.PlanID).Updates(map[string]any{
			"status":     model.CountStatusDiffGenerated,
			"version":    gorm.Expr("version + 1"),
			"updated_by": uid,
			"updated_at": now,
		}).Error
	}); err != nil {
		return nil, err
	}

	if createdDiffID == uuid.Nil {
		return nil, nil
	}
	return s.GetCountDiff(ctx, createdDiffID)
}

func (s *Service) ListCountDiffs(ctx context.Context, whID *uuid.UUID, docStatus string, page, pageSize int) ([]model.InvCountDiff, int64, error) {
	page, pageSize = NormalizePage(page, pageSize)
	db := pgdb.DB(ctx).Model(&model.InvCountDiff{})
	if s.mdm != nil {
		var err error
		db, err = s.mdm.ApplyWarehouseScope(ctx, db, "warehouse_id")
		if err != nil {
			return nil, 0, err
		}
	}
	if whID != nil {
		db = db.Where("warehouse_id = ?", *whID)
	}
	if docStatus != "" {
		db = db.Where("doc_status = ?", docStatus)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, httpx.Internal("统计盘盈盘亏单失败", err)
	}
	var rows []model.InvCountDiff
	if err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, httpx.Internal("查询盘盈盘亏单失败", err)
	}
	if len(rows) > 0 {
		countIDs := make([]uuid.UUID, 0, len(rows))
		seen := make(map[uuid.UUID]struct{}, len(rows))
		for _, r := range rows {
			if _, ok := seen[r.CountID]; !ok {
				seen[r.CountID] = struct{}{}
				countIDs = append(countIDs, r.CountID)
			}
		}
		var counts []model.InvCount
		countMap := make(map[uuid.UUID]string, len(countIDs))
		if err := pgdb.DB(ctx).Select("id, count_no").Where("id IN ?", countIDs).Find(&counts).Error; err == nil {
			for _, c := range counts {
				countMap[c.ID] = c.CountNo
			}
		}
		for i := range rows {
			rows[i].CountNo = countMap[rows[i].CountID]
			rows[i].NetAmount = rows[i].ProfitAmount.Sub(rows[i].LossAmount)
		}
	}
	mask.Apply(ctx, &rows)
	return rows, total, nil
}

func (s *Service) GetCountDiff(ctx context.Context, id uuid.UUID) (*CountDiffDetailResp, error) {
	var diff model.InvCountDiff
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&diff).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("盘盈盘亏单不存在")
		}
		return nil, httpx.Internal("查询盘盈盘亏单失败", err)
	}
	if err := s.checkWarehousePerm(ctx, diff.WarehouseID); err != nil {
		return nil, err
	}
	var items []model.InvCountDiffItem
	if err := pgdb.DB(ctx).Where("diff_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, httpx.Internal("查询盘盈盘亏明细失败", err)
	}
	var poolIDs []uuid.UUID
	itemIDs := make([]uuid.UUID, 0, len(items))
	countItemIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ItemID)
		if it.CountItemID != uuid.Nil {
			countItemIDs = append(countItemIDs, it.CountItemID)
		}
		if it.SerialPoolID != nil && *it.SerialPoolID != uuid.Nil {
			poolIDs = append(poolIDs, *it.SerialPoolID)
		}
	}
	var itemMap map[uuid.UUID]mdmapi.ItemInfo
	if s.mdm != nil && len(itemIDs) > 0 {
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	countItemMap := make(map[uuid.UUID]model.InvCountItem, len(countItemIDs))
	if len(countItemIDs) > 0 {
		var cItems []model.InvCountItem
		if err := pgdb.DB(ctx).Select("id, book_qty, final_qty, diff_qty").Where("id IN ?", countItemIDs).Find(&cItems).Error; err == nil {
			for _, ci := range cItems {
				countItemMap[ci.ID] = ci
			}
		}
	}
	var poolSums map[uuid.UUID]invapi.SerialPoolSummary
	if len(poolIDs) > 0 {
		var sErr error
		poolSums, sErr = s.GetSerialPoolSummaries(ctx, poolIDs)
		if sErr != nil {
			return nil, sErr
		}
	}
	for i := range items {
		if info, ok := itemMap[items[i].ItemID]; ok {
			items[i].ItemCode = info.ItemCode
			items[i].ItemName = info.ItemName
		}
		if ci, ok := countItemMap[items[i].CountItemID]; ok {
			items[i].BookQty = ci.BookQty
			if ci.FinalQty != nil {
				items[i].ActualQty = *ci.FinalQty
			} else {
				items[i].ActualQty = ci.BookQty.Add(ci.DiffQty)
			}
			items[i].DiffQty = ci.DiffQty
		} else if items[i].Direction == invapi.DirectionOut {
			items[i].DiffQty = items[i].Qty.Neg()
		} else {
			items[i].DiffQty = items[i].Qty
		}
		if items[i].SerialPoolID != nil && *items[i].SerialPoolID != uuid.Nil {
			if sum, ok := poolSums[*items[i].SerialPoolID]; ok {
				items[i].SerialCount = sum.Count
				items[i].SerialPreview = sum.Preview
			}
		}
	}
	var cnt model.InvCount
	if err := pgdb.DB(ctx).Select("count_no").Where("id = ?", diff.CountID).First(&cnt).Error; err == nil {
		diff.CountNo = cnt.CountNo
	}
	diff.NetAmount = diff.ProfitAmount.Sub(diff.LossAmount)
	resp := &CountDiffDetailResp{
		InvCountDiff: diff,
		Names:        auditmeta.ResolveNames(ctx, nil, diff.CreatedBy, diff.UpdatedBy, diff.ApprovedBy),
		Items:        items,
	}
	if s.mdm != nil {
		if wh, err := s.mdm.GetWarehouse(ctx, diff.WarehouseID); err == nil && wh != nil {
			resp.WhName = wh.WhName
		}
	}
	mask.Apply(ctx, resp)
	return resp, nil
}

// AuditCountDiff 审核盘盈盘亏单：同事务解冻 → 盘盈 in / 盘亏 out 过账 → 标记盘点完成。
func (s *Service) AuditCountDiff(ctx context.Context, id uuid.UUID) (*CountDiffDetailResp, error) {
	uid := currentUserID(ctx)
	now := time.Now()
	var billNo, fromSt string

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		db := pgdb.DB(txCtx)
		var diff model.InvCountDiff
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&diff).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("盘盈盘亏单不存在")
			}
			return httpx.Internal("查询盘盈盘亏单失败", err)
		}
		if err := s.checkWarehousePerm(txCtx, diff.WarehouseID); err != nil {
			return err
		}
		if diff.DocStatus != docstate.Draft && diff.DocStatus != docstate.Pending {
			return httpx.Conflict("只有草稿或待审状态的盘盈盘亏单允许审核")
		}
		var items []model.InvCountDiffItem
		if err := db.Where("diff_id = ?", id).Order("line_no ASC").Find(&items).Error; err != nil {
			return httpx.Internal("查询盘盈盘亏明细失败", err)
		}
		if len(items) == 0 {
			return httpx.BadRequest("盘盈盘亏单明细不能为空")
		}

		// 先在同事务内解除该盘点方案的冻结（若过账失败则事务整体回滚，冻结不丢失）
		if err := s.Unfreeze(txCtx, diff.PlanID); err != nil {
			return err
		}

		nextSeq := diff.PostSeq + 1
		lines := make([]invapi.PostLine, 0, len(items))
		for _, it := range items {
			lines = append(lines, invapi.PostLine{
				BillLineID:  it.ID,
				Direction:   it.Direction,
				WarehouseID: diff.WarehouseID,
				LocationID:  it.LocationID,
				ItemID:      it.ItemID,
				BatchID:     it.BatchID,
				StockStatus: it.StockStatus,
				Qty:         it.Qty,
				UnitCost:        it.UnitCost,
				Amount:          it.Amount,
				TaxRate:         it.TaxRate,
				UnitCostWithTax: it.UnitCostWithTax,
				TaxAmount:       it.TaxAmount,
				AmountWithTax:   it.AmountWithTax,
				SerialPoolID:    uuidPtrVal(it.SerialPoolID),
				Remark:      it.Remark,
			})
		}

		ledgers, err := s.Post(txCtx, invapi.PostCmd{
			BillType: billtype.InvCountDiff,
			BillID:   diff.ID,
			BillNo:   diff.BillNo,
			BillDate: diff.BillDate,
			PostSeq:  nextSeq,
			Lines:    lines,
		})
		if err != nil {
			return err
		}

		profitAmt, profitTax, profitWT := decimal.Zero, decimal.Zero, decimal.Zero
		lossAmt, lossTax, lossWT := decimal.Zero, decimal.Zero, decimal.Zero
		for _, l := range ledgers {
			if l.Direction == invapi.DirectionIn {
				profitAmt = profitAmt.Add(l.Amount)
				profitTax = profitTax.Add(l.TaxAmount)
				profitWT = profitWT.Add(l.AmountWithTax)
			} else {
				lossAmt = lossAmt.Add(l.Amount)
				lossTax = lossTax.Add(l.TaxAmount)
				lossWT = lossWT.Add(l.AmountWithTax)
			}
			_ = db.Model(&model.InvCountDiffItem{}).Where("id = ?", l.BillLineID).Updates(map[string]any{
				"unit_cost":          l.UnitCost,
				"amount":             l.Amount,
				"tax_rate":           l.TaxRate,
				"unit_cost_with_tax": l.UnitCostWithTax,
				"tax_amount":         l.TaxAmount,
				"amount_with_tax":    l.AmountWithTax,
			}).Error
		}

		billNo = diff.BillNo
		fromSt = diff.DocStatus

		if err := db.Model(&diff).Updates(map[string]any{
			"doc_status":             docstate.Approved,
			"post_seq":               nextSeq,
			"profit_amount":          money.RoundAmount(profitAmt),
			"profit_tax_amount":      money.RoundAmount(profitTax),
			"profit_amount_with_tax": money.RoundAmount(profitWT),
			"loss_amount":            money.RoundAmount(lossAmt),
			"loss_tax_amount":        money.RoundAmount(lossTax),
			"loss_amount_with_tax":   money.RoundAmount(lossWT),
			"approved_by":            uid,
			"approved_at":   now,
			"version":       gorm.Expr("version + 1"),
			"updated_by":    uid,
			"updated_at":    now,
		}).Error; err != nil {
			return httpx.Internal("更新盘盈盘亏单状态失败", err)
		}

		_ = db.Model(&model.InvCount{}).Where("id = ?", diff.CountID).Updates(map[string]any{
			"status":     model.CountStatusCompleted,
			"updated_by": uid,
			"updated_at": now,
		}).Error
		_ = db.Model(&model.InvCountPlan{}).Where("id = ?", diff.PlanID).Updates(map[string]any{
			"status":     model.CountStatusCompleted,
			"updated_by": uid,
			"updated_at": now,
		}).Error
		return nil
	}); err != nil {
		return nil, err
	}
	s.logDocAction(ctx, billtype.InvCountDiff, id, billNo, docstate.ActionAudit, fromSt, docstate.Approved, "")
	return s.GetCountDiff(ctx, id)
}
