# `notice` 子域（通知公告，已并入 `core`）

原独立 `notice` 模块已并入 `core`，作为内核内部子包 `server/modules/core/internal/notice` 由 `core.Module` 自动装配，路由（`/api/v1/notice/*`）、权限码（`notice:{list,add,edit,remove}`）、数据表（`notice_item`）、MCP 工具（`notice_list`、`notice_create`）与前端视图（`web/src/modules/system/views/notice/index.vue`、`LatestNoticeCard.vue`）均保持兼容。

## 目录结构（单实体轻量模块样板）

- `perms.go`：权限码唯一声明
- `model.go`：`pgdb.BaseModel` + 乐观锁 `version`
- `service.go`：`pgdb.DB(ctx)` + 乐观锁更新
- `handler.go`：标准分页与 CRUD（含 `GET /notice/latest`）
- `module.go`：内部子模块，由 `core.Module` 在 `Setup` / `Routes` 中装配
- SQL 已合并至 `server/modules/core/sql/{schema,seed,tenant}.sql`

## 人工执行 SQL

随 `core` 模块统一执行：

```powershell
psql "$DB_DSN" -f server/modules/core/sql/schema.sql
psql "$DB_DSN" -f server/modules/core/sql/seed.sql
# 启用 tenant 模块时执行：
psql "$DB_DSN" -f server/modules/core/sql/tenant.sql
```

## 停用或清理方式

`notice` 已并入 `core`，不在 `server/modules/registry.go` 单独注册。如不需要通知公告功能，可在角色菜单权限中取消授权或在 `core/module.go` 中移除 `notice` 子域装配；如需彻底清理表与种子数据，人工执行：

```sql
DROP TABLE IF EXISTS notice_item;
DELETE FROM sys_role_menu WHERE menu_id IN (SELECT id FROM sys_menu WHERE module = 'core' AND perms LIKE 'notice:%');
DELETE FROM sys_menu WHERE module = 'core' AND (perms LIKE 'notice:%' OR component = 'notice/index');
DELETE FROM sys_dict_data WHERE dict_code = 'notice_type';
DELETE FROM sys_dict_type WHERE code = 'notice_type';
```
