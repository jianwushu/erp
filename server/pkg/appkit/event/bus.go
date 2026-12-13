package event

import (
	"context"
	"sync"

	"go.uber.org/zap"
)

// Handler 是进程内事件订阅函数。
type Handler func(ctx context.Context, payload any) error

// Bus 是轻量进程内事件总线，仅用于进程内模块解耦。
type Bus struct {
	mu       sync.RWMutex
	handlers map[string][]Handler
	logger   *zap.Logger
}

func NewBus(logger *zap.Logger) *Bus {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Bus{
		handlers: make(map[string][]Handler),
		logger:   logger,
	}
}

// Subscribe 订阅指定主题。
func (b *Bus) Subscribe(topic string, h Handler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers[topic] = append(b.handlers[topic], h)
}

// Publish 同步派发事件，单个订阅者出错只记录日志不影响其余订阅者。
func (b *Bus) Publish(ctx context.Context, topic string, payload any) {
	b.mu.RLock()
	hs := append([]Handler(nil), b.handlers[topic]...)
	b.mu.RUnlock()

	for _, h := range hs {
		func() {
			defer func() {
				if r := recover(); r != nil {
					b.logger.Error("event handler panicked", zap.String("topic", topic), zap.Any("panic", r))
				}
			}()
			if err := h(ctx, payload); err != nil {
				b.logger.Error("event handler failed", zap.String("topic", topic), zap.Error(err))
			}
		}()
	}
}

type afterCommitKey struct{}

type pendingEvent struct {
	topic   string
	payload any
}

type afterCommitHolder struct {
	mu     sync.Mutex
	events []pendingEvent
}

// WithAfterCommit 由 TxManager 在开启事务时调用，挂接事务后置事件队列。
func WithAfterCommit(ctx context.Context) (context.Context, func() []pendingEvent) {
	h := &afterCommitHolder{}
	return context.WithValue(ctx, afterCommitKey{}, h), func() []pendingEvent {
		h.mu.Lock()
		defer h.mu.Unlock()
		out := h.events
		h.events = nil
		return out
	}
}

// PublishAfterCommit 在事务中调用时暂存，事务提交后自动派发；非事务中立即派发。
func (b *Bus) PublishAfterCommit(ctx context.Context, topic string, payload any) {
	if h, ok := ctx.Value(afterCommitKey{}).(*afterCommitHolder); ok && h != nil {
		h.mu.Lock()
		h.events = append(h.events, pendingEvent{topic: topic, payload: payload})
		h.mu.Unlock()
		return
	}
	b.Publish(ctx, topic, payload)
}

// Flush 由 TxManager 在 Commit 成功后调用。
func (b *Bus) Flush(ctx context.Context, evs []pendingEvent) {
	for _, ev := range evs {
		b.Publish(ctx, ev.topic, ev.payload)
	}
}
