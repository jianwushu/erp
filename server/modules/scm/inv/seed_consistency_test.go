package inv

import (
	"os"
	"strings"
	"testing"

	"base-admin/modules/scm/inv/locales"
	"base-admin/pkg/appkit/i18n"
)

func TestSeedSQLConsistency(t *testing.T) {
	raw, err := os.ReadFile("sql/seed.sql")
	if err != nil {
		t.Fatalf("read seed.sql failed: %v", err)
	}
	content := string(raw)
	for _, p := range New(nil, nil).Perms() {
		if !strings.Contains(content, "'"+p.Code+"'") {
			t.Errorf("seed.sql 缺少权限码: %s", p.Code)
		}
	}
	for _, dictCode := range []string{"inv_direction", "inv_stock_status", "inv_reserve_type", "inv_reserve_status", "inv_alert_type", "inv_alert_level", "inv_alert_status"} {
		if !strings.Contains(content, "'"+dictCode+"'") {
			t.Errorf("seed.sql 缺少字典编码: %s", dictCode)
		}
	}
}

func TestTenantSQLConsistency(t *testing.T) {
	raw, err := os.ReadFile("sql/tenant.sql")
	if err != nil {
		t.Fatalf("read tenant.sql failed: %v", err)
	}
	content := string(raw)
	for _, tbl := range New(nil, nil).Schema().Tables {
		if tbl.Tenant && !strings.Contains(content, "tenant_enable('"+tbl.Name+"')") {
			t.Errorf("tenant.sql 缺少租户隔离注册: %s", tbl.Name)
		}
	}
}

func TestNoTenantIDInSchemaOrSeed(t *testing.T) {
	for _, path := range []string{"sql/schema.sql", "sql/seed.sql"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s failed: %v", path, err)
		}
		if strings.Contains(strings.ToLower(string(raw)), "tenant_id") {
			t.Errorf("%s 不得出现 tenant_id", path)
		}
	}
}

func TestLocalesParity(t *testing.T) {
	if err := i18n.ValidateParity("inv", locales.FS, []string{"zh-CN", "en-US"}); err != nil {
		t.Fatal(err)
	}
}
