package fin

import (
	"os"
	"strings"
	"testing"

	"base-admin/modules/fin/locales"
	"base-admin/pkg/appkit/i18n"
)

func TestSeedAndTenantConsistency(t *testing.T) {
	seedRaw, err := os.ReadFile("sql/seed.sql")
	if err != nil {
		t.Fatalf("read seed.sql failed: %v", err)
	}
	seedContent := string(seedRaw)

	m := New(nil, nil)
	for _, p := range m.Perms() {
		if !strings.Contains(seedContent, "'"+p.Code+"'") {
			t.Errorf("seed.sql 缺少权限码: %s", p.Code)
		}
	}

	requiredComponents := []string{
		"fin/ap/index",
		"fin/ar/index",
		"fin/payment/index",
		"fin/collection/index",
		"fin/statement/index",
		"fin/voucher/index",
		"fin/voucher-tpl/index",
	}
	for _, comp := range requiredComponents {
		if !strings.Contains(seedContent, "'"+comp+"'") {
			t.Errorf("seed.sql 缺少菜单 component: %s", comp)
		}
	}

	tenantRaw, err := os.ReadFile("sql/tenant.sql")
	if err != nil {
		t.Fatalf("read tenant.sql failed: %v", err)
	}
	tenantContent := string(tenantRaw)
	for _, tbl := range m.Schema().Tables {
		if tbl.Tenant && !strings.Contains(tenantContent, "tenant_enable('"+tbl.Name+"')") {
			t.Errorf("tenant.sql 缺少 tenant_enable('%s')", tbl.Name)
		}
	}
}

func TestLocalesParity(t *testing.T) {
	if err := i18n.ValidateParity("fin", locales.FS, []string{"zh-CN", "en-US"}); err != nil {
		t.Fatal(err)
	}
}
