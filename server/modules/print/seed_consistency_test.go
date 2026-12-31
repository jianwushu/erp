package printmod

import (
	"os"
	"regexp"
	"strings"
	"testing"

	printapi "base-admin/modules/print/api"
	"base-admin/modules/print/locales"
	"base-admin/pkg/appkit/i18n"

	"github.com/shopspring/decimal"
)

func TestSeedPermConsistency(t *testing.T) {
	raw, err := os.ReadFile("sql/seed.sql")
	if err != nil {
		t.Fatalf("read sql/seed.sql: %v", err)
	}
	re := regexp.MustCompile(`'print:[a-z0-9_:]+'`)
	seedPerms := make(map[string]bool)
	for _, m := range re.FindAllString(string(raw), -1) {
		seedPerms[strings.Trim(m, "'")] = true
	}

	declared := make(map[string]bool)
	for _, p := range modulePerms() {
		declared[p.Code] = true
		if !seedPerms[p.Code] {
			t.Errorf("perm %q declared in perms.go but missing in sql/seed.sql", p.Code)
		}
	}
	for code := range seedPerms {
		if !declared[code] {
			t.Errorf("perm %q in sql/seed.sql but not declared in perms.go", code)
		}
	}
}

func TestLocaleParity(t *testing.T) {
	if err := i18n.ValidateParity("print", locales.FS, []string{"zh-CN", "en-US"}); err != nil {
		t.Fatalf("locale parity failed: %v", err)
	}
}

func TestToChineseUpper(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"0", "零元整"},
		{"1234.56", "壹仟贰佰叁拾肆元伍角陆分"},
		{"10000.00", "壹万元整"},
		{"10005.08", "壹万零伍元零捌分"},
		{"-88.50", "负捌拾捌元伍角整"},
	}
	for _, tc := range cases {
		got := printapi.ToChineseUpper(decimal.RequireFromString(tc.in))
		if got != tc.want {
			t.Errorf("ToChineseUpper(%s) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
