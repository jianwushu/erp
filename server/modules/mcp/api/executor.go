package api

import (
	"context"
	"encoding/json"
	"strings"

	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/openapi"
	"github.com/google/uuid"
)

// Sensitivity 常量（RFC-04）：仅允许 S0/S1/S2，S3 永久禁止通过 MCP 返回。
const (
	SensitivityS0 = "S0"
	SensitivityS1 = "S1"
	SensitivityS2 = "S2"
)

// ContextMeta 写入 context 的 MCP 调用元信息。
type ContextMeta struct {
	IsMCP          bool
	TokenID        uuid.UUID
	TokenName      string
	MaxSensitivity string
	AllowedPerms   []string
}

type metaCtxKey struct{}

// NormalizeSensitivity 规范化敏感级别，仅允许 S0/S1/S2，其余（含 S3）一律降级为 S1。
func NormalizeSensitivity(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case SensitivityS0:
		return SensitivityS0
	case SensitivityS2:
		return SensitivityS2
	default:
		return SensitivityS1
	}
}

// IsValidSensitivity 校验用户输入是否合法（空串视为默认 S1；禁止 S3 及未知值）。
func IsValidSensitivity(raw string) bool {
	s := strings.ToUpper(strings.TrimSpace(raw))
	return s == "" || s == SensitivityS0 || s == SensitivityS1 || s == SensitivityS2
}

// WithMeta 将 MCP 调用上下文元信息写入 ctx。
func WithMeta(ctx context.Context, m ContextMeta) context.Context {
	m.MaxSensitivity = NormalizeSensitivity(m.MaxSensitivity)
	return context.WithValue(ctx, metaCtxKey{}, m)
}

// MetaFromCtx 读取 MCP 上下文元信息。
func MetaFromCtx(ctx context.Context) (ContextMeta, bool) {
	if ctx == nil {
		return ContextMeta{}, false
	}
	m, ok := ctx.Value(metaCtxKey{}).(ContextMeta)
	return m, ok
}

// IsMCP 返回当前请求是否处于 MCP Agent 调用上下文中。
func IsMCP(ctx context.Context) bool {
	m, ok := MetaFromCtx(ctx)
	return ok && m.IsMCP
}

// MaxSensitivity 返回当前 MCP 令牌允许的最高敏感级别（默认 S1，最高 S2）。
func MaxSensitivity(ctx context.Context) string {
	if m, ok := MetaFromCtx(ctx); ok && m.MaxSensitivity != "" {
		return NormalizeSensitivity(m.MaxSensitivity)
	}
	return SensitivityS1
}

// TokenName 返回当前 MCP 令牌名称（JWT/内置调用为空）。
func TokenName(ctx context.Context) string {
	if m, ok := MetaFromCtx(ctx); ok {
		return m.TokenName
	}
	return ""
}

// AllowsPerm 校验当前 MCP 令牌是否允许使用指定权限码（当令牌未配置 allowedPerms 白名单时视为全部允许；
// 非 MCP 上下文返回 true，仍需调用方配合 authz.Scope.HasPerm 校验）。
func AllowsPerm(ctx context.Context, permCode string) bool {
	if permCode == "" {
		return true
	}
	m, ok := MetaFromCtx(ctx)
	if !ok || len(m.AllowedPerms) == 0 {
		return true
	}
	for _, p := range m.AllowedPerms {
		if p == "*" || p == permCode {
			return true
		}
	}
	return false
}

// ToolInfo 描述对当前调用者可见的 MCP 工具元数据。
type ToolInfo struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Perm        string         `json:"perm,omitempty"`
	Risk        ext.ToolRisk   `json:"risk"`
	InputSchema openapi.Schema `json:"inputSchema"`
}

// ResourceInfo 描述对当前调用者可见的只读资源元数据。
type ResourceInfo struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MimeType    string `json:"mimeType,omitempty"`
}

// Executor 对内暴露的进程内 MCP 执行器契约（供未来内置 AI Agent 零网络开销直调）。
type Executor interface {
	ListTools(ctx context.Context) []ToolInfo
	CallTool(ctx context.Context, name string, rawArgs json.RawMessage) (any, error)
	ListResources(ctx context.Context) []ResourceInfo
	ReadResource(ctx context.Context, uri string) (string, string, error)
}
