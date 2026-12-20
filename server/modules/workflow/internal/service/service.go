package service

import (
	"context"
	"sort"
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
	bizObjects        map[string]wfapi.BizObjectOption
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
		bizObjects:        make(map[string]wfapi.BizObjectOption),
	}
}

// 编译期断言 Service 满足内核审批网关与 V2 扩展注册契约。
var (
	_ ext.ApprovalGateway            = (*Service)(nil)
	_ wfapi.BizHandlerRegistry       = (*Service)(nil)
	_ wfapi.ApproverResolverRegistry = (*Service)(nil)
	_ wfapi.BizObjectRegistry        = (*Service)(nil)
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

// RegisterBizObject 注册业务对象及其默认表单展示字段（由宿主/业务模块主动调用）。
func (s *Service) RegisterBizObject(opt wfapi.BizObjectOption) {
	code := strings.TrimSpace(opt.Code)
	if code == "" {
		return
	}
	opt.Code = code
	if strings.TrimSpace(opt.Name) == "" {
		opt.Name = code
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.bizObjects == nil {
		s.bizObjects = make(map[string]wfapi.BizObjectOption)
	}
	s.bizObjects[code] = opt
}

// ListBizObjects 返回已注册的业务对象列表（按 module、code 排序）。
func (s *Service) ListBizObjects() []wfapi.BizObjectOption {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]wfapi.BizObjectOption, 0, len(s.bizObjects))
	for _, opt := range s.bizObjects {
		out = append(out, opt)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Module != out[j].Module {
			return out[i].Module < out[j].Module
		}
		return out[i].Code < out[j].Code
	})
	return out
}

func (s *Service) getBizObject(code string) (wfapi.BizObjectOption, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	opt, ok := s.bizObjects[strings.TrimSpace(code)]
	return opt, ok
}

func (s *Service) bizObjectName(code string) string {
	if opt, ok := s.getBizObject(code); ok && strings.TrimSpace(opt.Name) != "" {
		return opt.Name
	}
	return code
}

func (s *Service) validateBizType(code string) bool {
	trimmed := strings.TrimSpace(code)
	if trimmed == "" {
		return true
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.bizObjects) == 0 {
		return false
	}
	_, ok := s.bizObjects[trimmed]
	return ok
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
