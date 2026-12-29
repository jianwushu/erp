package service

import (
	"context"
	"testing"

	"base-admin/modules/erp/bill/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/authz"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func newDryRunDB() *gorm.DB {
	stmt := &gorm.Statement{Clauses: map[string]clause.Clause{}}
	return &gorm.DB{Statement: stmt, Config: &gorm.Config{DryRun: true}}
}

func TestAIDraftOwnerFilter(t *testing.T) {
	uid := uuid.New()

	// 普通用户：应追加 created_by 过滤条件
	selfCtx := authz.IntoCtx(context.Background(), &authz.Scope{UserID: uid})
	db := AIDraftOwnerFilter(selfCtx, newDryRunDB())
	if _, ok := db.Statement.Clauses["WHERE"]; !ok {
		t.Fatal("self filter should append WHERE created_by condition")
	}

	// 管理员：不追加过滤
	adminCtx := authz.IntoCtx(context.Background(), &authz.Scope{UserID: uid, IsAdmin: true})
	adminDB := AIDraftOwnerFilter(adminCtx, newDryRunDB())
	if _, ok := adminDB.Statement.Clauses["WHERE"]; ok {
		t.Fatal("admin filter should not append WHERE")
	}

	// 无上下文：降级为 1=0，不放行
	emptyDB := AIDraftOwnerFilter(context.Background(), newDryRunDB())
	if _, ok := emptyDB.Statement.Clauses["WHERE"]; !ok {
		t.Fatal("empty ctx filter should append WHERE 1=0")
	}
}

func TestIsAIDraftOwnedByCaller(t *testing.T) {
	owner := uuid.New()
	other := uuid.New()

	owned := func() *model.BillAIDraft {
		return &model.BillAIDraft{}
	}
	setOwner := func(d *model.BillAIDraft, u uuid.UUID) {
		d.CreatedBy = &u
	}

	// 本人
	d := owned()
	setOwner(d, owner)
	ctx := auth.IntoCtx(context.Background(), &auth.Identity{UserID: owner})
	if !isAIDraftOwnedByCaller(ctx, d) {
		t.Fatal("owner should be allowed")
	}

	// 他人
	ctxOther := auth.IntoCtx(context.Background(), &auth.Identity{UserID: other})
	if isAIDraftOwnedByCaller(ctxOther, d) {
		t.Fatal("other user must not be allowed")
	}

	// 管理员放行
	adminCtx := authz.IntoCtx(context.Background(), &authz.Scope{UserID: other, IsAdmin: true})
	if !isAIDraftOwnedByCaller(adminCtx, d) {
		t.Fatal("admin should be allowed")
	}

	// AllData 放行
	allCtx := authz.IntoCtx(context.Background(), &authz.Scope{UserID: other, AllData: true})
	if !isAIDraftOwnedByCaller(allCtx, d) {
		t.Fatal("all-data user should be allowed")
	}

	// 无归属信息：不放行
	if isAIDraftOwnedByCaller(ctxOther, &model.BillAIDraft{}) {
		t.Fatal("draft without owner must not be allowed")
	}
}
