package authz

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func dryRunSQL(t *testing.T, fn func(*gorm.DB) *gorm.DB) string {
	t.Helper()
	db := &gorm.DB{
		Config: &gorm.Config{DryRun: true},
	}
	db.Statement = &gorm.Statement{
		DB:      db,
		Clauses: map[string]clause.Clause{},
	}
	res := fn(db)
	whereClause, ok := res.Statement.Clauses["WHERE"]
	if !ok {
		return ""
	}
	var sb strings.Builder
	if w, ok := whereClause.Expression.(clause.Where); ok {
		for _, expr := range w.Exprs {
			if e, ok := expr.(clause.Expr); ok {
				sb.WriteString(e.SQL)
				sb.WriteString(";")
			}
		}
	}
	return sb.String()
}

func TestDataScopeFailClosedWithoutCtx(t *testing.T) {
	sql := dryRunSQL(t, func(db *gorm.DB) *gorm.DB {
		return DataScope(context.Background(), db, ScopeCols{Dept: "dept_id", User: "created_by"})
	})
	if !strings.Contains(sql, "1 = 0") {
		t.Fatalf("expected Fail-Closed '1 = 0' when scope missing, got %q", sql)
	}
}

func TestDataScopeRejectsInvalidIdent(t *testing.T) {
	ctx := IntoCtx(context.Background(), &Scope{UserID: uuid.New(), SelfOnly: true})
	sql := dryRunSQL(t, func(db *gorm.DB) *gorm.DB {
		return DataScope(ctx, db, ScopeCols{User: "id; DROP TABLE sys_user"})
	})
	if !strings.Contains(sql, "1 = 0") {
		t.Fatalf("expected invalid column ident to be rejected, got %q", sql)
	}
}

func TestDataScopeAdminAndSelfOnly(t *testing.T) {
	adminCtx := IntoCtx(context.Background(), &Scope{UserID: uuid.New(), IsAdmin: true})
	if sql := dryRunSQL(t, func(db *gorm.DB) *gorm.DB {
		return DataScope(adminCtx, db, ScopeCols{Dept: "dept_id", User: "id"})
	}); sql != "" {
		t.Fatalf("expected admin to bypass filter, got %q", sql)
	}

	selfCtx := IntoCtx(context.Background(), &Scope{UserID: uuid.New(), SelfOnly: true})
	if sql := dryRunSQL(t, func(db *gorm.DB) *gorm.DB {
		return DataScope(selfCtx, db, ScopeCols{Dept: "dept_id", User: "created_by"})
	}); !strings.Contains(sql, "created_by = ?") {
		t.Fatalf("expected self filter, got %q", sql)
	}
}

func TestHasPermExplicitAdmin(t *testing.T) {
	sc := &Scope{IsAdmin: true, PermsExplicit: true, Permissions: map[string]struct{}{"system:user:list": {}}}
	if !sc.HasPerm("system:user:list") {
		t.Fatal("expected explicit permission to pass")
	}
	if sc.HasPerm("system:user:remove") {
		t.Fatal("expected explicit admin scope to deny unlisted permission")
	}
	full := &Scope{IsAdmin: true}
	if !full.HasPerm("anything") {
		t.Fatal("expected unrestricted admin to pass")
	}
}
