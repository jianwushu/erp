package file

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"

	"base-admin/modules/platform/file/locales"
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
	if err := i18n.ValidateParity("file", locales.FS, []string{"zh-CN", "en-US"}); err != nil {
		t.Fatal(err)
	}
}

func TestSecurityValidation(t *testing.T) {
	policy := newSecurityPolicy(1, nil) // 1 MB 上限

	// 1. 禁止的可执行/脚本扩展名
	for _, badName := range []string{"evil.html", "xss.svg", "run.js", "drop.exe", "shell.sh", "script.ps1", "index.php"} {
		if _, _, err := policy.Validate(badName, []byte("hello"), ""); err == nil {
			t.Errorf("expected forbidden extension error for %s, got nil", badName)
		}
	}

	// 2. 不在白名单的扩展名
	if _, _, err := policy.Validate("archive.zip", []byte("PK\x03\x04"), ""); err == nil {
		t.Errorf("expected disallowed extension error for archive.zip, got nil")
	}

	// 3. 即使白名单配置了危险扩展名，也会被黑名单底线拦截
	loosePolicy := newSecurityPolicy(1, []string{"html", "svg", "pdf"})
	if _, _, err := loosePolicy.Validate("a.svg", []byte("<svg></svg>"), ""); err == nil {
		t.Errorf("expected forbidden extension .svg to remain blocked")
	}

	// 4. 伪装扩展名但内容嗅探为 HTML
	if _, _, err := policy.Validate("fake.csv", []byte("<!DOCTYPE html><html><script>alert(1)</script></html>"), ""); err == nil {
		t.Errorf("expected dangerous HTML content sniff to be rejected")
	}

	// 5. 空文件与超限文件
	if _, _, err := policy.Validate("empty.pdf", nil, ""); err == nil {
		t.Errorf("expected empty file to be rejected")
	}
	oversized := bytes.Repeat([]byte("a"), 1*1024*1024+1)
	if _, _, err := policy.Validate("big.csv", oversized, ""); err == nil {
		t.Errorf("expected oversized file to be rejected")
	}

	// 6. 合法文件校验通过并生成 SHA256
	mime, sum, err := policy.Validate("report.csv", []byte("code,name\nA01,Bolt\n"), "text/csv")
	if err != nil {
		t.Fatalf("expected valid csv to pass, got %v", err)
	}
	if mime != "text/csv" {
		t.Errorf("expected mime text/csv, got %s", mime)
	}
	if len(sum) != 64 {
		t.Errorf("expected 64-char sha256 hex, got %q", sum)
	}
}

func TestGenerateThumbnail(t *testing.T) {
	// 构造 640x320 的测试 PNG 图片
	src := image.NewNRGBA(image.Rect(0, 0, 640, 320))
	for y := 0; y < 320; y++ {
		for x := 0; x < 640; x++ {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x % 256),
				G: uint8(y % 256),
				B: 120,
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatalf("encode test png failed: %v", err)
	}

	w, h, thumbBytes, thumbExt, err := InspectAndThumb(buf.Bytes(), "image/png", 320)
	if err != nil {
		t.Fatalf("InspectAndThumb failed: %v", err)
	}
	if w != 640 || h != 320 {
		t.Fatalf("expected dimensions 640x320, got %dx%d", w, h)
	}
	if thumbExt != ".png" || len(thumbBytes) == 0 {
		t.Fatalf("expected non-empty .png thumbnail, got ext=%q len=%d", thumbExt, len(thumbBytes))
	}

	thumbImg, _, err := image.Decode(bytes.NewReader(thumbBytes))
	if err != nil {
		t.Fatalf("decode thumbnail failed: %v", err)
	}
	tb := thumbImg.Bounds()
	if tb.Dx() != 320 || tb.Dy() != 160 {
		t.Fatalf("expected thumbnail 320x160, got %dx%d", tb.Dx(), tb.Dy())
	}

	// 宽度 <= 320 的图片不应生成缩略图
	small := image.NewNRGBA(image.Rect(0, 0, 200, 100))
	buf.Reset()
	if err := png.Encode(&buf, small); err != nil {
		t.Fatalf("encode small png failed: %v", err)
	}
	sw, sh, smallThumb, _, err := InspectAndThumb(buf.Bytes(), "image/png", 320)
	if err != nil {
		t.Fatalf("InspectAndThumb small failed: %v", err)
	}
	if sw != 200 || sh != 100 || len(smallThumb) != 0 {
		t.Fatalf("expected 200x100 without thumb, got %dx%d thumbLen=%d", sw, sh, len(smallThumb))
	}
}

func TestLocalStorageRoundTrip(t *testing.T) {
	ctx := context.Background()
	drv, err := newLocalDriver(t.TempDir())
	if err != nil {
		t.Fatalf("newLocalDriver failed: %v", err)
	}

	// 路径穿越校验
	for _, badKey := range []string{"", "../secret.txt", "2026/../../etc/passwd", "/abs/path.txt", "a\\..\\b"} {
		if err := drv.Put(ctx, badKey, []byte("x"), "text/plain"); err == nil {
			t.Errorf("expected path traversal rejection for %q, got nil", badKey)
		}
	}

	key := "2026/12/test-object.txt"
	payload := []byte("hello base-admin file storage")
	if err := drv.Put(ctx, key, payload, "text/plain"); err != nil {
		t.Fatalf("Put failed: %v", err)
	}

	got, err := drv.Get(ctx, key)
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("payload mismatch: got %q, want %q", string(got), string(payload))
	}

	if err := drv.Delete(ctx, key); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, err := drv.Get(ctx, key); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected os.ErrNotExist after Delete, got %v", err)
	}
	// 幂等删除
	if err := drv.Delete(ctx, key); err != nil {
		t.Fatalf("idempotent Delete failed: %v", err)
	}
}
