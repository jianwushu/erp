# platform 平台能力模块

统一承载管理系统通用能力，内部按能力域独立分包，对外只暴露 `platform` 一个模块名：

| 子域 | 路径 | 能力 |
|---|---|---|
| `file` | `file/` | 通用附件与图片存储、缩略图、安全校验、临时附件定时清理 |
| `message` | `message/` | 站内消息收件箱、外部推送渠道（企业微信/钉钉/飞书/SMTP） |
| `impexp` | `impexp/` | 通用 Excel 导入导出引擎（模板、分组解析、两阶段导入、异步任务、敏感列权限剔除） |

原 `file` / `message` / `impexp` 三个一级模块已合并入本模块，路由前缀（`/file/*`、`/message/*`、`/impexp/*`）、权限码、表名、MCP 工具名与定时任务 key 均保持不变。

## 对外契约

- 附件与消息契约只能 import `server/modules/platform/api`：
  - `api.Service`：附件服务契约（原 `file/api`）
  - `api.Sender`：消息发送契约（原 `message/api`）
- 导入导出的纯引擎与 Provider 契约已抽离到 `server/pkg/appkit/impexp`（无 DB/HTTP/模块依赖）：
  - `ColumnDef` / `Row` / `RowError` / `ImportOpts` / `ImportResult` / `RowWriter`
  - `Provider` / `ExportColumnProvider` / `Registry`
  - `GenerateTemplate` / `ParseExcel` / `GenerateErrorExcel` / `ExportExcel`
- 业务模块实现 `erpimpexp.Provider`，并在 `Setup` 中向注入的 `erpimpexp.Registry` 注册；`platform/impexp` 只保留 `impexp_job` 任务表、两阶段编排、异步任务、文件落盘、路由与 MCP 工具等运行时壳。

## 装配

- 在 `server/modules/registry.go` 中注册 `platform.New()`，通过 `platformMod.FileAPI()` / `Sender()` / `Registry()` 向其他模块注入契约。
- 业务模块在各自 `internal/impexp` 中实现 `api.Provider`，并在 `Setup` 中调用 `xxximpexp.Register(impexpReg, ...)` 注册。
- 原 `notice` 模块已并入 `core`（`server/modules/core/internal/notice`），不在本模块内。

## 人工执行的 SQL

1. 建表（必选）：`server/modules/platform/sql/schema.sql`
2. 菜单、权限与字典（必选，可重复执行）：`server/modules/platform/sql/seed.sql`
   - 含旧菜单迁移语句：将 `module` 为 `file` / `message` 的菜单改为 `platform`，并将 `i18n_key` 同步为 `platform.*` 前缀；同时清理已下线的 impexp 独立菜单。
3. 租户隔离（仅在启用 `tenant` 模块时执行）：`server/modules/platform/sql/tenant.sql`
