# `platform` 平台能力聚合模块

统一承载管理系统跨业务通用的平台能力，内部按能力域独立分包并实现 `boot.SubModules()`，对外只暴露 `platform` 一个模块名（`DependsOn = ["core"]`）：

| 子域 | 路径 | 可拆卸 | 核心能力 |
|---|---|---|---|
| `file` | [`file/`](file/README.md) | 必选 | 通用附件与图片存储（local/S3）、缩略图、安全校验、临时附件定时清理 |
| `impexp` | [`impexp/`](impexp/README.md) | 必选 | 通用 Excel 导入导出引擎（模板、主子表分组解析、两阶段导入、异步任务、敏感列剔除） |
| `message` | [`message/`](message/README.md) | 可选（`WithoutMessage()`） | 站内消息、推送渠道（企微/钉钉/飞书/SMTP）、场景路由、轻量模板、文件消息与邮箱自动解析 |
| `watermark` | [`watermark/`](watermark/README.md) | 可选（`WithoutWatermark()`） | 全局防泄密水印配置与登录态生效下发（租户隔离、变量模板与路径范围控制） |

`Perms()`、`Schema()`、`Routes()`、`Setup()` 均动态聚合已启用子域；原 `file / message / impexp` 三个一级模块合并后，路由前缀（`/file/*`、`/message/*`、`/impexp/*`、`/watermark/*`）、权限码、表名、MCP 工具名与定时任务键均保持兼容。原 `notice` 模块已并入 `core`。

## 对外契约

- **附件与消息契约（`server/modules/platform/api`）**：
  - `api.Service`：附件服务契约（`SaveBytes` / `ReadBytes` / `Bind` / `ListByBiz` / `Delete`），由 `platformMod.FileAPI()` 暴露；
  - `api.Sender`：消息发送与场景注册契约（`Send` / `RegisterScene`），配套 `SceneMeta`、`VarHint`、`MessageFile`、`NoopSender`、`OrNoop`、`BoolPtr`、`IsPerUserChannel`，由 `platformMod.Sender()` 暴露。
- **导入导出纯引擎与 Provider 契约（`server/pkg/appkit/impexp`）**：
  - 无 DB/HTTP/模块依赖，提供 `ColumnDef` / `Row` / `RowError` / `ImportOpts` / `ImportResult` / `RowWriter`、`Provider` / `ExportColumnProvider` / `ExportFileNameProvider` / `Registry`、`GenerateTemplate` / `ParseExcel` / `GenerateErrorExcel` / `ExportExcel` / `NewExportWriter`。
  - 业务模块在各自 `internal/impexp` 中实现 `erpimpexp.Provider`，并在 `Setup` 中向注入的 `platformMod.Registry()` 注册。

## 装配方式

```go
// 默认装配全部 4 个子域
platformMod := platform.New(coreMod.API())

// 可按需组合 Option 拆卸增强子域（自动卸载对应路由、权限码与表自检）
platformMod := platform.New(coreMod.API(), platform.WithoutMessage(), platform.WithoutWatermark())
```

拆卸 `message` 后 `platformMod.Sender()` 自动返回 `api.NoopSender{}`，其他业务模块零改动即可编译运行。

## 人工执行 SQL

全部 4 个子域的 SQL 统一维护在 `server/modules/platform/sql/`：

```powershell
psql "$DB_DSN" -f server/modules/platform/sql/schema.sql   # file_object / msg_* / impexp_job / sys_watermark_config
psql "$DB_DSN" -f server/modules/platform/sql/seed.sql     # 菜单、权限与字典（含 watermark 菜单与旧菜单清理，可重复执行）
# 启用 tenant 模块时执行：
psql "$DB_DSN" -f server/modules/platform/sql/tenant.sql   # 全部 6 张表 tenant_enable 及租户唯一索引重建
```

## 前端挂载（`web/src/modules/platform`）

- 视图：`file/objects`、`message/inbox`、`message/channels`、`watermark/config`。
- 插槽：`header:right`（`MessageBell.vue`）、`layout:overlay`（`WatermarkOverlay.vue`）。
- API 聚合层：`web/src/modules/platform/api/{file,impexp,message,watermark,index}.ts`。
