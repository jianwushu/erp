# `mfg` 生产管理子域

隶属 `scm` 聚合模块（`DependsOn = ["core", "bill", "mdm", "inv", "pur", "platform"]`），提供生产订单（MO）、生产订单变更、生产领料、生产退料、完工入库及用料缺料人工补料闭环（共 11 张租户表）。

## 核心能力

- **生产订单（`mfg_order` / `mfg_order_bom`）**：
  - 支持 BOM 展开、提交审批/直审/反审核（已接入 `bill.RegisterBillType`）；反审核仅允许未开工/未完工/未结案、无领料且无下游领退入库单的工单，自动释放库存预扣并回到草稿；
  - 支持下达预扣（`partial` 部分预扣 / `strict` 严格预扣）、反下达（`POST /mfg/orders/:id/unrelease`）、缺料再预扣（`re-reserve`）、替代料检测与一键替换（`substitutes / substitute`）、齐套领料建议（`GET /mfg/orders/:id/kit-pick-suggest`）及工单结案成本核算；
  - 列表与详情实时返回每行用料可用库存（`stockLines` / `boms[].availableQty`），草稿态即可判断齐套准备情况（`kitting_rate` / `shortage_count` 仅保留存量兼容列）。
- **缺料人工补料（`mfg_shortage_log`）**：
  - 缺料明细内嵌在生产订单详情的用料明细中（原独立「缺料跟踪」页已下线，下达不再自动建请购）；
  - 外购/委外件调用 `POST /mfg/orders/:id/trigger-shortage-pr`（支持勾选多行 `orderBomIds` 单工单合并生成一张采购申请草稿，保留行级 `SrcLineID` 并按行累加 `pr_qty` 防重复）；自制件调用 `POST /mfg/orders/:id/shortage-mo` 生成下级生产订单草稿；`relatedDocs` 实时校验关联单据是否有效（删除/作废/关闭后自动恢复待安排缺口）。
- **生产订单变更单（`mfg_order_change` / `_item`）**：支持修改计划量、交期与 BOM 用料行，直审生效（`POST /mfg/order-changes/:id/audit`，无反审核）。
- **执行单据（领料 `mfg_pick` / 退料 `mfg_return` / 完工入库 `mfg_receipt`）**：
  - 层层下推（同事务建单并写 `bill_link`）：`POST /mfg/orders/:id/push-pick`（及手动拆单 `batch-push-pick`）、`POST /mfg/picks/:id/push-return`、`POST /mfg/picks/:id/push-receipt`；
  - 完工入库提供领料匹配校验（`GET /mfg/receipts/material-match`），严格校验净已领料量是否支持合格品入库数量，并按分批领料成本核算完工成本；
  - 严格反审核守卫（`guards.go`）：存在未作废下游单据、或关联工单存在已审核完工入库单时禁止反审核领料/退料；领料反审核校验净已领量非负并同步回补 `mfg_order_bom.reserved_qty`（全部反审核后工单回退 `released`）；列表/详情返回 `canUnaudit` 与 `unauditBlockedReason`；
  - 三类执行单据明细均已接入 `inv_bill_serial` 10w+ 序列号池。
- **对账与驾驶舱**：注册对账检查器 `I8_MFG` 与驾驶舱指标 `DashboardMetrics`。

## 人工执行 SQL

```powershell
psql "$DB_DSN" -f server/modules/scm/mfg/sql/schema.sql
psql "$DB_DSN" -f server/modules/scm/mfg/sql/tenant.sql
psql "$DB_DSN" -f server/modules/scm/mfg/sql/seed.sql
```

- **数据表（11 张，全部租户隔离）**：`mfg_order`、`mfg_order_bom`、`mfg_order_change`、`mfg_order_change_item`、`mfg_shortage_log`、`mfg_pick`、`mfg_pick_item`、`mfg_return`、`mfg_return_item`、`mfg_receipt`、`mfg_receipt_item`。
- **隐藏编辑路由（5 条）**：全部 5 类生产单据均使用专属隐藏菜单页（`/mfg/{order,order-change,pick,return,receipt}/edit`，菜单 ID `...70e1~70e5`）。
- **升级说明**：`schema.sql` 末尾包含 `mfg_order.wf_instance_id`、序列号池列增量升级及清理旧 `serial_nos` 列的语句；原参数 `mfg.shortage.action` 已废弃。

## 业务参数（`bill_param`）

| 参数键 | 默认值 | 说明 |
|---|---|---|
| `mfg.order.auto_release_on_approve` | `true` | 生产订单审核通过后是否自动下达预扣 |
| `mfg.reserve.mode` | `partial` | 预扣模式：`partial`（部分预扣）或 `strict`（缺料禁止下达） |
| `mfg.shortage.buffer_days` | `2` | 人工触发缺料补采时，采购申请需求日期提前缓冲天数 |
| `mfg.pick.allow_over` | `true` | 生产领料是否允许超领 |

## 对外契约、权限码、导入导出、MCP 与前端

- **对外 `api` 契约（`mfg/api/api.go`）**：`CreateOrderDraft`。
- **聚合选项接口**：`GET /api/v1/mfg/org-options`、`GET /api/v1/mfg/bom-options/:itemId`、`GET /api/v1/mfg/order-options`。
- **权限码（共 37 个）**：`mfg:order`（13）、`mfg:order_change`（4）、`mfg:shortage:{trigger,sub-mo}`（2）、`mfg:pick`（6）、`mfg:return`（6）、`mfg:receipt`（6）。
- **导入导出 Provider（1 个）**：`mfg.order`（导出成本列按 `erp:field:inv_cost` 脱敏）。
- **MCP 工具（13 个）**：12 只读（`erp.mfg.{order_list,order_get,order_substitutes,kit_pick_suggest,pick_list,pick_get,order_change_list,order_change_get,return_list,return_get,receipt_list,receipt_get}`）+ 1 写草稿（`erp.mfg.create_order_draft`）。
- **前端（`web/src/modules/scm/mfg`）**：5 组视图目录（`order`、`order-change`、`pick`、`return`、`receipt`，均含列表与专属编辑页）；`api/` 拆分为 6 个文件并经 `api/index.ts` 统一导出。
