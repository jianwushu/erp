package approval

import (
	"context"
	"fmt"
	"sync"

	"github.com/google/uuid"
)

const (
	DecisionApproved   = "approved"
	DecisionRejected   = "rejected"
	DecisionWithdrawn  = "withdrawn"
	DecisionTerminated = "terminated"
)

type SubmitInput struct {
	BizType       string
	BizID         uuid.UUID
	BizNo         string
	BizTitle      string
	Variables     map[string]any
	InitiatorID   uuid.UUID
	InitiatorName string
}

type ResultEvent struct {
	BizType      string
	BizID        uuid.UUID
	InstanceID   uuid.UUID
	Decision     string
	OperatorID   uuid.UUID
	OperatorName string
	Comment      string
}

type CallbackFunc func(ctx context.Context, event ResultEvent) error

// Gateway 底座统一审批网关接口：
// - 一期 MVP 注入内置 DirectGateway（轻量直审）
// - 二期接入 DAG 工作流插件时仅需替换此接口实现，业务单据零改动
type Gateway interface {
	RegisterCallback(bizType string, fn CallbackFunc)
	Submit(ctx context.Context, input SubmitInput) (uuid.UUID, error)
	Decide(ctx context.Context, event ResultEvent) error
}

// DirectGateway 一期内置轻量直审实现（支持在调用方事务 txCtx 中同步触发业务回调）。
type DirectGateway struct {
	mu        sync.RWMutex
	callbacks map[string]CallbackFunc
}

func NewDirectGateway() *DirectGateway {
	return &DirectGateway{callbacks: make(map[string]CallbackFunc)}
}

func (g *DirectGateway) RegisterCallback(bizType string, fn CallbackFunc) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.callbacks[bizType] = fn
}

func (g *DirectGateway) Submit(_ context.Context, _ SubmitInput) (uuid.UUID, error) {
	// 直审模式无外部工作流实例，返回 uuid.Nil
	return uuid.Nil, nil
}

func (g *DirectGateway) Decide(ctx context.Context, event ResultEvent) error {
	g.mu.RLock()
	fn, ok := g.callbacks[event.BizType]
	g.mu.RUnlock()
	if !ok {
		return fmt.Errorf("no approval callback registered for bizType=%s", event.BizType)
	}
	return fn(ctx, event)
}
