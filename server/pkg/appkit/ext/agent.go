package ext

import (
	"context"
	"encoding/json"
	"fmt"

	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/openapi"
)

// ToolRisk 定义 AI Agent 工具的风险等级，用于控制默认放行与写操作护栏。
type ToolRisk string

const (
	RiskRead        ToolRisk = "read"
	RiskWrite       ToolRisk = "write"
	RiskDestructive ToolRisk = "destructive"
)

// AgentTool 描述一个向内置/外部 AI Agent 暴露的业务工具。
type AgentTool struct {
	Name        string
	Description string
	Perm        authz.Perm // 复用模块 perms.go 权限码；空 Code 表示登录且具备 mcp:call 即可调用
	Risk        ToolRisk
	InputSchema openapi.Schema
	Handler     func(ctx context.Context, rawArgs json.RawMessage) (any, error)
}

// NewTool 泛型构造 AgentTool：自动从 T 反射生成 JSON Schema 并在调用时反序列化入参。
func NewTool[T any](
	name string,
	description string,
	perm authz.Perm,
	risk ToolRisk,
	fn func(ctx context.Context, in T) (any, error),
) AgentTool {
	if risk == "" {
		risk = RiskRead
	}
	return AgentTool{
		Name:        name,
		Description: description,
		Perm:        perm,
		Risk:        risk,
		InputSchema: openapi.SchemaOf[T](),
		Handler: func(ctx context.Context, rawArgs json.RawMessage) (any, error) {
			var in T
			if len(rawArgs) > 0 && string(rawArgs) != "null" {
				if err := json.Unmarshal(rawArgs, &in); err != nil {
					return nil, fmt.Errorf("invalid tool arguments: %w", err)
				}
			}
			return fn(ctx, in)
		},
	}
}

// AgentResource 描述一个只读上下文资源（如字典、组织结构概览）。
type AgentResource struct {
	URI         string
	Name        string
	Description string
	MimeType    string
	Perm        authz.Perm
	Read        func(ctx context.Context) (string, error)
}
