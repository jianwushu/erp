package pur

import (
	"os"
	"strings"
	"testing"

	"base-admin/modules/scm/pur/locales"
	"base-admin/pkg/appkit/i18n"
)

func TestSeedSQLConsistency(t *testing.T) {
	raw, err := os.ReadFile("sql/seed.sql")
	if err != nil {
		t.Fatalf("read seed.sql failed: %v", err)
	}
	content := string(raw)

	m := New(nil, nil, nil)
	for _, p := range m.Perms() {
		if !strings.Contains(content, "'"+p.Code+"'") {
			t.Errorf("seed.sql 缺少权限码: %s", p.Code)
		}
	}

	requiredComponents := []string{
		"pur/price-list/index",
		"pur/price-change/index",
		"pur/requisition/index",
		"pur/rfq/index",
		"pur/quote/index",
		"pur/order/index",
		"pur/order-change/index",
		"pur/receipt/index",
		"pur/shipment/index",
		"pur/return/index",
		"pur/analytics/index",
	}
	for _, comp := range requiredComponents {
		if !strings.Contains(content, "'"+comp+"'") {
			t.Errorf("seed.sql 缺少菜单 component: %s", comp)
		}
	}

	requiredDicts := []string{
		"pur_price_source",
		"pur_price_scope",
		"pur_price_type",
		"pur_purchase_mode",
		"pur_platform_type",
		"pur_pay_method",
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

	m := New(nil, nil, nil)
	if len(m.Schema().Tables) != 20 {
		t.Fatalf("expected 20 tables in Schema(), got %d", len(m.Schema().Tables))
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
	if strings.Contains(strings.ToLower(string(schemaRaw)), "tenant_id") {
		t.Errorf("schema.sql 严禁出现 tenant_id 字段")
	}
}

func TestLocalesParity(t *testing.T) {
	if err := i18n.ValidateParity("pur", locales.FS, []string{"zh-CN", "en-US"}); err != nil {
		t.Fatal(err)
	}
}
