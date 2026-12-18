package service

import (
	"context"

	"base-admin/modules/scm/pur/model"
	"base-admin/pkg/appkit/authz"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// applyDataScope 按当前用户的数据权限范围过滤查询（统一经 authz.DataScope 注入条件）。
// ctx 无 Scope 时 authz.DataScope 返回 1 = 0（Fail-Closed），非 HTTP 内部调用需显式注入管理员 Scope。
func applyDataScope(ctx context.Context, db *gorm.DB, deptCol, userCol string) *gorm.DB {
	return authz.DataScope(ctx, db, authz.ScopeCols{Dept: deptCol, User: userCol})
}

// ApplyOrderDataScope 采购订单口径的数据权限过滤（dept_id / buyer_id），供导出等外部包复用。
func ApplyOrderDataScope(ctx context.Context, db *gorm.DB) *gorm.DB {
	return applyDataScope(ctx, db, "dept_id", "buyer_id")
}

// visibleRequisition 按采购申请归属（需求部门 / 申请人）取可见单据，越权按不存在处理。
func visibleRequisition(ctx context.Context, db *gorm.DB, id uuid.UUID) (*model.PurRequisition, error) {
	var head model.PurRequisition
	if err := applyDataScope(ctx, db, "dept_id", "applicant_id").Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	return &head, nil
}

// visibleOrder 按采购订单归属（采购员部门 / 采购员）取可见单据，越权按不存在处理。
func visibleOrder(ctx context.Context, db *gorm.DB, id uuid.UUID) (*model.PurOrder, error) {
	var head model.PurOrder
	if err := applyDataScope(ctx, db, "dept_id", "buyer_id").Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	return &head, nil
}

// visibleRFQ 按询价单归属（采购员部门 / 采购员）取可见单据，越权按不存在处理。
func visibleRFQ(ctx context.Context, db *gorm.DB, id uuid.UUID) (*model.PurRFQ, error) {
	var head model.PurRFQ
	if err := applyDataScope(ctx, db, "dept_id", "buyer_id").Where("id = ?", id).First(&head).Error; err != nil {
		return nil, err
	}
	return &head, nil
}
