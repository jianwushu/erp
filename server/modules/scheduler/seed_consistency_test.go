package scheduler

import (
	"os"
	"strings"
	"testing"

	"base-admin/modules/scheduler/locales"
	"base-admin/pkg/appkit/i18n"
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
}

func TestLocalesParity(t *testing.T) {
	if err := i18n.ValidateParity("scheduler", locales.FS, []string{"zh-CN", "en-US"}); err != nil {
		t.Fatal(err)
	}
}

func TestHashJobKeyDeterministic(t *testing.T) {
	k1 := hashJobKey("demo.stock.snapshot")
	k2 := hashJobKey("demo.stock.snapshot")
	k3 := hashJobKey("demo.fin.reconcile")

	if k1 != k2 {
		t.Fatalf("expected deterministic hash for identical keys, got %d vs %d", k1, k2)
	}
	if k1 == k3 {
		t.Fatalf("expected different hashes for distinct keys, both got %d", k1)
	}
	if k1 == 0 {
		t.Fatalf("expected non-zero hash for job key")
	}
}

func TestValidateCronExpr(t *testing.T) {
	valid := []string{
		"0 2 * * *",
		"*/5 * * * *",
		"30 8 1 * 1-5",
		"@hourly",
		"@daily",
	}
	for _, expr := range valid {
		if err := ValidateCronExpr(expr); err != nil {
			t.Errorf("expected valid cron %q, got error: %v", expr, err)
		}
	}

	invalid := []string{
		"",
		"   ",
		"* * *",
		"60 * * * *",
		"0 0 0 0 0 0",
		"not-a-cron",
	}
	for _, expr := range invalid {
		if err := ValidateCronExpr(expr); err == nil {
			t.Errorf("expected invalid cron %q to fail validation", expr)
		}
	}
}
