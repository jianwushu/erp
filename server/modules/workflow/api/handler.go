package api

import (
	"context"

	"github.com/google/uuid"
)

// BizHandler 业务回调接口：在审批终结（通过 / 驳回 / 撤回）的同一个数据库事务内同步调用。
// 若回调返回非 nil 错误，整个审批事务回滚，保证业务单据与审批实例强一致。
type BizHandler interface {
	OnApproved(txCtx context.Context, ev CompletedEvent) error
	OnRejected(txCtx context.Context, ev CompletedEvent) error
	OnWithdrawn(txCtx context.Context, ev CompletedEvent) error
}

// NoopBizHandler 空实现基类，业务模块可嵌入它并按需覆写部分回调方法。
type NoopBizHandler struct{}

func (NoopBizHandler) OnApproved(context.Context, CompletedEvent) error  { return nil }
func (NoopBizHandler) OnRejected(context.Context, CompletedEvent) error  { return nil }
func (NoopBizHandler) OnWithdrawn(context.Context, CompletedEvent) error { return nil }

// BizHandlerFunc 函数式适配器，方便快速注册只关心部分终态的业务回调。
type BizHandlerFunc struct {
	Approved  func(txCtx context.Context, ev CompletedEvent) error
	Rejected  func(txCtx context.Context, ev CompletedEvent) error
	Withdrawn func(txCtx context.Context, ev CompletedEvent) error
}

func (f BizHandlerFunc) OnApproved(txCtx context.Context, ev CompletedEvent) error {
	if f.Approved != nil {
		return f.Approved(txCtx, ev)
	}
	return nil
}

func (f BizHandlerFunc) OnRejected(txCtx context.Context, ev CompletedEvent) error {
	if f.Rejected != nil {
		return f.Rejected(txCtx, ev)
	}
	return nil
}

func (f BizHandlerFunc) OnWithdrawn(txCtx context.Context, ev CompletedEvent) error {
	if f.Withdrawn != nil {
		return f.Withdrawn(txCtx, ev)
	}
	return nil
}

// BizHandlerRegistry 业务回调注册契约（由 workflow.Service 实现）。
type BizHandlerRegistry interface {
	RegisterBizHandler(bizType string, h BizHandler)
	RegisterDefaultBizHandler(h BizHandler)
}

// RegisterBizHandler 将业务回调注册到审批网关（通常传入 k.Ext.ApprovalGateway.Get()）。
// 当未注册 workflow 模块或网关未实现 BizHandlerRegistry 时安全空操作并返回 false。
func RegisterBizHandler(gw any, bizType string, h BizHandler) bool {
	reg, ok := gw.(BizHandlerRegistry)
	if !ok || reg == nil || h == nil {
		return false
	}
	reg.RegisterBizHandler(bizType, h)
	return true
}

// RegisterDefaultBizHandler 注册兜底业务回调（当 bizType 未单独注册时触发）。
func RegisterDefaultBizHandler(gw any, h BizHandler) bool {
	reg, ok := gw.(BizHandlerRegistry)
	if !ok || reg == nil || h == nil {
		return false
	}
	reg.RegisterDefaultBizHandler(h)
	return true
}

// ApproverResolverFunc 自定义审批人解析器函数签名。
type ApproverResolverFunc func(ctx context.Context, formData map[string]any, initiatorID uuid.UUID) ([]uuid.UUID, error)

// ApproverResolverRegistry 自定义审批人解析器注册契约（由 workflow.Service 实现）。
type ApproverResolverRegistry interface {
	RegisterApproverResolver(key string, fn ApproverResolverFunc)
}

// RegisterApproverResolver 将自定义审批人解析器注册到审批网关（通常传入 k.Ext.ApprovalGateway.Get()）。
// 未注册 workflow 模块或网关未实现 ApproverResolverRegistry 时安全空操作并返回 false。
func RegisterApproverResolver(gw any, key string, fn ApproverResolverFunc) bool {
	reg, ok := gw.(ApproverResolverRegistry)
	if !ok || reg == nil || fn == nil {
		return false
	}
	reg.RegisterApproverResolver(key, fn)
	return true
}

// BizObjectRegistry 业务对象注册契约（由支持流程配置的审批网关实现，OA 适配器可不实现）。
type BizObjectRegistry interface {
	RegisterBizObject(opt BizObjectOption)
}

// RegisterBizObject 将业务对象及其默认展示字段注册到审批网关（通常传入 k.Ext.ApprovalGateway.Get()）。
// 未注册 workflow 模块或网关未实现 BizObjectRegistry 时安全空操作并返回 false。
func RegisterBizObject(gw any, opt BizObjectOption) bool {
	reg, ok := gw.(BizObjectRegistry)
	if !ok || reg == nil || opt.Code == "" {
		return false
	}
	reg.RegisterBizObject(opt)
	return true
}
