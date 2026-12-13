package core

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"base-admin/modules/core/locales"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/i18n"
)

func TestSeedSQLConsistency(t *testing.T) {
	raw, err := os.ReadFile("sql/seed.sql")
	if err != nil {
		t.Fatalf("read seed.sql failed: %v", err)
	}
	content := string(raw)

	mod := New()
	for _, p := range mod.Perms() {
		needle := "'" + p.Code + "'"
		if !strings.Contains(content, needle) {
			t.Errorf("seed.sql 缺少权限码: %s", p.Code)
		}
	}

	re := regexp.MustCompile(`'\$2[aby]\$\d+\$[^']+'`)
	m := re.FindString(content)
	if m == "" {
		t.Fatal("seed.sql 中未找到 admin 密码 bcrypt 哈希")
	}
	hash := strings.Trim(m, "'")
	if !auth.VerifyPassword(hash, "Admin@123") {
		t.Fatalf("seed.sql 中的默认密码哈希与 Admin@123 不匹配")
	}
}

func TestLocalesParity(t *testing.T) {
	if err := i18n.ValidateParity("core", locales.FS, []string{"zh-CN", "en-US"}); err != nil {
		t.Fatal(err)
	}
}
