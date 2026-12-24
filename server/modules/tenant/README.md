# tenant 模块（多租户隔离）

通过「DDL 加 `tenant_id` 列（自动回填默认平台租户值）+ GORM 全局回调自动注入/过滤 `tenant_id`」实现租户隔离。**不依赖 PostgreSQL RLS，可直接使用 `postgres` 等任意数据库账号连接**；业务模块与 `core` 的 Go 模型和 SQL 均无需感知 `tenant_id`。

## 功能清单

- **租户管理**（仅平台租户可访问）：租户分页查询、新增（事务内自动调用所有 `TenantInitHook` 初始化根部门/角色/管理员账号）、修改、删除。
- **租户套餐**（仅平台租户可访问）：按菜单 ID 集合定义套餐，通过 `MenuFilter` 自动裁剪租户可见菜单与可分配角色菜单。
- **自动隔离**：启动时从 `information_schema` 自动扫描当前 schema 下所有包含 `tenant_id` 的表（涵盖 `core` 与全部业务表），在 GORM `Create / Query / Update / Delete / Row` 阶段自动注入和校验 `tenant_id`；未设置租户上下文且未显式调用 `tenant.AsPlatform(ctx)` 时直接报错（失败即安全）。
- **缓存与登录**：缓存 Key 自动加 `t:{tid}:` 前缀；支持 `code`（登录页下拉选择普通租户，默认）与 `domain`（按访问域名识别）两种租户登录模式。
- **双登录入口隔离**：
  - 普通租户入口：前端 `/login` + 后端 `POST /api/v1/system/auth/login`；`/tenant/public/options` 排除平台租户，且 `ResolveIdentity` 禁止普通入口登录 `PlatformTenantID`。
  - 平台管理入口：前端 `/platform/auth/login`（无公开导航链接）+ 后端 `POST /api/v1/tenant/platform/auth/login`，固定解析 `PlatformTenantID` 并通过 `core/api.AuthService` 委托核心认证；退出登录、修改密码与 401 失效回跳按当前登录入口自动回到对应登录页。
  - 底座定制说明：`core` 新增 `core/api/auth.go`（`LoginEntry` 上下文标识与 `AuthService`），前端 `kernel/http`、`kernel/stores/auth`、`kernel/router` 配合记录登录入口用于退出与 401 回跳。

## 配置参数（`config.yaml`）

```yaml
tenant:
  login_mode: code      # code（默认）| domain
  default_code: ""      # 可选：login_mode=code 且未输入租户编码时的默认编码（如 platform）
```

## 启用步骤

1. 确保各模块的 `schema.sql` 与 `seed.sql` 已执行（先跑或后跑均可，不挑顺序）。
2. 执行 `tenant` 模块 SQL 及各模块的 `tenant.sql`（自动为所有租户表/业务表新增 `tenant_id` 列，并将已有数据回填为默认平台租户 `00000000-0000-7000-8000-000000000001`）：
   ```bash
   psql "$BA_DATABASE_DSN" -f server/modules/tenant/sql/schema.sql
   psql "$BA_DATABASE_DSN" -f server/modules/tenant/sql/seed.sql
   psql "$BA_DATABASE_DSN" -f server/modules/core/sql/tenant.sql
   psql "$BA_DATABASE_DSN" -f server/modules/platform/sql/tenant.sql
   psql "$BA_DATABASE_DSN" -f server/modules/mcp/sql/tenant.sql
   ```
3. 在 `server/modules/registry.go` 中取消 `tenant.New()` 注释并重新编译。
4. 执行 `go run ./cmd/server --check` 确认表、`tenant_id` 列与权限码全部通过后启动。

## 注意事项

- 通过 `pgdb.DB(ctx)` 的标准 GORM 查询/写入会自动带上 `tenant_id`；若业务中手写绕过 GORM 查询构建器的 `db.Raw(...)`，需自行处理 `tenant_id` 条件。
- 一旦在生产数据上启用 `tenant` 模块，不支持移除。
