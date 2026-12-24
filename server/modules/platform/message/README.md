# message 模块（消息中心）

提供站内消息收件箱与外部推送渠道（企业微信 / 钉钉 / 飞书 / SMTP / 企业微信自建应用 / 飞书自建应用）管理能力，并对外暴露 `server/modules/platform/api.Sender` 契约供业务模块发送审批、预警、缺货、系统类消息。

## 人工执行的 SQL 脚本

按顺序执行：

```sql
-- 1. 建表（含旧库幂等升级：msg_channel_config 自动补列 corp_id / agent_id / app_id / portal_base_url）
\i server/modules/platform/sql/schema.sql

-- 2. 菜单、权限码与字典种子（可重复执行）
\i server/modules/platform/sql/seed.sql

-- 3. 租户隔离补丁（仅在启用了 tenant 模块时执行）
\i server/modules/platform/sql/tenant.sql
```

## 权限码

| 权限码 | 说明 |
|---|---|
| `message:inbox:list` | 站内消息查询 |
| `message:channel:list` | 推送渠道查询 |
| `message:channel:manage` | 推送渠道新增、修改、删除与连通性测试 |

## 推送渠道类型

| 类型 | 说明 | 配置字段 |
|---|---|---|
| `wecom` | 企业微信群机器人（群内广播） | `webhookUrl` |
| `dingtalk` | 钉钉群机器人（群内广播） | `webhookUrl`、`secret`（加签） |
| `feishu` | 飞书群机器人（群内广播） | `webhookUrl` |
| `smtp` | 邮件 SMTP | `smtpHost/smtpPort/smtpUser/smtpPass/smtpFrom` |
| `wecom_app` | **企业微信自建应用消息（专人推送）** | `corpId`（企业 ID）、`agentId`、`secret`（应用 Secret）、`portalBaseUrl`（可选，用于拼接跳转链接） |
| `feishu_app` | **飞书自建应用消息（专人推送）** | `appId`、`secret`（应用 App Secret）、`portalBaseUrl`（可选） |

订阅过滤（`categories` 为空=全部订阅、`minLevel` 最低级别、`status` 启用）对广播渠道与专人渠道一致生效。站内信不受渠道订阅影响，始终落库。

### 专人推送（企业微信 / 飞书自建应用）

与群机器人 Webhook 不同，`wecom_app` / `feishu_app` 会按站内信接收人逐个推送，适合审批待办、抄送等需要精准触达具体成员的场景：

1. 在消息中心新增渠道，类型选择「企业微信应用(专人)」或「飞书应用(专人)」，填写应用凭证并订阅所需分类（如「审批通知」）；
2. 为用户配置平台身份映射（`sys_user.ext`，jsonb）：
   - 企业微信：`{"wecomUserId": "zhangsan"}`（对应企业微信成员 UserID）
   - 飞书：`{"feishuOpenId": "ou_xxx"}`；未配置 `feishuOpenId` 时自动回退使用 `sys_user.email`（以 `receive_id_type=email` 发送）
3. 推送时：企业微信调用 `gettoken` 获取并缓存 `access_token`，再调用 `message/send`（`touser` 为成员 UserID，配置了 `portalBaseUrl` 且消息带相对 `actionUrl` 时使用 `textcard` 卡片并附「查看详情」链接，否则发送文本）；飞书调用 `tenant_access_token/internal` 获取并缓存 token，再调用 `im/v1/messages` 按 `open_id`（或邮箱）发送文本/交互卡片；
4. token 进程内缓存并提前 5 分钟刷新；单成员缺少映射或推送失败只记日志并继续推送其他成员，不阻塞主业务；
5. 「发送测试」对专人渠道会弹出输入框，直接填写测试接收人（企微成员 UserID，或飞书 open_id/邮箱）即可，仅本次测试使用、不会保存；未填写时回退使用当前操作人在 `sys_user.ext` 中的映射。测试前请确保该成员在企微应用的可见范围内（否则企微会返回 81013）。

> 说明：飞书「服务台推送中心」是服务台管理后台的定时定向推送配置（按部门/成员/名单/群），开放平台 helpdesk v1 接口面向工单管理，不提供业务系统实时触发推送中心的公开接口；企业微信也没有面向内部成员的「服务台」推送 API（微信客服面向外部客户）。因此业务系统的实时专人推送统一采用自建应用消息（`wecom_app` / `feishu_app`）实现。

## 模块集成

在 `server/modules/registry.go` 中通过 `platform.New(coreMod.API())` 装配，其他业务模块可通过 `platformMod.Sender()` 获取 `api.Sender` 契约发送消息（支持按用户 ID / 权限码接收、显式并入内置 `super_admin`、去重窗口、按需跳过站内信仅外推以及按级别与分类匹配异步外推）。目前 `bill`（每日对账预警）、`scm/mfg`（缺料预警，仅外部渠道推送）与 `workflow`（审批待办/抄送/结果通知）已接入。

## 前端挂载点

- 菜单视图：`message/inbox`（站内消息）、`message/channels`（推送渠道），位于 `web/src/modules/platform/views/message/`
- 顶部栏插槽：`header:right`（`MessageBell.vue` 未读角标与快捷抽屉）
- 翻译命名空间：`platform.message.*`（`web/src/modules/platform/locales/<lang>/message.ts`）
