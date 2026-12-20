package service

import (
	"context"
	"errors"

	"base-admin/modules/scm/sal/model"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/httpx"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// applyDataScope 按当前用户的数据权限范围过滤查询（统一经 authz.DataScope 注入条件）。
// ctx 无 Scope 时 authz.DataScope 返回 1 = 0（Fail-Closed），非 HTTP 内部调用需显式注入管理员 Scope。
func applyDataScope(ctx context.Context, db *gorm.DB, deptCol, userCol string) *gorm.DB {
	return authz.DataScope(ctx, db, authz.ScopeCols{Dept: deptCol, User: userCol})
}

// ApplyOrderDataScope 销售订单口径的数据权限过滤（dept_id / owner_id），供导出等外部包复用。
func ApplyOrderDataScope(ctx context.Context, db *gorm.DB) *gorm.DB {
	return applyDataScope(ctx, db, "dept_id", "owner_id")
}

// visibleQuotation 按销售报价归属（销售部门 / 业务员）取可见单据，越权按不存在处理。
func visibleQuotation(ctx context.Context, db *gorm.DB, id uuid.UUID) (*model.SalQuotation, error) {
	var head model.SalQuotation
	if err := applyDataScope(ctx, db, "dept_id", "owner_id").Where("id = ?", id).First(&head).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("销售报价单不存在")
		}
		return nil, err
	}
	return &head, nil
}

// visibleOrder 按销售订单归属（销售部门 / 业务员）取可见单据，越权按不存在处理。
func visibleOrder(ctx context.Context, db *gorm.DB, id uuid.UUID) (*model.SalOrder, error) {
	var head model.SalOrder
	if err := applyDataScope(ctx, db, "dept_id", "owner_id").Where("id = ?", id).First(&head).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("销售订单不存在")
		}
		return nil, err
	}
	return &head, nil
}
