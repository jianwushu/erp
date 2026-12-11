# PostgreSQL 18 数据库脚本说明

本目录包含通用型多租户 ERP 的完整 PostgreSQL 18 建表与初始化脚本。

## 设计约定
- **数据库版本**：PostgreSQL 18+（原生使用 `uuidv7()`、`UUID`、`JSONB`、`TIMESTAMPTZ`、`NUMERIC` 与部分唯一索引）
- **无物理外键**：关联由应用层事务维护，所有高频关联列与 `(tenant_id, ...)` 组合均已建索引
- **软删除唯一性**：所有业务唯一编码均采用 `WHERE deleted_at IS NULL` 部分唯一索引
- **两套模式同结构**：共享库模式（`shared`）与独立库模式（`dedicated`）使用 **100% 相同的 `tenant/` 脚本**

## 执行顺序（数据库：`postgres`，模式：`erp`）

> 所有脚本顶部已内置 `CREATE SCHEMA IF NOT EXISTS erp; SET search_path TO erp, public;`，直接连接 `postgres` 库执行即可自动建表到 `erp` 模式。

### 1. 平台控制面库（Platform DB）
```bash
psql -U postgres -d postgres -f sql/platform/001_platform_init.sql
```

### 2. 租户业务库（共享库或每个独立租户库）
按文件名顺序执行：
```bash
psql -U postgres -d postgres -f sql/tenant/001_sys_rbac.sql
psql -U postgres -d postgres -f sql/tenant/002_scm_master.sql
psql -U postgres -d postgres -f sql/tenant/003_scm_inventory.sql
psql -U postgres -d postgres -f sql/tenant/004_scm_purchase.sql
psql -U postgres -d postgres -f sql/tenant/005_scm_sales.sql
psql -U postgres -d postgres -f sql/tenant/006_scm_production.sql
# 开发/演示环境导入默认租户种子数据（默认租户编码: demo，管理员: admin / admin123）
psql -U postgres -d postgres -f sql/tenant/099_tenant_seed.sql
```
