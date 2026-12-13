# core 模块（必选最小底座）

提供系统最小 RBAC 权限管理与基础支撑能力：
- 认证与安全：登录（含图形验证码、失败锁定）、Refresh Token 轮换、退出、个人中心
- 组织与权限：用户管理、角色管理（菜单权限 + 5 档数据权限）、菜单管理、部门管理（`ancestors uuid[]`）
- 基础支撑：字典管理、参数设置、登录日志、操作日志（异步批量写库）、在线用户与强退

## 人工执行 SQL

```bash
psql "$BA_DATABASE_DSN" -f server/modules/core/sql/schema.sql
psql "$BA_DATABASE_DSN" -f server/modules/core/sql/seed.sql
# 租户系统在注册 tenant 模块后需额外执行：
# psql "$BA_DATABASE_DSN" -f server/modules/core/sql/tenant.sql
```

默认超级管理员：`admin` / `Admin@123`（请首次登录后立即修改）。
