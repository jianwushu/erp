package mdm

import (
	"os"
	"strings"
	"testing"

	"base-admin/modules/erp/mdm/locales"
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

	requiredComponents := []string{
		"mdm/item/index",
		"mdm/category/index",
		"mdm/unit/index",
		"mdm/supplier/index",
		"mdm/customer/index",
		"mdm/warehouse/index",
		"mdm/finance/index",
		"mdm/payment-term/index",
		"mdm/wh-perm/index",
		"mdm/bom/index",
	}
	for _, comp := range requiredComponents {
		if !strings.Contains(content, "'"+comp+"'") {
			t.Errorf("seed.sql 缺少菜单 component: %s", comp)
		}
	}
}

func TestTenantSQLConsistency(t *testing.T) {
	raw, err := os.ReadFile("sql/tenant.sql")
	if err != nil {
		t.Fatalf("read tenant.sql failed: %v", err)
	}
	content := string(raw)
	for _, tbl := range New().Schema().Tables {
		if tbl.Tenant && !strings.Contains(content, "tenant_enable('"+tbl.Name+"')") {
			t.Errorf("tenant.sql 缺少租户隔离声明: %s", tbl.Name)
		}
	}
}

func TestLocalesParity(t *testing.T) {
	if err := i18n.ValidateParity("mdm", locales.FS, []string{"zh-CN", "en-US"}); err != nil {
		t.Fatal(err)
	}
}
