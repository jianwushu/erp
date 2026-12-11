package event

import (
	"context"
	"sync"
	"time"

	"github.com/erp-base/appkit/log"
	"github.com/erp-base/appkit/pgdb"
	"github.com/erp-base/appkit/tenant"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// DomainEvent 所有供应链/财务领域事件的统一信封结构。
type DomainEvent struct {
	EventID    uuid.UUID `json:"eventId"`
	Name       string    `json:"name"`
	TenantID   uuid.UUID `json:"tenantId"`
	OccurredAt time.Time `json:"occurredAt"`
	Payload    any       `json:"payload"`
}

type Handler func(ctx context.Context, ev DomainEvent) error

// Bus 轻量进程内事件总线（与 pgdb.OnAfterCommit 联动，二期可无缝扩展 Outbox 持久化）。
type Bus struct {
	mu       sync.RWMutex
	handlers map[string][]Handler
}

func NewBus() *Bus {
	return &Bus{handlers: make(map[string][]Handler)}
}

func (b *Bus) Subscribe(eventName string, h Handler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers[eventName] = append(b.handlers[eventName], h)
}

// PublishAfterCommit 在当前数据库事务提交成功后异步/同步派发事件；若事务回滚则自动丢弃。
func (b *Bus) PublishAfterCommit(ctx context.Context, name string, payload any) {
	tid, _ := tenant.MustTenantID(ctx)
	ev := DomainEvent{
		EventID:    pgdb.NewUUIDv7(),
		Name:       name,
		TenantID:   tid,
		OccurredAt: time.Now().UTC(),
		Payload:    payload,
	}
	pgdb.OnAfterCommit(ctx, func(committedCtx context.Context) {
		b.dispatch(committedCtx, ev)
	})
}

func (b *Bus) dispatch(ctx context.Context, ev DomainEvent) {
	b.mu.RLock()
	hs := append([]Handler(nil), b.handlers[ev.Name]...)
	b.mu.RUnlock()
	for _, h := range hs {
		if err := h(ctx, ev); err != nil {
			log.FromCtx(ctx).Error("domain event handler failed",
				zap.String("event", ev.Name),
				zap.String("event_id", ev.EventID.String()),
				zap.Error(err),
			)
		}
	}
}
