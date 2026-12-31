package salprint

import (
	"testing"
	"time"
)

func TestStripPersonTitle(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"钱伟（仓库主管）", "钱伟"},
		{"张明 (管理员)", "张明"},
		{"孙强（成品仓管）", "孙强"},
		{"李明 - 基础员工", "李明"},
		{"陈晨 / 销售专员", "陈晨"},
		{"王银桦", "王银桦"},
		{"（管理员）", "（管理员）"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := stripPersonTitle(tc.in); got != tc.want {
			t.Errorf("stripPersonTitle(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFormatStatementPeriod(t *testing.T) {
	now := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	d1 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	d3 := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

	if got := formatStatementPeriod(d1, d2, now); got != "2026-12" {
		t.Errorf("same month period = %q, want 2026-12", got)
	}
	if got := formatStatementPeriod(d3, d2, now); got != "2026-11-01 ~ 2026-12-31" {
		t.Errorf("cross month period = %q, want 2026-11-01 ~ 2026-12-31", got)
	}
	if got := formatStatementPeriod(time.Time{}, time.Time{}, now); got != "2026-12" {
		t.Errorf("empty period = %q, want 2026-12", got)
	}
}

func TestFormatCurrencyLabel(t *testing.T) {
	if got := formatCurrencyLabel("CNY"); got != "人民币 CNY" {
		t.Errorf("CNY = %q", got)
	}
	if got := formatCurrencyLabel("USD"); got != "美元 USD" {
		t.Errorf("USD = %q", got)
	}
}
