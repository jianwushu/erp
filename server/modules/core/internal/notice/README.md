# notice 子域（通知公告，已并入 core）

原独立 `notice` 模块已并入 `core`，作为内核内部子包 `server/modules/core/internal/notice` 装配，路由（`/notice/*`）、权限码、表名与菜单均保持不变。

本子域沿用新增业务模块的标准结构，可作为新模块的样板参考：
- `perms.go`：权限码唯一声明
- `model.go`：`pgdb.BaseModel` + 乐观锁 `version`
- `service.go`：`pgdb.DB(ctx)` + 乐观锁更新
- `handler.go`：标准分页与 CRUD
- `module.go`：内部子模块，由 `core.Module` 在 `Setup` / `Routes` 中装配
- SQL 已合并至 `server/modules/core/sql/{schema,seed,tenant}.sql`

## 人工执行的 SQL

```bash
psql "$BA_DATABASE_DSN" -f server/modules/core/sql/schema.sql
psql "$BA_DATABASE_DSN" -f server/modules/core/sql/seed.sql
# 租户系统再执行：
# psql "$BA_DATABASE_DSN" -f server/modules/core/sql/tenant.sql
```

## 移除步骤

1. 从 `server/modules/registry.go` 删除 `notice.New()` 并重新编译；
2. 菜单自动隐藏，数据表保留；如需彻底清理，手动执行：
   ```sql
   DROP TABLE IF EXISTS notice_item;
   DELETE FROM sys_role_menu WHERE menu_id IN (SELECT id FROM sys_menu WHERE module = 'core' AND perms LIKE 'notice:%');
   DELETE FROM sys_menu WHERE module = 'core' AND perms LIKE 'notice:%';
   DELETE FROM sys_dict_data WHERE dict_code IN ('notice_type');
   DELETE FROM sys_dict_type WHERE code IN ('notice_type');
   ```
