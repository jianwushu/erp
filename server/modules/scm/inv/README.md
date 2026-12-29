# `inv` 库存管理子域

隶属 `scm` 聚合模块（`DependsOn = ["core", "bill", "mdm"]`），是 ERP 全系统**唯一允许写入库存余额、成本与流水的核心子域**。所有采购入库/退料、销售出库/退货、生产领退料/完工入库、库内作业、调拨与盘盈盘亏均须在事务内调用 `inv/api.Service`（`Post` / `Reverse`）。

## 核心能力

- **库存核心引擎（`inv/api.Service`）**：
  - 过账与冲销：`Post`、`Reverse`、`ActiveLedgerBillIDs`（移动加权平均成本、不可变流水 `inv_ledger`）；
  - 预留与可用量：`Reserve`、`ReleaseReserve`、`QueryAvailable`（支持 `IncludeSupplyDemand: true` 附带预计入/出与预计可用量）、`QueryStockPick`、`GetAvgCost`；
  - 冻结与序列号池：`CheckFrozen`、`Freeze`、`Unfreeze`、`GetSerialPoolSummaries`、`ListSerialPoolValues`、`SyncSerialPool`、`CheckDuplicateSerialsAcrossLines`、`CheckDuplicateInboundBatches`（`inv_bill_serial` 支持 10w+ 级单据序列号分页导入、在库挑选、校验与过账）。
- **库内作业单据**：期初库存（`inv_init`，支持 `inv.init` 导入导出）、其他入库（`inv_other_in`）、其他出库（`inv_other_out`，支持无源手工建单及由领用申请单下推）、领用申请单（`inv_requisition`，覆盖个人领用/部门消耗/研发试制/设备维保/样品领用，接入 `workflow V2` 审批流与 BOTP 下推 `inv_other_out`）、库存调拨（`inv_transfer`，支持 `one_step` 一步原子调拨与 `two_step` 两步在途调拨）。
- **6 类盘点体系**：支持 `full / cycle / spot / moved / location / category`，支持盲盘（`blind_mode`）、冻结库存（`freeze_stock`）、一盘/复盘阈值判定与盘盈盘亏（`inv_count_diff`）过账自动解冻。
- **库存预警中心（`inv_alert_rule` / `inv_alert_log`）**：支持 `below_safety / below_min / above_max / near_expiry / expired / slow_moving` 6 类预警，未解除前按 `(warehouse_id, item_id, batch_id, alert_type)` 去重，恢复正常自动 `resolved`；注册租户级每日巡检 `inv.alert.scan`（`0 8 * * *`），并订阅 `inv.stock.changed` 进程内事件经异步队列实时增量检测数量类预警。
- **收发存汇总、对账与驾驶舱**：`/api/v1/inv/summary` 收发存汇总（金额列按 `erp:field:inv_cost` 脱敏）；注册 `bill` 对账检查器（I1/I2/I3/I8）、驾驶舱指标 `DashboardMetrics`、MDM 引用检查器及平台级每日全租户对账任务 `inv.reconcile.daily`（`0 2 * * *`）。

## 消息场景接入（可选）

经 `scm.New(...).WithMessageSender(platformMod.Sender())` 注入 `Sender` 后，自动注册 2 个消息场景（拆卸 `platform/message` 时退化为 `NoopSender`）：
- `inv.alert.digest`：库存预警巡检汇总（广播，`warn`）；
- `inv.alert.urgent`：紧急库存预警（断货/低于最低库存/批次已过期，`urgent`）。

## 人工执行 SQL

```powershell
psql "$DB_DSN" -f server/modules/scm/inv/sql/schema.sql
psql "$DB_DSN" -f server/modules/scm/inv/sql/tenant.sql   # 通过 tenant_enable + GORM 全局回调隔离
psql "$DB_DSN" -f server/modules/scm/inv/sql/seed.sql
```

- **数据表（26 张，全部租户隔离）**：
  - 核心/冻结/序列号池（9）：`inv_stock`、`inv_cost`、`inv_ledger`、`inv_reserve`、`inv_batch`、`inv_serial`、`inv_serial_trace`、`inv_bill_serial`、`inv_freeze`
  - 库内单据（10）：`inv_init` / `_item`、`inv_other_in` / `_item`、`inv_other_out` / `_item`（含来源追溯列 `src_type/src_id/src_line_id`）、`inv_transfer` / `_item`、`inv_requisition` / `_item`
  - 盘点体系（5）：`inv_count_plan`、`inv_count`、`inv_count_item`、`inv_count_diff`、`inv_count_diff_item`
  - 预警中心（2）：`inv_alert_rule`、`inv_alert_log`
- **菜单与字典**：11 个可见二级菜单 + 5 个库内单据隐藏编辑页（`/inv/{init,other-in,other-out,transfer,requisition}/edit`，菜单 ID `...30e1~30e5`），10 组库存字典（新增 `inv_requisition_purpose` 领用用途字典）。
- **升级说明**：`schema.sql` 末尾包含 `inv_requisition` / `inv_requisition_item` 建表及存量库 `inv_other_out_item` 来源列幂等增量升级（`ALTER TABLE ADD COLUMN IF NOT EXISTS`），并已清理旧 `serial_nos` 列。

## 业务参数（`bill_param`）

| 参数键 | 默认值 | 说明 |
|---|---|---|
| `inv.cost.scope` | `tenant` | 成本核算范围：`tenant`（全租户统一均价）或 `warehouse`（按仓库独立均价） |
| `inv.allow_negative` | `false` | 全局负库存开关；仓库级配置不得比全局更宽松（`global && warehouse`） |

## 权限码、路由、导入导出、MCP 与前端

- **权限码（共 48 个）**：`inv:{stock,ledger,reserve,batch,serial,summary}:list`、`inv:init:{list,add,edit,remove,audit,unaudit,import,export}`、`inv:other_in:*`、`inv:other_out:*`、`inv:requisition:{list,add,edit,remove,submit,unaudit,close,reopen,push}`、`inv:transfer:{...,receive}`、`inv:count:{list,add,edit,freeze,audit}`、`inv:alert:{list,manage,scan}`。
- **主要路由（`/api/v1/inv`）**：`/options*`、`/requisition-options`、`/requisitions*`、`/stocks*`、`/ledgers`、`/reserves`、`/batches`、`/serials*`、`/serial-pools/*`、`/init*`、`/other-in*`、`/other-out*`、`/transfers*`、`/count-plans*`、`/counts*`、`/count-diffs*`、`/summary`、`/alerts*`、`/alert-rules*`。
- **导入导出 Provider（1 个）**：`inv.init`（成本列按 `erp:field:inv_cost` 脱敏）。
- **MCP 工具（23 个，全部只读）**：`erp.inv.{stock_query,stock_detail,ledger_list,reserve_list,batch_list,serial_list,serial_trace,summary,init_list,init_get,other_in_list,other_in_get,other_out_list,other_out_get,requisition_list,requisition_get,transfer_list,transfer_get,count_plan_list,count_list,count_get,count_diff_list,count_diff_get}`。
- **前端（`web/src/modules/scm/inv`）**：视图 `stock`、`ledger`、`trace`、`init(+edit)`、`other-in(+edit)`、`other-out(+edit)`、`requisition(+edit)`、`transfer(+edit)`、`count`、`summary`、`alert`。
