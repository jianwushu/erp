package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"base-admin/modules/bill/api"
	"base-admin/modules/bill/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/appkit/tenant"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const outboxMaxRetries = 8

// outboxBackoffTable 指数退避阶梯（对齐 docs/12 §7：5s / 30s / 2m / 10m / 30m / 1h / 2h / 4h）。
var outboxBackoffTable = []time.Duration{
	5 * time.Second,
	30 * time.Second,
	2 * time.Minute,
	10 * time.Minute,
	30 * time.Minute,
	1 * time.Hour,
	2 * time.Hour,
	4 * time.Hour,
}

// NextOutboxBackoff 返回第 retryCount 次失败后的退避时长。
func NextOutboxBackoff(retryCount int) time.Duration {
	if retryCount <= 0 {
		return outboxBackoffTable[0]
	}
	if retryCount >= len(outboxBackoffTable) {
		return outboxBackoffTable[len(outboxBackoffTable)-1]
	}
	return outboxBackoffTable[retryCount-1]
}

// Subscribe 注册 Outbox 消费者（consumer 用于 bill_outbox_consumed 幂等去重）。
func (s *Service) Subscribe(topic, consumer string, handler api.OutboxHandler) {
	if strings.TrimSpace(topic) == "" || strings.TrimSpace(consumer) == "" || handler == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.outboxSubs[topic] = append(s.outboxSubs[topic], outboxSub{
		topic:    topic,
		consumer: consumer,
		handler:  handler,
	})
}

// Emit 在业务事务内写入一条可靠事件到 bill_outbox，并尝试唤醒异步派发器。
func (s *Service) Emit(txCtx context.Context, topic string, payload any) (uuid.UUID, error) {
	topic = strings.TrimSpace(topic)
	if topic == "" {
		return uuid.Nil, httpx.BadRequest("outbox topic 不能为空")
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return uuid.Nil, err
	}
	pm := model.JSONMap{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &pm); err != nil {
			pm = model.JSONMap{"raw": string(raw)}
		}
	}

	ev := model.BillOutbox{
		ID:          pgdb.NewID(),
		Topic:       topic,
		Payload:     pm,
		Status:      model.OutboxPending,
		RetryCount:  0,
		NextRetryAt: time.Now(),
	}
	if err := pgdb.DB(txCtx).Create(&ev).Error; err != nil {
		return uuid.Nil, err
	}

	// 非阻塞唤醒内存派发器
	select {
	case s.notifyCh <- struct{}{}:
	default:
	}
	return ev.ID, nil
}

func (s *Service) outboxLoop() {
	defer s.workerWg.Done()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-s.stopCh:
			return
		case <-s.notifyCh:
			// 稍等事务提交完成再扫描
			time.Sleep(50 * time.Millisecond)
			s.DispatchAllTenants(context.Background())
		case <-ticker.C:
			s.DispatchAllTenants(context.Background())
		}
	}
}

// DispatchAllTenants 遍历全部租户扫描并投递待重试的 Outbox 事件。
func (s *Service) DispatchAllTenants(ctx context.Context) {
	if s.ext == nil {
		return
	}
	runCtx := tenant.WithRunner(ctx, s.ext.TenantRunner.Get())
	_ = tenant.Each(runCtx, func(tctx context.Context) error {
		dbCtx, release := s.ext.DBScope.Get().Enter(tctx)
		defer release()
		return s.DispatchPending(dbCtx, 50)
	})
}

// DispatchPending 扫描当前租户待投递的 Outbox 事件并投递给已注册消费者（幂等去重）。
func (s *Service) DispatchPending(ctx context.Context, limit int) error {
	if limit <= 0 {
		limit = 50
	}
	db := pgdb.DB(ctx)
	var events []model.BillOutbox
	if err := db.Where("status = ? AND next_retry_at <= ?", model.OutboxPending, time.Now()).
		Order("created_at ASC").
		Limit(limit).
		Find(&events).Error; err != nil {
		return err
	}
	for _, ev := range events {
		s.deliverOne(ctx, ev)
	}
	return nil
}

func (s *Service) deliverOne(ctx context.Context, ev model.BillOutbox) {
	s.mu.RLock()
	subs := append([]outboxSub(nil), s.outboxSubs[ev.Topic]...)
	s.mu.RUnlock()

	db := pgdb.DB(ctx)
	if len(subs) == 0 {
		// 尚无订阅者的事件标记为已投递，避免堆积
		_ = db.Model(&model.BillOutbox{}).Where("id = ?", ev.ID).Updates(map[string]any{
			"status":     model.OutboxSent,
			"updated_at": time.Now(),
		}).Error
		return
	}

	raw, _ := json.Marshal(ev.Payload)
	var lastErr error
	for _, sub := range subs {
		// 幂等去重检查
		var consumedCount int64
		if err := db.Model(&model.BillOutboxConsumed{}).
			Where("event_id = ? AND consumer = ?", ev.ID, sub.consumer).
			Count(&consumedCount).Error; err != nil {
			lastErr = err
			break
		}
		if consumedCount > 0 {
			continue
		}

		if err := sub.handler(ctx, ev.ID, ev.Topic, raw); err != nil {
			lastErr = err
			break
		}

		rec := model.BillOutboxConsumed{
			ID:         pgdb.NewID(),
			EventID:    ev.ID,
			Consumer:   sub.consumer,
			ConsumedAt: time.Now(),
		}
		_ = db.Clauses(clause.OnConflict{DoNothing: true}).Create(&rec).Error
	}

	now := time.Now()
	if lastErr == nil {
		_ = db.Model(&model.BillOutbox{}).Where("id = ?", ev.ID).Updates(map[string]any{
			"status":     model.OutboxSent,
			"last_error": "",
			"updated_at": now,
		}).Error
		return
	}

	nextRetry := ev.RetryCount + 1
	status := model.OutboxPending
	if nextRetry >= outboxMaxRetries {
		status = model.OutboxDead
	}
	if s.logger != nil {
		s.logger.Warn("bill outbox delivery failed",
			zap.String("eventId", ev.ID.String()),
			zap.String("topic", ev.Topic),
			zap.Int("retry", nextRetry),
			zap.Error(lastErr),
		)
	}
	_ = db.Model(&model.BillOutbox{}).Where("id = ?", ev.ID).Updates(map[string]any{
		"status":        status,
		"retry_count":   nextRetry,
		"next_retry_at": now.Add(NextOutboxBackoff(nextRetry)),
		"last_error":    lastErr.Error(),
		"updated_at":    now,
	}).Error
}

// ListOutbox 分页查询可靠事件列表。
func (s *Service) ListOutbox(ctx context.Context, status, topic string, page, pageSize int) ([]model.BillOutbox, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	q := pgdb.DB(ctx).Model(&model.BillOutbox{})
	if v := strings.TrimSpace(status); v != "" {
		q = q.Where("status = ?", v)
	}
	if v := strings.TrimSpace(topic); v != "" {
		q = q.Where("topic = ?", v)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.BillOutbox
	if err := q.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// RetryOutbox 人工重置死信/失败事件并立即触发一次投递。
func (s *Service) RetryOutbox(ctx context.Context, id uuid.UUID) (*model.BillOutbox, error) {
	db := pgdb.DB(ctx)
	var ev model.BillOutbox
	if err := db.Where("id = ?", id).First(&ev).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("可靠事件不存在")
		}
		return nil, err
	}
	now := time.Now()
	if err := db.Model(&model.BillOutbox{}).Where("id = ?", ev.ID).Updates(map[string]any{
		"status":        model.OutboxPending,
		"retry_count":   0,
		"next_retry_at": now,
		"last_error":    "",
		"updated_at":    now,
	}).Error; err != nil {
		return nil, err
	}
	ev.Status = model.OutboxPending
	ev.RetryCount = 0
	ev.NextRetryAt = now
	s.deliverOne(ctx, ev)
	if err := db.Where("id = ?", ev.ID).First(&ev).Error; err != nil {
		return nil, err
	}
	return &ev, nil
}
