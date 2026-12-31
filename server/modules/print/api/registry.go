package api

import (
	"sort"
	"sync"
)

type memRegistry struct {
	mu        sync.RWMutex
	providers map[string]Provider
}

// NewRegistry 创建线程安全的内存打印 Provider 注册中心。
func NewRegistry() Registry {
	return &memRegistry{providers: make(map[string]Provider)}
}

func (r *memRegistry) Enabled() bool { return true }

func (r *memRegistry) Register(p Provider) {
	if p == nil || p.BizType() == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.providers[p.BizType()] = p
}

func (r *memRegistry) Get(bizType string) (Provider, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.providers[bizType]
	return p, ok
}

func (r *memRegistry) List() []BizMeta {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]BizMeta, 0, len(r.providers))
	for _, p := range r.providers {
		out = append(out, p.Meta())
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Module != out[j].Module {
			return out[i].Module < out[j].Module
		}
		return out[i].BizType < out[j].BizType
	})
	return out
}

// NoopRegistry 空注册中心实现，便于测试或未启用打印模块时安全降级。
type NoopRegistry struct{}

func (NoopRegistry) Enabled() bool               { return false }
func (NoopRegistry) Register(Provider)           {}
func (NoopRegistry) Get(string) (Provider, bool) { return nil, false }
func (NoopRegistry) List() []BizMeta             { return nil }

// ProviderRegistry 打印数据源注册契约（供 RegisterProvider 类型断言使用）。
type ProviderRegistry interface {
	Register(p Provider)
}

// RegisterProvider 将业务打印数据源注册到打印网关（通常传入 k.Ext.PrintGateway.Get()）。
// 未装配 print 模块时安全返回 false，业务模块零侵入。
func RegisterProvider(gw any, p Provider) bool {
	reg, ok := gw.(ProviderRegistry)
	if !ok || reg == nil || p == nil || p.BizType() == "" {
		return false
	}
	reg.Register(p)
	return true
}
