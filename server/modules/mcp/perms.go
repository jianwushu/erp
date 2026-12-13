package mcp

import "base-admin/pkg/appkit/authz"

var (
	PermCall        = authz.Perm{Code: "mcp:call", Name: "MCP 工具调用"}
	PermTokenSelf   = authz.Perm{Code: "mcp:token:self", Name: "个人 MCP 令牌管理"}
	PermTokenManage = authz.Perm{Code: "mcp:token:manage", Name: "全部 MCP 令牌管理"}
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{PermCall, PermTokenSelf, PermTokenManage}
}
