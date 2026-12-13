# pur 采购管理模块（WP-11 + WP-12）

覆盖完整采购寻源与执行闭环（共 17 张表）：

## WP-11：寻源、价目表与货比三家
- **采购价目表（`pur_price_list` / `_item`）**：维护供应商-物料协议价（未税/含税、税率、阶梯起订量、有效期、交期）与审核/反审核。
- **采购申请（`pur_requisition` / `_item`）**：部门/计划提报采购需求，支持审核、反审核、关闭，以及经 `bill_link` 下推询价单或直接下推采购订单。下推询价前校验申请行没有进行中（`rfq_status <> closed`、未删除）的询价单，避免重复生成；`PR → RFQ` 关系为 `count_qty = false`（仅追溯，不占用申请数量）。
- **询价单（`pur_rfq` / `_item` / `_supplier`）**：向多家候选供应商发出询价与关闭。
- **供应商报价单（`pur_quote` / `_item`）**：统一经 `erpkit/pricing` 计算未税/税额/含税总额，确认后回填询价供应商报价状态。
- **货比三家比价定标（`pur_compare` / `_item`）**：横向比价矩阵、拆单中标校验、非最低价理由与 `pur:compare:override_lowest` 权限控制，审核沉淀价目表，并支持一键按中标供应商拆单生成采购订单；下推带幂等守卫（同一 `source_compare_id` 存在未作废订单即拒绝），列表视图返回 `pushedOrderCount` / `pushedOrderBillNos` 供前端展示「已下推」。
- **候选供应商价格聚合（`pur/api.Service`）**：对外提供 `PriceCandidates`（未税/含税三套成本方案）与 `LookupBestPrice`（有效价目表 → 有效报价 → 历史订单价 → 物料参考采购价）。

## WP-12：采购执行、任务预览与供需集成
- **采购订单（`pur_order` / `_item`）**：支持多单位换算、多币种汇率、含税/未税切换、运费杂费、强制比价门槛守卫（`pur.compare.enforce`）、关闭/反关闭、提交固化预估快照（`est_amount_with_tax` / `est_saving`）与预估 vs 实际执行偏差对比；已审核未关闭订单自动注册为 `inv.SupplyDemandProvider` 预计入库供应。
- **采购入库单（`pur_receipt` / `_item`）**：支持按 PO 分批下推与超收容差校验（`pur.receipt.over_tolerance`）、L4 仓库权限守卫、批次/效期/序列号录入；审核同事务调用 `inv.Post(in)`（按 `pur.tax.deductible` 决定未税/含税入账成本）、经 `bill_link` 反写 PO `executed_qty`/`exec_status` 与实际入库金额、记录准时交货标记，并通过 `bill_outbox` 发布 `bill.doc.approved` 事件；反审核自动调用 `inv.Reverse` 冲销。
- **采购退料单（`pur_return` / `_item`）**：关联原入库行校验可退量、L4 仓库权限守卫、质量退货标记；审核同事务调用 `inv.Post(out)` 按原入库成本冲减并反写入库单与订单退料量。
- **采购任务动态预览（`POST /api/v1/pur/preview`）**：纯读零落库、单次 `IN` 批量查询，动态计算总未税/税额/含税总花费、相对近 90 天均价节约/超支、距最低报价差距、到货后超储诊断、比价门槛提示与预计付款节奏，前端 `TaskPreviewPanel` 300ms 防抖实时联动。
- **导入导出（`impexp`）**：注册 `pur.price_list` 与 `pur.order` 导入导出 Provider，敏感价格列标注 `mask.PermPurPrice`。

## 人工执行 SQL 顺序

1. 建表：`server/modules/pur/sql/schema.sql`
2. 菜单/权限/字典：`server/modules/pur/sql/seed.sql`（可重复执行）
3. 启用租户隔离（如启用 `tenant` 模块）：`server/modules/pur/sql/tenant.sql`
4. 增量脚本（已有库升级时执行，可重复执行）：
   - `server/modules/pur/sql/upgrade/20261213_pur_push_guard_index.sql`：新增 `ix_pur_rfq_item_src_pr_line`、`ix_pur_order_source_compare`，支撑「重复下推守卫」与「已下推订单」反查
   - 若 `bill_link` 尚未有 `count_qty` 列（询价不再占用申请数量），先执行 `server/modules/bill/sql/upgrade/20261213_bill_link_count_qty.sql`

## 业务参数（`bill_param`）

| 键 | 默认值 | 说明 |
|---|---|---|
| `pur.compare.amount_threshold` | `10000.00` | 触发强制比价的含税金额阈值 |
| `pur.compare.min_quotes` | `3` | 货比三家最少报价家数 |
| `pur.compare.enforce` | `warn_approve` | `off` / `warn_approve` / `block` |
| `pur.compare.weight_price` | `60` | 比价综合评分：价格权重 |
| `pur.compare.weight_lead` | `20` | 比价综合评分：交期权重 |
| `pur.compare.weight_credit` | `20` | 比价综合评分：信誉权重 |
| `pur.receipt.over_tolerance` | `0` | 采购入库超收容差百分比 |
| `pur.tax.deductible` | `true` | 进项税是否可抵扣（决定入库成本取未税还是含税） |

## 敏感字段脱敏

所有采购单价、未税金额、税额、含税金额字段均标注 `mask:"erp:field:pur_price" sens:"S2"`，库存入账成本字段标注 `mask:"erp:field:inv_cost" sens:"S2"`，返回前统一经 `mask.Apply(ctx, ...)` 脱敏。
