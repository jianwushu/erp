package file

import (
	"net/url"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"gorm.io/gorm/schema"
)

func TestSanitizeFilename(t *testing.T) {
	t.Run("preserve chinese filename", func(t *testing.T) {
		got := sanitizeFilename("2026年度采购框架合同-V1.pdf")
		if got != "2026年度采购框架合同-V1.pdf" {
			t.Fatalf("unexpected filename: %q", got)
		}
	})

	t.Run("strip path and control chars", func(t *testing.T) {
		got := sanitizeFilename(`..\..\dir\合同\r\n扫描件.pdf`)
		if strings.ContainsAny(got, `/\`) {
			t.Fatalf("path separator not stripped: %q", got)
		}
		got2 := sanitizeFilename("dir/合同\r\n发票.pdf")
		if got2 != "合同发票.pdf" {
			t.Fatalf("unexpected sanitized filename: %q", got2)
		}
	})

	t.Run("truncate long chinese filename by rune preserving utf8 and ext", func(t *testing.T) {
		longName := strings.Repeat("合", 300) + ".pdf"
		got := sanitizeFilename(longName)
		if !utf8.ValidString(got) {
			t.Fatalf("truncated filename is not valid UTF-8: %q", got)
		}
		if utf8.RuneCountInString(got) != 255 {
			t.Fatalf("expected 255 runes, got %d", utf8.RuneCountInString(got))
		}
		if !strings.HasSuffix(got, ".pdf") {
			t.Fatalf("expected .pdf suffix preserved, got %q", got)
		}
	})
}

func TestBuildContentDisposition(t *testing.T) {
	name := "采购合同-2026.pdf"
	attach := buildContentDisposition(name)
	if !strings.HasPrefix(attach, "attachment; ") {
		t.Fatalf("expected attachment prefix, got %q", attach)
	}
	wantEncoded := "filename*=UTF-8''" + url.PathEscape(name)
	if !strings.Contains(attach, wantEncoded) {
		t.Fatalf("expected %q in %q", wantEncoded, attach)
	}

	inline := buildContentDispositionWithType("inline", name)
	if !strings.HasPrefix(inline, "inline; ") {
		t.Fatalf("expected inline prefix, got %q", inline)
	}
	if !strings.Contains(inline, wantEncoded) {
		t.Fatalf("expected %q in %q", wantEncoded, inline)
	}
}

func TestFileObjectIsTempNotSkippedOnFalse(t *testing.T) {
	s, err := schema.Parse(&FileObject{}, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatalf("parse FileObject schema failed: %v", err)
	}
	f := s.LookUpField("IsTemp")
	if f == nil {
		t.Fatal("IsTemp field not found in FileObject schema")
	}
	if f.HasDefaultValue {
		t.Fatalf("IsTemp must not declare gorm default value (got %q), otherwise GORM skips false on Create", f.DefaultValue)
	}
}
