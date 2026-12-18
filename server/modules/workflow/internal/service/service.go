package service

import (
	"context"
	"strings"
	"sync"

	msgapi "base-admin/modules/platform/api"
	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
)

// Service 聚合工作流全部领域服务。
type Service struct {
	k   *boot.Kernel
	org OrgResolver
	msg msgapi.Sender

	mu                sync.RWMutex
	bizHandlers       map[string]wfapi.BizHandler
	defaultBizHandler wfapi.BizHandler
	approverResolvers map[string]wfapi.ApproverResolverFunc
}

func New(k *boot.Kernel, senders ...msgapi.Sender) *Service {
	var sender msgapi.Sender
	if len(senders) > 0 {
		sender = senders[0]
	}
	return &Service{
		k:                 k,
		org:               newDBOrgResolver(),
		msg:               sender,
		bizHandlers:       make(map[string]wfapi.BizHandler),
		approverResolvers: make(map[string]wfapi.ApproverResolverFunc),
	}
}

// 编译期断言 Service 满足内核审批网关与 V2 扩展注册契约。
var (
	_ ext.ApprovalGateway            = (*Service)(nil)
	_ wfapi.BizHandlerRegistry       = (*Service)(nil)
	_ wfapi.ApproverResolverRegistry = (*Service)(nil)
)

// RegisterBizHandler 注册指定业务类型的同步事务回调。
func (s *Service) RegisterBizHandler(bizType string, h wfapi.BizHandler) {
	key := strings.TrimSpace(bizType)
	if key == "" || h == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.bizHandlers == nil {
		s.bizHandlers = make(map[string]wfapi.BizHandler)
	}
	s.bizHandlers[key] = h
}

// RegisterDefaultBizHandler 注册兜底业务回调。
func (s *Service) RegisterDefaultBizHandler(h wfapi.BizHandler) {
	if h == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.defaultBizHandler = h
}

// RegisterApproverResolver 注册自定义审批人解析器。
func (s *Service) RegisterApproverResolver(key string, fn wfapi.ApproverResolverFunc) {
	k := strings.TrimSpace(key)
	if k == "" || fn == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.approverResolvers == nil {
		s.approverResolvers = make(map[string]wfapi.ApproverResolverFunc)
	}
	s.approverResolvers[k] = fn
}

func (s *Service) getApproverResolver(key string) (wfapi.ApproverResolverFunc, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn, ok := s.approverResolvers[strings.TrimSpace(key)]
	return fn, ok
}

// invokeBizHandler 在审批终结的同一数据库事务内同步调用业务回调。
// 若回调返回错误，调用方应直接返回该错误以回滚整个审批事务。
func (s *Service) invokeBizHandler(txCtx context.Context, inst *model.WfInstance, status, comment string) error {
	s.mu.RLock()
	h := s.bizHandlers[inst.BizType]
	if h == nil {
		h = s.defaultBizHandler
	}
	s.mu.RUnlock()
	if h == nil {
		return nil
	}

	ev := wfapi.CompletedEvent{
		InstanceID: inst.ID,
		BizType:    inst.BizType,
		BizID:      inst.BizID,
		Status:     status,
		Comment:    comment,
		FormData:   map[string]any(inst.FormData),
	}

	switch status {
	case wfapi.StatusApproved:
		return h.OnApproved(txCtx, ev)
	case wfapi.StatusRejected:
		return h.OnRejected(txCtx, ev)
	case wfapi.StatusWithdrawn:
		return h.OnWithdrawn(txCtx, ev)
	default:
		return nil
	}
}
