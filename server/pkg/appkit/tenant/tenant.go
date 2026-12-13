package tenant

import (
	"context"

	"base-admin/pkg/appkit/ext"
	"github.com/google/uuid"
)

type (
	runnerCtxKey struct{}
	idCtxKey     struct{}
)

// WithRunner 将内核 TenantRunner 绑定到 ctx（由 boot 层注入，避免包级全局变量）。
func WithRunner(ctx context.Context, runner ext.TenantRunner) context.Context {
	if runner == nil {
		return ctx
	}
	return context.WithValue(ctx, runnerCtxKey{}, runner)
}

func runnerFromCtx(ctx context.Context) ext.TenantRunner {
	if ctx != nil {
		if r, ok := ctx.Value(runnerCtxKey{}).(ext.TenantRunner); ok && r != nil {
			return r
		}
	}
	return ext.DefaultTenantRunner{}
}

// WithID 将租户 ID 写入 ctx（供 tenant 模块中间件或事件恢复调用）。
func WithID(ctx context.Context, tenantID uuid.UUID) context.Context {
	if tenantID == uuid.Nil {
		return ctx
	}
	return context.WithValue(ctx, idCtxKey{}, tenantID)
}

// IDFromCtx 从 ctx 读取当前租户 ID（单体模式或未设置时返回 uuid.Nil, false）。
func IDFromCtx(ctx context.Context) (uuid.UUID, bool) {
	if ctx == nil {
		return uuid.Nil, false
	}
	id, ok := ctx.Value(idCtxKey{}).(uuid.UUID)
	return id, ok && id != uuid.Nil
}

// Each 按启用中的租户逐个执行 fn 并隔离错误；未注册 tenant 模块时直接以原 ctx 执行一次。
func Each(ctx context.Context, fn func(tctx context.Context) error) error {
	return runnerFromCtx(ctx).Each(ctx, fn)
}

// With 在指定租户上下文中执行 fn；未注册 tenant 模块时直接以原 ctx 执行。
func With(ctx context.Context, tenantID uuid.UUID, fn func(tctx context.Context) error) error {
	return runnerFromCtx(ctx).With(ctx, tenantID, fn)
}

// AsPlatform 声明平台级跨租户上下文（tenant 模块下将设置 app.bypass_rls = on）；未注册时原样返回。
func AsPlatform(ctx context.Context) context.Context {
	return runnerFromCtx(ctx).AsPlatform(ctx)
}
