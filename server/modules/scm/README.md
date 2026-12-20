# `scm` 供应链模块（合并 `inv` / `pur` / `sal` / `mfg`）

`scm` 是 ERP 供应链唯一业务模块，统一装配四个业务域：

```text
server/modules/scm/
├── module.go          # 根模块：Name=scm，聚合 Perms/Schema/Routes/Setup
├── inv/               # 库存域：/api/v1/inv/*（表前缀 inv_，权限码 inv:*，含 sql/）
├── pur/               # 采购域：/api/v1/pur/*（表前缀 pur_，权限码 pur:*，含 sql/）
├── sal/               # 销售域：/api/v1/sal/*（表前缀 sal_，权限码 sal:*，含 sql/）
└── mfg/               # 生产域：/api/v1/mfg/*（表前缀 mfg_，权限码 mfg:*，含 sql/）
```

约定：

- 四个子域仍各自保留 `api/ model/ internal/service internal/handler internal/impexp locales/ sql/ perms.go` 分层；跨子域只允许 import 对方 `api` 包（`pur → inv/api`、`sal → inv/api + pur/api`、`mfg → inv/api + pur/api`）。
- **不再维护 `scm/sql/{schema,seed,tenant}.sql` 聚合脚本**，各子域 `scm/{inv,pur,sal,mfg}/sql/` 为唯一事实来源，`cmd/dbinit` 按 `inv → pur → sal → mfg` 顺序直接执行各子域脚本。
- 对外 HTTP 路由前缀、数据库表名、权限码与前端菜单 `component` 保持兼容，无需修改既有调用方。
- 前端对应单一模块 `web/src/modules/scm/`，通过 `index.ts` 统一注册四域视图，语言命名空间仍保留 `inv.* / pur.* / sal.* / mfg.*`。

## 人工执行 SQL 顺序

按 `inv → pur → sal → mfg` 依次执行各子域脚本（推荐使用 `go run ./cmd/dbinit -mode init`）：

```powershell
# 1. 建表（schema.sql）
psql $DSN -f server/modules/scm/inv/sql/schema.sql
psql $DSN -f server/modules/scm/pur/sql/schema.sql
psql $DSN -f server/modules/scm/sal/sql/schema.sql
psql $DSN -f server/modules/scm/mfg/sql/schema.sql

# 2. 多租户隔离（tenant.sql）
psql $DSN -f server/modules/scm/inv/sql/tenant.sql
psql $DSN -f server/modules/scm/pur/sql/tenant.sql
psql $DSN -f server/modules/scm/sal/sql/tenant.sql
psql $DSN -f server/modules/scm/mfg/sql/tenant.sql

# 3. 种子数据（seed.sql）
psql $DSN -f server/modules/scm/inv/sql/seed.sql
psql $DSN -f server/modules/scm/pur/sql/seed.sql
psql $DSN -f server/modules/scm/sal/sql/seed.sql
psql $DSN -f server/modules/scm/mfg/sql/seed.sql
```

## 销售域对齐采购方案（2026-12-15）

- 销售价目表 / 报价单 / 订单 / 订单变更单 / 出库单 / 退货单全部注册 `bill.BillTypeSpec`，提交、直审、反审核统一由 `bill` 引擎驱动（审批流同步回调 + `bill_doc_log` + `bill_link` 反写）。
- 新增提交审批接口与权限：`sal:price_list:submit`、`sal:quotation:submit`、`sal:order:submit`、`sal:order_change:submit`。
- 销售价目表移除反审核（`sal:price_list:unaudit`），新增手动截止 `POST /sal/price-lists/:id/close`（`sal:price_list:close`）；到期替换请新建下期价目表并截止旧表。
- 销售订单审核时固化预估成本/毛利快照（库存均价回退物料标准成本/参考采购价），列表返回 `changed / lastChangeBillNo / lastChangeType`，订单行返回 `changeStatus / changeCount`。
- 新增 `GET /sal/line-changes?srcType=sal_order&srcLineId=` 行级变更下钻（复用 `sal:order_change:list`，价格按 `erp:field:sal_price` 脱敏）。
- 新增 `GET /sal/org-options` 部门/人员下拉，供销售部门与销售员选择。
