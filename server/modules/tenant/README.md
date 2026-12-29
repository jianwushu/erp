# `tenant` 多租户隔离模块

通过「DDL 追加 `tenant_id` 列（自动回填默认平台租户）+ GORM 全局回调自动注入/过滤 `tenant_id`」实现业务无感多租户隔离。**不依赖 PostgreSQL RLS**，可直接使用常规数据库账号连接；业务模块与 `core` 的 Go 模型和 SQL 均无需感知 `tenant_id`。

## 核心能力

- **租户管理**（仅平台租户可访问）：租户分页查询、新增（事务内触发全部 `TenantInitHook` 初始化根部门/角色/管理员及模块预设）、修改、删除，记录联系人（`contact_name`/`contact_phone`）与套餐/过期时间。
- **租户套餐**（仅平台租户可访问）：按菜单 ID 集合定义套餐，提供只读下拉 `GET /api/v1/tenant/packages/options`，通过 `MenuFilter` 自动裁剪租户可见菜单与可分配权限。
- **自动租户隔离**：启动时从 `information_schema` 扫描当前 schema 下所有含 `tenant_id` 的表，在主库及开启 `rls` 的扩展库上注册 GORM `Create / Query / Update / Delete / Row` 回调；未绑定租户上下文且未显式调用 `tenant.AsPlatform(ctx)` 时直接拒绝（失败即安全）。
- **缓存与扩展点**：自动为缓存 Key 添加 `t:{tid}:` 前缀；替换内核 `DBScope`、`TenantRunner`、`CacheKeyer`、`IdentityResolver`，并注册 `Middleware`（Order `-100`）、`MenuFilter`、`MeExtender` 与 `Capability`（暴露 `loginMode`、`defaultCode`）。
- **双登录入口隔离**：
  - **普通租户入口**：前端 `/login` + 后端 `POST /api/v1/system/auth/login`；`GET /api/v1/tenant/public/options` 排除平台租户，且 `ResolveIdentity` 禁止普通入口登录 `PlatformTenantID`。
  - **平台管理入口**：前端 `/platform/auth/login`（无公开导航链接）+ 后端 `POST /api/v1/tenant/platform/auth/login`，固定解析 `PlatformTenantID` 并通过 `core/api.AuthService` 委托核心认证；退出登录、改密与 401 失效自动回跳对应入口。

## 模块装配与依赖

- **依赖**：`DependsOn = ["core"]`。
- **装配**：在 `server/modules/registry.go` 中已默认启用：
  ```go
  tenant.New(coreMod.API()).WithAuthAPI(coreMod.AuthAPI())
  ```
  其中 `coreMod.API()` 用于回填平台表审计人姓名，`coreMod.AuthAPI()` 用于平台入口登录委托。

## 配置参数（`config.yaml` 可选）

```yaml
tenant:
  login_mode: code      # code（默认）| domain
  default_code: ""      # 可选：login_mode=code 且未输入租户编码时的默认编码
```

## 人工执行 SQL

推荐使用 `go run ./cmd/dbinit -mode init` 自动按序执行全部模块的 `schema.sql → tenant.sql → seed.sql`。如需手工执行，先执行本模块表与种子，再执行各业务模块的 `tenant.sql`：

```powershell
psql "$DB_DSN" -f server/modules/tenant/sql/schema.sql
psql "$DB_DSN" -f server/modules/tenant/sql/seed.sql
# 依次为各租户表开启 tenant_enable(...)：
# core / platform / mcp / scheduler / workflow / erp/{bill,mdm,inv,pur,sal,mfg,qms} 的 sql/tenant.sql
```

- **平台表（2 张，无 `tenant_id`）**：`sys_tenant`、`sys_tenant_package`，并定义 PL/pgSQL 函数 `tenant_enable(p_table, p_default_tenant)`。
- **新建业务租户补齐共有预设**：可调用 `SELECT erp_seed_tenant_common_by_code('<tenant_code>');` 一键幂等复制系统编码规则、转换规则、业务参数与常用基础档案（详见 `server/scripts/tenant_seed/README.md`）。

## 权限码、路由与前端

- **权限码（共 8 个）**：`tenant:{list,add,edit,remove}`、`tenant:package:{list,add,edit,remove}`。
- **HTTP 路由（`/api/v1/tenant`）**：公开 `GET /public/options`、`POST /platform/auth/login`；平台专属鉴权 `/tenants` CRUD、`/packages` CRUD + `GET /packages/options`。
- **前端（`web/src/modules/tenant`）**：视图 `tenant/list`、`tenant/package`；插槽 `login:form-prepend`（`TenantLoginInput.vue`）、`header:right`（`TenantPackageBadge.vue`）；公开路由 `/platform/auth/login`（`PlatformLoginView.vue`）。

## 注意事项

- 通过 `pgdb.DB(ctx)` 的标准 GORM 查询/写入会自动处理 `tenant_id`；非 HTTP 场景使用 `tenant.Each / With / AsPlatform`；手写 `Raw` SQL 须自行处理租户条件。
- 一旦在生产数据上启用 `tenant` 模块，不支持移除。
