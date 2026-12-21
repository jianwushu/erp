# `inv` 库存管理模块

`inv` 是 ERP 全系统**唯一允许写入库存余额、成本与流水的核心模块**。所有采购入库、销售出库、生产领退料、完工入库、库内作业单据、调拨、盘盈盘亏均须在事务内调用 `inv/api.Service`（`Post` / `Reverse`）。

## 人工执行的 SQL

按以下顺序人工执行（禁止 AutoMigrate）：

1. `server/modules/inv/sql/schema.sql`（24 张表 DDL：核心 8 表 + 库内单据 8 表 + 盘点体系 5 表 + 预警 2 表 + 月结快照 1 表）
2. `server/modules/inv/sql/seed.sql`（11 个二级菜单、全部按钮权限码与 7 组库存字典，可重复执行）
3. `server/modules/inv/sql/tenant.sql`（启用多租户时执行，为全部 24 张表注入 RLS 策略与 `tenant_id`）

> 已有数据库升级：
> - `schema.sql` 末尾新增单据序列号池表 `inv_bill_serial`（及 `tenant.sql` 中对应的 `tenant_enable('inv_bill_serial')` 与唯一索引），并为 `inv_init_item / inv_other_in_item / inv_other_out_item / inv_transfer_item / inv_count_item / inv_count_diff_item` 增量增加 `serial_pool_id / serial_count`，用于大批量序列号（10w+）暂存、分页查询与批量过账，需人工执行；
> - `schema.sql` 中包含 `ALTER TABLE inv_count_item / inv_count_diff_item ADD COLUMN IF NOT EXISTS serial_nos`，用于盘点与盘盈盘亏明细支持序列号录入，需人工执行（平台不做自动迁移）。

## 模块装配与可选注入

`inv.New(mdmSvc, billSvc, opts...)` 保持向后兼容，支持通过可选选项注入通用能力：

```go
invMod := inv.New(
    mdmMod.API(),
    billMod.API(),
    inv.WithImpExp(impexpMod.API()),       // 可选：注册 inv.init 期初库存导入导出 Provider
    inv.WithMessageSender(msgMod.API()),   // 可选：预警巡检自动推送站内信
)
```

## 业务参数（`bill_param`）

| 参数键 | 默认值 | 说明 |
|---|---|---|
| `inv.cost.scope` | `tenant` | 成本核算范围：`tenant`（全租户统一均价）或 `warehouse`（按仓库独立均价） |
| `inv.allow_negative` | `false` | 全局负库存开关；仓库级配置不得比全局更宽松（`global && warehouse`） |

## 功能清单

- **核心库存引擎（`inv/api`）**：`Post` / `Reverse` / `Reserve` / `ReleaseReserve` / `QueryAvailable` / `RegisterSupplyDemand` / `ListSupplyDemand` / `CheckFrozen` / `Freeze` / `Unfreeze` / `GetAvgCost`。
- **库内作业单据**：期初库存单（`inv_init`，支持 `inv.init` Excel 导入导出）、其他入库单（`inv_other_in`）、其他出库单（`inv_other_out`）、调拨单（`inv_transfer`，支持 `one_step` 一步原子调拨与 `two_step` 两步在途调拨）。内置 `inv.docs` 供需提供者将待审单据与两步在途单纳入供需推演。
- **6 类盘点体系**：支持 `full` / `cycle` / `spot` / `moved` / `location` / `category`，支持盲盘（`blind_mode`）、冻结库存（`freeze_stock`）、一盘/复盘阈值判定与盘盈盘亏过账自动解冻。
- **多维度预警中心**：支持 `below_safety` / `below_rop` / `above_max` / `near_expiry` / `expired` / `slow_moving`，未解除前按 `(warehouse_id, item_id, alert_type)` 去重，恢复正常自动 `resolved`，并向 `scheduler` 注册每日任务 `inv.alert.scan`。
- **供需推演、收发存汇总与月结关账**：实时库存增强 `expectedInQty`/`expectedOutQty`/`projectedAvailableQty`，`/supply-demand` 逐笔明细，`/projection` 未来 N 天结余曲线与跌破预警，`/summary` 收发存汇总（金额列按 `erp:field:inv_cost` 脱敏），`/period-close` 校验无待审单据并生成 `inv_period_balance` 快照。

## 库存单据隐藏菜单路由（`seed.sql` 第 3 段）

期初库存、其他入库、其他出库、库存调拨 4 类单据的新建、编辑、查看统一改为隐藏菜单专属页（`/inv/<doc>/edit`，无 `id` 为新建、`?id=xxx` 为编辑、`?id=xxx&mode=view` 为只读查看），隐藏菜单 ID 段 `00000000-0000-7000-8000-0000000030e1` ~ `30e4`。已有库升级请重新执行 `server/modules/scm/inv/sql/seed.sql`（幂等插入隐藏菜单并自动按租户复制授权给已拥有对应列表菜单的角色）。
