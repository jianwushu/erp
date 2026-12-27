# `impexp` 子域（通用 Excel 导入导出引擎）

隶属 `platform` 聚合模块（`DependsOn = ["core"]`），提供统一的 `.xlsx` 模板生成、主子表分组键合并解析、两阶段导入（预检 → 确认落库）、敏感列权限剔除导出以及同步/异步任务记录管理。

> 系统管理下的独立「导入导出」页面（`impexp/jobs`）、`GET /impexp/jobs*` 接口与 `impexp:job:list` 权限码已下线移除，导入导出改为各业务页面内嵌 `ImpExpDialog` 或导出按钮直调 `/api/v1/impexp/*`；任务记录仍写入 `impexp_job`。

## 架构与运行时约定

- **纯引擎与契约分离**：Excel 解析/模板/导出/错误回执引擎与 `Provider` / `ExportColumnProvider` / `ExportFileNameProvider` / `Registry` 契约位于 `server/pkg/appkit/impexp`（无 DB/HTTP/模块依赖）；本子域仅负责 `impexp_job` 任务表、编排、异步执行、文件落盘、路由与 MCP 工具。
- **两阶段导入**：上传限制 `20 MiB`；`preview` 先执行 `ValidateAndImport(DryRun=true)` 再落盘原件（避免校验直接失败产生孤儿文件）；`commit` 支持传 `file` 或复用预检 `fileId`（强校验 `BizType == "impexp_job" && Tag == "import_source"`）。
- **同步/异步阈值与保留期**：导入超 **500 行**、导出超 **2000 行**或带 `?async=1` 自动转异步任务；同步导出通过响应头 `X-Impexp-Job-Id` 返回任务 ID；经 `file` 子域保存的源文件、导出结果与错误回执默认保留 **7 天**。
- **权限机制**：本子域自身不声明静态权限码（`Perms()` 返回 `nil`），各接口动态校验对应 Provider 的 `ImportPerm()` / `ExportPerm()` 及列级 `MaskPerm`。

## 人工执行 SQL 与配置

- 随 `platform` 聚合模块执行 `server/modules/platform/sql/{schema,seed,tenant}.sql`（表名：`impexp_job`，租户隔离；`seed.sql` 包含清理历史 `impexp` 独立菜单语句）。
- 无 `config.yaml` 配置段，无定时任务。

## HTTP 接口与 MCP 工具

- **HTTP 路由（`/api/v1/impexp`，均需登录）**：
  - `GET /providers`：列出当前用户有权的导入导出 Provider
  - `GET /template/:provider`：下载 Excel 导入模板
  - `POST /import/:provider/preview`：第一阶段预检
  - `POST /import/:provider/commit`：第二阶段确认落库（记录操作日志）
  - `POST /export/:provider`：导出 Excel（支持 `?async=1`，记录操作日志）
- **MCP 工具（1 个，只读）**：`impexp_provider_list`（按当前会话权限过滤可用 Provider）。
- **前端封装**：`web/src/modules/platform/api/impexp.ts` 与通用弹窗 `web/src/erp-kit/components/common/ImpExpDialog.vue`。
