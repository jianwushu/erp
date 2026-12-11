package tenant

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

type IsolationMode string

const (
	ModeDisabled  IsolationMode = "disabled"  // 单租户模式（如 admin-hh）
	ModeShared    IsolationMode = "shared"    // 共享库逻辑隔离
	ModeDedicated IsolationMode = "dedicated" // 独立库物理隔离
	ModeHybrid    IsolationMode = "hybrid"    // 混合多租户（共享 + 独立共存）
)

var (
	ErrMissingTenant   = errors.New("tenant context is required")
	ErrTenantMismatch  = errors.New("record tenant_id does not match context tenant_id")
	ErrTenantSuspended = errors.New("tenant is suspended or expired")
	ErrTenantReadOnly  = errors.New("tenant is migrating, write operations temporarily blocked")
)

type Info struct {
	TenantID      uuid.UUID
	TenantCode    string
	TenantName    string
	IsolationMode IsolationMode
	DatasourceID  *uuid.UUID
	PackageID     uuid.UUID
	Status        string // active / suspended / migrating / expired
}

type (
	tenantCtxKey  struct{}
	bypassCtxKey  struct{}
)

// WithTenant 写入租户上下文。
func WithTenant(ctx context.Context, info *Info) context.Context {
	return context.WithValue(ctx, tenantCtxKey{}, info)
}

// FromContext 提取租户上下文。
func FromContext(ctx context.Context) (*Info, bool) {
	if ctx == nil {
		return nil, false
	}
	info, ok := ctx.Value(tenantCtxKey{}).(*Info)
	return info, ok && info != nil
}

// MustTenantID 提取租户 ID，缺失时返回 ErrMissingTenant。
func MustTenantID(ctx context.Context) (uuid.UUID, error) {
	info, ok := FromContext(ctx)
	if !ok || info.TenantID == uuid.Nil {
		return uuid.Nil, ErrMissingTenant
	}
	return info.TenantID, nil
}

// WithoutScope 显式跳过租户隔离过滤（仅限平台控制面/跨租户任务受控使用）。
func WithoutScope(ctx context.Context) context.Context {
	return context.WithValue(ctx, bypassCtxKey{}, true)
}

// IsScopeBypassed 检查是否显式跳过了租户过滤。
func IsScopeBypassed(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(bypassCtxKey{}).(bool)
	return v
}
