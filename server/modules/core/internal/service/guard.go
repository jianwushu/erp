package service

import (
	"context"

	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/httpx"
	appkitTenant "base-admin/pkg/appkit/tenant"

	"github.com/google/uuid"
)

// isPlatformTenantScope 判断当前上下文是否属于平台租户；未注册 tenant 模块时恒为 true。
func (s *Service) isPlatformTenantScope(ctx context.Context) bool {
	if s.k == nil || !s.k.HasModule("tenant") {
		return true
	}
	pid := s.k.Ext.TenantRunner.Get().PlatformTenantID()
	if pid == uuid.Nil {
		return true
	}
	tid, ok := appkitTenant.IDFromCtx(ctx)
	return ok && tid == pid
}

// ensureGlobalAdminWrite 全局表（菜单、字典）只允许平台租户中的超级管理员写入，
// 防止普通租户超管改写全局数据影响其他租户。
func (s *Service) ensureGlobalAdminWrite(ctx context.Context, msgKey string) error {
	sc, ok := authz.FromCtx(ctx)
	if !ok || sc == nil {
		return httpx.UnauthorizedKey("appkit.unauthorized")
	}
	if !sc.IsAdmin || !s.isPlatformTenantScope(ctx) {
		return httpx.ForbiddenKey(msgKey)
	}
	return nil
}

// operatorScope 返回当前请求的操作者权限上下文。
func operatorScope(ctx context.Context) (*authz.Scope, error) {
	sc, ok := authz.FromCtx(ctx)
	if !ok || sc == nil {
		return nil, httpx.UnauthorizedKey("appkit.unauthorized")
	}
	return sc, nil
}

// scopeCoversDataScope 判断操作者现有数据范围是否覆盖目标角色数据范围（防止越权放大）。
func scopeCoversDataScope(sc *authz.Scope, target int16) bool {
	if sc == nil {
		return false
	}
	if sc.IsAdmin || sc.AllData {
		return true
	}
	switch target {
	case authz.ScopeAll:
		return false
	case authz.ScopeCustomDept:
		return len(sc.CustomDeptIDs) > 0
	case authz.ScopeOwnDept:
		return sc.OwnDeptOnly || sc.OwnDeptAndSub
	case authz.ScopeDeptAndBelow:
		return sc.OwnDeptAndSub
	case authz.ScopeSelfOnly:
		return true
	default:
		return false
	}
}
