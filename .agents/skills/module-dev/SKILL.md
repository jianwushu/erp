---
name: module-dev
description: 在 base-admin 底座中新增或扩充业务模块的完整步骤、目录约定与验收清单（以 platform/message 模块为标准样板）。当需要新建业务模块、补充模块表结构、菜单权限或对应前端页面时使用。
---

# 新增业务模块指南（base-admin）

动手前必须先读项目根目录的 `AGENTS.md`，并参考样板模块：
- 后端样板：`server/modules/platform/message/`（单实体小模块也可参考已并入 core 的 `server/modules/core/internal/notice/`）
- 前端样板：`web/src/modules/platform/`（含 `views/`、`components/`、`api/`、`locales/`）

## 1. 后端步骤（`server/modules/<name>/`）

1. **建表与种子 SQL（严禁 AutoMigrate）**
   - `sql/schema.sql`：建表 DDL。主键 `uuid`，软删除唯一索引必须带 `WHERE deleted_at IS NULL`，**严禁出现 `tenant_id`**。**每个字段（含 `created_by`/`created_at`/`updated_by`/`updated_at`/`deleted_at`）都必须写 `COMMENT ON COLUMN` 备注**，枚举/状态列注明取值（如 `1启用 0停用`）；旧库 `ALTER TABLE ADD COLUMN IF NOT EXISTS` 的备注放在 `ALTER` 之后；`tenant_id` 由 `tenant_enable()` 自动补备注。
   - `sql/seed.sql`：向 `sys_menu` 写入菜单与按钮权限（`module = '<name>'`，`ON CONFLICT (id) DO NOTHING`），向 `sys_dict_type`/`sys_dict_data` 写入业务枚举字典。
   - `sql/tenant.sql`：需要按租户隔离的表调用 `SELECT tenant_enable('<table_name>');`，并将唯一索引改为 `(tenant_id, ...)`。
2. **权限声明 `perms.go`**
   - 集中声明 `authz.Perm` 变量，并实现 `Perms() []authz.Perm`。
   - 路由注册必须用 `r.Perm(PermXxx)` 引用变量，禁止手写字符串。
3. **目录组织与代码分层**
   - 小模块（1~2 个实体，如 `platform/message`）：扁平文件 `model.go` / `service.go` / `handler.go` + `locales/{zh-CN,en-US}.yaml`。
   - 大模块（3 个及以上功能域，如 `core`）：采用 `api/` + `model/`（按实体拆文件）+ `internal/{service,handler}/`（按功能域拆文件，同包零循环依赖）+ `locales/{zh-CN,en-US}/<domain>.yaml`。
   - 模型嵌入 `pgdb.BaseModel`（应用侧 UUIDv7 + 审计字段 + 软删除）；多人并发编辑表加 `Version int` 乐观锁。
   - 数据库访问一律走 `pgdb.DB(ctx)`（多数据源显式用 `pgdb.DBOf` / `pgdb.Use`），事务用 `k.Tx.InTx(ctx, fn)`。
   - 业务错误优先用 `httpx.BadRequestKey("<mod>.<key>")` 等 i18n 构造函数，并在单测中调用 `i18n.ValidateParity` 校验双语 Key 对齐。
   - 需要数据权限过滤的查询，显式调用 `authz.DataScope(ctx, db, authz.ScopeCols{...})`。
   - 跨模块交互只通过对方 `api` 子包或 `k.Ext` 扩展点，禁止访问对方内部包或表。
4. **模块装配 `module.go` 与注册**
   - 实现 `boot.Module`、`boot.Dependent`（依赖 `core`）、`boot.SchemaDeclarer`、`boot.PermDeclarer`。
   - 在 `server/modules/registry.go` 的 `All()` 中加入 `<name>.New()`。
   - 补充 `seed_consistency_test.go` 校验 `perms.go` 与 `seed.sql` 一致。
5. **模块说明 `README.md` 与文档同步**
   - 写明需人工执行的 SQL、模块配置/业务参数、核心能力与移除方式；新增或修改模块能力时同步更新对应模块 `README.md`，涉及模块清单或全局架构变更时同步更新根目录 `README.md`。

## 2. 前端步骤（`web/src/modules/<name>/`）

1. `api/`：通过 `@/kernel/http` 的 `request<T>` 封装接口并经 `api/index.ts` 统一聚合导出。
2. `views/*.vue`：
   - **优先参考现有同类页面设计**，保持 UI 风格与交互一致，复用 `web/src/kit`（`ListPageLayout`、`useColumnConfig`、`AuditColumns` 等）与 `web/src/erp-kit`（单据页组件、`ImpExpDialog`、价税/权限 hooks 等）既有公共能力，除明确个性化需求外不得重复造轮子；
   - 分页列表用 `useTable`；
   - 按钮用 `v-perm="'<name>:add'"`；
   - 枚举展示用 `<DictTag code="..." :value="..." />` / `useDict(...)`。
3. `index.ts`：使用 `defineModule` 导出清单，`views` 的 key 必须与 `seed.sql` 中 `sys_menu.component` 完全一致；如需向登录页/顶栏/首页注入 UI，使用 `slots`。

## 3. 验收命令

```powershell
# 后端
cd server
go build ./...
go vet ./...
go test ./...
go run ./cmd/server --check

# 前端
cd web
pnpm typecheck
pnpm build
```
