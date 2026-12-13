package service

import (
	"context"
	"testing"

	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/mdm/model"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func TestConvertUomQty(t *testing.T) {
	baseID := uuid.New()
	boxID := uuid.New()

	// 1. 同基本单位直接按精度截位返回
	got, err := convertUomQty(baseID, baseID, decimal.RequireFromString("12.3456"), nil, 2)
	if err != nil {
		t.Fatalf("same unit failed: %v", err)
	}
	if !got.Equal(decimal.RequireFromString("12.35")) {
		t.Fatalf("expected 12.35, got %s", got.String())
	}

	// 2. 辅助单位按 conversionRate 折算并按基本单位 precision 截位（1 箱 = 12.5 个，买 3.33 箱 -> 41.625 -> 41.63）
	rate := decimal.RequireFromString("12.5")
	got, err = convertUomQty(baseID, boxID, decimal.RequireFromString("3.33"), &rate, 2)
	if err != nil {
		t.Fatalf("aux unit failed: %v", err)
	}
	if !got.Equal(decimal.RequireFromString("41.63")) {
		t.Fatalf("expected 41.63, got %s", got.String())
	}

	// 3. 精度为 0 的整数单位
	got, err = convertUomQty(baseID, boxID, decimal.RequireFromString("1.5"), &rate, 0)
	if err != nil {
		t.Fatalf("aux unit precision 0 failed: %v", err)
	}
	if !got.Equal(decimal.RequireFromString("19")) {
		t.Fatalf("expected 19, got %s", got.String())
	}

	// 4. 未配置换算关系返回错误
	if _, err := convertUomQty(baseID, boxID, decimal.NewFromInt(2), nil, 2); err == nil {
		t.Fatalf("expected error when conversion rate is missing")
	}

	// 5. 非正数换算率返回错误
	zero := decimal.Zero
	if _, err := convertUomQty(baseID, boxID, decimal.NewFromInt(2), &zero, 2); err == nil {
		t.Fatalf("expected error when conversion rate is zero")
	}
}

func TestWarehouseScopeFailClosedAndAdmin(t *testing.T) {
	svc := New()
	wh1 := uuid.New()
	wh2 := uuid.New()

	// 无鉴权上下文 -> Fail-Closed
	scope, err := svc.UserWarehouses(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if scope.All || len(scope.WarehouseIDs) != 0 {
		t.Fatalf("expected empty fail-closed scope, got %+v", scope)
	}
	if scopeAllowsWarehouse(scope, wh1) {
		t.Fatalf("empty scope should deny warehouse")
	}

	// 超管 -> All=true
	adminCtx := authz.IntoCtx(context.Background(), &authz.Scope{
		UserID:  uuid.New(),
		IsAdmin: true,
	})
	scope, err = svc.UserWarehouses(adminCtx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !scope.All {
		t.Fatalf("admin should have All=true")
	}
	if !scopeAllowsWarehouse(scope, wh1) {
		t.Fatalf("all scope should allow any warehouse")
	}

	// 指定仓库集合
	limited := mdmapi.WarehouseScope{All: false, WarehouseIDs: []uuid.UUID{wh1}}
	if !scopeAllowsWarehouse(limited, wh1) {
		t.Fatalf("expected wh1 to be allowed")
	}
	if scopeAllowsWarehouse(limited, wh2) {
		t.Fatalf("expected wh2 to be denied")
	}

	// SQL 注入列名拦截 -> Fail-Closed
	if isValidColumnIdent("warehouse_id; DROP TABLE mdm_warehouse") {
		t.Fatalf("malicious column ident must be rejected")
	}
	if !isValidColumnIdent("s.warehouse_id") {
		t.Fatalf("qualified column ident should be valid")
	}

	// 验证 applyWarehouseScopeToDB 对空集合注入 1 = 0
	dryDB := &gorm.DB{Config: &gorm.Config{DryRun: true}}
	dryDB.Statement = &gorm.Statement{DB: dryDB}
	filtered := applyWarehouseScopeToDB(dryDB.Session(&gorm.Session{NewDB: true}), "warehouse_id", mdmapi.WarehouseScope{})
	if len(filtered.Statement.Clauses) == 0 {
		t.Fatalf("expected WHERE 1 = 0 clause to be added for empty scope")
	}
}

func TestCategoryAncestorsRebuild(t *testing.T) {
	rootA := uuid.New()
	rootB := uuid.New()
	node := uuid.New()

	// 原路径: rootA -> node -> child，将 node 移到 rootB 下 -> child 路径应变为 [rootB, node]
	got := rebuildDescendantAncestors(node, model.UUIDArray{rootB}, model.UUIDArray{rootA, node})
	if len(got) != 2 || got[0] != rootB || got[1] != node {
		t.Fatalf("unexpected rebuilt ancestors: %v", got)
	}
}

func TestBuildCategoryTree(t *testing.T) {
	rootID := uuid.New()
	childID := uuid.New()
	c1 := model.Category{CatCode: "A", CatName: "Root"}
	c1.ID = rootID
	c2 := model.Category{CatCode: "A-1", CatName: "Child", ParentID: &rootID}
	c2.ID = childID

	roots := buildCategoryTree([]model.Category{c1, c2})
	if len(roots) != 1 || roots[0].ID != rootID {
		t.Fatalf("expected 1 root, got %d", len(roots))
	}
	if len(roots[0].Children) != 1 || roots[0].Children[0].ID != childID {
		t.Fatalf("expected 1 child under root")
	}
}

func TestResponseMasking(t *testing.T) {
	// 1. ItemResp：无任何字段权限 -> 价格/成本均置 nil
	item := ItemResp{
		ItemCode:        "MAT-001",
		RefPurPrice:     decPtr(decimal.NewFromInt(100)),
		RefSalPrice:     decPtr(decimal.NewFromInt(150)),
		StdCost:         decPtr(decimal.NewFromInt(80)),
		StdLaborCost:    decPtr(decimal.NewFromInt(10)),
		StdOverheadCost: decPtr(decimal.NewFromInt(5)),
	}
	noPermCtx := authz.IntoCtx(context.Background(), &authz.Scope{
		UserID:      uuid.New(),
		Permissions: map[string]struct{}{},
	})
	mask.Apply(noPermCtx, &item)
	if item.RefPurPrice != nil || item.RefSalPrice != nil || item.StdCost != nil || item.StdLaborCost != nil || item.StdOverheadCost != nil {
		t.Fatalf("expected all sensitive price/cost fields to be nil without perms, got %+v", item)
	}

	// 2. ItemResp：仅有 sal_price 权限 -> 仅保留 RefSalPrice
	item2 := ItemResp{
		ItemCode:    "MAT-002",
		RefPurPrice: decPtr(decimal.NewFromInt(100)),
		RefSalPrice: decPtr(decimal.NewFromInt(150)),
		StdCost:     decPtr(decimal.NewFromInt(80)),
	}
	salCtx := authz.IntoCtx(context.Background(), &authz.Scope{
		UserID:      uuid.New(),
		Permissions: map[string]struct{}{mask.PermSalPrice: {}},
	})
	mask.Apply(salCtx, &item2)
	if item2.RefPurPrice != nil || item2.StdCost != nil {
		t.Fatalf("expected pur_price and std_cost to be redacted")
	}
	if item2.RefSalPrice == nil || !item2.RefSalPrice.Equal(decimal.NewFromInt(150)) {
		t.Fatalf("expected sal_price to be preserved")
	}

	// 3. CustomerResp：Web 无 partner_contact 权限 -> S3 变 "***"，S2 creditLimit 保留
	cust := CustomerResp{
		CustomerCode: "CUS-001",
		CreditLimit:  decPtr(decimal.NewFromInt(50000)),
		TaxNo:        "91310000123456789X",
		BankName:     "招商银行",
		BankAccount:  "6225880100001234",
		Contacts: []PartnerContactResp{
			{Name: "张三", Phone: "13800138000", Email: "zs@example.com"},
		},
		Addresses: []PartnerAddressResp{
			{Label: "总部", Address: "上海市浦东新区", Phone: "13900139000"},
		},
	}
	mask.Apply(noPermCtx, &cust)
	if cust.TaxNo != "***" || cust.BankName != "***" || cust.BankAccount != "***" {
		t.Fatalf("expected S3 partner fields to be masked as ***, got %q %q %q", cust.TaxNo, cust.BankName, cust.BankAccount)
	}
	if cust.Contacts[0].Phone != "***" || cust.Contacts[0].Email != "***" || cust.Addresses[0].Phone != "***" {
		t.Fatalf("expected nested contact/address phone/email to be masked")
	}
	if cust.CreditLimit == nil || !cust.CreditLimit.Equal(decimal.NewFromInt(50000)) {
		t.Fatalf("expected creditLimit to be preserved on web")
	}

	// 4. CustomerResp：MCP 默认 S1 上下文 -> 即使有管理员权限，S2 creditLimit 置 nil 且 S3 置 ""
	custMCP := CustomerResp{
		CustomerCode: "CUS-002",
		CreditLimit:  decPtr(decimal.NewFromInt(50000)),
		TaxNo:        "91310000123456789X",
		Contacts:     []PartnerContactResp{{Name: "李四", Phone: "13800138000", Email: "ls@example.com"}},
	}
	mcpCtx := mask.WithMCP(authz.IntoCtx(context.Background(), &authz.Scope{
		UserID:  uuid.New(),
		IsAdmin: true,
	}), mask.S1)
	mask.Apply(mcpCtx, &custMCP)
	if custMCP.CreditLimit != nil {
		t.Fatalf("expected S2 creditLimit to be nil in MCP S1 context")
	}
	if custMCP.TaxNo != "" || custMCP.Contacts[0].Phone != "" || custMCP.Contacts[0].Email != "" {
		t.Fatalf("expected S3 fields to be empty in MCP context")
	}
}
