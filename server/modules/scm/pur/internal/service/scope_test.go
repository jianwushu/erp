package service

import (
	"context"
	"strings"
	"testing"

	"base-admin/modules/scm/pur/model"
	"base-admin/pkg/appkit/authz"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newScopeDryRunDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(
		postgres.New(postgres.Config{DSN: "host=127.0.0.1 port=1 user=x dbname=x"}),
		&gorm.Config{DryRun: true, SkipDefaultTransaction: true, DisableAutomaticPing: true, Logger: logger.Discard},
	)
	if err != nil {
		t.Fatalf("open dry-run gorm failed: %v", err)
	}
	return db
}

func scopeSQL(t *testing.T, query func(*gorm.DB) *gorm.DB) string {
	t.Helper()
	return newScopeDryRunDB(t).ToSQL(query)
}

func TestRequisitionListDataScope(t *testing.T) {
	uid := uuid.New()
	deptID := uuid.New()
	deptA := uuid.New()
	deptB := uuid.New()

	build := func(ctx context.Context) string {
		return scopeSQL(t, func(tx *gorm.DB) *gorm.DB {
			return applyDataScope(ctx, tx.Model(&model.PurRequisition{}), "dept_id", "applicant_id").
				Find(&[]model.PurRequisition{})
		})
	}

	// 1. 全部数据权限：不追加过滤条件
	allSQL := build(authz.IntoCtx(context.Background(), &authz.Scope{UserID: uid, DeptID: &deptID, AllData: true}))
	if strings.Contains(allSQL, "sys_dept") || strings.Contains(allSQL, "applicant_id =") || strings.Contains(allSQL, "1 = 0") {
		t.Fatalf("AllData should not filter requisitions, got %s", allSQL)
	}

	// 2. 本部门及以下：按 sys_dept.ancestors 过滤 dept_id
	subSQL := build(authz.IntoCtx(context.Background(), &authz.Scope{UserID: uid, DeptID: &deptID, OwnDeptAndSub: true}))
	if !strings.Contains(subSQL, "dept_id IN (SELECT id FROM sys_dept") || !strings.Contains(subSQL, "ancestors @>") {
		t.Fatalf("OwnDeptAndSub should filter by dept subtree, got %s", subSQL)
	}

	// 3. 本部门：dept_id 等于当前用户部门
	onlySQL := build(authz.IntoCtx(context.Background(), &authz.Scope{UserID: uid, DeptID: &deptID, OwnDeptOnly: true}))
	if !strings.Contains(onlySQL, "dept_id =") || strings.Contains(onlySQL, "ancestors @>") {
		t.Fatalf("OwnDeptOnly should filter by exact dept, got %s", onlySQL)
	}

	// 4. 仅本人：按 applicant_id 过滤
	selfSQL := build(authz.IntoCtx(context.Background(), &authz.Scope{UserID: uid, DeptID: &deptID, SelfOnly: true}))
	if !strings.Contains(selfSQL, "applicant_id =") || strings.Contains(selfSQL, "sys_dept") {
		t.Fatalf("SelfOnly should filter by applicant_id, got %s", selfSQL)
	}

	// 5. 自定义部门
	customSQL := build(authz.IntoCtx(context.Background(), &authz.Scope{UserID: uid, DeptID: &deptID, CustomDeptIDs: []uuid.UUID{deptA, deptB}}))
	if !strings.Contains(customSQL, "dept_id IN") {
		t.Fatalf("CustomDeptIDs should filter by dept list, got %s", customSQL)
	}

	// 6. 无 Scope（非 HTTP 上下文未注入）：Fail-Closed 全不可见
	noScopeSQL := build(context.Background())
	if !strings.Contains(noScopeSQL, "1 = 0") {
		t.Fatalf("missing scope should fail closed with 1 = 0, got %s", noScopeSQL)
	}
}

func TestOrderListDataScope(t *testing.T) {
	uid := uuid.New()
	deptID := uuid.New()

	build := func(ctx context.Context) string {
		return scopeSQL(t, func(tx *gorm.DB) *gorm.DB {
			return applyDataScope(ctx, tx.Model(&model.PurOrder{}), "dept_id", "buyer_id").
				Find(&[]model.PurOrder{})
		})
	}

	allSQL := build(authz.IntoCtx(context.Background(), &authz.Scope{UserID: uid, DeptID: &deptID, AllData: true}))
	if strings.Contains(allSQL, "sys_dept") || strings.Contains(allSQL, "buyer_id =") || strings.Contains(allSQL, "1 = 0") {
		t.Fatalf("AllData should not filter orders, got %s", allSQL)
	}

	subSQL := build(authz.IntoCtx(context.Background(), &authz.Scope{UserID: uid, DeptID: &deptID, OwnDeptAndSub: true}))
	if !strings.Contains(subSQL, "dept_id IN (SELECT id FROM sys_dept") || !strings.Contains(subSQL, "ancestors @>") {
		t.Fatalf("OwnDeptAndSub should filter orders by dept subtree, got %s", subSQL)
	}

	onlySQL := build(authz.IntoCtx(context.Background(), &authz.Scope{UserID: uid, DeptID: &deptID, OwnDeptOnly: true}))
	if !strings.Contains(onlySQL, "dept_id =") || strings.Contains(onlySQL, "ancestors @>") {
		t.Fatalf("OwnDeptOnly should filter orders by exact dept, got %s", onlySQL)
	}

	selfSQL := build(authz.IntoCtx(context.Background(), &authz.Scope{UserID: uid, DeptID: &deptID, SelfOnly: true}))
	if !strings.Contains(selfSQL, "buyer_id =") || strings.Contains(selfSQL, "sys_dept") {
		t.Fatalf("SelfOnly should filter orders by buyer_id, got %s", selfSQL)
	}

	noScopeSQL := build(context.Background())
	if !strings.Contains(noScopeSQL, "1 = 0") {
		t.Fatalf("missing scope should fail closed with 1 = 0, got %s", noScopeSQL)
	}
}

func TestOrderExportUsesOrderDataScope(t *testing.T) {
	uid := uuid.New()
	deptID := uuid.New()
	ctx := authz.IntoCtx(context.Background(), &authz.Scope{UserID: uid, DeptID: &deptID, OwnDeptAndSub: true})
	sql := scopeSQL(t, func(tx *gorm.DB) *gorm.DB {
		return ApplyOrderDataScope(ctx, tx.Model(&model.PurOrder{})).Find(&[]model.PurOrder{})
	})
	if !strings.Contains(sql, "dept_id IN (SELECT id FROM sys_dept") || !strings.Contains(sql, "ancestors @>") {
		t.Fatalf("order export should share order data scope, got %s", sql)
	}

	// 导出无 Scope 时同样 Fail-Closed，不泄露全量订单
	noScopeSQL := scopeSQL(t, func(tx *gorm.DB) *gorm.DB {
		return ApplyOrderDataScope(context.Background(), tx.Model(&model.PurOrder{})).Find(&[]model.PurOrder{})
	})
	if !strings.Contains(noScopeSQL, "1 = 0") {
		t.Fatalf("order export without scope should fail closed, got %s", noScopeSQL)
	}
}

func TestRFQListDataScope(t *testing.T) {
	uid := uuid.New()
	deptID := uuid.New()
	ctx := authz.IntoCtx(context.Background(), &authz.Scope{UserID: uid, DeptID: &deptID, OwnDeptAndSub: true})
	sql := scopeSQL(t, func(tx *gorm.DB) *gorm.DB {
		return applyDataScope(ctx, tx.Model(&model.PurRFQ{}), "dept_id", "buyer_id").Find(&[]model.PurRFQ{})
	})
	if !strings.Contains(sql, "dept_id IN (SELECT id FROM sys_dept") || !strings.Contains(sql, "ancestors @>") {
		t.Fatalf("OwnDeptAndSub should filter RFQs by dept subtree, got %s", sql)
	}
}

func TestDetailQueryAppliesDataScope(t *testing.T) {
	uid := uuid.New()
	deptID := uuid.New()
	ctx := authz.IntoCtx(context.Background(), &authz.Scope{UserID: uid, DeptID: &deptID, OwnDeptAndSub: true})
	docID := uuid.New()

	// 详情按 ID 查询时同样叠加数据权限条件，他部门单据因不满足过滤条件而查不到
	sql := scopeSQL(t, func(tx *gorm.DB) *gorm.DB {
		return applyDataScope(ctx, tx.Model(&model.PurRequisition{}), "dept_id", "applicant_id").
			Where("id = ?", docID).
			First(&model.PurRequisition{})
	})
	if !strings.Contains(sql, "dept_id IN (SELECT id FROM sys_dept") || !strings.Contains(sql, "ancestors @>") || !strings.Contains(sql, "id =") {
		t.Fatalf("detail query should combine id and data scope conditions, got %s", sql)
	}
}

func TestPurTableDataScope(t *testing.T) {
	uid := uuid.New()
	deptID := uuid.New()
	subCtx := authz.IntoCtx(context.Background(), &authz.Scope{UserID: uid, DeptID: &deptID, OwnDeptAndSub: true})
	selfCtx := authz.IntoCtx(context.Background(), &authz.Scope{UserID: uid, DeptID: &deptID, SelfOnly: true})

	cases := []struct {
		table    string
		userCol  string
		unscoped bool
	}{
		{"pur_requisition", "applicant_id", false},
		{"pur_order", "buyer_id", false},
		{"pur_rfq", "buyer_id", false},
		{"pur_price_list", "", true},
	}
	for _, c := range cases {
		subSQL := scopeSQL(t, func(tx *gorm.DB) *gorm.DB {
			return applyPurTableDataScope(subCtx, tx.Table(c.table), c.table).Find(&[]map[string]any{})
		})
		if c.unscoped {
			if strings.Contains(subSQL, "sys_dept") || strings.Contains(subSQL, "1 = 0") {
				t.Fatalf("%s should stay permission-code controlled, got %s", c.table, subSQL)
			}
			continue
		}
		if !strings.Contains(subSQL, "dept_id IN (SELECT id FROM sys_dept") {
			t.Fatalf("%s should apply dept subtree scope, got %s", c.table, subSQL)
		}
		selfSQL := scopeSQL(t, func(tx *gorm.DB) *gorm.DB {
			return applyPurTableDataScope(selfCtx, tx.Table(c.table), c.table).Find(&[]map[string]any{})
		})
		if !strings.Contains(selfSQL, c.userCol+" =") {
			t.Fatalf("%s SelfOnly scope should filter by %s, got %s", c.table, c.userCol, selfSQL)
		}
	}
}
