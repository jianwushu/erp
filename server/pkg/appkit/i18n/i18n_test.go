package i18n

import (
	"context"
	"testing"
	"testing/fstest"
)

func TestBundleRegisterAndTranslate(t *testing.T) {
	fsys := fstest.MapFS{
		"locales/zh-CN/user.yaml": {Data: []byte("not_found: 用户不存在\nlocked: 账号已锁定 %d 分钟\n")},
		"locales/en-US/user.yaml": {Data: []byte("not_found: User not found\nlocked: Account locked for %d minutes\n")},
	}

	b := NewBundle("zh-CN", []string{"zh-CN", "en-US"})
	if err := b.Register("core", fsys); err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if err := ValidateParity("core", fsys, []string{"zh-CN", "en-US"}); err != nil {
		t.Fatalf("ValidateParity failed: %v", err)
	}

	if got := b.Negotiate("en-US,en;q=0.9,zh-CN;q=0.8"); got != "en-US" {
		t.Fatalf("expected en-US, got %s", got)
	}
	if got := b.Negotiate("fr-FR"); got != "zh-CN" {
		t.Fatalf("expected fallback zh-CN, got %s", got)
	}

	ctxEn := IntoCtx(context.Background(), b, "en-US")
	if got := T(ctxEn, "core.user.locked", 15); got != "Account locked for 15 minutes" {
		t.Fatalf("unexpected en translation: %q", got)
	}
	ctxZh := IntoCtx(context.Background(), b, "zh-CN")
	if got := T(ctxZh, "core.user.not_found"); got != "用户不存在" {
		t.Fatalf("unexpected zh translation: %q", got)
	}
}

func TestValidateParityDetectsMissingKey(t *testing.T) {
	fsys := fstest.MapFS{
		"locales/zh-CN.yaml": {Data: []byte("a: 甲\nb: 乙\n")},
		"locales/en-US.yaml": {Data: []byte("a: A\n")},
	}
	if err := ValidateParity("notice", fsys, []string{"zh-CN", "en-US"}); err == nil {
		t.Fatal("expected parity error when en-US misses key 'b'")
	}
}
