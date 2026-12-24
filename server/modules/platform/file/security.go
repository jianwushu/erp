package file

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"path/filepath"
	"strings"

	"base-admin/pkg/appkit/httpx"
)

const (
	defaultMaxSizeMB = 20
	maxThumbWidthPx  = 320
)

// SecurityPolicy 附件上传安全策略（扩展名黑/白名单、大小上限、MIME 嗅探与哈希）。
type SecurityPolicy struct {
	maxSizeMB    int
	maxSizeBytes int64
	allowedExts  map[string]bool
	forbidden    map[string]bool
}

func defaultAllowedExtList() []string {
	return []string{
		"jpg", "jpeg", "png", "webp",
		"pdf", "ofd", "xlsx", "xls", "csv", "docx",
		"dwg", "dxf",
	}
}

func forbiddenExtSet() map[string]bool {
	return map[string]bool{
		".html": true,
		".htm":  true,
		".svg":  true,
		".js":   true,
		".mjs":  true,
		".exe":  true,
		".bat":  true,
		".cmd":  true,
		".sh":   true,
		".ps1":  true,
		".php":  true,
	}
}

func newSecurityPolicy(maxSizeMB int, allowedExts []string) *SecurityPolicy {
	if maxSizeMB <= 0 {
		maxSizeMB = defaultMaxSizeMB
	}
	list := allowedExts
	if len(list) == 0 {
		list = defaultAllowedExtList()
	}
	forbidden := forbiddenExtSet()
	allowed := make(map[string]bool, len(list))
	for _, raw := range list {
		ext := normalizeExt(raw)
		if ext == "" || forbidden[ext] {
			continue
		}
		allowed[ext] = true
	}
	return &SecurityPolicy{
		maxSizeMB:    maxSizeMB,
		maxSizeBytes: int64(maxSizeMB) * 1024 * 1024,
		allowedExts:  allowed,
		forbidden:    forbidden,
	}
}

func normalizeExt(raw string) string {
	e := strings.ToLower(strings.TrimSpace(raw))
	if e == "" {
		return ""
	}
	if !strings.HasPrefix(e, ".") {
		e = "." + e
	}
	return e
}

// sanitizeFilename 清洗原始文件名，移除路径分隔符与换行符以防注入。
func sanitizeFilename(name string) string {
	s := strings.ReplaceAll(name, "\\", "/")
	s = filepath.Base(strings.TrimSpace(s))
	s = strings.NewReplacer("\r", "", "\n", "", "\x00", "").Replace(s)
	if s == "" || s == "." || s == "/" {
		return ""
	}
	runes := []rune(s)
	if len(runes) > 255 {
		extRunes := []rune(filepath.Ext(s))
		keep := 255 - len(extRunes)
		if keep < 1 {
			return string(runes[:255])
		}
		return string(runes[:keep]) + string(extRunes)
	}
	return s
}

// Validate 执行安全校验并返回嗅探后的标准 MIME 类型与 SHA256 摘要。
func (p *SecurityPolicy) Validate(origName string, data []byte, declaredMime string) (mimeType string, sha256Hex string, err error) {
	if len(data) == 0 {
		return "", "", httpx.BadRequestKey("file.file_empty")
	}
	if int64(len(data)) > p.maxSizeBytes {
		return "", "", httpx.BadRequestKey("file.file_too_large", p.maxSizeMB)
	}

	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(origName)))
	if p.forbidden[ext] {
		return "", "", httpx.BadRequestKey("file.ext_forbidden", ext)
	}
	if ext == "" || !p.allowedExts[ext] {
		return "", "", httpx.BadRequestKey("file.ext_not_allowed", ext)
	}

	sniffLen := len(data)
	if sniffLen > 512 {
		sniffLen = 512
	}
	detected := http.DetectContentType(data[:sniffLen])
	baseDetected := strings.ToLower(strings.TrimSpace(strings.Split(detected, ";")[0]))
	if baseDetected == "text/html" || baseDetected == "application/javascript" || baseDetected == "text/javascript" || baseDetected == "image/svg+xml" {
		return "", "", httpx.BadRequestKey("file.mime_forbidden", baseDetected)
	}

	mimeType = resolveSafeMime(ext, baseDetected, declaredMime)
	sum := sha256.Sum256(data)
	return mimeType, hex.EncodeToString(sum[:]), nil
}

func resolveSafeMime(ext, detected, declared string) string {
	switch ext {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".pdf":
		return "application/pdf"
	case ".ofd":
		return "application/ofd"
	case ".xlsx":
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case ".xls":
		return "application/vnd.ms-excel"
	case ".csv":
		return "text/csv"
	case ".docx":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case ".dwg":
		return "application/acad"
	case ".dxf":
		return "application/dxf"
	}
	if detected != "" && detected != "application/octet-stream" {
		return detected
	}
	decl := strings.ToLower(strings.TrimSpace(strings.Split(declared, ";")[0]))
	if decl != "" && decl != "text/html" && decl != "image/svg+xml" && decl != "application/javascript" {
		return decl
	}
	return "application/octet-stream"
}
