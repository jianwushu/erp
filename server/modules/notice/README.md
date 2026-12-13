# notice 模块（通知公告 / 二开标准样板）

本模块演示新增业务模块的标准结构：
- `perms.go`：权限码唯一声明
- `model.go`：`pgdb.BaseModel` + 乐观锁 `version`
- `service.go`：`pgdb.DB(ctx)` + 乐观锁更新
- `handler.go`：标准分页与 CRUD
- `module.go`：实现 `boot.Module`、`boot.Dependent`、`boot.SchemaDeclarer`、`boot.PermDeclarer`
- `sql/schema.sql`、`sql/seed.sql`、`sql/tenant.sql`

## 启用步骤

1. 在 `server/modules/registry.go` 中注册 `notice.New()`
2. 人工执行 SQL：
   ```bash
   psql "$BA_DATABASE_DSN" -f server/modules/notice/sql/schema.sql
   psql "$BA_DATABASE_DSN" -f server/modules/notice/sql/seed.sql
   # 租户系统再执行：
   # psql "$BA_DATABASE_DSN" -f server/modules/notice/sql/tenant.sql
   ```
3. 执行 `go run ./cmd/server --check` 验证通过后启动。

## 移除步骤

1. 从 `server/modules/registry.go` 删除 `notice.New()` 并重新编译；
2. 菜单自动隐藏，数据表保留；如需彻底清理，手动执行：
   ```sql
   DROP TABLE IF EXISTS notice_item;
   DELETE FROM sys_role_menu WHERE menu_id IN (SELECT id FROM sys_menu WHERE module = 'notice');
   DELETE FROM sys_menu WHERE module = 'notice';
   DELETE FROM sys_dict_data WHERE dict_code IN ('notice_type', 'notice_status');
   DELETE FROM sys_dict_type WHERE code IN ('notice_type', 'notice_status');
   ```
