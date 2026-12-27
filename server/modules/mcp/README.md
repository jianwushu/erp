# `mcp` AI Agent / MCP 接入模块

提供标准 **MCP Streamable HTTP（`POST /mcp`）** 协议端点、PAT 个人/服务账号令牌管理、权限收窄、敏感级别上限控制（`S0 / S1 / S2`，禁止 `S3`）、令牌桶限流与操作审计日志，并对外暴露进程内 `api.Executor` 供内置 Agent 调用。

## 模块装配与对外契约

- **依赖**：`DependsOn = ["core"]`。
- **装配**：在 `server/modules/registry.go` 中注册 `mcp.New(coreMod.API())`（传入 `UserDirectory` 用于回填令牌归属与审计人姓名）。
- **对外契约（`server/modules/mcp/api`）**：
  - `Executor` 接口：`ListTools`、`CallTool`、`ListResources`、`ReadResource`（由 `Module.Executor()` 暴露）。
  - 敏感分级与上下文工具：`SensitivityS0 / S1 / S2`、`NormalizeSensitivity`、`IsValidSensitivity`、`ContextMeta`、`WithMeta`、`MetaFromCtx`、`IsMCP`、`MaxSensitivity`、`TokenName`、`AllowsPerm`。
- **扩展点**：向 `k.Ext.Capability` 注册 `"mcp"` 能力声明（返回 `endpoint` 与协议版本）。

## 配置参数（`config.yaml` 可选）

```yaml
mcp:
  rateLimitPerMin: 60                     # 单令牌每分钟最大调用次数（默认 60）
  publicEndpoint: "https://erp.example.com/mcp"  # 可选：对外展示的 MCP 接入地址（须以 http:// 或 https:// 开头，留空回退 /mcp）
```

## 人工执行 SQL

```powershell
psql "$DB_DSN" -f server/modules/mcp/sql/schema.sql
psql "$DB_DSN" -f server/modules/mcp/sql/seed.sql
# 启用 tenant 模块时执行：
psql "$DB_DSN" -f server/modules/mcp/sql/tenant.sql
```

- **数据表（1 张，租户隔离）**：`mcp_token`（含 `max_sensitivity` 敏感上限与租户内唯一索引 `uk_mcp_token_hash`）。
- **字典补充**：`seed.sql` 向 `sys_oper_type` 追加 `MCP` 操作类型。

## 权限码、路由与前端

- **权限码（共 3 个）**：`mcp:call`、`mcp:token:self`、`mcp:token:manage`。
- **协议端点**：`POST /mcp`（Bearer JWT/PAT 鉴权，经 `DBScope` 中间件）；`GET /mcp` 返回 405；`DELETE /mcp` 返回 204。
- **管理端路由（`/api/v1/mcp`）**：`GET /tools`、`/my-tokens`（`mcp:token:self`）、`/tokens`（`mcp:token:manage`，含 `PUT /tokens/:id/status` 启停）。
- **前端（`web/src/modules/mcp`）**：视图 `mcp/tokens`（`TokensView.vue`，含个人令牌与全部令牌 Tab）。

## 移除步骤

1. 从 `server/modules/registry.go` 删除 `mcp.New(...)` 并重新编译；
2. 菜单自动隐藏、`/mcp` 端点停止挂载；如需彻底清理，人工执行：
   ```sql
   DROP TABLE IF EXISTS mcp_token;
   DELETE FROM sys_role_menu WHERE menu_id IN (SELECT id FROM sys_menu WHERE module = 'mcp');
   DELETE FROM sys_menu WHERE module = 'mcp';
   DELETE FROM sys_dict_data WHERE dict_code = 'sys_oper_type' AND dict_value = 'MCP';
   ```
