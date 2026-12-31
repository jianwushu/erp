# `message` 子域（消息中心 — 可拆卸增强子域）

> **AI 与开发者必读规范**：`message` 是 `platform` 下的**可拆卸增强子域**（`DependsOn = ["core"]`），采用 **「业务场景注册 + 前台路由配置 + 渠道自适应降级 + 邮箱统一身份解析」** 架构。

---

## 一、可拆卸原则（硬性红线）

消息推送属于增强能力，拆卸后**不得影响任何其他业务模块的编译、启动自检与核心流程**：

1. **契约与实现隔离**：业务模块**只能 import** `server/modules/platform/api`，**严禁 import** `server/modules/platform/message`；通过可选参数接收 `msgapi.Sender` 并以 `msgapi.OrNoop(sender)` 包装。
2. **一键拆卸**：
   - **后端**：在 `server/modules/registry.go` 中改为 `platform.New(coreMod.API(), platform.WithoutMessage())`（自动卸载 `/message/*` 路由、权限码与 `msg_*` 表自检，`Sender()` 返回 `api.NoopSender{}`）。
   - **前端**：在 `web/src/modules/platform/index.ts` 中移除 `message/inbox`、`message/channels` 视图及 `header:right` 的 `MessageBell.vue` 插槽。
   - **数据库**：停用或删除 `sys_menu` 中 `00000000-0000-7000-8000-000000000700~0703` 菜单。

---

## 二、业务模块接入规范（两步接入）

1. **启动期注册场景（`RegisterScene`）**：在 `Setup(k *boot.Kernel)` 中调用 `m.msg.RegisterScene(msgapi.SceneMeta{...})` 声明场景码（`<模块>.<事件>`）、归属模块、名称、分类（`approval / alert / shortage / system`）、默认级别（`info / warn / urgent`）、`DefaultInbox`、`AudienceHint`、`IsBroadcast` 与 `VarHints`，前台「推送渠道 → 场景路由」自动展示。
2. **运行期投递事实（`Send`）**：只传 `Scene`、`UserIDs`、`Title`、`Content`、`Vars`、`Files`（支持 `FileID` 经 `file` 子域读取，≤20MB）、`BizType`/`BizID`、`ActionURL`、`DedupKey`，禁止在业务代码中硬编码渠道 ID 或平台卡片 JSON。数据库事务内优先通过 `k.Events.PublishAfterCommit` 提交后再推送。

**当前已接入业务场景**：
- `workflow.notify`：审批流通知（`workflow`）
- `inv.alert.digest`：库存预警巡检汇总（`scm/inv`，广播汇总、`warn`）
- `inv.alert.urgent`：紧急库存预警（`scm/inv`，断货/低于最低库存/批次已过期、`urgent`）

---

## 三、场景路由、多渠道与安全可靠性

- **渠道表（`msg_channel_config`）与场景路由表（`msg_scene_route`）**：按 `scene_code` 绑定 `0~N` 个外部渠道，控制 `inboxEnabled` 与可选 Go `text/template` 轻量模板（渲染失败自动回退默认文案）；未配路由时按 `SceneMeta.DefaultInbox` 及渠道 `categories / minLevel` 兜底（列表响应自动脱敏 `Secret`/`SMTPPass`）。
- **有界异步与双路径去重**：外部推送走有界并发信号量（上限 16、排队超时 30s）；落站内信路径通过 `pg_advisory_xact_lock` 按「租户 + `dedupKey`」串行去重；不落站内信路径通过进程内 `extDedup` 窗口（24h）防重复外推。
- **SSRF 与注入防护**：出站 HTTP 经 `safeDialContext` 拦截回环/私网/链路本地/组播/CGNAT（`100.64.0.0/10`）与 DNS 重绑定，限制最多 3 次重定向；错误日志自动脱敏 URL query/userinfo；SMTP 自动清洗邮件头防注入。

---

## 四、富文本、文件消息与各平台触达能力矩阵

| 渠道类型 | 富文本 / Markdown | `@全体` / `@指定人` | 批量推送 | 文件消息（`SendReq.Files`） |
|---|---|---|---|---|
| `wecom`（企微群机器人） | `markdown` | 支持 `@all` / `@指定人`（开启 `@人` 自动降级 `text` + `mentioned_list`） | 群内广播 | 上传 `webhook/upload_media` 后发 `file` 消息（≤20MB），正文与文件拆 2 条 |
| `feishu`（飞书群机器人） | `interactive` 卡片（`lark_md`）/`text` | `<at user_id="all">` / `open_id` / 无自建应用时原生 `<at email=xxx>` | 群内广播 | 自动降级为卡片末尾附带下载链接（需配 `portalBaseUrl`） |
| `dingtalk`（钉钉群机器人） | `markdown` / `text` | 支持 `isAtAll` | 群内广播 | 正文附带下载链接 |
| `wecom_app`（企微自建应用） | 有跳转链接发 `textcard`，否则 `markdown`/`text` | —（直达成员） | `touser` 最多 1000 人/次；支持 `@all` | 上传 `media/upload` 后批量发 `file` 消息（≤20MB） |
| `feishu_app`（飞书自建应用） | `interactive` 卡片 / `text` | —（直达成员） | `message/v4/batch_send/`（200 人/批） | 上传 `im/v1/files` 换 `file_key` 后发 `file` 消息（≤20MB） |
| `smtp`（邮件） | 纯文本正文（支持 465 隐式 SSL/TLS 与 587 STARTTLS，渠道测试可指定收件人邮箱） | — | 多收件人邮箱 | 自动封装 `multipart/mixed` MIME 附件 |

---

## 五、统一「邮箱」身份解析（惰性缓存）

前台「追加接收人邮箱」「`@指定邮箱`」与用户资料统一以 `sys_user.email` 为标准标识：

1. **解析优先级**：先读 `sys_user.ext.wecomUserId` / `sys_user.ext.feishuOpenId`；未配置时调用企微 `get_userid_by_email`（先企业邮箱后个人邮箱）或飞书 `contact/v3/users/batch_get_id`（50 邮箱/批，无通讯录权限单发自动回退 `receive_id_type=email`）反查并进程内缓存 12h（更新渠道凭证时自动清缓存）。
2. **群机器人 `@指定人`**：企微机器人自动借用同平台已启用自建应用的 token 反查 `wecomUserId`（无自建应用时仅支持 `ext` 映射或 `@all`）；飞书机器人除借用自建应用反查 `open_id` 外，无自建应用时仍可直接通过 `<at email=xxx>` 精准 `@` 对应邮箱用户。

---

## 六、SQL、权限码、路由与 MCP

- **人工执行 SQL**：随 `platform` 统一执行 `server/modules/platform/sql/{schema,seed,tenant}.sql`（3 张租户表：`msg_inbox`、`msg_channel_config`、`msg_scene_route`）。无 `config.yaml` 配置段。
- **权限码（3 个）**：`message:inbox:list`、`message:channel:list`、`message:channel:manage`。
- **HTTP 路由（`/api/v1/message`）**：
  - 站内信：`GET /inbox`、`GET /inbox/unread-count`、`POST /inbox/:id/read`、`POST /inbox/read-all`、`POST /inbox/batch-delete`（上限 500 条）、`DELETE /inbox/:id`
  - 渠道：`GET/POST /channels`、`PUT/DELETE /channels/:id`、`POST /channels/:id/test`
  - 场景路由：`GET /scenes`、`PUT/DELETE /scenes/:code/route`
- **MCP 工具（2 个，只读）**：`message_inbox_list`、`message_unread_count`（`message:inbox:list`）。
- **前端**：视图 `message/inbox`（`InboxView.vue`）、`message/channels`（`ChannelView.vue` 内嵌 `SceneRoutePanel.vue`）；顶部插槽 `header:right`（`MessageBell.vue`）。
