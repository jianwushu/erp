package api

import (
	"context"

	"github.com/google/uuid"
)

// ==================== 1. 业务终态回调契约 ====================

// BizHandler 业务回调接口：在审批到达终态的同一个数据库事务内同步调用。
// 返回非 nil 错误时整个审批事务回滚，保证业务单据与审批实例强一致。
type BizHandler interface {
	OnApproved(txCtx context.Context, ev CompletedEvent) error
	OnRejected(txCtx context.Context, ev CompletedEvent) error
	OnWithdrawn(txCtx context.Context, ev CompletedEvent) error
	OnTerminated(txCtx context.Context, ev CompletedEvent) error
}

// NoopBizHandler 空实现基类，业务模块可嵌入后按需覆写。
type NoopBizHandler struct{}

func (NoopBizHandler) OnApproved(context.Context, CompletedEvent) error   { return nil }
func (NoopBizHandler) OnRejected(context.Context, CompletedEvent) error   { return nil }
func (NoopBizHandler) OnWithdrawn(context.Context, CompletedEvent) error  { return nil }
func (NoopBizHandler) OnTerminated(context.Context, CompletedEvent) error { return nil }

// BizHandlerFunc 函数式回调适配器。
type BizHandlerFunc struct {
	Approved   func(txCtx context.Context, ev CompletedEvent) error
	Rejected   func(txCtx context.Context, ev CompletedEvent) error
	Withdrawn  func(txCtx context.Context, ev CompletedEvent) error
	Terminated func(txCtx context.Context, ev CompletedEvent) error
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

func (f BizHandlerFunc) OnTerminated(txCtx context.Context, ev CompletedEvent) error {
	if f.Terminated != nil {
		return f.Terminated(txCtx, ev)
	}
	return nil
}

// BizHandlerRegistry 业务回调注册契约。
type BizHandlerRegistry interface {
	RegisterBizHandler(bizType string, h BizHandler)
	RegisterDefaultBizHandler(h BizHandler)
}

// RegisterBizHandler 将业务回调注册到审批网关（通常传入 k.Ext.ApprovalGateway.Get()）。
func RegisterBizHandler(gw any, bizType string, h BizHandler) bool {
	reg, ok := gw.(BizHandlerRegistry)
	if !ok || reg == nil || h == nil {
		return false
	}
	reg.RegisterBizHandler(bizType, h)
	return true
}

// RegisterDefaultBizHandler 注册兜底业务回调（bizType 未单独注册时触发）。
func RegisterDefaultBizHandler(gw any, h BizHandler) bool {
	reg, ok := gw.(BizHandlerRegistry)
	if !ok || reg == nil || h == nil {
		return false
	}
	reg.RegisterDefaultBizHandler(h)
	return true
}

// ==================== 2. 业务对象注册契约 ====================

// BizObjectRegistry 业务对象注册契约。
type BizObjectRegistry interface {
	RegisterBizObject(opt BizObjectOption)
}

// RegisterBizObject 将业务对象及其默认展示字段注册到审批网关。
func RegisterBizObject(gw any, opt BizObjectOption) bool {
	reg, ok := gw.(BizObjectRegistry)
	if !ok || reg == nil || opt.Code == "" {
		return false
	}
	reg.RegisterBizObject(opt)
	return true
}

// ==================== 3. 自定义业务节点模板注册契约（新增） ====================

// NodePresetOption 业务审批节点 / 自动服务节点模板注册项。
// 所有钩子均在流程流转的同一数据库事务内同步执行，返回错误则回滚本次操作。
type NodePresetOption struct {
	NodePresetMeta
	// OnEnter 进入该节点时执行（审批节点可用于锁额度/前置校验；service 自动节点直接在此执行业务动作）。
	OnEnter func(txCtx context.Context, ev NodeHookEvent) error
	// OnApproved 审批节点通过时执行（如财务审核通过后更新预算状态）。
	OnApproved func(txCtx context.Context, ev NodeHookEvent) error
	// OnRejected 审批节点驳回时执行（如释放锁定额度）。
	OnRejected func(txCtx context.Context, ev NodeHookEvent) error
}

// NodePresetRegistry 业务节点模板注册契约。
type NodePresetRegistry interface {
	RegisterNodePreset(opt NodePresetOption)
}

// RegisterNodePreset 注册自定义业务审批节点或自动服务节点模板。
func RegisterNodePreset(gw any, opt NodePresetOption) bool {
	reg, ok := gw.(NodePresetRegistry)
	if !ok || reg == nil || opt.Key == "" {
		return false
	}
	if opt.NodeType == "" {
		opt.NodeType = NodeApprove
	}
	reg.RegisterNodePreset(opt)
	return true
}

// ==================== 4. 自定义审批人解析器契约（升级为元数据注册） ====================

// ApproverResolverFunc 自定义审批人解析器签名（params 来自节点配置的参数表单）。
type ApproverResolverFunc func(ctx context.Context, formData map[string]any, initiatorID uuid.UUID, params map[string]any) ([]uuid.UUID, error)

// ApproverResolverOption 带元数据的自定义审批人解析器注册项。
type ApproverResolverOption struct {
	ApproverResolverMeta
	Resolve ApproverResolverFunc
}

// ApproverResolverRegistry 自定义审批人解析器注册契约。
type ApproverResolverRegistry interface {
	RegisterApproverResolver(opt ApproverResolverOption)
}

// RegisterApproverResolver 注册带元数据的自定义审批人解析器。
func RegisterApproverResolver(gw any, opt ApproverResolverOption) bool {
	reg, ok := gw.(ApproverResolverRegistry)
	if !ok || reg == nil || opt.Key == "" || opt.Resolve == nil {
		return false
	}
	if opt.Name == "" {
		opt.Name = opt.Key
	}
	reg.RegisterApproverResolver(opt)
	return true
}

// ==================== 5. 表单预加载数据源契约（新增） ====================

// DataLoaderRequest 预加载数据源请求上下文（发起人身份由服务端强制注入，防伪造）。
type DataLoaderRequest struct {
	InitiatorID uuid.UUID      `json:"initiatorId"`
	DeptID      *uuid.UUID     `json:"deptId,omitempty"`
	BizType     string         `json:"bizType,omitempty"`
	DefCode     string         `json:"defCode,omitempty"`
	Params      map[string]any `json:"params,omitempty"`
	FormData    map[string]any `json:"formData,omitempty"`
}

// DataLoaderFunc 预加载数据源加载函数签名，返回键值对（供字段按 path 提取）。
type DataLoaderFunc func(ctx context.Context, req DataLoaderRequest) (map[string]any, error)

// DataLoaderOption 表单预加载数据源注册项。
type DataLoaderOption struct {
	DataLoaderMeta
	Load DataLoaderFunc
}

// DataLoaderRegistry 表单预加载数据源注册契约。
type DataLoaderRegistry interface {
	RegisterDataLoader(opt DataLoaderOption)
}

// RegisterDataLoader 注册表单预加载数据源（如剩余年假天数、部门可用预算等）。
func RegisterDataLoader(gw any, opt DataLoaderOption) bool {
	reg, ok := gw.(DataLoaderRegistry)
	if !ok || reg == nil || opt.Key == "" || opt.Load == nil {
		return false
	}
	if opt.Name == "" {
		opt.Name = opt.Key
	}
	reg.RegisterDataLoader(opt)
	return true
}

// ==================== 6. 业务数据加载与实例清理钩子 ====================

// BizDataLoaderFunc 审批详情抽屉加载关联业务单据数据的函数签名。
type BizDataLoaderFunc func(ctx context.Context, bizID uuid.UUID) (any, error)

// BizDataLoaderRegistry 业务数据加载器注册契约。
type BizDataLoaderRegistry interface {
	RegisterBizDataLoader(bizType string, fn BizDataLoaderFunc)
}

// RegisterBizDataLoader 注册实例详情业务数据加载器。
func RegisterBizDataLoader(gw any, bizType string, fn BizDataLoaderFunc) bool {
	reg, ok := gw.(BizDataLoaderRegistry)
	if !ok || reg == nil || bizType == "" || fn == nil {
		return false
	}
	reg.RegisterBizDataLoader(bizType, fn)
	return true
}

// PurgeHookFunc 管理员物理清理终态实例时的业务解绑钩子签名。
type PurgeHookFunc func(ctx context.Context, instanceIDs []uuid.UUID) error

// PurgeHookRegistry 实例清理解绑钩子注册契约。
type PurgeHookRegistry interface {
	RegisterPurgeHook(fn PurgeHookFunc)
}

// RegisterPurgeHook 注册实例清理解绑钩子。
func RegisterPurgeHook(gw any, fn PurgeHookFunc) bool {
	reg, ok := gw.(PurgeHookRegistry)
	if !ok || reg == nil || fn == nil {
		return false
	}
	reg.RegisterPurgeHook(fn)
	return true
}
