package mcp

import (
	"fmt"
	"strings"

	coreapi "base-admin/modules/core/api"
	"base-admin/modules/mcp/api"
	"base-admin/modules/mcp/locales"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
)

type Module struct {
	svc     *Service
	h       *handler
	k       *boot.Kernel
	userDir coreapi.UserDirectory
}

func New(userDirs ...coreapi.UserDirectory) *Module {
	var userDir coreapi.UserDirectory
	if len(userDirs) > 0 {
		userDir = userDirs[0]
	}
	return &Module{userDir: userDir}
}

func (m *Module) Name() string        { return "mcp" }
func (m *Module) DependsOn() []string { return []string{"core"} }

// Executor 供未来内置 Agent 进程内直调。
func (m *Module) Executor() api.Executor { return m.svc }

func (m *Module) Setup(k *boot.Kernel) error {
	m.k = k
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}
	var cfg Config
	if err := k.Config.Section("mcp", &cfg); err != nil {
		return err
	}
	if ep := strings.TrimSpace(cfg.PublicEndpoint); ep != "" &&
		!strings.HasPrefix(ep, "http://") && !strings.HasPrefix(ep, "https://") {
		return fmt.Errorf("mcp.publicEndpoint 必须以 http:// 或 https:// 开头")
	}
	m.svc = NewService(k, cfg, m.userDir)
	m.h = newHandler(m.svc)

	k.Ext.Capability.Add(m.Name(), func() map[string]any {
		// 按 owner 聚合后前端读取 config.mcp.endpoint，此处返回扁平结构避免双重嵌套。
		return map[string]any{
			"endpoint": m.svc.PublicEndpoint(),
			"protocol": mcpProtocolVersion,
		}
	})
	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "mcp",
		SchemaFile: "server/modules/mcp/sql/schema.sql",
		SeedFile:   "server/modules/mcp/sql/seed.sql",
		TenantFile: "server/modules/mcp/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{
				Name:    "mcp_token",
				Columns: []string{"id", "user_id", "name", "token_prefix", "token_hash", "allow_write", "max_sensitivity", "allowed_tools", "allowed_perms", "status"},
				Tenant:  true,
			},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	// 外部 AI Agent 接入点（Streamable HTTP，经过 DBScope 中间件并在 handler 内完成 Bearer JWT/PAT 认证）
	r.Root.POST("/mcp", m.k.Ext.DBScope.Get().WrapMiddleware(), m.h.handleMCP)
	// 客户端可能发起 GET 探测 SSE 流或 DELETE 终止会话，按规范返回 405 / 204 而非 404
	r.Root.GET("/mcp", m.h.handleMCPMethodNotAllowed)
	r.Root.DELETE("/mcp", m.h.handleMCPDelete)

	g := r.Authed.Group("/mcp")
	g.GET("/tools", r.Perm(PermTokenSelf), m.h.listRegisteredTools)

	// 个人令牌
	my := g.Group("/my-tokens")
	my.GET("", r.Perm(PermTokenSelf), m.h.listMyTokens)
	my.POST("", r.Perm(PermTokenSelf), r.OperLog("个人 MCP 令牌", httpx.OpCreate), m.h.createMyToken)
	my.PUT("/:id", r.Perm(PermTokenSelf), r.OperLog("个人 MCP 令牌", httpx.OpUpdate), m.h.updateMyToken)
	my.DELETE("/:id", r.Perm(PermTokenSelf), r.OperLog("个人 MCP 令牌", httpx.OpDelete), m.h.revokeMyToken)

	// 管理员管理全部令牌（含服务账号令牌）
	all := g.Group("/tokens")
	all.GET("", r.Perm(PermTokenManage), m.h.listAllTokens)
	all.POST("", r.Perm(PermTokenManage), r.OperLog("MCP 令牌管理", httpx.OpCreate), m.h.createManagedToken)
	all.PUT("/:id", r.Perm(PermTokenManage), r.OperLog("MCP 令牌管理", httpx.OpUpdate), m.h.updateManagedToken)
	all.PUT("/:id/status", r.Perm(PermTokenManage), r.OperLog("MCP 令牌管理", httpx.OpUpdate), m.h.updateTokenStatus)
	all.DELETE("/:id", r.Perm(PermTokenManage), r.OperLog("MCP 令牌管理", httpx.OpDelete), m.h.revokeManagedToken)
}
