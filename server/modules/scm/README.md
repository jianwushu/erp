# `scm` 供应链聚合模块（`inv` / `pur` / `sal` / `mfg`）

`scm` 是 ERP 供应链唯一一级业务模块，实现 `boot.SubModules()`，按 `inv → pur → sal → mfg` 顺序装配四个子域（外部依赖并集 `DependsOn = ["core", "bill", "mdm", "platform"]`）：

| 子域 | 路径 | 路由前缀 | 表数量 | 核心职责 |
|---|---|---|---|---|
| `inv` | [`inv/`](inv/README.md) | `/api/v1/inv/*` | 26 | 库存唯一写核心（过账/冲销/预留/成本/序列号池）、领用申请与库内单据、盘点、预警、收发存、每日对账 |
| `pur` | [`pur/`](pur/README.md) | `/api/v1/pur/*` | 22 | 采购价目与变更、申请/询价/报价/比价定标、订单与变更、收料（含零散采购收口）、入库/退料/发运、分析 |
| `sal` | [`sal/`](sal/README.md) | `/api/v1/sal/*` | 15 | 销售价目与变更、报价、订单与变更（毛利监控与锁库）、出库/发运/退货、分析 |
| `mfg` | [`mfg/`](mfg/README.md) | `/api/v1/mfg/*` | 13 | 生产订单（BOM 展开/下达预扣/替代料/缺料补料/结案核算）、订单变更、领料/退料/完工入库、工单下推 MES |

## 架构约定与装配

- **装配方式**（`server/modules/registry.go`）：
  ```go
  scmMod := scm.New(mdmMod.API(), billMod.API(), platformMod.Registry()).WithMessageSender(platformMod.Sender())
  ```
  - `WithMessageSender(...)` 将消息中心 `Sender` 透传给 `inv` 子域（用于库存预警推送，拆卸 `platform/message` 时自动退化为 `NoopSender`）；
  - `scmMod.PurAPI()` 对外暴露 `pur/api.Service`，供 `qms` 等外部模块注册采购入库质检守卫与拉取入库单选项。
- **分层与依赖方向**：四子域各自维护 `api/ model/ internal/service internal/handler internal/impexp locales/ sql/ perms.go`；跨子域仅允许 import 对方 `api` 包（`pur → inv/api`、`sal → inv/api + pur/api`、`mfg → inv/api + pur/api`），不存在顶层 `scm/api/` 或聚合 `scm/sql/` 目录。
- **前端模块（`web/src/modules/scm`）**：单一前端模块 `defineModule({ name: 'scm', backend: 'scm' })` 统一注册四域视图与语言命名空间（`inv.* / pur.* / sal.* / mfg.*`），提供公共组件 `BatchSerialInput`、`LineChangeDrawer`、`SerialManagerDialog`、`StockPickerDialog` 及公共 composables；采购发运与销售发运在菜单上统一归并至一级目录「物流管理（`/logistics/*`）」。

## 人工执行 SQL 顺序

各子域 SQL 独立维护于 `server/modules/scm/{inv,pur,sal,mfg}/sql/`（共 74 张租户表），推荐使用 `go run ./cmd/dbinit -mode init` 一键初始化；手工执行须按 `inv → pur → sal → mfg` 顺序：

```powershell
# 1. 建表（schema.sql）
psql "$DB_DSN" -f server/modules/scm/inv/sql/schema.sql
psql "$DB_DSN" -f server/modules/scm/pur/sql/schema.sql
psql "$DB_DSN" -f server/modules/scm/sal/sql/schema.sql
psql "$DB_DSN" -f server/modules/scm/mfg/sql/schema.sql

# 2. 多租户隔离（tenant.sql）
psql "$DB_DSN" -f server/modules/scm/inv/sql/tenant.sql
psql "$DB_DSN" -f server/modules/scm/pur/sql/tenant.sql
psql "$DB_DSN" -f server/modules/scm/sal/sql/tenant.sql
psql "$DB_DSN" -f server/modules/scm/mfg/sql/tenant.sql

# 3. 菜单、权限与字典（seed.sql）
psql "$DB_DSN" -f server/modules/scm/inv/sql/seed.sql
psql "$DB_DSN" -f server/modules/scm/pur/sql/seed.sql
psql "$DB_DSN" -f server/modules/scm/sal/sql/seed.sql
psql "$DB_DSN" -f server/modules/scm/mfg/sql/seed.sql
```
