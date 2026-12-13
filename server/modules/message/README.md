# message 模块（消息中心）

提供站内消息收件箱与外部推送渠道（企业微信 / 钉钉 / 飞书 / SMTP）管理能力，并对外暴露 `server/modules/message/api.Sender` 契约供业务模块发送审批、预警、缺货、系统类消息。

## 人工执行的 SQL 脚本

按顺序执行：

```sql
-- 1. 建表
\i server/modules/message/sql/schema.sql

-- 2. 菜单、权限码与字典种子（可重复执行）
\i server/modules/message/sql/seed.sql

-- 3. 租户隔离补丁（仅在启用了 tenant 模块时执行）
\i server/modules/message/sql/tenant.sql
```

## 权限码

| 权限码 | 说明 |
|---|---|
| `message:inbox:list` | 站内消息查询 |
| `message:channel:list` | 推送渠道查询 |
| `message:channel:manage` | 推送渠道新增、修改、删除与连通性测试 |

## 模块集成

在 `server/modules/registry.go` 中注册 `message.New()`，其他业务模块可通过 `msgMod.Sender()` 获取 `api.Sender` 契约发送消息（支持按用户 ID / 角色编码接收、去重窗口以及按级别与分类匹配异步外推）。

## 前端挂载点

- 菜单视图：`message/inbox`（站内消息）、`message/channels`（推送渠道）
- 顶部栏插槽：`header:right`（`MessageBell.vue` 未读角标与快捷抽屉）
