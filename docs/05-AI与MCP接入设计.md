# 05. AI Agent 与 MCP 接入设计（含 OpenAPI 文档端点）

> 目标：在遵循 base-admin「单仓一体、注册即启用、扩展点增强、租户无感、人工 DDL」原则的前提下，
> 为系统提供 **OpenAPI 3.1 文档端点** 与 **MCP（Model Context Protocol）接入能力**，
> 同时支撑**内置 Agent**（进程内直调）与**外部 Agent**（Cursor / Claude / Antigravity / Dify / Coze 等通过 `/mcp` 访问）。

---

## 1. 核心设计原则

1. **同源 Schema，暴露面解耦**
   - **OpenAPI 3.1** 面向开发者与外部系统联调，可覆盖全量 REST 路由；
   - **MCP** 面向 LLM / AI Agent，采用**显式声明（Opt-in）**精选高语义工具，避免将上百个细碎表单 CRUD 接口机械暴露导致上下文膨胀与越权风险；
   - 两者共享同一套 Go Struct → JSON Schema 2020-12 反射生成能力，避免双份维护。
2. **内核轻契约 + 可选模块装配**
   - 内核 `pkg/appkit/ext` 新增多槽扩展点 `AgentTool` / `AgentResource`（零第三方重依赖）；
   - `server/modules/mcp` 为**可选模块**，在 `registry.go` 注册即启用；未注册时各模块声明的 Tool 仅作元数据收集，不暴露 `/mcp` 端点、零运行开销。
3. **业务权限与租户隔离零重写**
   - 不另起一套 Agent 独立 RBAC；MCP Tool 直接复用 `perms.go` 权限码，执行时走完整认证、租户上下文（GORM 回调自动隔离 `tenant_id`）与 `authz.DataScope` 链，业务 Service 零改动。

---

## 2. 架构与调用链路

```mermaid
flowchart TB
    EXT["外部 Agent<br/>(Cursor / Claude / Antigravity / Dify)"] -->|"POST /mcp (Streamable HTTP)<br/>Bearer JWT / PAT"| MCP["modules/mcp（可选模块）<br/>协议层 + PAT 鉴权 + 风险拦截 + 限流 + 审计"]
    INT["内置 Agent（进程内直调）<br/>前端 AI 助手 / 自动化工作流"] -->|"调用 mcp/api.Executor<br/>复用当前用户 ctx"| MCP
    MCP --> PIPE["统一执行管线<br/>Auth → Tenant DBScope → Authz Scope → Risk Check → OperLog"]
    PIPE --> REG["pkg/appkit/ext<br/>AgentTool / AgentResource 扩展点"]
    REG --> CORE["core 模块 Tool<br/>(用户/部门/字典/日志只读查询)"]
    REG --> BIZ["core（notice）/ 业务模块 Tool<br/>(查询 / 受控写入)"]
```

---

## 3. 权限与身份继承模型

### 3.1 两种接入主体，统一归口 `sys_user`

| 场景 | 认证方式 | 归属账号 | 生命周期与权限继承 |
|---|---|---|---|
| **内置 Agent**（人在回路） | 当前用户 JWT | 当前登录用户 | 直接继承当前用户普通 RBAC 权限与租户；**严禁以超管代查** |
| **外部个人 Agent**（员工本地 IDE / 客户端） | 个人 PAT（`ba_pat_xxx`） | 签发人 `user_id` | 继承签发人普通 RBAC 权限；员工离职/停用/改角色时令牌**实时同步失效或缩权** |
| **外部系统 / 机器人 Agent**（Dify / 飞书机器人 / 巡检） | 服务账号 PAT | 专用服务账号 `user_id` | 复用 `sys_user`，在预留的 `sys_user.ext` 中标记 `{"isServiceAccount": true}`（**不修改 core 表结构**），由 `core` 登录逻辑禁止其密码登录 Web 端；管理员像普通用户一样为其分配部门与普通角色，不受个人离职影响 |

### 3.2 两层权限与求交集公式

1. **业务功能权限 & 数据权限**：完全复用普通 `sys_role`（现有菜单/按钮权限码 + 5 档 `authz.DataScope`）。
2. **MCP 准入与风险护栏**：
   - 在 `sys_role` 中新增 `mcp` 模块的 3 个基础权限码：
     - `mcp:call`：允许通过 MCP 协议调用工具（无此权限的角色即使持有 JWT 也无法调用 `/mcp`）；
     - `mcp:token:self`：允许用户为自己签发/吊销个人 PAT；
     - `mcp:token:manage`：允许管理员管理全员及服务账号的 PAT。
   - **PAT 令牌级收窄（最小权限）**：签发 PAT 时可配置 `allowWrite`（默认 `false`，只读）、`maxSensitivity`（最高敏感级别 `S0/S1/S2`，默认 `S1`，禁止 `S3`）、`allowedTools`（工具白名单，空表示不额外限制）、`allowedPerms`（权限码子集，支持 `*`）与 `expiresAt`。

所有 MCP 调用的最终生效权限统一遵循：

```text
实际生效权限 = 归属账号的普通 RBAC 权限（功能 + 数据 + 租户隔离）
             ∩ MCP 准入（mcp:call + Tool 风险等级策略）
             ∩ PAT 令牌收窄范围（若使用 PAT）
```

- **`tools/list` 动态裁剪**：仅返回当前调用者具备对应 `Perm` 且满足 PAT 约束与风险策略的 Tool，无权工具不暴露给 LLM。
- **`tools/call` 二次校验**：执行前再次校验权限、风险等级与限流，并注入 `auth.Identity`、`authz.Scope` 与租户 `DBScope`。

---

## 4. 内核扩展点契约（`pkg/appkit/ext`）

### 4.1 风险等级

| 等级 | 常量 | 默认策略 |
|---|---|---|
| 只读 | `ext.RiskRead` | 有业务 `Perm` 即放行 |
| 写入 | `ext.RiskWrite` | 需 PAT 显式开启 `allowWrite = true`（或内置 Agent 确认） |
| 破坏性 | `ext.RiskDestructive` | 默认禁止外部 Agent 直接执行；可通过 `ApprovalGateway` 接入人工审批流程（当前默认直审） |

### 4.2 业务模块注册示例

```go
type ListNoticeInput struct {
    httpx.PageQuery
    Keyword string `json:"keyword,omitempty" desc:"标题或内容关键字"`
    Type    string `json:"type,omitempty" desc:"公告类型编码"`
}

func (m *Module) Setup(k *boot.Kernel) error {
    // ...
    k.Ext.AgentTool.Add(m.Name(), ext.NewTool[ListNoticeInput](
        "notice.list",
        "分页查询系统通知公告列表",
        PermList,      // 直接引用 perms.go，禁止手写字符串
        ext.RiskRead,
        func(ctx context.Context, in ListNoticeInput) (any, error) {
            return m.svc.List(ctx, in.PageQuery, in.Keyword, in.Type, nil)
        },
    ))
    return nil
}
```

- `ext.NewTool[T]` 自动利用 `pkg/appkit/openapi.SchemaOf[T]()` 反射生成 JSON Schema（支持 `json`、`binding:"required,oneof=..."`、`desc` 标签），并在调用时自动反序列化校验入参。
- `ext.AgentResource`（多槽）：用于向 Agent 暴露只读上下文资源（如 `base-admin://dicts/{code}`、`base-admin://org/depts`）。

---

## 5. `modules/mcp` 模块设计

### 5.1 目录结构

```text
server/modules/mcp/
├── module.go        # 实现 boot.Module / Dependent(core) / SchemaDeclarer / PermDeclarer
├── perms.go         # mcp:call, mcp:token:self, mcp:token:manage
├── api/
│   └── executor.go  # 对外公开进程内 Executor 接口（供内置 Agent 直调）
├── model.go         # McpToken 模型（无 tenant_id）
├── service.go       # PAT 签发/哈希校验/收窄/限流/Tool 调度执行
├── protocol.go      # MCP Streamable HTTP (JSON-RPC 2.0) 协议处理器
├── handler.go       # PAT 管理 HTTP 接口 + POST /mcp 协议端点
├── locales/         # zh-CN.yaml / en-US.yaml
├── sql/
│   ├── schema.sql   # mcp_token 建表 DDL
│   ├── seed.sql     # MCP 菜单、权限码与字典
│   └── tenant.sql   # SELECT tenant_enable('mcp_token') + 唯一索引改造
└── README.md
```

前端对应 `web/src/modules/mcp/`：提供「个人 MCP 令牌」与「令牌管理（含服务账号签发）」页面，令牌明文仅在创建成功时展示一次。

### 5.2 MCP 传输协议（Streamable HTTP）

- 暴露单一端点 `POST /mcp`（兼容 MCP 2025-03+ Streamable HTTP 规范，无状态 JSON-RPC 2.0，天然支持集群部署与反向代理）。前端不代理 MCP 协议请求，外部 Agent 直连后端；后端可通过 `mcp.publicEndpoint` 配置前端展示的直连绝对地址。
- 支持核心方法：`initialize`、`notifications/initialized`、`ping`、`tools/list`、`tools/call`、`resources/list`、`resources/read`。
- 认证头：`Authorization: Bearer <JWT 或 ba_pat_xxx>`，与现有认证体系风格统一。
- 若启用租户模块，PAT 在创建时归属当前租户；认证时先通过哈希解析所属租户与 `user_id`，再进入 `DBScope` 租户会话。

### 5.3 数据表（`sql/schema.sql`）

```sql
CREATE TABLE IF NOT EXISTS mcp_token (
    id            uuid PRIMARY KEY,
    user_id       uuid NOT NULL,
    name          varchar(64) NOT NULL,
    token_prefix  varchar(24) NOT NULL,         -- 如 ba_pat_a1b2c3d4，用于列表展示识别
    token_hash    char(64) NOT NULL,            -- SHA-256 十六进制哈希，绝不存明文
    allow_write   boolean NOT NULL DEFAULT false,
    allowed_tools jsonb NOT NULL DEFAULT '[]'::jsonb,
    allowed_perms jsonb NOT NULL DEFAULT '[]'::jsonb,
    expires_at    timestamptz,                  -- NULL 表示长期有效
    last_used_at  timestamptz,
    status        smallint NOT NULL DEFAULT 1,  -- 1 启用 / 0 停用
    remark        varchar(255) NOT NULL DEFAULT '',
    created_by    uuid,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_by    uuid,
    updated_at    timestamptz NOT NULL DEFAULT now(),
    deleted_at    timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_mcp_token_hash
    ON mcp_token (token_hash) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mcp_token_user
    ON mcp_token (user_id) WHERE deleted_at IS NULL;
```

### 5.4 审计与限流

- **审计**：每次 `tools/call` 复用内核 `AsyncOperLogSink` 写入 `sys_oper_log`（`op_type = 'MCP'`，`title = 'MCP:' + toolName`，`path = '/mcp/' + toolName`，入参经 `sanitizeBody` 脱敏，`user_id`/`username` 为归属账号并在备注或体中标注 PAT 名称）。
- **限流**：基于内核 `cache.Store.Incr` 按「PAT ID 或 UserID / 分钟」做滑动窗口限流（默认如 `60 req/min`，可在配置文件 `mcp.rateLimitPerMin` 调整），防止外部 Agent 死循环拖垮数据库。

---

## 6. OpenAPI 3.1 文档端点设计（`pkg/appkit/openapi`）

- **轻量反射**：`openapi.SchemaOf[T]()` 从 Go Struct 生成标准 JSON Schema 2020-12，复用于 OpenAPI 与 `ext.NewTool[T]`。
- **渐进式路由标注**：在 `boot.Router` 上提供可选辅助方法，不强制改造现有 Gin Handler；即使未标注入参/出参类型的路由，也会自动收录方法、路径、权限码与操作日志标题。
- **端点暴露**：
  - `GET /openapi.json`：输出完整 OpenAPI 3.1 JSON；
  - `GET /docs`：内嵌轻量 API 文档预览页（默认仅 `server.mode == debug` 开启，`release` 模式关闭，避免生产暴露接口清单）。

