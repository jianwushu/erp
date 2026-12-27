package watermark

import (
	"os"
	"strings"
	"testing"

	"base-admin/modules/platform/watermark/locales"
	"base-admin/pkg/appkit/i18n"
)

func TestSeedSQLConsistency(t *testing.T) {
	raw, err := os.ReadFile("../sql/seed.sql")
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
	if err := i18n.ValidateParity("watermark", locales.FS, []string{"zh-CN", "en-US"}); err != nil {
		t.Fatal(err)
	}
}

func TestValidateAndNormalize(t *testing.T) {
	valid := SaveConfigReq{
		Enabled:      true,
		ContentTpl:   "  {nickname} {username}\n{date}  ",
		FontSize:     14,
		FontColor:    "",
		Rotate:       -22,
		GapX:         140,
		GapY:         110,
		ZIndex:       1500,
		Scope:        ScopeExclude,
		ExcludePaths: []string{"dashboard", "/profile", "/dashboard", " "},
	}
	got, err := validateAndNormalize(valid)
	if err != nil {
		t.Fatalf("expected valid config, got err: %v", err)
	}
	if got.FontColor == "" {
		t.Fatalf("expected default font color to be filled")
	}
	if len(got.ExcludePaths) != 2 || got.ExcludePaths[0] != "/dashboard" || got.ExcludePaths[1] != "/profile" {
		t.Fatalf("unexpected normalized ExcludePaths: %#v", got.ExcludePaths)
	}

	// 启用时内容模板为空
	badEmpty := valid
	badEmpty.ContentTpl = "   "
	if _, err := validateAndNormalize(badEmpty); err == nil {
		t.Errorf("expected error when enabled with empty template")
	}

	// 非法 scope
	badScope := valid
	badScope.Scope = "unknown"
	if _, err := validateAndNormalize(badScope); err == nil {
		t.Errorf("expected error for invalid scope")
	}

	// 字体大小越界
	badFont := valid
	badFont.FontSize = 8
	if _, err := validateAndNormalize(badFont); err == nil {
		t.Errorf("expected error for out-of-range fontSize")
	}
}
