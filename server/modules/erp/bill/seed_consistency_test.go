package bill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"base-admin/modules/erp/bill/internal/service"
	"base-admin/modules/erp/bill/locales"
	"base-admin/pkg/appkit/i18n"
	"base-admin/pkg/erpkit/billtype"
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
	if err := i18n.ValidateParity("bill", locales.FS, []string{"zh-CN", "en-US"}); err != nil {
		t.Fatal(err)
	}
}

func TestConvertRuleSeedConsistency(t *testing.T) {
	seedRaw, err := os.ReadFile("sql/seed.sql")
	if err != nil {
		t.Fatalf("read seed.sql failed: %v", err)
	}
	demoRaw, err := os.ReadFile(filepath.Join("..", "..", "..", "scripts", "demo_seed", "sql", "02_bill_wf_config.sql"))
	if err != nil {
		t.Fatalf("read 02_bill_wf_config.sql failed: %v", err)
	}
	seedStr := string(seedRaw)
	demoStr := string(demoRaw)

	// 1. 预设转换规则集中在 bill/sql/seed.sql
	for _, r := range service.BuiltinConvertRules() {
		token := "'" + r.RuleCode + "'"
		if !strings.Contains(seedStr, token) {
			t.Errorf("bill/sql/seed.sql 缺少预置转换规则: %s", r.RuleCode)
		}
	}

	// 2. 预设编码规则（32 条）与业务参数（含 bill.push.over_tolerance = 0）集中在 bill/sql/seed.sql
	excludedCodeTypes := map[string]bool{
		billtype.MdmItem:     true,
		billtype.MdmSupplier: true,
		billtype.MdmCustomer: true,
		billtype.MdmBom:      true,
		billtype.PurRFQAward: true,
	}
	if !strings.Contains(seedStr, "'"+service.RuleCodeContract+"'") {
		t.Errorf("bill/sql/seed.sql 缺少预置编码规则: %s", service.RuleCodeContract)
	}
	for _, bt := range billtype.All() {
		if excludedCodeTypes[bt.Code] {
			continue
		}
		if !strings.Contains(seedStr, "'"+bt.Code+"'") {
			t.Errorf("bill/sql/seed.sql 缺少预置编码规则: %s", bt.Code)
		}
	}
	if !strings.Contains(seedStr, "'bill.push.over_tolerance',          'bill', '下推超额容差(%)',            'decimal', '0'") {
		t.Errorf("bill/sql/seed.sql 的全局默认 bill.push.over_tolerance 应为 '0'")
	}

	// 3. demo_seed 02_bill_wf_config.sql 不应重复硬编码预设编码规则/业务参数或全局菜单清理，仅保留演示租户定制
	if strings.Contains(demoStr, "INSERT INTO bill_code_rule") {
		t.Errorf("demo_seed 02_bill_wf_config.sql 不应硬编码 bill_code_rule（请收口至 bill/sql/seed.sql）")
	}
	if strings.Contains(demoStr, "INSERT INTO bill_param") {
		t.Errorf("demo_seed 02_bill_wf_config.sql 不应硬编码 bill_param（请收口至 bill/sql/seed.sql）")
	}
	if strings.Contains(demoStr, "DELETE FROM sys_menu") {
		t.Errorf("demo_seed 02_bill_wf_config.sql 不应包含全局 sys_menu 清理（请收口至 pur/sql/seed.sql）")
	}

	for _, removed := range []string{
		"pur_pr_to_rfq", "pur_rfq_to_quote", "pur_quote_to_po", "pur_receipt_to_return",
		"sal_quote_to_order", "sal_order_to_outbound", "sal_outbound_to_shipment",
		"sal_outbound_to_return", "sal_order_to_mfg",
		"mfg_order_to_pick", "mfg_pick_to_return", "mfg_pick_to_receipt", "mfg_order_to_receipt",
	} {
		token := "'" + removed + "'"
		if strings.Contains(seedStr, token) {
			t.Errorf("bill/sql/seed.sql 不应再包含已精简规则: %s", removed)
		}
		if strings.Contains(demoStr, token) {
			t.Errorf("demo_seed 02_bill_wf_config.sql 不应再包含已精简规则: %s", removed)
		}
	}
}
