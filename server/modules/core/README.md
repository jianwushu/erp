# `core` 系统核心模块（必选最小底座）

提供系统最小 RBAC 权限管理、认证会话、组织字典、日志审计以及并入的通知公告子域（`internal/notice`），无前置模块依赖。

## 核心能力

- **认证与安全**：登录（图形验证码、失败重试锁定）、JWT Access/Refresh Token 轮换、退出、个人中心与密码修改，支持普通租户与平台管理双入口隔离（`core/api/auth.go`）。
- **组织与权限**：用户管理、角色管理（菜单权限 + 5 档数据权限）、菜单管理、部门管理（`ancestors uuid[]`）、聚合只读选项（`GET /api/v1/system/options`）。
- **基础支撑**：字典类型与字典数据、系统参数（`sys_config`）、登录日志、操作日志（`AsyncOperLogSink` 异步批量写库）、在线用户与强制下线。
- **通知公告子域（`internal/notice`）**：原独立 `notice` 模块已并入 `core`，路由前缀 `/api/v1/notice/*`，前端挂载在 `web/src/modules/system/views/notice/` 及首页 `dashboard:cards` 插槽（`LatestNoticeCard.vue`）。

## 模块装配与对外契约

- 在 `server/modules/registry.go` 中注册 `coreMod := core.New()`。
- **对外契约（`server/modules/core/api`）**：
  - `coreMod.API()` → `coreapi.Service`（`UserDirectory` 别名）：提供 `ResolveRoleUsers`、`ListUserIDsByPerms`、`UserIdentities`、`UserNames` 及常量 `RoleCodeSuperAdmin`。
  - `coreMod.AuthAPI()` → `coreapi.AuthService`：提供 `LoginWithEntry` 与 `LoginEntry`（`LoginEntryTenant` / `LoginEntryPlatform`），供 `tenant` 等模块实现登录入口隔离。
- **内核扩展注册**：注册 `SessionValidator`、`PrincipalLoader`、`ScopeLoader`、`OperLogSink` 及 `TenantInitHook`（新租户初始化根部门/内置角色/管理员）。

## 人工执行 SQL

```powershell
psql "$DB_DSN" -f server/modules/core/sql/schema.sql
psql "$DB_DSN" -f server/modules/core/sql/seed.sql
# 启用 tenant 模块时执行：
psql "$DB_DSN" -f server/modules/core/sql/tenant.sql
```

- **数据表（13 张）**：`sys_dept`、`sys_user`、`sys_role`、`sys_menu`、`sys_user_role`、`sys_role_menu`、`sys_role_dept`、`sys_dict_type`、`sys_dict_data`、`sys_config`、`sys_login_log`、`sys_oper_log`、`notice_item`。其中除全局共享的 `sys_menu` / `sys_dict_type` / `sys_dict_data` 外，其余 10 张表均由 `tenant.sql` 开启租户隔离。
- 默认平台超级管理员：`admin` / `Admin@123`（首次登录后请立即修改）。

## 运行时系统参数（`sys_config`）

本模块无独立 `config.yaml` 配置段（`server`/`database`/`redis`/`auth`/`i18n`/`log` 由内核读取），运行时从 `sys_config` 读取以下内置参数：

| 参数键 | 说明 |
|---|---|
| `sys.captcha.enabled` | 是否启用登录图形验证码 |
| `sys.user.initPassword` | 重置/新建用户默认初始密码 |
| `sys.login.maxRetry` | 登录失败最大重试次数 |
| `sys.login.lockMinutes` | 失败锁定分钟数 |

## 权限码、路由与 MCP 工具

- **权限码（共 33 个）**：`system:user:{list,add,edit,remove,resetPwd}`、`system:role:{list,add,edit,remove}`、`system:menu:{list,add,edit,remove}`、`system:dept:{list,add,edit,remove}`、`system:dict:{list,add,edit,remove}`、`system:config:{list,add,edit,remove}`、`system:online:{list,forceLogout}`、`system:log:list`、`notice:{list,add,edit,remove}`。
- **HTTP 路由**：公开 `/api/v1/system/auth/{captcha,login,refresh}`；鉴权 `/api/v1/system/{auth/logout,auth/me,profile,options,users,roles,menus,depts,dict/types,dict/data,configs,online,logs/login,logs/oper}` 及 `/api/v1/notice/*`（含无需按钮权限的 `GET /notice/latest`）。
- **MCP 工具（5 个）**：`system_users_list`、`system_depts_tree`、`system_dicts_get`、`notice_list`、`notice_create`。
- **前端视图（`web/src/modules/system`）**：`system/{user,role,menu,dept,dict,config,online,log}` 与 `notice/index`。
