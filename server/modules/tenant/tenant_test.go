package tenant

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	coreapi "base-admin/modules/core/api"
	"base-admin/modules/tenant/locales"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/i18n"
	"base-admin/pkg/appkit/pgdb"
	appkitTenant "base-admin/pkg/appkit/tenant"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func TestSeedSQLConsistency(t *testing.T) {
	raw, err := os.ReadFile("sql/seed.sql")
	if err != nil {
		t.Fatalf("read seed.sql failed: %v", err)
	}
	content := string(raw)
	for _, p := range New().Perms() {
		if !strings.Contains(content, "'"+p.Code+"'") {
			t.Errorf("seed.sql 缺少权限码: %s", p.Code)
		}
	}
	if !strings.Contains(content, PlatformTenantID.String()) {
		t.Errorf("seed.sql 缺少平台内置租户 ID: %s", PlatformTenantID)
	}
}

func TestLocalesParity(t *testing.T) {
	if err := i18n.ValidateParity("tenant", locales.FS, []string{"zh-CN", "en-US"}); err != nil {
		t.Fatal(err)
	}
}

func TestCacheKeyer(t *testing.T) {
	tid := uuid.MustParse("01900000-0000-7000-8000-000000000999")

	if got := tenantCacheKeyer(context.Background(), "core:session:abc"); got != "core:session:abc" {
		t.Fatalf("expected unprefixed key, got %q", got)
	}

	ctx := appkitTenant.WithID(context.Background(), tid)
	want := "t:" + tid.String() + ":core:session:abc"
	if got := tenantCacheKeyer(ctx, "core:session:abc"); got != want {
		t.Fatalf("want %q, got %q", want, got)
	}

	authCtx := auth.IntoCtx(context.Background(), &auth.Identity{
		UserID: uuid.New(),
		Extra:  map[string]any{"tid": tid.String()},
	})
	if got := tenantCacheKeyer(authCtx, "core:tver:123"); got != "t:"+tid.String()+":core:tver:123" {
		t.Fatalf("unexpected key from auth ctx: %q", got)
	}

	for _, gk := range []string{"core:refresh:tok1", "core:refresh_lock:tok1", "core:captcha:c1", "tenant:meta:" + tid.String()} {
		if got := tenantCacheKeyer(ctx, gk); got != gk {
			t.Fatalf("global key %q should not be prefixed, got %q", gk, got)
		}
	}
}

func TestExtractHost(t *testing.T) {
	cases := map[string]string{
		"Demo.Example.com:8080": "demo.example.com",
		"acme.local":            "acme.local",
		"  ":                    "",
		"localhost:5173":        "localhost",
	}
	for in, want := range cases {
		if got := extractHost(in); got != want {
			t.Errorf("extractHost(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFilterMenuItems(t *testing.T) {
	mCore := uuid.New()
	mNotice := uuid.New()
	mTenant := uuid.New()
	items := []ext.MenuItem{
		{ID: mCore, Module: "core", Perms: "system:user:list"},
		{ID: mNotice, Module: "notice", Perms: "notice:list"},
		{ID: mTenant, Module: "tenant", Perms: "tenant:list"},
	}

	plat := filterMenuItems(items, true, nil)
	if len(plat) != 3 {
		t.Fatalf("platform tenant should see all 3 menus, got %d", len(plat))
	}

	noPkg := filterMenuItems(items, false, nil)
	if len(noPkg) != 2 {
		t.Fatalf("normal tenant without package should see 2 menus, got %d", len(noPkg))
	}

	allowed := map[uuid.UUID]bool{mCore: true, mTenant: true}
	withPkg := filterMenuItems(items, false, allowed)
	if len(withPkg) != 1 || withPkg[0].ID != mCore {
		t.Fatalf("expected only mCore, got %+v", withPkg)
	}
}

func TestCheckTenantUsable(t *testing.T) {
	future := time.Now().Add(time.Hour)
	past := time.Now().Add(-time.Hour)

	if err := checkTenantUsable(1, nil); err != nil {
		t.Fatalf("active tenant without expiry should be usable: %v", err)
	}
	if err := checkTenantUsable(1, &future); err != nil {
		t.Fatalf("active tenant with future expiry should be usable: %v", err)
	}
	if err := checkTenantUsable(0, nil); err == nil {
		t.Fatal("disabled tenant should fail")
	}
	if err := checkTenantUsable(1, &past); err == nil {
		t.Fatal("expired tenant should fail")
	}
}

func TestCheckTenantEntryAccess(t *testing.T) {
	normalTID := uuid.New()

	// 普通入口不可登录平台租户
	if err := checkTenantEntryAccess(coreapi.LoginEntryTenant, PlatformTenantID, 1, nil); err == nil {
		t.Fatal("tenant login entry must reject platform tenant")
	}
	if err := checkTenantEntryAccess("", PlatformTenantID, 1, nil); err == nil {
		t.Fatal("unset login entry must reject platform tenant")
	}

	// 普通入口允许正常租户
	if err := checkTenantEntryAccess(coreapi.LoginEntryTenant, normalTID, 1, nil); err != nil {
		t.Fatalf("tenant login entry should allow normal tenant: %v", err)
	}

	// 平台入口允许平台租户
	if err := checkTenantEntryAccess(coreapi.LoginEntryPlatform, PlatformTenantID, 1, nil); err != nil {
		t.Fatalf("platform login entry should allow platform tenant: %v", err)
	}
}

func TestUUIDArrayScanValue(t *testing.T) {
	id1 := uuid.New()
	id2 := uuid.New()
	arr := UUIDArray{id1, id2}

	val, err := arr.Value()
	if err != nil {
		t.Fatalf("Value() failed: %v", err)
	}
	var parsed UUIDArray
	if err := parsed.Scan(val); err != nil {
		t.Fatalf("Scan() failed: %v", err)
	}
	if len(parsed) != 2 || parsed[0] != id1 || parsed[1] != id2 {
		t.Fatalf("round-trip mismatch: got %v, want %v", parsed, arr)
	}
}

type mockNotice struct {
	pgdb.BaseModel
	Title string `gorm:"size:128"`
}

func (mockNotice) TableName() string { return "notice_item" }

type dummyConnPool struct{}

func (dummyConnPool) PrepareContext(context.Context, string) (*sql.Stmt, error) { return nil, nil }
func (dummyConnPool) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	return nil, nil
}
func (dummyConnPool) QueryContext(context.Context, string, ...any) (*sql.Rows, error) {
	return nil, nil
}
func (dummyConnPool) QueryRowContext(context.Context, string, ...any) *sql.Row { return nil }

func newDryRunDB(t *testing.T, tenantTables ...string) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: dummyConnPool{}}), &gorm.Config{
		DryRun: true,
	})
	if err != nil {
		t.Fatalf("open dry-run gorm failed: %v", err)
	}
	reg := newTenantTableRegistry()
	reg.SetTables(tenantTables...)
	registerTenantCallbacks(db, reg)
	return db
}

func TestGormCallbacksTenantIsolation(t *testing.T) {
	db := newDryRunDB(t, "notice_item", "sys_role", "sys_role_menu")
	tid := uuid.MustParse("01900000-0000-7000-8000-000000000777")
	tctx := appkitTenant.WithID(context.Background(), tid)

	// 1. 租户表查询自动追加 tenant_id 过滤
	var list []mockNotice
	stmt := db.WithContext(tctx).Where("title = ?", "hi").Find(&list).Statement
	if stmt.Error != nil {
		t.Fatalf("query error: %v", stmt.Error)
	}
	sqlStr := stmt.SQL.String()
	if !strings.Contains(sqlStr, `"notice_item"."tenant_id" =`) {
		t.Fatalf("expected tenant_id filter in SQL, got: %s", sqlStr)
	}

	// 2. 租户表无上下文时 fail-closed 报错
	err := db.WithContext(context.Background()).Find(&list).Error
	if !errors.Is(err, ErrNoTenantContext) {
		t.Fatalf("expected ErrNoTenantContext, got: %v", err)
	}

	// 3. AsPlatform 跳过租户过滤
	pctx := withPlatformFlag(context.Background(), true)
	stmtPlat := db.WithContext(pctx).Find(&list).Statement
	if stmtPlat.Error != nil {
		t.Fatalf("platform query error: %v", stmtPlat.Error)
	}
	if strings.Contains(stmtPlat.SQL.String(), "tenant_id") {
		t.Fatalf("platform query should not contain tenant_id filter, got: %s", stmtPlat.SQL.String())
	}

	// 4. 非租户表（如 sys_menu）不追加 tenant_id，但 JOIN 租户表时对 JOIN 别名追加 tenant_id
	var perms []string
	stmtJoin := db.WithContext(tctx).
		Table("sys_menu m").
		Joins("JOIN sys_role_menu rm ON rm.menu_id = m.id").
		Pluck("m.perms", &perms).Statement
	if stmtJoin.Error != nil {
		t.Fatalf("join query error: %v", stmtJoin.Error)
	}
	joinSQL := stmtJoin.SQL.String()
	if !strings.Contains(joinSQL, `"rm"."tenant_id" =`) {
		t.Fatalf("expected joined tenant alias filter in SQL, got: %s", joinSQL)
	}

	// 5. 业务表 Create（结构体不含 TenantID 字段）自动注入 tenant_id 列与值
	item := &mockNotice{Title: "hello"}
	stmtCreate := db.WithContext(tctx).Create(item).Statement
	if stmtCreate.Error != nil {
		t.Fatalf("create error: %v", stmtCreate.Error)
	}
	createSQL := stmtCreate.SQL.String()
	if !strings.Contains(createSQL, `"tenant_id"`) {
		t.Fatalf("expected tenant_id column in INSERT SQL, got: %s", createSQL)
	}
	foundTID := false
	for _, v := range stmtCreate.Vars {
		if id, ok := v.(uuid.UUID); ok && id == tid {
			foundTID = true
			break
		}
	}
	if !foundTID {
		t.Fatalf("expected tid %s in INSERT vars: %#v", tid, stmtCreate.Vars)
	}

	// 6. 业务表 Update & Delete 自动带 tenant_id
	stmtUpd := db.WithContext(tctx).Model(&mockNotice{}).Where("id = ?", uuid.New()).Update("title", "new").Statement
	if stmtUpd.Error != nil {
		t.Fatalf("update error: %v", stmtUpd.Error)
	}
	if !strings.Contains(stmtUpd.SQL.String(), `"notice_item"."tenant_id" =`) {
		t.Fatalf("expected tenant_id in UPDATE SQL, got: %s", stmtUpd.SQL.String())
	}

	stmtDel := db.WithContext(tctx).Where("id = ?", uuid.New()).Delete(&mockNotice{}).Statement
	if stmtDel.Error != nil {
		t.Fatalf("delete error: %v", stmtDel.Error)
	}
	if !strings.Contains(stmtDel.SQL.String(), `"notice_item"."tenant_id" =`) {
		t.Fatalf("expected tenant_id in DELETE SQL, got: %s", stmtDel.SQL.String())
	}
}

type mockCodeSeq struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	RuleCode  string    `gorm:"column:rule_code;size:40;not null"`
	ScopeKey  string    `gorm:"column:scope_key;size:64;not null"`
	Seq       int64     `gorm:"column:seq;not null"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null"`
}

func (mockCodeSeq) TableName() string { return "bill_code_seq" }

func TestGormCallbacksOnConflictAndReturning(t *testing.T) {
	db := newDryRunDB(t, "bill_code_seq", "inv_stock")
	tid := uuid.MustParse("01900000-0000-7000-8000-000000000888")
	tctx := appkitTenant.WithID(context.Background(), tid)

	// 1. Create + ON CONFLICT DO NOTHING 必须自动注入 tenant_id 且保留 ON CONFLICT DO NOTHING
	seed := mockCodeSeq{
		ID:        pgdb.NewID(),
		RuleCode:  "pur_order",
		ScopeKey:  "20261212",
		Seq:       0,
		UpdatedAt: time.Now(),
	}
	stmtCreate := db.WithContext(tctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&seed).Statement
	if stmtCreate.Error != nil {
		t.Fatalf("on conflict create error: %v", stmtCreate.Error)
	}
	sqlCreate := stmtCreate.SQL.String()
	if !strings.Contains(sqlCreate, `"tenant_id"`) || !strings.Contains(sqlCreate, "ON CONFLICT DO NOTHING") {
		t.Fatalf("unexpected OnConflict INSERT SQL: %s", sqlCreate)
	}

	// 2. Updates + Returning 必须自动追加 tenant_id 过滤并保留 RETURNING
	var updated mockCodeSeq
	stmtUpd := db.WithContext(tctx).Model(&updated).
		Clauses(clause.Returning{Columns: []clause.Column{{Name: "seq"}}}).
		Where("rule_code = ? AND scope_key = ?", "pur_order", "20261212").
		Updates(map[string]any{"seq": gorm.Expr("seq + 1")}).Statement
	if stmtUpd.Error != nil {
		t.Fatalf("returning update error: %v", stmtUpd.Error)
	}
	sqlUpd := stmtUpd.SQL.String()
	if !strings.Contains(sqlUpd, `"bill_code_seq"."tenant_id" =`) || !strings.Contains(sqlUpd, `RETURNING "seq"`) {
		t.Fatalf("unexpected Returning UPDATE SQL: %s", sqlUpd)
	}
}
