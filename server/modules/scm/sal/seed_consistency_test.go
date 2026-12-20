package sal

import (
	"os"
	"strings"
	"testing"

	"base-admin/modules/scm/sal/locales"
	"base-admin/pkg/appkit/i18n"
)

func TestSeedSQLConsistency(t *testing.T) {
	raw, err := os.ReadFile("sql/seed.sql")
	if err != nil {
		t.Fatalf("read seed.sql failed: %v", err)
	}
	content := string(raw)

	m := New(nil, nil, nil, nil)
	for _, p := range m.Perms() {
		if !strings.Contains(content, "'"+p.Code+"'") {
			t.Errorf("seed.sql 缺少权限码: %s", p.Code)
		}
	}

	requiredComponents := []string{
		"sal/price-list/index",
		"sal/price-change/index",
		"sal/quotation/index",
		"sal/order/index",
		"sal/order-change/index",
		"sal/outbound/index",
		"sal/shipment/index",
		"sal/return/index",
		"sal/analytics/index",
	}
	for _, comp := range requiredComponents {
		if !strings.Contains(content, "'"+comp+"'") {
			t.Errorf("seed.sql 缺少菜单 component: %s", comp)
		}
	}

	requiredDicts := []string{
		"sal_price_source",
		"sal_ship_status",
		"sal_return_type",
	}
	for _, dict := range requiredDicts {
		if !strings.Contains(content, "'"+dict+"'") {
			t.Errorf("seed.sql 缺少字典编码: %s", dict)
		}
	}
}

func TestTenantSQLConsistency(t *testing.T) {
	raw, err := os.ReadFile("sql/tenant.sql")
	if err != nil {
		t.Fatalf("read tenant.sql failed: %v", err)
	}
	content := string(raw)

	m := New(nil, nil, nil, nil)
	if len(m.Schema().Tables) != 15 {
		t.Fatalf("expected 15 tables in Schema(), got %d", len(m.Schema().Tables))
	}
	for _, tbl := range m.Schema().Tables {
		if tbl.Tenant && !strings.Contains(content, "tenant_enable('"+tbl.Name+"')") {
			t.Errorf("tenant.sql 缺少租户隔离声明: %s", tbl.Name)
		}
	}

	schemaRaw, err := os.ReadFile("sql/schema.sql")
	if err != nil {
		t.Fatalf("read schema.sql failed: %v", err)
	}
	// 注释中可能提及禁含字样，只检查非注释行
	for _, line := range strings.Split(string(schemaRaw), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "--") {
			continue
		}
		if strings.Contains(strings.ToLower(trimmed), "tenant_id") {
			t.Errorf("schema.sql 严禁出现 tenant_id 字段: %s", trimmed)
		}
	}
}

func TestLocalesParity(t *testing.T) {
	if err := i18n.ValidateParity("sal", locales.FS, []string{"zh-CN", "en-US"}); err != nil {
		t.Fatal(err)
	}
}
