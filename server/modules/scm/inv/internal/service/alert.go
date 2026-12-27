package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	mdmapi "base-admin/modules/mdm/api"
	msgapi "base-admin/modules/platform/api"
	invapi "base-admin/modules/scm/inv/api"
	"base-admin/modules/scm/inv/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/appkit/tenant"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// 库存预警消息场景码与内部事件主题。
const (
	AlertSceneDigest       = "inv.alert.digest"
	AlertSceneUrgent       = "inv.alert.urgent"
	AlertStockChangedTopic = "inv.stock.changed"
	alertPermCode          = "inv:alert:list"
	alertActionURL         = "/inv/alert"

	alertRuleCacheTTL      = 60 * time.Second
	alertRealtimeQueueSize = 128
	alertRealtimeTimeout   = 5 * time.Second
)

// stockChangedKey 过账引发库存变动的最小维度键。
type stockChangedKey struct {
	WarehouseID uuid.UUID
	ItemID      uuid.UUID
}

// stockChangedEvent 库存过账提交后的增量事件载荷（仅进程内流转）。
type stockChangedEvent struct {
	BillType string
	BillNo   string
	Keys     []stockChangedKey
}

type alertRealtimeTask struct {
	ctx context.Context
	ev  stockChangedEvent
}

type cachedQtyRules struct {
	rules     []model.InvAlertRule
	expiresAt time.Time
}

// AlertRuleReq 创建/更新预警规则请求。
type AlertRuleReq struct {
	RuleName         string     `json:"ruleName" binding:"required"`
	AlertType        string     `json:"alertType" binding:"required"`
	WarehouseID      *uuid.UUID `json:"warehouseId"`
	CategoryID       *uuid.UUID `json:"categoryId"`
	ItemID           *uuid.UUID `json:"itemId"`
	IncludeInTransit bool       `json:"includeInTransit"`
	NearExpiryDays   int        `json:"nearExpiryDays"`
	SlowMovingDays   int        `json:"slowMovingDays"`
	CooldownHours    int        `json:"cooldownHours"`
	Enabled          *bool      `json:"enabled"`
	Remark           string     `json:"remark"`
}

// AlertRuleView 预警规则视图（附带仓库/分类/物料名称）。
type AlertRuleView struct {
	model.InvAlertRule
	WarehouseName string `json:"warehouseName,omitempty"`
	CategoryName  string `json:"categoryName,omitempty"`
	ItemCode      string `json:"itemCode,omitempty"`
	ItemName      string `json:"itemName,omitempty"`
}

// AlertLogQuery 预警记录查询条件。
type AlertLogQuery struct {
	Status      string
	AlertType   string
	Level       string
	WarehouseID *uuid.UUID
	Keyword     string
	Page        int
	PageSize    int
}

// AlertLogView 预警记录视图（附带仓库/物料/批次名称）。
type AlertLogView struct {
	model.InvAlertLog
	WarehouseName string     `json:"warehouseName,omitempty"`
	ItemCode      string     `json:"itemCode,omitempty"`
	ItemName      string     `json:"itemName,omitempty"`
	Spec          string     `json:"spec,omitempty"`
	BatchNo       string     `json:"batchNo,omitempty"`
	ExpiryDate    *time.Time `json:"expiryDate,omitempty"`
}

// ScanAlertResult 预警巡检结果汇总。
type ScanAlertResult struct {
	NewCount      int `json:"newCount"`
	UpdatedCount  int `json:"updatedCount"`
	ResolvedCount int `json:"resolvedCount"`
	ActiveCount   int `json:"activeCount"`
	UrgentCount   int `json:"urgentCount"`
}

// alertDimKey 预警去重维度键。
type alertDimKey struct {
	WarehouseID uuid.UUID
	ItemID      uuid.UUID
	BatchID     uuid.UUID
	AlertType   string
}

type alertCandidate struct {
	RuleID        uuid.UUID
	WarehouseID   uuid.UUID
	ItemID        uuid.UUID
	BatchID       uuid.UUID
	AlertType     string
	Level         string
	CurrentQty    decimal.Decimal
	ThresholdQty  decimal.Decimal
	SuggestQty    decimal.Decimal
	Message       string
	CooldownHours int
}

var validAlertTypes = map[string]bool{
	model.AlertTypeBelowSafety: true,
	model.AlertTypeBelowMin:    true,
	model.AlertTypeAboveMax:    true,
	model.AlertTypeNearExpiry:  true,
	model.AlertTypeExpired:     true,
	model.AlertTypeSlowMoving:  true,
}

func isQtyAlertType(t string) bool {
	return t == model.AlertTypeBelowSafety || t == model.AlertTypeBelowMin || t == model.AlertTypeAboveMax
}

func alertTypeLabel(t string) string {
	switch t {
	case model.AlertTypeBelowSafety:
		return "低于安全库存"
	case model.AlertTypeBelowMin:
		return "低于最低库存"
	case model.AlertTypeAboveMax:
		return "高于最高库存"
	case model.AlertTypeNearExpiry:
		return "临期预警"
	case model.AlertTypeExpired:
		return "已过期预警"
	case model.AlertTypeSlowMoving:
		return "呆滞库存"
	default:
		return t
	}
}

func alertTenantCacheKey(ctx context.Context) uuid.UUID {
	tid, _ := tenant.IDFromCtx(ctx)
	return tid
}

func (s *Service) invalidateAlertRuleCache(ctx context.Context) {
	s.alertRuleCache.Delete(alertTenantCacheKey(ctx))
}

func (s *Service) startAlertWorker() {
	s.alertWorkerOnce.Do(func() {
		s.alertQueue = make(chan alertRealtimeTask, alertRealtimeQueueSize)
		go func() {
			for task := range s.alertQueue {
				s.processRealtimeAlertTask(task.ctx, task.ev)
			}
		}()
	})
}

// publishStockChanged 在过账/冲销事务内收集变动 (warehouse_id, item_id) 并注册提交后增量检测事件。
func (s *Service) publishStockChanged(txCtx context.Context, billType, billNo string, ledgers []model.InvLedger) {
	if s == nil || s.events == nil || len(ledgers) == 0 {
		return
	}
	seen := make(map[stockChangedKey]struct{}, len(ledgers))
	keys := make([]stockChangedKey, 0, len(ledgers))
	for _, l := range ledgers {
		if l.WarehouseID == uuid.Nil || l.ItemID == uuid.Nil {
			continue
		}
		k := stockChangedKey{WarehouseID: l.WarehouseID, ItemID: l.ItemID}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		return
	}
	s.events.PublishAfterCommit(txCtx, AlertStockChangedTopic, stockChangedEvent{
		BillType: billType,
		BillNo:   billNo,
		Keys:     keys,
	})
}

// HandleStockChanged 订阅过账提交事件：非阻塞投递到轻量异步队列，绝不阻塞主业务链路。
func (s *Service) HandleStockChanged(ctx context.Context, payload any) error {
	ev, ok := payload.(stockChangedEvent)
	if !ok {
		if ptr, okPtr := payload.(*stockChangedEvent); okPtr && ptr != nil {
			ev = *ptr
		} else {
			return nil
		}
	}
	if len(ev.Keys) == 0 {
		return nil
	}
	s.startAlertWorker()
	bgCtx := context.WithoutCancel(ctx)
	select {
	case s.alertQueue <- alertRealtimeTask{ctx: bgCtx, ev: ev}:
	default:
		if s.logger != nil {
			s.logger.Warn("inv: realtime alert queue full, skipped (will be covered by daily scan)",
				zap.String("billNo", ev.BillNo),
				zap.Int("keyCount", len(ev.Keys)),
			)
		}
	}
	return nil
}

// getCachedEnabledQtyRules 获取当前租户已启用的数量类预警规则（60s 短缓存，无规则时后续零 SQL）。
func (s *Service) getCachedEnabledQtyRules(ctx context.Context) ([]model.InvAlertRule, error) {
	key := alertTenantCacheKey(ctx)
	now := time.Now()
	if v, ok := s.alertRuleCache.Load(key); ok {
		if entry, ok2 := v.(cachedQtyRules); ok2 && now.Before(entry.expiresAt) {
			return entry.rules, nil
		}
	}
	var rules []model.InvAlertRule
	if err := pgdb.DB(ctx).
		Where("enabled = ? AND alert_type IN ?", true, []string{
			model.AlertTypeBelowSafety, model.AlertTypeBelowMin, model.AlertTypeAboveMax,
		}).
		Order("created_at ASC").
		Find(&rules).Error; err != nil {
		return nil, err
	}
	s.alertRuleCache.Store(key, cachedQtyRules{
		rules:     rules,
		expiresAt: now.Add(alertRuleCacheTTL),
	})
	return rules, nil
}

func ruleMatches(rule model.InvAlertRule, whID uuid.UUID, item mdmapi.ItemInfo) bool {
	if rule.WarehouseID != nil && *rule.WarehouseID != uuid.Nil && *rule.WarehouseID != whID {
		return false
	}
	if rule.ItemID != nil && *rule.ItemID != uuid.Nil && *rule.ItemID != item.ID {
		return false
	}
	if rule.CategoryID != nil && *rule.CategoryID != uuid.Nil {
		if item.CategoryID == nil || *item.CategoryID != *rule.CategoryID {
			return false
		}
	}
	return true
}

func evalQtyCandidate(
	rule model.InvAlertRule,
	whID uuid.UUID,
	whName string,
	item mdmapi.ItemInfo,
	onHand, reserved, inTransit decimal.Decimal,
) (alertCandidate, bool) {
	avail := onHand.Sub(reserved)
	if rule.IncludeInTransit {
		avail = avail.Add(inTransit)
	}
	itemLabel := fmt.Sprintf("%s %s", item.ItemCode, item.ItemName)
	if whName == "" {
		whName = whID.String()[:8]
	}

	switch rule.AlertType {
	case model.AlertTypeBelowSafety:
		if !item.SafetyStock.IsPositive() || !avail.LessThan(item.SafetyStock) {
			return alertCandidate{}, false
		}
		target := item.SafetyStock
		if item.MaxStock.GreaterThan(target) {
			target = item.MaxStock
		}
		suggest := target.Sub(avail)
		if suggest.IsNegative() {
			suggest = decimal.Zero
		}
		lvl := model.AlertLevelWarn
		if !avail.IsPositive() {
			lvl = model.AlertLevelUrgent
		}
		return alertCandidate{
			RuleID:        rule.ID,
			WarehouseID:   whID,
			ItemID:        item.ID,
			BatchID:       uuid.Nil,
			AlertType:     model.AlertTypeBelowSafety,
			Level:         lvl,
			CurrentQty:    avail,
			ThresholdQty:  item.SafetyStock,
			SuggestQty:    suggest,
			CooldownHours: normalizeCooldownHours(rule.CooldownHours),
			Message:       fmt.Sprintf("[%s] %s 可用量 %s 低于安全库存 %s", whName, itemLabel, avail.StringFixed(2), item.SafetyStock.StringFixed(2)),
		}, true

	case model.AlertTypeBelowMin:
		if !item.MinStock.IsPositive() || !avail.LessThan(item.MinStock) {
			return alertCandidate{}, false
		}
		target := item.SafetyStock
		if target.LessThan(item.MinStock) {
			target = item.MinStock
		}
		suggest := target.Sub(avail)
		if suggest.IsNegative() {
			suggest = decimal.Zero
		}
		return alertCandidate{
			RuleID:        rule.ID,
			WarehouseID:   whID,
			ItemID:        item.ID,
			BatchID:       uuid.Nil,
			AlertType:     model.AlertTypeBelowMin,
			Level:         model.AlertLevelUrgent,
			CurrentQty:    avail,
			ThresholdQty:  item.MinStock,
			SuggestQty:    suggest,
			CooldownHours: normalizeCooldownHours(rule.CooldownHours),
			Message:       fmt.Sprintf("[%s] %s 可用量 %s 低于最低库存 %s", whName, itemLabel, avail.StringFixed(2), item.MinStock.StringFixed(2)),
		}, true

	case model.AlertTypeAboveMax:
		if !item.MaxStock.IsPositive() || !onHand.GreaterThan(item.MaxStock) {
			return alertCandidate{}, false
		}
		excess := onHand.Sub(item.MaxStock)
		return alertCandidate{
			RuleID:        rule.ID,
			WarehouseID:   whID,
			ItemID:        item.ID,
			BatchID:       uuid.Nil,
			AlertType:     model.AlertTypeAboveMax,
			Level:         model.AlertLevelWarn,
			CurrentQty:    onHand,
			ThresholdQty:  item.MaxStock,
			SuggestQty:    excess,
			CooldownHours: normalizeCooldownHours(rule.CooldownHours),
			Message:       fmt.Sprintf("[%s] %s 现存量 %s 高于最高库存 %s", whName, itemLabel, onHand.StringFixed(2), item.MaxStock.StringFixed(2)),
		}, true
	}
	return alertCandidate{}, false
}

func normalizeCooldownHours(h int) int {
	if h <= 0 {
		return 24
	}
	if h > 720 {
		return 720
	}
	return h
}

// processRealtimeAlertTask 执行轻量增量预警判定（仅数量类，5s 超时保护）。
func (s *Service) processRealtimeAlertTask(parentCtx context.Context, ev stockChangedEvent) {
	ctx, cancel := context.WithTimeout(parentCtx, alertRealtimeTimeout)
	defer cancel()

	rules, err := s.getCachedEnabledQtyRules(ctx)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("inv: realtime alert load rules failed", zap.Error(err))
		}
		return
	}
	if len(rules) == 0 || s.mdm == nil {
		return
	}

	whSet := make(map[uuid.UUID]struct{}, len(ev.Keys))
	itemSet := make(map[uuid.UUID]struct{}, len(ev.Keys))
	whIDs := make([]uuid.UUID, 0, len(ev.Keys))
	itemIDs := make([]uuid.UUID, 0, len(ev.Keys))
	for _, k := range ev.Keys {
		if _, ok := whSet[k.WarehouseID]; !ok {
			whSet[k.WarehouseID] = struct{}{}
			whIDs = append(whIDs, k.WarehouseID)
		}
		if _, ok := itemSet[k.ItemID]; !ok {
			itemSet[k.ItemID] = struct{}{}
			itemIDs = append(itemIDs, k.ItemID)
		}
	}

	itemMap, err := s.mdm.GetItems(ctx, itemIDs)
	if err != nil {
		return
	}
	// 快速剪枝：只保留至少设置了 safety/min/max 之一阈值的变动键
	activeKeys := make([]stockChangedKey, 0, len(ev.Keys))
	activeWhSet := make(map[uuid.UUID]struct{})
	activeItemSet := make(map[uuid.UUID]struct{})
	for _, k := range ev.Keys {
		it, ok := itemMap[k.ItemID]
		if !ok || !it.NeedStock {
			continue
		}
		if !it.SafetyStock.IsPositive() && !it.MinStock.IsPositive() && !it.MaxStock.IsPositive() {
			continue
		}
		activeKeys = append(activeKeys, k)
		activeWhSet[k.WarehouseID] = struct{}{}
		activeItemSet[k.ItemID] = struct{}{}
	}
	if len(activeKeys) == 0 {
		return
	}

	activeWhIDs := make([]uuid.UUID, 0, len(activeWhSet))
	for id := range activeWhSet {
		activeWhIDs = append(activeWhIDs, id)
	}
	activeItemIDs := make([]uuid.UUID, 0, len(activeItemSet))
	for id := range activeItemSet {
		activeItemIDs = append(activeItemIDs, id)
	}
	whMap, _ := s.mdm.GetWarehouses(ctx, activeWhIDs)

	type stockAgg struct {
		WarehouseID  uuid.UUID       `gorm:"column:warehouse_id"`
		ItemID       uuid.UUID       `gorm:"column:item_id"`
		OnHandQty    decimal.Decimal `gorm:"column:on_hand_qty"`
		ReservedQty  decimal.Decimal `gorm:"column:reserved_qty"`
		InTransitQty decimal.Decimal `gorm:"column:in_transit_qty"`
	}
	var aggs []stockAgg
	db := pgdb.DB(ctx)
	if err := db.Model(&model.InvStock{}).
		Select("warehouse_id, item_id, COALESCE(SUM(on_hand_qty),0) AS on_hand_qty, COALESCE(SUM(reserved_qty),0) AS reserved_qty, COALESCE(SUM(in_transit_qty),0) AS in_transit_qty").
		Where("warehouse_id IN ? AND item_id IN ? AND stock_status = ?", activeWhIDs, activeItemIDs, invapi.StockStatusNormal).
		Group("warehouse_id, item_id").
		Scan(&aggs).Error; err != nil {
		return
	}
	aggMap := make(map[stockChangedKey]stockAgg, len(aggs))
	for _, a := range aggs {
		aggMap[stockChangedKey{WarehouseID: a.WarehouseID, ItemID: a.ItemID}] = a
	}

	// 计算本次变动键命中的候选预警与参与评估的维度集合
	candidates := make(map[alertDimKey]alertCandidate)
	evaluated := make(map[alertDimKey]struct{})
	for _, k := range activeKeys {
		it := itemMap[k.ItemID]
		whName := whMap[k.WarehouseID].WhName
		agg := aggMap[k]
		for _, r := range rules {
			if !ruleMatches(r, k.WarehouseID, it) {
				continue
			}
			dk := alertDimKey{
				WarehouseID: k.WarehouseID,
				ItemID:      k.ItemID,
				BatchID:     uuid.Nil,
				AlertType:   r.AlertType,
			}
			evaluated[dk] = struct{}{}
			if cand, hit := evalQtyCandidate(r, k.WarehouseID, whName, it, agg.OnHandQty, agg.ReservedQty, agg.InTransitQty); hit {
				candidates[dk] = cand
			}
		}
	}
	if len(evaluated) == 0 {
		return
	}

	// 查询这些变动键当前的 active 预警记录
	var existing []model.InvAlertLog
	if err := db.Where(
		"status = ? AND warehouse_id IN ? AND item_id IN ? AND batch_id = ? AND alert_type IN ?",
		model.AlertStatusActive, activeWhIDs, activeItemIDs, uuid.Nil,
		[]string{model.AlertTypeBelowSafety, model.AlertTypeBelowMin, model.AlertTypeAboveMax},
	).Find(&existing).Error; err != nil {
		return
	}
	existMap := make(map[alertDimKey]model.InvAlertLog, len(existing))
	for _, e := range existing {
		existMap[alertDimKey{
			WarehouseID: e.WarehouseID,
			ItemID:      e.ItemID,
			BatchID:     e.BatchID,
			AlertType:   e.AlertType,
		}] = e
	}

	now := time.Now()
	var newlyUrgent []alertCandidate
	var newlyWarn []alertCandidate

	// 新增或更新活跃预警
	for dk, cand := range candidates {
		if old, ok := existMap[dk]; ok {
			_ = db.Model(&model.InvAlertLog{}).Where("id = ?", old.ID).Updates(map[string]any{
				"rule_id":         cand.RuleID,
				"level":           cand.Level,
				"current_qty":     cand.CurrentQty,
				"threshold_qty":   cand.ThresholdQty,
				"suggest_qty":     cand.SuggestQty,
				"message":         cand.Message,
				"last_checked_at": now,
			}).Error
			continue
		}
		ruleID := cand.RuleID
		row := model.InvAlertLog{
			ID:            pgdb.NewID(),
			RuleID:        &ruleID,
			WarehouseID:   cand.WarehouseID,
			ItemID:        cand.ItemID,
			BatchID:       cand.BatchID,
			AlertType:     cand.AlertType,
			Level:         cand.Level,
			Status:        model.AlertStatusActive,
			CurrentQty:    cand.CurrentQty,
			ThresholdQty:  cand.ThresholdQty,
			SuggestQty:    cand.SuggestQty,
			Message:       cand.Message,
			FirstRaisedAt: now,
			LastCheckedAt: now,
		}
		if err := db.Create(&row).Error; err == nil {
			if cand.Level == model.AlertLevelUrgent {
				newlyUrgent = append(newlyUrgent, cand)
			} else {
				newlyWarn = append(newlyWarn, cand)
			}
		}
	}

	// 自动解除已恢复正常的活跃预警
	for dk, old := range existMap {
		if _, inScope := evaluated[dk]; !inScope {
			continue
		}
		if _, stillHit := candidates[dk]; stillHit {
			continue
		}
		_ = db.Model(&model.InvAlertLog{}).Where("id = ?", old.ID).Updates(map[string]any{
			"status":         model.AlertStatusResolved,
			"resolved_at":    now,
			"resolve_remark": "库存变动自动恢复",
		}).Error
	}

	// 仅对新触发的预警按单据合并推送（防刷屏）
	s.pushRealtimeAlerts(ctx, ev.BillNo, newlyUrgent, newlyWarn, now)
}

func (s *Service) pushRealtimeAlerts(ctx context.Context, billNo string, urgentList, warnList []alertCandidate, now time.Time) {
	if s.msg == nil || (len(urgentList) == 0 && len(warnList) == 0) {
		return
	}
	if len(urgentList) > 0 {
		window := time.Duration(minCooldownHours(urgentList)) * time.Hour
		summary := buildCandidateSummary(urgentList, 5)
		title := fmt.Sprintf("【紧急库存预警】新增 %d 项低于最低库存/断货预警", len(urgentList))
		if len(urgentList) == 1 {
			title = fmt.Sprintf("【紧急库存预警】%s", urgentList[0].Message)
		}
		content := summary
		if strings.TrimSpace(billNo) != "" {
			content = fmt.Sprintf("触发单据：%s\n%s", billNo, summary)
		}
		dedup := buildRealtimeDedupKey("urgent", urgentList)
		_ = s.msg.Send(ctx, msgapi.SendReq{
			Scene:       AlertSceneUrgent,
			PermCodes:   []string{alertPermCode},
			Category:    msgapi.CategoryShortage,
			Level:       msgapi.LevelUrgent,
			Title:       title,
			Content:     content,
			Vars: map[string]any{
				"totalCount":  len(urgentList),
				"newCount":    len(urgentList),
				"urgentCount": len(urgentList),
				"summary":     summary,
				"billNo":      billNo,
				"scanTime":    now.Format("2006-01-02 15:04:05"),
				"actionUrl":   alertActionURL,
			},
			BizType:     "inv_alert",
			ActionURL:   alertActionURL,
			DedupKey:    dedup,
			DedupWindow: window,
		})
	}
	if len(warnList) > 0 {
		window := time.Duration(minCooldownHours(warnList)) * time.Hour
		summary := buildCandidateSummary(warnList, 5)
		title := fmt.Sprintf("【库存预警】新增 %d 项库存预警", len(warnList))
		if len(warnList) == 1 {
			title = fmt.Sprintf("【库存预警】%s", warnList[0].Message)
		}
		content := summary
		if strings.TrimSpace(billNo) != "" {
			content = fmt.Sprintf("触发单据：%s\n%s", billNo, summary)
		}
		dedup := buildRealtimeDedupKey("warn", warnList)
		_ = s.msg.Send(ctx, msgapi.SendReq{
			Scene:       AlertSceneDigest,
			PermCodes:   []string{alertPermCode},
			Category:    msgapi.CategoryAlert,
			Level:       msgapi.LevelWarn,
			Title:       title,
			Content:     content,
			Vars: map[string]any{
				"totalCount":  len(warnList),
				"newCount":    len(warnList),
				"urgentCount": 0,
				"summary":     summary,
				"billNo":      billNo,
				"scanTime":    now.Format("2006-01-02 15:04:05"),
				"actionUrl":   alertActionURL,
			},
			BizType:     "inv_alert",
			ActionURL:   alertActionURL,
			DedupKey:    dedup,
			DedupWindow: window,
		})
	}
}

func minCooldownHours(list []alertCandidate) int {
	minH := 24
	for i, c := range list {
		h := normalizeCooldownHours(c.CooldownHours)
		if i == 0 || h < minH {
			minH = h
		}
	}
	return minH
}

func buildRealtimeDedupKey(tag string, list []alertCandidate) string {
	if len(list) == 1 {
		c := list[0]
		return fmt.Sprintf("inv:alert:rt:%s:%s:%s", c.WarehouseID.String(), c.ItemID.String(), c.AlertType)
	}
	parts := make([]string, 0, len(list))
	for _, c := range list {
		parts = append(parts, c.WarehouseID.String()[:8]+":"+c.ItemID.String()[:8]+":"+c.AlertType)
	}
	sort.Strings(parts)
	if len(parts) > 4 {
		parts = parts[:4]
	}
	return fmt.Sprintf("inv:alert:rt:%s:%d:%s", tag, len(list), strings.Join(parts, ","))
}

func buildCandidateSummary(list []alertCandidate, maxItems int) string {
	if len(list) == 0 {
		return ""
	}
	limit := len(list)
	if limit > maxItems {
		limit = maxItems
	}
	var b strings.Builder
	for i := 0; i < limit; i++ {
		if i > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "- [%s] %s", alertTypeLabel(list[i].AlertType), list[i].Message)
	}
	if len(list) > limit {
		fmt.Fprintf(&b, "\n... 等共 %d 项，请前往预警中心查看明细", len(list))
	}
	return b.String()
}

// --- 预警规则 CRUD ---

// ListAlertRules 查询预警规则列表。
func (s *Service) ListAlertRules(ctx context.Context, alertType string) ([]AlertRuleView, error) {
	db := pgdb.DB(ctx).Model(&model.InvAlertRule{})
	if t := strings.TrimSpace(alertType); t != "" {
		db = db.Where("alert_type = ?", t)
	}
	var rows []model.InvAlertRule
	if err := db.Order("created_at DESC").Find(&rows).Error; err != nil {
		return nil, httpx.Internal("查询预警规则失败", err)
	}
	if len(rows) == 0 {
		return []AlertRuleView{}, nil
	}
	whIDs := make([]uuid.UUID, 0)
	itemIDs := make([]uuid.UUID, 0)
	for _, r := range rows {
		if r.WarehouseID != nil && *r.WarehouseID != uuid.Nil {
			whIDs = append(whIDs, *r.WarehouseID)
		}
		if r.ItemID != nil && *r.ItemID != uuid.Nil {
			itemIDs = append(itemIDs, *r.ItemID)
		}
	}
	whMap := make(map[uuid.UUID]mdmapi.WarehouseInfo)
	itemMap := make(map[uuid.UUID]mdmapi.ItemInfo)
	catMap := make(map[uuid.UUID]string)
	if s.mdm != nil {
		if len(whIDs) > 0 {
			whMap, _ = s.mdm.GetWarehouses(ctx, whIDs)
		}
		if len(itemIDs) > 0 {
			itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
		}
		if cats, err := s.mdm.ListActiveCategories(ctx); err == nil {
			for _, c := range cats {
				catMap[c.ID] = c.CatName
			}
		}
	}
	out := make([]AlertRuleView, 0, len(rows))
	for _, r := range rows {
		v := AlertRuleView{InvAlertRule: r}
		if r.WarehouseID != nil {
			v.WarehouseName = whMap[*r.WarehouseID].WhName
		}
		if r.CategoryID != nil {
			v.CategoryName = catMap[*r.CategoryID]
		}
		if r.ItemID != nil {
			if it, ok := itemMap[*r.ItemID]; ok {
				v.ItemCode = it.ItemCode
				v.ItemName = it.ItemName
			}
		}
		out = append(out, v)
	}
	return out, nil
}

func validateAlertRuleReq(req AlertRuleReq) error {
	if strings.TrimSpace(req.RuleName) == "" {
		return httpx.BadRequest("规则名称不能为空")
	}
	if !validAlertTypes[strings.TrimSpace(req.AlertType)] {
		return httpx.BadRequest("无效的预警类型")
	}
	return nil
}

// CreateAlertRule 新增预警规则。
func (s *Service) CreateAlertRule(ctx context.Context, req AlertRuleReq) (*model.InvAlertRule, error) {
	if err := validateAlertRuleReq(req); err != nil {
		return nil, err
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	nearDays := req.NearExpiryDays
	if nearDays <= 0 {
		nearDays = 30
	}
	slowDays := req.SlowMovingDays
	if slowDays <= 0 {
		slowDays = 90
	}
	row := &model.InvAlertRule{
		RuleName:         strings.TrimSpace(req.RuleName),
		AlertType:        strings.TrimSpace(req.AlertType),
		WarehouseID:      req.WarehouseID,
		CategoryID:       req.CategoryID,
		ItemID:           req.ItemID,
		IncludeInTransit: req.IncludeInTransit,
		NearExpiryDays:   nearDays,
		SlowMovingDays:   slowDays,
		CooldownHours:    normalizeCooldownHours(req.CooldownHours),
		Enabled:          enabled,
		Remark:           strings.TrimSpace(req.Remark),
		Version:          1,
	}
	if err := pgdb.DB(ctx).Create(row).Error; err != nil {
		return nil, httpx.Internal("新增预警规则失败", err)
	}
	s.invalidateAlertRuleCache(ctx)
	return row, nil
}

// UpdateAlertRule 修改预警规则。
func (s *Service) UpdateAlertRule(ctx context.Context, id uuid.UUID, req AlertRuleReq) (*model.InvAlertRule, error) {
	if err := validateAlertRuleReq(req); err != nil {
		return nil, err
	}
	db := pgdb.DB(ctx)
	var row model.InvAlertRule
	if err := db.Where("id = ?", id).First(&row).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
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
	updates := map[string]any{
		"rule_name":          strings.TrimSpace(req.RuleName),
		"alert_type":         strings.TrimSpace(req.AlertType),
		"warehouse_id":       req.WarehouseID,
		"category_id":        req.CategoryID,
		"item_id":            req.ItemID,
		"include_in_transit": req.IncludeInTransit,
		"near_expiry_days":   nearDays,
		"slow_moving_days":   slowDays,
		"cooldown_hours":     normalizeCooldownHours(req.CooldownHours),
		"remark":             strings.TrimSpace(req.Remark),
		"version":            row.Version + 1,
	}
	if req.Enabled != nil {
		updates["enabled"] = *req.Enabled
	}
	if err := db.Model(&row).Updates(updates).Error; err != nil {
		return nil, httpx.Internal("修改预警规则失败", err)
	}
	s.invalidateAlertRuleCache(ctx)
	_ = db.Where("id = ?", id).First(&row).Error
	return &row, nil
}

// ToggleAlertRule 启用或停用预警规则。
func (s *Service) ToggleAlertRule(ctx context.Context, id uuid.UUID, enabled bool) error {
	res := pgdb.DB(ctx).Model(&model.InvAlertRule{}).Where("id = ?", id).Update("enabled", enabled)
	if res.Error != nil {
		return httpx.Internal("切换预警规则状态失败", res.Error)
	}
	if res.RowsAffected == 0 {
		return httpx.NotFound("预警规则不存在")
	}
	s.invalidateAlertRuleCache(ctx)
	return nil
}

// DeleteAlertRule 软删除预警规则。
func (s *Service) DeleteAlertRule(ctx context.Context, id uuid.UUID) error {
	res := pgdb.DB(ctx).Where("id = ?", id).Delete(&model.InvAlertRule{})
	if res.Error != nil {
		return httpx.Internal("删除预警规则失败", res.Error)
	}
	if res.RowsAffected == 0 {
		return httpx.NotFound("预警规则不存在")
	}
	s.invalidateAlertRuleCache(ctx)
	return nil
}

// --- 预警记录查询与人工解除 ---

// ListAlertLogs 分页查询预警记录（受 L4 仓库数据权限约束）。
func (s *Service) ListAlertLogs(ctx context.Context, q AlertLogQuery) ([]AlertLogView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.InvAlertLog{})
	if s.mdm != nil {
		var err error
		db, err = s.mdm.ApplyWarehouseScope(ctx, db, "warehouse_id")
		if err != nil {
			return nil, 0, err
		}
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		db = db.Where("status = ?", st)
	}
	if t := strings.TrimSpace(q.AlertType); t != "" {
		db = db.Where("alert_type = ?", t)
	}
	if lv := strings.TrimSpace(q.Level); lv != "" {
		db = db.Where("level = ?", lv)
	}
	if q.WarehouseID != nil && *q.WarehouseID != uuid.Nil {
		db = db.Where("warehouse_id = ?", *q.WarehouseID)
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		db = db.Where("message ILIKE ?", "%"+kw+"%")
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, httpx.Internal("统计预警记录失败", err)
	}
	if total == 0 {
		return []AlertLogView{}, 0, nil
	}

	var rows []model.InvAlertLog
	if err := db.Order("CASE WHEN status = 'active' THEN 0 ELSE 1 END ASC, CASE WHEN level = 'urgent' THEN 0 ELSE 1 END ASC, first_raised_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&rows).Error; err != nil {
		return nil, 0, httpx.Internal("查询预警记录失败", err)
	}

	whIDs := make([]uuid.UUID, 0, len(rows))
	itemIDs := make([]uuid.UUID, 0, len(rows))
	batchIDs := make([]uuid.UUID, 0)
	for _, r := range rows {
		whIDs = append(whIDs, r.WarehouseID)
		itemIDs = append(itemIDs, r.ItemID)
		if r.BatchID != uuid.Nil {
			batchIDs = append(batchIDs, r.BatchID)
		}
	}

	whMap := make(map[uuid.UUID]mdmapi.WarehouseInfo)
	itemMap := make(map[uuid.UUID]mdmapi.ItemInfo)
	if s.mdm != nil {
		whMap, _ = s.mdm.GetWarehouses(ctx, whIDs)
		itemMap, _ = s.mdm.GetItems(ctx, itemIDs)
	}
	batchMap := make(map[uuid.UUID]model.InvBatch)
	if len(batchIDs) > 0 {
		var batches []model.InvBatch
		if err := pgdb.DB(ctx).Where("id IN ?", batchIDs).Find(&batches).Error; err == nil {
			for _, b := range batches {
				batchMap[b.ID] = b
			}
		}
	}

	out := make([]AlertLogView, 0, len(rows))
	for _, r := range rows {
		v := AlertLogView{
			InvAlertLog:   r,
			WarehouseName: whMap[r.WarehouseID].WhName,
		}
		if it, ok := itemMap[r.ItemID]; ok {
			v.ItemCode = it.ItemCode
			v.ItemName = it.ItemName
			v.Spec = it.Spec
		}
		if r.BatchID != uuid.Nil {
			if b, ok := batchMap[r.BatchID]; ok {
				v.BatchNo = b.BatchNo
				v.ExpiryDate = b.ExpiryDate
			}
		}
		out = append(out, v)
	}
	return out, total, nil
}

// ResolveAlertLog 人工解除单条预警。
func (s *Service) ResolveAlertLog(ctx context.Context, id uuid.UUID, remark string) error {
	now := time.Now()
	var uid *uuid.UUID
	if id, ok := auth.FromCtx(ctx); ok && id.UserID != uuid.Nil {
		cp := id.UserID
		uid = &cp
	}
	r := strings.TrimSpace(remark)
	if r == "" {
		r = "人工处理解除"
	}
	res := pgdb.DB(ctx).Model(&model.InvAlertLog{}).
		Where("id = ? AND status = ?", id, model.AlertStatusActive).
		Updates(map[string]any{
			"status":         model.AlertStatusResolved,
			"resolved_at":    now,
			"resolved_by":    uid,
			"resolve_remark": r,
		})
	if res.Error != nil {
		return httpx.Internal("解除预警失败", res.Error)
	}
	if res.RowsAffected == 0 {
		return httpx.NotFound("未找到活跃中的预警记录")
	}
	return nil
}

// BatchResolveAlertLogs 批量人工解除预警。
func (s *Service) BatchResolveAlertLogs(ctx context.Context, ids []uuid.UUID, remark string) (int64, error) {
	if len(ids) == 0 {
		return 0, httpx.BadRequest("请选择至少一条预警记录")
	}
	now := time.Now()
	var uid *uuid.UUID
	if id, ok := auth.FromCtx(ctx); ok && id.UserID != uuid.Nil {
		cp := id.UserID
		uid = &cp
	}
	r := strings.TrimSpace(remark)
	if r == "" {
		r = "批量人工处理解除"
	}
	res := pgdb.DB(ctx).Model(&model.InvAlertLog{}).
		Where("id IN ? AND status = ?", ids, model.AlertStatusActive).
		Updates(map[string]any{
			"status":         model.AlertStatusResolved,
			"resolved_at":    now,
			"resolved_by":    uid,
			"resolve_remark": r,
		})
	if res.Error != nil {
		return 0, httpx.Internal("批量解除预警失败", res.Error)
	}
	return res.RowsAffected, nil
}

// --- 全量预警巡检（供定时任务 inv.alert.scan 与手动巡检调用） ---

// ScanAlerts 执行当前租户的全量库存预警巡检，完成新增、刷新、自动解除与消息汇总推送。
func (s *Service) ScanAlerts(ctx context.Context) (*ScanAlertResult, error) {
	db := pgdb.DB(ctx)
	var rules []model.InvAlertRule
	if err := db.Where("enabled = ?", true).Order("created_at ASC").Find(&rules).Error; err != nil {
		return nil, httpx.Internal("加载预警规则失败", err)
	}
	res := &ScanAlertResult{}
	if len(rules) == 0 || s.mdm == nil {
		return res, nil
	}

	whs, err := s.mdm.ListActiveWarehouses(ctx)
	if err != nil {
		return nil, err
	}
	whMap := make(map[uuid.UUID]mdmapi.WarehouseInfo, len(whs))
	for _, w := range whs {
		whMap[w.ID] = w
	}

	// 按预警类型分组规则
	rulesByType := make(map[string][]model.InvAlertRule)
	for _, r := range rules {
		rulesByType[r.AlertType] = append(rulesByType[r.AlertType], r)
	}

	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	candidates := make(map[alertDimKey]alertCandidate)

	// 1. 数量类预警（below_safety / below_min / above_max）
	qtyRules := make([]model.InvAlertRule, 0)
	qtyRules = append(qtyRules, rulesByType[model.AlertTypeBelowSafety]...)
	qtyRules = append(qtyRules, rulesByType[model.AlertTypeBelowMin]...)
	qtyRules = append(qtyRules, rulesByType[model.AlertTypeAboveMax]...)
	if len(qtyRules) > 0 {
		type stockRow struct {
			WarehouseID  uuid.UUID       `gorm:"column:warehouse_id"`
			ItemID       uuid.UUID       `gorm:"column:item_id"`
			OnHandQty    decimal.Decimal `gorm:"column:on_hand_qty"`
			ReservedQty  decimal.Decimal `gorm:"column:reserved_qty"`
			InTransitQty decimal.Decimal `gorm:"column:in_transit_qty"`
		}
		var rows []stockRow
		if err := db.Model(&model.InvStock{}).
			Select("warehouse_id, item_id, COALESCE(SUM(on_hand_qty),0) AS on_hand_qty, COALESCE(SUM(reserved_qty),0) AS reserved_qty, COALESCE(SUM(in_transit_qty),0) AS in_transit_qty").
			Where("stock_status = ?", invapi.StockStatusNormal).
			Group("warehouse_id, item_id").
			Scan(&rows).Error; err != nil {
			return nil, httpx.Internal("汇总实时库存失败", err)
		}
		itemSet := make(map[uuid.UUID]struct{}, len(rows))
		for _, r := range rows {
			itemSet[r.ItemID] = struct{}{}
		}
		for _, rule := range qtyRules {
			if rule.ItemID != nil && *rule.ItemID != uuid.Nil {
				itemSet[*rule.ItemID] = struct{}{}
			}
		}
		itemIDs := make([]uuid.UUID, 0, len(itemSet))
		for id := range itemSet {
			itemIDs = append(itemIDs, id)
		}
		itemMap := make(map[uuid.UUID]mdmapi.ItemInfo)
		if len(itemIDs) > 0 {
			itemMap, err = s.mdm.GetItems(ctx, itemIDs)
			if err != nil {
				return nil, err
			}
		}
		aggMap := make(map[stockChangedKey]stockRow, len(rows))
		for _, r := range rows {
			aggMap[stockChangedKey{WarehouseID: r.WarehouseID, ItemID: r.ItemID}] = r
		}
		for _, r := range rows {
			wh, whOK := whMap[r.WarehouseID]
			it, itOK := itemMap[r.ItemID]
			if !whOK || !itOK || !it.NeedStock {
				continue
			}
			for _, rule := range qtyRules {
				if !ruleMatches(rule, r.WarehouseID, it) {
					continue
				}
				if cand, hit := evalQtyCandidate(rule, r.WarehouseID, wh.WhName, it, r.OnHandQty, r.ReservedQty, r.InTransitQty); hit {
					dk := alertDimKey{WarehouseID: cand.WarehouseID, ItemID: cand.ItemID, BatchID: uuid.Nil, AlertType: cand.AlertType}
					candidates[dk] = cand
				}
			}
		}
		// 规则显式指定了具体仓库+物料但库存表中尚无行（0 库存）时也参与判定
		for _, rule := range qtyRules {
			if rule.WarehouseID == nil || *rule.WarehouseID == uuid.Nil || rule.ItemID == nil || *rule.ItemID == uuid.Nil {
				continue
			}
			k := stockChangedKey{WarehouseID: *rule.WarehouseID, ItemID: *rule.ItemID}
			if _, exists := aggMap[k]; exists {
				continue
			}
			wh, whOK := whMap[k.WarehouseID]
			it, itOK := itemMap[k.ItemID]
			if !whOK || !itOK || !it.NeedStock {
				continue
			}
			if cand, hit := evalQtyCandidate(rule, k.WarehouseID, wh.WhName, it, decimal.Zero, decimal.Zero, decimal.Zero); hit {
				dk := alertDimKey{WarehouseID: cand.WarehouseID, ItemID: cand.ItemID, BatchID: uuid.Nil, AlertType: cand.AlertType}
				candidates[dk] = cand
			}
		}
	}

	// 2. 效期类预警（near_expiry / expired）
	expiryRules := make([]model.InvAlertRule, 0)
	expiryRules = append(expiryRules, rulesByType[model.AlertTypeNearExpiry]...)
	expiryRules = append(expiryRules, rulesByType[model.AlertTypeExpired]...)
	if len(expiryRules) > 0 {
		type batchStockRow struct {
			WarehouseID uuid.UUID       `gorm:"column:warehouse_id"`
			ItemID      uuid.UUID       `gorm:"column:item_id"`
			BatchID     uuid.UUID       `gorm:"column:batch_id"`
			BatchNo     string          `gorm:"column:batch_no"`
			ExpiryDate  *time.Time      `gorm:"column:expiry_date"`
			OnHandQty   decimal.Decimal `gorm:"column:on_hand_qty"`
		}
		var bRows []batchStockRow
		if err := db.Model(&model.InvStock{}).
			Joins("JOIN inv_batch ON inv_batch.id = inv_stock.batch_id").
			Select("inv_stock.warehouse_id, inv_stock.item_id, inv_stock.batch_id, inv_batch.batch_no, inv_batch.expiry_date, COALESCE(SUM(inv_stock.on_hand_qty),0) AS on_hand_qty").
			Where("inv_stock.batch_id <> ? AND inv_batch.expiry_date IS NOT NULL", uuid.Nil).
			Group("inv_stock.warehouse_id, inv_stock.item_id, inv_stock.batch_id, inv_batch.batch_no, inv_batch.expiry_date").
			Having("COALESCE(SUM(inv_stock.on_hand_qty),0) > 0").
			Scan(&bRows).Error; err != nil {
			return nil, httpx.Internal("扫描批次效期库存失败", err)
		}
		if len(bRows) > 0 {
			bItemIDs := make([]uuid.UUID, 0, len(bRows))
			for _, br := range bRows {
				bItemIDs = append(bItemIDs, br.ItemID)
			}
			bItemMap, _ := s.mdm.GetItems(ctx, bItemIDs)
			for _, br := range bRows {
				if br.ExpiryDate == nil {
					continue
				}
				wh, whOK := whMap[br.WarehouseID]
				it, itOK := bItemMap[br.ItemID]
				if !whOK || !itOK {
					continue
				}
				expDay := time.Date(br.ExpiryDate.Year(), br.ExpiryDate.Month(), br.ExpiryDate.Day(), 0, 0, 0, 0, today.Location())
				daysLeft := int(expDay.Sub(today).Hours() / 24)
				for _, rule := range expiryRules {
					if !ruleMatches(rule, br.WarehouseID, it) {
						continue
					}
					if rule.AlertType == model.AlertTypeExpired && daysLeft <= 0 {
						dk := alertDimKey{WarehouseID: br.WarehouseID, ItemID: br.ItemID, BatchID: br.BatchID, AlertType: model.AlertTypeExpired}
						candidates[dk] = alertCandidate{
							RuleID:        rule.ID,
							WarehouseID:   br.WarehouseID,
							ItemID:        br.ItemID,
							BatchID:       br.BatchID,
							AlertType:     model.AlertTypeExpired,
							Level:         model.AlertLevelUrgent,
							CurrentQty:    br.OnHandQty,
							ThresholdQty:  decimal.Zero,
							SuggestQty:    br.OnHandQty,
							CooldownHours: normalizeCooldownHours(rule.CooldownHours),
							Message:       fmt.Sprintf("[%s] %s %s 批次 %s 已于 %s 过期（结存 %s）", wh.WhName, it.ItemCode, it.ItemName, br.BatchNo, expDay.Format("2006-01-02"), br.OnHandQty.StringFixed(2)),
						}
					}
					if rule.AlertType == model.AlertTypeNearExpiry && daysLeft > 0 {
						thresholdDays := rule.NearExpiryDays
						if thresholdDays <= 0 {
							thresholdDays = 30
						}
						if daysLeft <= thresholdDays {
							dk := alertDimKey{WarehouseID: br.WarehouseID, ItemID: br.ItemID, BatchID: br.BatchID, AlertType: model.AlertTypeNearExpiry}
							candidates[dk] = alertCandidate{
								RuleID:        rule.ID,
								WarehouseID:   br.WarehouseID,
								ItemID:        br.ItemID,
								BatchID:       br.BatchID,
								AlertType:     model.AlertTypeNearExpiry,
								Level:         model.AlertLevelWarn,
								CurrentQty:    br.OnHandQty,
								ThresholdQty:  decimal.NewFromInt(int64(thresholdDays)),
								SuggestQty:    br.OnHandQty,
								CooldownHours: normalizeCooldownHours(rule.CooldownHours),
								Message:       fmt.Sprintf("[%s] %s %s 批次 %s 将在 %d 天后到期（%s，结存 %s）", wh.WhName, it.ItemCode, it.ItemName, br.BatchNo, daysLeft, expDay.Format("2006-01-02"), br.OnHandQty.StringFixed(2)),
							}
						}
					}
				}
			}
		}
	}

	// 3. 呆滞库存预警（slow_moving）
	slowRules := rulesByType[model.AlertTypeSlowMoving]
	if len(slowRules) > 0 {
		type slowStockRow struct {
			WarehouseID uuid.UUID       `gorm:"column:warehouse_id"`
			ItemID      uuid.UUID       `gorm:"column:item_id"`
			OnHandQty   decimal.Decimal `gorm:"column:on_hand_qty"`
		}
		var sRows []slowStockRow
		if err := db.Model(&model.InvStock{}).
			Select("warehouse_id, item_id, COALESCE(SUM(on_hand_qty),0) AS on_hand_qty").
			Group("warehouse_id, item_id").
			Having("COALESCE(SUM(on_hand_qty),0) > 0").
			Scan(&sRows).Error; err != nil {
			return nil, httpx.Internal("扫描呆滞库存失败", err)
		}
		if len(sRows) > 0 {
			type lastOutRow struct {
				WarehouseID uuid.UUID `gorm:"column:warehouse_id"`
				ItemID      uuid.UUID `gorm:"column:item_id"`
				LastOutAt   time.Time `gorm:"column:last_out_at"`
			}
			var outRows []lastOutRow
			_ = db.Model(&model.InvLedger{}).
				Select("warehouse_id, item_id, MAX(posted_at) AS last_out_at").
				Where("direction = ?", invapi.DirectionOut).
				Group("warehouse_id, item_id").
				Scan(&outRows).Error
			lastOutMap := make(map[stockChangedKey]time.Time, len(outRows))
			for _, o := range outRows {
				lastOutMap[stockChangedKey{WarehouseID: o.WarehouseID, ItemID: o.ItemID}] = o.LastOutAt
			}
			sItemIDs := make([]uuid.UUID, 0, len(sRows))
			for _, sr := range sRows {
				sItemIDs = append(sItemIDs, sr.ItemID)
			}
			sItemMap, _ := s.mdm.GetItems(ctx, sItemIDs)
			for _, sr := range sRows {
				wh, whOK := whMap[sr.WarehouseID]
				it, itOK := sItemMap[sr.ItemID]
				if !whOK || !itOK {
					continue
				}
				lastOut, hasOut := lastOutMap[stockChangedKey{WarehouseID: sr.WarehouseID, ItemID: sr.ItemID}]
				for _, rule := range slowRules {
					if !ruleMatches(rule, sr.WarehouseID, it) {
						continue
					}
					slowDays := rule.SlowMovingDays
					if slowDays <= 0 {
						slowDays = 90
					}
					cutoff := now.AddDate(0, 0, -slowDays)
					if !hasOut || lastOut.Before(cutoff) {
						dk := alertDimKey{WarehouseID: sr.WarehouseID, ItemID: sr.ItemID, BatchID: uuid.Nil, AlertType: model.AlertTypeSlowMoving}
						lastDesc := "无出库记录"
						if hasOut {
							lastDesc = fmt.Sprintf("上次出库 %s", lastOut.Format("2006-01-02"))
						}
						candidates[dk] = alertCandidate{
							RuleID:        rule.ID,
							WarehouseID:   sr.WarehouseID,
							ItemID:        sr.ItemID,
							BatchID:       uuid.Nil,
							AlertType:     model.AlertTypeSlowMoving,
							Level:         model.AlertLevelWarn,
							CurrentQty:    sr.OnHandQty,
							ThresholdQty:  decimal.NewFromInt(int64(slowDays)),
							SuggestQty:    sr.OnHandQty,
							CooldownHours: normalizeCooldownHours(rule.CooldownHours),
							Message:       fmt.Sprintf("[%s] %s %s 超过 %d 天无出库（%s，结存 %s）", wh.WhName, it.ItemCode, it.ItemName, slowDays, lastDesc, sr.OnHandQty.StringFixed(2)),
						}
					}
				}
			}
		}
	}

	// 4. 与现有 active 预警对账：新增、刷新、自动解除
	var activeLogs []model.InvAlertLog
	if err := db.Where("status = ?", model.AlertStatusActive).Find(&activeLogs).Error; err != nil {
		return nil, httpx.Internal("查询活跃预警失败", err)
	}
	existMap := make(map[alertDimKey]model.InvAlertLog, len(activeLogs))
	for _, al := range activeLogs {
		existMap[alertDimKey{
			WarehouseID: al.WarehouseID,
			ItemID:      al.ItemID,
			BatchID:     al.BatchID,
			AlertType:   al.AlertType,
		}] = al
	}

	allActive := make([]alertCandidate, 0, len(candidates))
	newUrgent := make([]alertCandidate, 0)
	for dk, cand := range candidates {
		allActive = append(allActive, cand)
		if old, ok := existMap[dk]; ok {
			_ = db.Model(&model.InvAlertLog{}).Where("id = ?", old.ID).Updates(map[string]any{
				"rule_id":         cand.RuleID,
				"level":           cand.Level,
				"current_qty":     cand.CurrentQty,
				"threshold_qty":   cand.ThresholdQty,
				"suggest_qty":     cand.SuggestQty,
				"message":         cand.Message,
				"last_checked_at": now,
			}).Error
			res.UpdatedCount++
			continue
		}
		ruleID := cand.RuleID
		row := model.InvAlertLog{
			ID:            pgdb.NewID(),
			RuleID:        &ruleID,
			WarehouseID:   cand.WarehouseID,
			ItemID:        cand.ItemID,
			BatchID:       cand.BatchID,
			AlertType:     cand.AlertType,
			Level:         cand.Level,
			Status:        model.AlertStatusActive,
			CurrentQty:    cand.CurrentQty,
			ThresholdQty:  cand.ThresholdQty,
			SuggestQty:    cand.SuggestQty,
			Message:       cand.Message,
			FirstRaisedAt: now,
			LastCheckedAt: now,
		}
		if err := db.Create(&row).Error; err == nil {
			res.NewCount++
			if cand.Level == model.AlertLevelUrgent {
				newUrgent = append(newUrgent, cand)
			}
		}
	}

	// 自动解除：仅解除本轮有对应启用规则类型但不再命中的活跃预警
	for dk, old := range existMap {
		if len(rulesByType[dk.AlertType]) == 0 {
			continue
		}
		if _, stillHit := candidates[dk]; stillHit {
			continue
		}
		if err := db.Model(&model.InvAlertLog{}).Where("id = ?", old.ID).Updates(map[string]any{
			"status":         model.AlertStatusResolved,
			"resolved_at":    now,
			"resolve_remark": "巡检自动恢复",
		}).Error; err == nil {
			res.ResolvedCount++
		}
	}

	res.ActiveCount = len(allActive)
	for _, c := range allActive {
		if c.Level == model.AlertLevelUrgent {
			res.UrgentCount++
		}
	}

	// 5. 推送汇总消息（有活跃预警时推 digest，有新增紧急预警时单推 urgent）
	s.pushScanAlerts(ctx, res, allActive, newUrgent, now)
	return res, nil
}

func (s *Service) pushScanAlerts(ctx context.Context, res *ScanAlertResult, allActive, newUrgent []alertCandidate, now time.Time) {
	if s.msg == nil {
		return
	}
	dayKey := now.Format("2006-01-02")
	if len(allActive) > 0 {
		// 优先把 urgent 排在摘要前面
		sorted := make([]alertCandidate, len(allActive))
		copy(sorted, allActive)
		sort.Slice(sorted, func(i, j int) bool {
			if sorted[i].Level != sorted[j].Level {
				return sorted[i].Level == model.AlertLevelUrgent
			}
			return sorted[i].Message < sorted[j].Message
		})
		summary := buildCandidateSummary(sorted, 8)
		title := fmt.Sprintf("【库存预警巡检】当前活跃 %d 项（新增 %d / 紧急 %d）", res.ActiveCount, res.NewCount, res.UrgentCount)
		_ = s.msg.Send(ctx, msgapi.SendReq{
			Scene:     AlertSceneDigest,
			PermCodes: []string{alertPermCode},
			Category:  msgapi.CategoryAlert,
			Level:     msgapi.LevelWarn,
			Title:     title,
			Content:   summary,
			Vars: map[string]any{
				"totalCount":  res.ActiveCount,
				"newCount":    res.NewCount,
				"urgentCount": res.UrgentCount,
				"summary":     summary,
				"scanTime":    now.Format("2006-01-02 15:04:05"),
				"actionUrl":   alertActionURL,
			},
			BizType:     "inv_alert",
			ActionURL:   alertActionURL,
			DedupKey:    fmt.Sprintf("inv:alert:digest:%s:%d:%d", dayKey, res.ActiveCount, res.NewCount),
			DedupWindow: 12 * time.Hour,
		})
	}
	if len(newUrgent) > 0 {
		summary := buildCandidateSummary(newUrgent, 5)
		title := fmt.Sprintf("【紧急库存预警】本次巡检新增 %d 项紧急预警", len(newUrgent))
		_ = s.msg.Send(ctx, msgapi.SendReq{
			Scene:     AlertSceneUrgent,
			PermCodes: []string{alertPermCode},
			Category:  msgapi.CategoryShortage,
			Level:     msgapi.LevelUrgent,
			Title:     title,
			Content:   summary,
			Vars: map[string]any{
				"totalCount":  len(newUrgent),
				"newCount":    len(newUrgent),
				"urgentCount": len(newUrgent),
				"summary":     summary,
				"scanTime":    now.Format("2006-01-02 15:04:05"),
				"actionUrl":   alertActionURL,
			},
			BizType:     "inv_alert",
			ActionURL:   alertActionURL,
			DedupKey:    fmt.Sprintf("inv:alert:urgent:scan:%s:%d", dayKey, len(newUrgent)),
			DedupWindow: 12 * time.Hour,
		})
	}
}
