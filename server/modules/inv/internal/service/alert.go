package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	invapi "base-admin/modules/inv/api"
	"base-admin/modules/inv/model"
	mdmapi "base-admin/modules/mdm/api"
	msgapi "base-admin/modules/message/api"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/appkit/tenant"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// --- 纯函数：预警判定与去重/自动恢复对账（可独立单测） ---

// AlertDedupKey 预警去重键：(warehouse_id, item_id, alert_type)。
type AlertDedupKey struct {
	WarehouseID uuid.UUID
	ItemID      uuid.UUID
	AlertType   string
}

// DetectedAlert 单次巡检识别出的异常预警。
type DetectedAlert struct {
	WarehouseID  uuid.UUID
	ItemID       uuid.UUID
	BatchID      uuid.UUID
	AlertType    string
	Level        string
	CurrentQty   decimal.Decimal
	ThresholdQty decimal.Decimal
	SuggestQty   decimal.Decimal
	Message      string
}

// AlertReconcilePlan 巡检结果与既有活跃预警的对账计划。
type AlertReconcilePlan struct {
	ToCreate  []model.InvAlertLog
	ToRefresh []model.InvAlertLog
	ToResolve []uuid.UUID
}

// IsValidAlertType 校验 6 类预警类型。
func IsValidAlertType(t string) bool {
	switch t {
	case model.AlertTypeBelowSafety, model.AlertTypeBelowROP, model.AlertTypeAboveMax, model.AlertTypeNearExpiry, model.AlertTypeExpired, model.AlertTypeSlowMoving:
		return true
	default:
		return false
	}
}

// EvaluateStockAlerts 基于物料阈值与库存汇总计算低库存/再订货点/超储三类预警。
func EvaluateStockAlerts(summary invapi.AvailableSummary, item mdmapi.ItemInfo, includeInTransit bool, enabledTypes map[string]bool) []DetectedAlert {
	var out []DetectedAlert
	checkQty := summary.AvailableQty
	if includeInTransit {
		checkQty = summary.ProjectedAvailableQty
	}

	// 1. 低库存预警 below_safety
	if enabledTypes[model.AlertTypeBelowSafety] && item.SafetyStock.IsPositive() && checkQty.LessThan(item.SafetyStock) {
		suggest := item.SafetyStock.Sub(checkQty)
		if item.MaxStock.GreaterThan(checkQty) {
			suggest = item.MaxStock.Sub(checkQty)
		}
		out = append(out, DetectedAlert{
			WarehouseID:  summary.WarehouseID,
			ItemID:       summary.ItemID,
			BatchID:      invapi.ZeroUUID,
			AlertType:    model.AlertTypeBelowSafety,
			Level:        model.AlertLevelUrgent,
			CurrentQty:   checkQty,
			ThresholdQty: item.SafetyStock,
			SuggestQty:   suggest,
			Message:      fmt.Sprintf("可用量 %s 低于安全库存 %s", checkQty.String(), item.SafetyStock.String()),
		})
	}

	// 2. 再订货点预警 below_rop
	if enabledTypes[model.AlertTypeBelowROP] && item.ReorderPoint.IsPositive() && summary.ProjectedAvailableQty.LessThanOrEqual(item.ReorderPoint) {
		suggest := decimal.Zero
		if item.MaxStock.GreaterThan(summary.ProjectedAvailableQty) {
			suggest = item.MaxStock.Sub(summary.ProjectedAvailableQty)
		} else {
			suggest = item.ReorderPoint.Sub(summary.ProjectedAvailableQty)
		}
		out = append(out, DetectedAlert{
			WarehouseID:  summary.WarehouseID,
			ItemID:       summary.ItemID,
			BatchID:      invapi.ZeroUUID,
			AlertType:    model.AlertTypeBelowROP,
			Level:        model.AlertLevelWarn,
			CurrentQty:   summary.ProjectedAvailableQty,
			ThresholdQty: item.ReorderPoint,
			SuggestQty:   suggest,
			Message:      fmt.Sprintf("预计可用量 %s 已触及再订货点 %s", summary.ProjectedAvailableQty.String(), item.ReorderPoint.String()),
		})
	}

	// 3. 超储预警 above_max
	if enabledTypes[model.AlertTypeAboveMax] && item.MaxStock.IsPositive() && summary.OnHandQty.GreaterThan(item.MaxStock) {
		out = append(out, DetectedAlert{
			WarehouseID:  summary.WarehouseID,
			ItemID:       summary.ItemID,
			BatchID:      invapi.ZeroUUID,
			AlertType:    model.AlertTypeAboveMax,
			Level:        model.AlertLevelWarn,
			CurrentQty:   summary.OnHandQty,
			ThresholdQty: item.MaxStock,
			SuggestQty:   decimal.Zero,
			Message:      fmt.Sprintf("现存量 %s 超过最高库存上限 %s", summary.OnHandQty.String(), item.MaxStock.String()),
		})
	}

	return out
}

// ReconcileAlerts 按 (warehouse_id, item_id, alert_type) 去重，并将已恢复正常的活跃预警置为待自动解除。
func ReconcileAlerts(activeLogs []model.InvAlertLog, detected []DetectedAlert, now time.Time) AlertReconcilePlan {
	activeMap := make(map[AlertDedupKey]model.InvAlertLog, len(activeLogs))
	for _, a := range activeLogs {
		if a.Status != model.AlertStatusActive {
			continue
		}
		k := AlertDedupKey{WarehouseID: a.WarehouseID, ItemID: a.ItemID, AlertType: a.AlertType}
		activeMap[k] = a
	}

	detectedMap := make(map[AlertDedupKey]DetectedAlert, len(detected))
	for _, d := range detected {
		k := AlertDedupKey{WarehouseID: d.WarehouseID, ItemID: d.ItemID, AlertType: d.AlertType}
		if _, dup := detectedMap[k]; !dup {
			detectedMap[k] = d
		}
	}

	var plan AlertReconcilePlan
	for k, d := range detectedMap {
		if existing, ok := activeMap[k]; ok {
			existing.BatchID = d.BatchID
			existing.Level = d.Level
			existing.CurrentQty = d.CurrentQty
			existing.ThresholdQty = d.ThresholdQty
			existing.SuggestQty = d.SuggestQty
			existing.Message = d.Message
			existing.LastCheckedAt = now
			plan.ToRefresh = append(plan.ToRefresh, existing)
		} else {
			plan.ToCreate = append(plan.ToCreate, model.InvAlertLog{
				ID:            pgdb.NewID(),
				WarehouseID:   d.WarehouseID,
				ItemID:        d.ItemID,
				BatchID:       d.BatchID,
				AlertType:     d.AlertType,
				Level:         d.Level,
				Status:        model.AlertStatusActive,
				CurrentQty:    d.CurrentQty,
				ThresholdQty:  d.ThresholdQty,
				SuggestQty:    d.SuggestQty,
				Message:       d.Message,
				FirstRaisedAt: now,
				LastCheckedAt: now,
			})
		}
	}

	for k, a := range activeMap {
		if _, stillActive := detectedMap[k]; !stillActive {
			plan.ToResolve = append(plan.ToResolve, a.ID)
		}
	}

	return plan
}

// --- DTO ---

type SaveAlertRuleReq struct {
	RuleName         string     `json:"ruleName" binding:"required"`
	AlertType        string     `json:"alertType" binding:"required"`
	WarehouseID      *uuid.UUID `json:"warehouseId"`
	ItemID           *uuid.UUID `json:"itemId"`
	IncludeInTransit bool       `json:"includeInTransit"`
	NearExpiryDays   int        `json:"nearExpiryDays"`
	SlowMovingDays   int        `json:"slowMovingDays"`
	NotifyRoles      []string   `json:"notifyRoles"`
	Enabled          *bool      `json:"enabled"`
	Remark           string     `json:"remark"`
}

type AlertScanResult struct {
	ScannedAt      time.Time `json:"scannedAt"`
	RaisedCount    int       `json:"raisedCount"`
	RefreshedCount int       `json:"refreshedCount"`
	ResolvedCount  int       `json:"resolvedCount"`
}

type ResolveAlertReq struct {
	Remark string `json:"remark"`
}

// --- Service 方法 ---

func (s *Service) ListAlertRules(ctx context.Context, alertType string, page, pageSize int) ([]model.InvAlertRule, int64, error) {
	page, pageSize = NormalizePage(page, pageSize)
	db := pgdb.DB(ctx).Model(&model.InvAlertRule{})
	if alertType != "" {
		db = db.Where("alert_type = ?", alertType)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, httpx.Internal("统计预警规则失败", err)
	}
	var rows []model.InvAlertRule
	if err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, httpx.Internal("查询预警规则失败", err)
	}
	return rows, total, nil
}

func (s *Service) CreateAlertRule(ctx context.Context, req SaveAlertRuleReq) (*model.InvAlertRule, error) {
	if !IsValidAlertType(req.AlertType) {
		return nil, httpx.BadRequest("无效的预警类型: " + req.AlertType)
	}
	nearDays := req.NearExpiryDays
	if nearDays <= 0 {
		nearDays = 30
	}
	slowDays := req.SlowMovingDays
	if slowDays <= 0 {
		slowDays = 90
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	uid := currentUserID(ctx)
	now := time.Now()
	rule := model.InvAlertRule{
		BaseModel: pgdb.BaseModel{
			ID:        pgdb.NewID(),
			CreatedBy: uid,
			UpdatedBy: uid,
			CreatedAt: now,
			UpdatedAt: now,
		},
		RuleName:         strings.TrimSpace(req.RuleName),
		AlertType:        req.AlertType,
		WarehouseID:      req.WarehouseID,
		ItemID:           req.ItemID,
		IncludeInTransit: req.IncludeInTransit,
		NearExpiryDays:   nearDays,
		SlowMovingDays:   slowDays,
		NotifyRoles:      model.StringList(req.NotifyRoles),
		Enabled:          enabled,
		Remark:           strings.TrimSpace(req.Remark),
		Version:          1,
	}
	if err := pgdb.DB(ctx).Create(&rule).Error; err != nil {
		return nil, httpx.Internal("创建预警规则失败", err)
	}
	return &rule, nil
}

func (s *Service) UpdateAlertRule(ctx context.Context, id uuid.UUID, req SaveAlertRuleReq) (*model.InvAlertRule, error) {
	if !IsValidAlertType(req.AlertType) {
		return nil, httpx.BadRequest("无效的预警类型: " + req.AlertType)
	}
	var rule model.InvAlertRule
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&rule).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("预警规则不存在")
		}
		return nil, httpx.Internal("查询预警规则失败", err)
	}
	nearDays := req.NearExpiryDays
	if nearDays <= 0 {
		nearDays = 30
	}
	slowDays := req.SlowMovingDays
	if slowDays <= 0 {
		slowDays = 90
	}
	enabled := rule.Enabled
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	uid := currentUserID(ctx)
	now := time.Now()
	if err := pgdb.DB(ctx).Model(&rule).Updates(map[string]any{
		"rule_name":          strings.TrimSpace(req.RuleName),
		"alert_type":         req.AlertType,
		"warehouse_id":       req.WarehouseID,
		"item_id":            req.ItemID,
		"include_in_transit": req.IncludeInTransit,
		"near_expiry_days":   nearDays,
		"slow_moving_days":   slowDays,
		"notify_roles":       model.StringList(req.NotifyRoles),
		"enabled":            enabled,
		"remark":             strings.TrimSpace(req.Remark),
		"version":            gorm.Expr("version + 1"),
		"updated_by":         uid,
		"updated_at":         now,
	}).Error; err != nil {
		return nil, httpx.Internal("更新预警规则失败", err)
	}
	_ = pgdb.DB(ctx).Where("id = ?", id).First(&rule).Error
	return &rule, nil
}

func (s *Service) DeleteAlertRule(ctx context.Context, id uuid.UUID) error {
	res := pgdb.DB(ctx).Where("id = ?", id).Delete(&model.InvAlertRule{})
	if res.Error != nil {
		return httpx.Internal("删除预警规则失败", res.Error)
	}
	if res.RowsAffected == 0 {
		return httpx.NotFound("预警规则不存在")
	}
	return nil
}

func (s *Service) ListAlerts(ctx context.Context, whID, itemID *uuid.UUID, alertType, status string, page, pageSize int) ([]model.InvAlertLog, int64, error) {
	page, pageSize = NormalizePage(page, pageSize)
	db := pgdb.DB(ctx).Model(&model.InvAlertLog{})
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
	if itemID != nil {
		db = db.Where("item_id = ?", *itemID)
	}
	if alertType != "" {
		db = db.Where("alert_type = ?", alertType)
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, httpx.Internal("统计库存预警失败", err)
	}
	var rows []model.InvAlertLog
	if err := db.Order("status ASC, first_raised_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, httpx.Internal("查询库存预警失败", err)
	}
	return rows, total, nil
}

func (s *Service) ResolveAlert(ctx context.Context, id uuid.UUID, remark string) (*model.InvAlertLog, error) {
	var log model.InvAlertLog
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&log).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("预警记录不存在")
		}
		return nil, httpx.Internal("查询预警记录失败", err)
	}
	if log.Status == model.AlertStatusResolved {
		return &log, nil
	}
	now := time.Now()
	uid := currentUserID(ctx)
	if err := pgdb.DB(ctx).Model(&log).Updates(map[string]any{
		"status":         model.AlertStatusResolved,
		"resolved_at":    now,
		"resolved_by":    uid,
		"resolve_remark": strings.TrimSpace(remark),
	}).Error; err != nil {
		return nil, httpx.Internal("解除预警失败", err)
	}
	log.Status = model.AlertStatusResolved
	log.ResolvedAt = &now
	log.ResolvedBy = uid
	log.ResolveRemark = strings.TrimSpace(remark)
	return &log, nil
}

// ScanAlerts 执行当前租户的 6 类库存预警全量巡检（去重 + 恢复自动解除 + 推送站内信）。
func (s *Service) ScanAlerts(ctx context.Context) (*AlertScanResult, error) {
	db := pgdb.DB(ctx)
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	// 1. 读取启用的预警规则；若尚未配置规则则默认启用全部 6 类
	var rules []model.InvAlertRule
	_ = db.Where("enabled = ?", true).Find(&rules).Error

	enabledTypes := map[string]bool{
		model.AlertTypeBelowSafety: true,
		model.AlertTypeBelowROP:    true,
		model.AlertTypeAboveMax:    true,
		model.AlertTypeNearExpiry:  true,
		model.AlertTypeExpired:     true,
		model.AlertTypeSlowMoving:  true,
	}
	includeInTransit := false
	nearExpiryDays := 30
	slowMovingDays := 90
	var notifyRoles []string

	if len(rules) > 0 {
		enabledTypes = make(map[string]bool)
		for _, r := range rules {
			enabledTypes[r.AlertType] = true
			if r.IncludeInTransit {
				includeInTransit = true
			}
			if r.AlertType == model.AlertTypeNearExpiry && r.NearExpiryDays > 0 {
				nearExpiryDays = r.NearExpiryDays
			}
			if r.AlertType == model.AlertTypeSlowMoving && r.SlowMovingDays > 0 {
				slowMovingDays = r.SlowMovingDays
			}
			for _, role := range r.NotifyRoles {
				notifyRoles = append(notifyRoles, role)
			}
		}
	}

	// 2. 汇总实时可用与供需推演，检测 below_safety / below_rop / above_max
	summaries, err := s.QueryAvailable(ctx, invapi.AvailableFilter{IncludeSupplyDemand: true})
	if err != nil {
		return nil, err
	}

	itemIDs := make([]uuid.UUID, 0, len(summaries))
	itemSeen := make(map[uuid.UUID]struct{})
	for _, sm := range summaries {
		if _, ok := itemSeen[sm.ItemID]; !ok {
			itemSeen[sm.ItemID] = struct{}{}
			itemIDs = append(itemIDs, sm.ItemID)
		}
	}

	itemMap := make(map[uuid.UUID]mdmapi.ItemInfo)
	if s.mdm != nil && len(itemIDs) > 0 {
		if m, err := s.mdm.GetItems(ctx, itemIDs); err == nil {
			itemMap = m
		}
	}

	var detected []DetectedAlert
	for _, sm := range summaries {
		it, ok := itemMap[sm.ItemID]
		if !ok {
			continue
		}
		detected = append(detected, EvaluateStockAlerts(sm, it, includeInTransit, enabledTypes)...)
	}

	// 3. 检测 near_expiry / expired 效期预警
	if enabledTypes[model.AlertTypeNearExpiry] || enabledTypes[model.AlertTypeExpired] {
		var batchStocks []model.InvStock
		if err := db.Where("batch_id <> ? AND on_hand_qty > 0", invapi.ZeroUUID).Find(&batchStocks).Error; err == nil && len(batchStocks) > 0 {
			batchIDs := make([]uuid.UUID, 0, len(batchStocks))
			for _, st := range batchStocks {
				batchIDs = append(batchIDs, st.BatchID)
			}
			var batches []model.InvBatch
			if err := db.Where("id IN ? AND expiry_date IS NOT NULL", batchIDs).Find(&batches).Error; err == nil {
				bMap := make(map[uuid.UUID]model.InvBatch, len(batches))
				for _, b := range batches {
					bMap[b.ID] = b
				}
				nearDeadline := today.AddDate(0, 0, nearExpiryDays)
				for _, st := range batchStocks {
					b, ok := bMap[st.BatchID]
					if !ok || b.ExpiryDate == nil {
						continue
					}
					if b.ExpiryDate.Before(today) {
						if enabledTypes[model.AlertTypeExpired] {
							detected = append(detected, DetectedAlert{
								WarehouseID:  st.WarehouseID,
								ItemID:       st.ItemID,
								BatchID:      st.BatchID,
								AlertType:    model.AlertTypeExpired,
								Level:        model.AlertLevelUrgent,
								CurrentQty:   st.OnHandQty,
								ThresholdQty: decimal.Zero,
								Message:      fmt.Sprintf("批次 %s 已于 %s 过期，当前结存 %s", b.BatchNo, b.ExpiryDate.Format("2006-01-02"), st.OnHandQty.String()),
							})
						}
					} else if !b.ExpiryDate.After(nearDeadline) {
						if enabledTypes[model.AlertTypeNearExpiry] {
							detected = append(detected, DetectedAlert{
								WarehouseID:  st.WarehouseID,
								ItemID:       st.ItemID,
								BatchID:      st.BatchID,
								AlertType:    model.AlertTypeNearExpiry,
								Level:        model.AlertLevelWarn,
								CurrentQty:   st.OnHandQty,
								ThresholdQty: decimal.NewFromInt(int64(nearExpiryDays)),
								Message:      fmt.Sprintf("批次 %s 将于 %s 到期（%d 天内），当前结存 %s", b.BatchNo, b.ExpiryDate.Format("2006-01-02"), nearExpiryDays, st.OnHandQty.String()),
							})
						}
					}
				}
			}
		}
	}

	// 4. 检测 slow_moving 呆滞预警（连续 N 天无出库流水且现存量 > 0）
	if enabledTypes[model.AlertTypeSlowMoving] {
		since := now.AddDate(0, 0, -slowMovingDays)
		type whItemKey struct {
			whID   uuid.UUID
			itemID uuid.UUID
		}
		var recentOuts []struct {
			WarehouseID uuid.UUID
			ItemID      uuid.UUID
		}
		_ = db.Model(&model.InvLedger{}).
			Select("DISTINCT warehouse_id, item_id").
			Where("direction = ? AND posted_at >= ?", invapi.DirectionOut, since).
			Scan(&recentOuts).Error
		activeOutSet := make(map[whItemKey]struct{}, len(recentOuts))
		for _, r := range recentOuts {
			activeOutSet[whItemKey{whID: r.WarehouseID, itemID: r.ItemID}] = struct{}{}
		}
		for _, sm := range summaries {
			if !sm.OnHandQty.IsPositive() {
				continue
			}
			if _, moved := activeOutSet[whItemKey{whID: sm.WarehouseID, itemID: sm.ItemID}]; !moved {
				detected = append(detected, DetectedAlert{
					WarehouseID:  sm.WarehouseID,
					ItemID:       sm.ItemID,
					BatchID:      invapi.ZeroUUID,
					AlertType:    model.AlertTypeSlowMoving,
					Level:        model.AlertLevelWarn,
					CurrentQty:   sm.OnHandQty,
					ThresholdQty: decimal.NewFromInt(int64(slowMovingDays)),
					Message:      fmt.Sprintf("连续 %d 天无出库流水，当前结存 %s", slowMovingDays, sm.OnHandQty.String()),
				})
			}
		}
	}

	// 5. 与现有活跃预警对账（去重 + 自动恢复）
	var activeLogs []model.InvAlertLog
	if err := db.Where("status = ?", model.AlertStatusActive).Find(&activeLogs).Error; err != nil {
		return nil, httpx.Internal("查询活跃库存预警失败", err)
	}
	plan := ReconcileAlerts(activeLogs, detected, now)

	if err := s.inTx(ctx, func(txCtx context.Context) error {
		tdb := pgdb.DB(txCtx)
		if len(plan.ToCreate) > 0 {
			if err := tdb.Create(&plan.ToCreate).Error; err != nil {
				return httpx.Internal("写入库存预警日志失败", err)
			}
		}
		for _, r := range plan.ToRefresh {
			if err := tdb.Model(&model.InvAlertLog{}).Where("id = ?", r.ID).Updates(map[string]any{
				"batch_id":        r.BatchID,
				"level":           r.Level,
				"current_qty":     r.CurrentQty,
				"threshold_qty":   r.ThresholdQty,
				"suggest_qty":     r.SuggestQty,
				"message":         r.Message,
				"last_checked_at": now,
			}).Error; err != nil {
				return httpx.Internal("刷新活跃预警状态失败", err)
			}
		}
		if len(plan.ToResolve) > 0 {
			if err := tdb.Model(&model.InvAlertLog{}).Where("id IN ?", plan.ToResolve).Updates(map[string]any{
				"status":         model.AlertStatusResolved,
				"resolved_at":    now,
				"resolve_remark": "库存恢复正常，系统自动解除",
			}).Error; err != nil {
				return httpx.Internal("自动解除已恢复预警失败", err)
			}
		}
		// 写入 Outbox 事件
		if s.bill != nil && len(plan.ToCreate) > 0 {
			for _, created := range plan.ToCreate {
				_, _ = s.bill.Emit(txCtx, invapi.TopicAlertRaised, created)
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	// 6. 推送站内信（可选注入 message.Sender）
	if s.msgSender != nil && len(plan.ToCreate) > 0 {
		for _, created := range plan.ToCreate {
			bizID := created.ID
			_ = s.msgSender.Send(ctx, msgapi.SendReq{
				RoleCodes: notifyRoles,
				Category:  msgapi.CategoryAlert,
				Level:     created.Level,
				Title:     fmt.Sprintf("库存预警[%s]", created.AlertType),
				Content:   created.Message,
				BizType:   "inv_alert",
				BizID:     &bizID,
				ActionURL: "/inv/alert",
				DedupKey:  fmt.Sprintf("inv:alert:%s:%s:%s", created.WarehouseID, created.ItemID, created.AlertType),
			})
		}
	}

	return &AlertScanResult{
		ScannedAt:      now,
		RaisedCount:    len(plan.ToCreate),
		RefreshedCount: len(plan.ToRefresh),
		ResolvedCount:  len(plan.ToResolve),
	}, nil
}

// ScanAlertsAllTenants 供 scheduler 每日定时任务 inv.alert.scan 遍历全租户执行。
func (s *Service) ScanAlertsAllTenants(ctx context.Context) error {
	if s.ext == nil {
		return nil
	}
	runCtx := tenant.WithRunner(ctx, s.ext.TenantRunner.Get())
	return tenant.Each(runCtx, func(tctx context.Context) error {
		dbCtx, release := s.ext.DBScope.Get().Enter(tctx)
		defer release()
		_, err := s.ScanAlerts(dbCtx)
		return err
	})
}
