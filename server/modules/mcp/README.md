# mcp 模块（AI Agent / MCP 接入）

提供标准 **MCP Streamable HTTP (`POST /mcp`)** 协议端点、PAT 个人/服务账号令牌管理、权限收窄、风险分级拦截、限流与审计日志，并对外暴露进程内 `api.Executor` 供未来内置 Agent 直调。

## 启用步骤

1. 在 `server/modules/registry.go` 中注册 `mcp.New()`；
2. 人工执行 SQL：
   ```bash
   psql "$BA_DATABASE_DSN" -f server/modules/mcp/sql/schema.sql
   psql "$BA_DATABASE_DSN" -f server/modules/mcp/sql/seed.sql
   # 租户系统再执行：
   # psql "$BA_DATABASE_DSN" -f server/modules/mcp/sql/tenant.sql
   ```
3. 可选配置（`config.yaml`）：
   ```yaml
   mcp:
     rateLimitPerMin: 60
   ```
4. 执行 `go run ./cmd/server --check` 通过后启动。

## 移除步骤

1. 从 `server/modules/registry.go` 删除 `mcp.New()` 并重新编译；
2. 菜单自动隐藏，`/mcp` 端点停止挂载；如需彻底清理，手动执行：
   ```sql
   DROP TABLE IF EXISTS mcp_token;
   DELETE FROM sys_role_menu WHERE menu_id IN (SELECT id FROM sys_menu WHERE module = 'mcp');
   DELETE FROM sys_menu WHERE module = 'mcp';
   ```
