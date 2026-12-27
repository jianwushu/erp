# `watermark` 子域（全局防泄密水印 — 可拆卸增强子域）

隶属 `platform` 聚合模块（`DependsOn = ["core"]`，不依赖 `file`/`message`/`impexp`），提供按租户独立配置的全局防泄密页面水印能力与登录态实时生效下发。

## 可拆卸方式

- **后端**：在 `server/modules/registry.go` 中改为 `platform.New(coreMod.API(), platform.WithoutWatermark())`，自动卸载 `/watermark/*` 路由、权限码与 `sys_watermark_config` 表自检。
- **前端**：在 `web/src/modules/platform/index.ts` 中移除 `watermark/config` 视图及 `layout:overlay` 的 `WatermarkOverlay.vue` 插槽注册。

## 核心能力与配置字段

- **单条租户配置（`sys_watermark_config`）**：按 `config_key = 'default'` 唯一存储（租户隔离），未配置时默认返回关闭态；并发首次保存自动处理唯一键冲突转为更新。
- **变量模板（`content_tpl`）**：默认 `"{nickname} {username}\n{date}"`，支持 `{nickname}`、`{username}`、`{phone}`（前端自动脱敏为 `138****1234`）、`{email}`、`{date}`、`{datetime}`，支持 `\n` 多行显示；含时间变量时前端每 60 秒自动刷新。
- **样式与层级**：`font_size`（10~40，默认 14）、`font_color`（默认 `rgba(100, 116, 139, 0.14)`）、`rotate`（-90~90，默认 -22）、`gap_x`/`gap_y`（40~400，默认 140/110）、`z_index`（1~9999，默认 3500）。
- **路径生效范围（`scope`）**：支持 `all`（全站）、`include`（仅指定路径前缀）与 `exclude`（排除指定路径前缀），后端对 `include_paths` / `exclude_paths` 自动补前导 `/` 并去重。
- **即时生效与跨标签同步**：保存配置后同页即时刷新，并通过 `localStorage`（key `ba:watermark:sync`）同步通知同浏览器其他标签页刷新。

## 人工执行 SQL 与配置

- 随 `platform` 聚合模块执行 `server/modules/platform/sql/{schema,seed,tenant}.sql`（表 `sys_watermark_config`；菜单 `00000000-0000-7000-8000-000000000810~0811`）。
- 无 `config.yaml` 配置段、无对外 Go `api` 契约、无定时任务、无 MCP 工具。

## 权限码、HTTP 接口与前端

- **权限码（2 个）**：`watermark:config:view`、`watermark:config:edit`。
- **HTTP 路由（`/api/v1/watermark`，均需登录）**：
  - `GET /effective`：返回当前租户生效水印精简响应（登录即可，不含审计与备注字段）
  - `GET /config`（`watermark:config:view`）：读取完整配置
  - `PUT /config`（`watermark:config:edit`）：保存配置（记录操作日志）
- **前端（`web/src/modules/platform`）**：
  - 配置页：`views/watermark/ConfigView.vue`（菜单 `watermark/config`，左栏表单+变量标签插入，右栏 `<el-watermark>` 实时预览）；
  - 全局浮层：`components/WatermarkOverlay.vue`（挂载于 `layout:overlay`，`<Teleport to="body">`）；
  - API 与工具：`api/watermark.ts`、`utils/watermark.ts`。
