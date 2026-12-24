# pur 采购管理模块（WP-11 + WP-12）

覆盖完整采购寻源与执行闭环（共 17 张表）：

## WP-11：寻源、价目表与货比三家
- **采购价目表（`pur_price_list` / `_item`）**：支持「供应商专属价目表（`scope = supplier`）」与「通用价目表（`scope = general`）」，按价格类型（`purchase/outsource/vmi`）、默认标记（`is_default`）、币种、含税口径、起订量阶梯与有效期维护；审核后锁定生效（**已移除反审核**），支持整表到期替换（`replaced_from_id`）与手动截止（`POST /pur/price-lists/:id/close`）。
- **采购价目变更单（`pur_price_change` / `_item`）**：针对已审核且未截止的采购价目表执行局部变更（调价 `modify` / 新增物料或阶梯 `add` / 停用行 `cancel`），统一经提交审批生效（**无直审、无反审核**）；审核通过后原子反写原价目表分录，价目表行展示变更状态与行变更历史下钻。
- **采购申请（`pur_requisition` / `_item`）**：部门/计划提报采购需求，可录入预估含税单价、税率与预估金额（字段权限 `erp:field:pur_est_price`，与采购价 `erp:field:pur_price` 分离；需求部门可填可看申请预算，但仍看不到价目表/订单成交价），支持提交审批、反审核、关闭，以及经 `bill_link` 下推询价单或直接下推采购订单；审批流按预估含税金额 `totalAmountWithTax` 分级（演示流程与采购订单统一阈值：`<= 50000` 采购经理审批，`> 50000` 采购经理 + 租户管理员会签；`totalQty` 仍作为流程变量保留）。下推询价前校验申请行没有进行中（`rfq_status <> closed`、未删除）的询价单，避免重复生成；`PR → RFQ` 关系为 `count_qty = false`（仅追溯，不占用申请数量）。
- **询价单（`pur_rfq` / `_item` / `_supplier`）**：向多家候选供应商发出询价与关闭。
- **供应商报价单（`pur_quote` / `_item`）**：统一经 `erpkit/pricing` 计算未税/税额/含税总额，确认后回填询价供应商报价状态。
- **货比三家比价定标（`pur_compare` / `_item`）**：横向比价矩阵、拆单中标校验、非最低价理由与 `pur:compare:override_lowest` 权限控制，审核沉淀价目表，并支持一键按中标供应商拆单生成采购订单；下推带幂等守卫（同一 `source_compare_id` 存在未作废订单即拒绝），列表视图返回 `pushedOrderCount` / `pushedOrderBillNos` 供前端展示「已下推」。
- **候选供应商价格聚合（`pur/api.Service` & `GET /pur/best-price`）**：对外提供 `PriceCandidates`（未税/含税成本方案+通用价目表参考）与 `LookupBestPrice`（优先级：有效供应商价目表 → 有效通用价目表 → 历史采购订单价；**不再从基础资料 `mdm_item.ref_pur_price` 自动带入报价**，`ref_pur_price` 仅作只读参考）。

## WP-12：采购执行、任务预览与供需集成
- **采购订单（`pur_order` / `_item`）**：支持多单位换算、多币种汇率、含税/未税切换、运费杂费、强制比价门槛守卫（`pur.compare.enforce`）、关闭/反关闭、提交固化预估快照（`est_amount_with_tax`）与预估 vs 实际执行偏差对比；已审核未关闭订单自动注册为 `inv.SupplyDemandProvider` 预计入库供应。
- **采购入库单（`pur_receipt` / `_item`）**：支持按 PO 分批下推与超收容差校验（`pur.receipt.over_tolerance`）、L4 仓库权限守卫、批次/效期/序列号录入；审核同事务调用 `inv.Post(in)`（按 `pur.tax.deductible` 决定未税/含税入账成本）、经 `bill_link` 反写 PO `executed_qty`/`exec_status` 与实际入库金额、记录准时交货标记，并通过 `bill_outbox` 发布 `bill.doc.approved` 事件；反审核自动调用 `inv.Reverse` 冲销。
- **采购退料单（`pur_return` / `_item`）**：关联原入库行校验可退量、L4 仓库权限守卫、质量退货标记；审核同事务调用 `inv.Post(out)` 按原入库成本冲减并反写入库单与订单退料量。
- **采购任务动态预览（`POST /api/v1/pur/preview`）**：纯读零落库、单次 `IN` 批量查询，动态计算总未税/税额/含税总花费、相对近 90 天均价节约/超支、距最低报价差距、到货后超储诊断、比价门槛提示与预计付款节奏，前端 `TaskPreviewPanel` 300ms 防抖实时联动。
- **导入导出（`impexp`）**：注册 `pur.price_list` 与 `pur.order` 导入导出 Provider，敏感价格列标注 `mask.PermPurPrice`。

## 审批流接入（对齐 `bill` 单据中台生命周期）

采购单据的提交/审核/反审核统一委托 `bill` 单据中台，不再各自维护状态机：

| 单据 | 流程定义 `code` | 提交接口 | 提交权限 | 说明 |
|---|---|---|---|---|
| 采购申请 | `pur_requisition` | `POST /pur/requisitions/:id/submit` | `pur:requisition:submit` | 统一走审批流（无直审） |
| 采购询价定标 | `pur_rfq_award` | `POST /pur/rfqs/:id/award` | `pur:rfq:award` | 询价发布（`POST /pur/rfqs/:id/submit`）无需审批流直通进入询价中；比价定标走审批流 |
| 采购价目表 | `pur_price_list` | `POST /pur/price-lists/:id/submit` | `pur:price_list:submit` | 统一走审批流（无直审） |
| 采购价目变更单 | `pur_price_change` | `POST /pur/price-changes/:id/submit` | `pur:price_change:submit` | 统一走审批流（无直审） |
| 采购订单 | `pur_order` | `POST /pur/orders/:id/submit` | `pur:order:submit` | 统一走审批流（无直审） |
| 订单变更单 | `pur_order_change` | `POST /pur/order-changes/:id/submit` | `pur:order_change:submit` | 统一走审批流（无直审） |

- 上述 6 类业务单据已彻底移除独立的「直审」路由与按钮，统一经 `POST .../submit` 提交审批；若某租户未启用对应 `wf_definition`，`bill.Submit` 自动按"无流程=直审"同事务通过（`workflow` 契约行为）。
- 演示租户统一采购申请、采购订单与订单变更单的金额会签阈值为 `50,000`（可在流程定义中自行调整）：
  - **采购申请（`pur_requisition`）**：按预估含税金额 `totalAmountWithTax` 分流（`<= 50,000` 采购经理单签，`> 50,000` 采购经理 + 总经理会签）。
  - **采购订单（`pur_order`）**：全部行可溯源到「已审核且未关闭」采购申请（支持申请直推及申请→已审已定标询价→中标报价→订单两条链路）且含税总额未超源申请剩余预算（`fromApprovedPr=true` 且 `prAmountExceedPct<=0`）时，走简化审批（采购经理单签复核）；其余订单（手工单、手工询价单、超预算单）按统一阈值 `50,000` 分流。
  - **订单变更单（`pur_order_change`）**：变更后含税总额 `> 50,000` 且金额增加（`amountDiff > 0`）走会签，其余走采购经理单签。
- `buildOrderWfVars` 输出 `fromApprovedPr` / `prBudgetRemain` / `prAmountDiff` / `prAmountExceedPct` / `prQtyExceeded` / `fromApprovedRfq`；`buildOrderChangeWfVars` 输出 `totalAmountWithTax` / `oldAmountWithTax` / `amountDiff`；`buildRFQAwardWfVars` 输出 `supplierCount` / `quotedCount` / `itemCount` / `awardedAmountWithTax` / `hasNonLowest` / `awardReason` / `sourcePrId` / `buyerId` / `deptId`，供流程定义自由自定义组合条件（如非最低价中标或大额中标触发会签）。
- 审批通过由 `workflow` 同步回调 `bill.handleWorkflowApproved`，在同一事务内执行 `OnApprove`（入库 `inv.Post`、PO 反写、金额快照等）。
- 入库单/退料单属于实物过账，保留 `POST .../audit` 直审通道，但同样经 `bill` 引擎执行（含 `bill_doc_log` 与 `bill_link` 反写）。
- **采购价目表与价目变更单审核后均不支持反审核**：修改局部价格请新建「采购价目变更单（`pur_price_change`）」；整表到期或替换请「到期替换」新建下期价目表并对旧表执行「手动截止（`POST /pur/price-lists/:id/close`）」。
- **订单变更单审核后不支持反审核**（不提供 `unaudit` 接口与权限码）：变更已反写订单与申请单行明细，回滚会破坏追溯链；需要恢复时新增一张反向变更单。
- 变更单审核生效时同事务反写：订单行（数量/价格/交期/关闭）→ 上游采购申请行（数量/预计金额/关闭，数量归零自动关闭申请行）→ 订单与申请单主表合计；取消/关闭行以 `count_qty = false`（仅追溯）关系保留 `pur_requisition → pur_order` 链路，追溯不因变更断链。
- 被变更单反写的上游单据行展示变更状态并支持下钻：采购订单行 `changeStatus`（`none` 原始 / `add` 新增 / `modify` 变更 / `cancel` 取消）与采购申请行 `changeStatus`（`none` / `modify` / `cancel`，变更单新增行无申请来源故不产生 `add`），取该行最新一张已审核变更单；订单/申请单列表返回 `changed`、`lastChangeBillNo`、`lastChangeType` 标记。`GET /pur/line-changes?srcType=pur_order|pur_requisition&srcLineId=` 返回该行全部变更明细（变更前后数量/单价/税率/交期/关闭状态），价格字段按 `erp:field:pur_price` 脱敏，复用 `pur:order_change:list` 权限。
- 采购申请单对外展示聚焦「申请 → 转单」自身职责（与 `bill_link` 语义一致）：`execStage` = `pending_order`(待下单) / `partial_ordered`(部分转单) / `ordered`(已转订单)，由行级 `qty/linked_qty/closed` 实时推导（`linkedQty`、`orderedQty`、`remainQty` 一并返回；`executed_qty` 为下游已审核订单量而非到货量）；列表支持 `?execStage=` 与 `?status=` 过滤。
- 统一状态投影（见 `docs/供应链单据统一状态定义.md`）：采购模块全部 9 类单据（采购申请、采购询价、供应商报价、采购订单、订单变更单、采购入库单、采购退料单、采购价目表、价目变更单）的列表/详情与追溯均已接入 `docstate.Project`，统一返回 `status` / `statusLabel` / `statusTag` 并支持 `?status=` 过滤，原 `docStatus` / `execStatus` / `rfqStatus` / `quoteStatus` / `closed` / `execStage` 字段保持兼容。
- 全流程写 `bill_doc_log`，可通过 `GET /bill/doc-logs` 与 `GET /bill/trace` 追溯。
- 审批节点配置 `dedupeInitiator: true` 时，审批人与制单人相同会自动跳过，杜绝自审自批。

## 人工执行 SQL 顺序

1. 建表：`server/modules/pur/sql/schema.sql`
2. 菜单/权限/字典：`server/modules/pur/sql/seed.sql`（可重复执行；本次新增 `pur:requisition:reopen`、`pur:rfq:reopen`、`pur:order:reopen` 权限，已部署环境需重新执行；scm 聚合脚本 `server/modules/scm/sql/seed.sql` 已同步）
3. 启用租户隔离（如启用 `tenant` 模块）：`server/modules/scm/pur/sql/tenant.sql`

## 关闭 / 重新打开规则（采购模块）

- 关闭仅终止剩余未执行数量，只更新表头 `closed/closed_by/closed_at/close_reason`，不覆盖 `doc_status`、询价 `rfq_status` 等生命周期状态，也不改写行级变更取消 `closed`。
- 采购申请：仅已审核且有剩余量可关闭，存在未关闭关联询价单时拦截；重新打开需仍有剩余量，恢复后剩余行可继续下推；变更单取消行不随重新打开恢复。
- 采购询价单：仅已审核可关闭（草稿直接删除）；未定标关闭为「终止询价」，已定标关闭为「完结」，`rfq_status=awarded` 保留；已产生下游订单/价目后不可重新打开；已关闭询价单不可下推订单，但已定标询价单仍可沉淀价目。
- 采购订单：仅已审核且有剩余量可关闭，存在未完成入库/退料草稿时拦截；已关闭订单不可继续入库/下推入库；重新打开需仍有剩余量；关闭/重新打开均写 `bill_doc_log`。
- 反关闭权限码与关闭权限分离：`pur:requisition:reopen`、`pur:rfq:reopen`、`pur:order:reopen`。

## 报表口径（采购）

- 下单额（驾驶舱 `monthAmount`）：已审核采购订单含税全额，含已关闭订单，按 `bill_date` 归属期间，历史金额不因关闭回滚。
- 实际采购额（`monthReceiptAmount`）：本月已审核入库减退货（含税）。
- 关闭未执行金额（`monthClosedUnexecutedAmount`）：本月关闭订单按剩余未收货数量折算的含税金额，备查。
- 价格趋势 / 历史比价 / 成本分析（订单口径）：已关闭订单仅按实际收货数量计入并同比例折算金额，剔除关闭未执行部分；默认成本分析仍使用实际入库净额口径。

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

## 单据公用下拉选项（聚合只读）

`GET /api/v1/pur/org-options` 一次返回采购单据所需的下拉选项：`users` / `depts`（需求部门、需求人、采购员）与 `suppliers` / `taxRates` / `currencies`（供应商、税率、币种精简只读选项）。供应商/税率/币种经 `mdm/api.Service` 的 `ListActiveSuppliers` / `ListActiveTaxRates` / `ListActiveCurrencies` 获取，仅返回启用状态与最小字段（供应商不含联系人、银行、税号等敏感列），采购前端各页面统一从该接口取选项，不直接调用受 `mdm:supplier:list` / `mdm:tax_rate:list` / `mdm:currency:list` 权限码保护的基础资料列表接口，避免仅具备采购角色（如仓库主管、成品仓管员）打开页面时出现 403 提示或选项为空。

> 例外：询价单录入报价需要自动带出供应商默认联系人（`erp:field:partner_contact` 敏感字段），该页面仍调用 `mdm` 供应商列表，仅采购专员/采购经理可用（二者具备 mdm 模块权限）。

## 增量升级 SQL（人工执行）

采购入库单（`pur_receipt_item`）与采购退料单（`pur_return_item`）已接入 `inv` 序列号池以支持 10w+ 级序列号录入与过账，已有数据库需人工执行 `server/modules/scm/pur/sql/schema.sql` 末尾增量升级段（同时需先在 `inv` 模块建好 `inv_bill_serial` 表）：

```sql
ALTER TABLE pur_receipt_item ADD COLUMN IF NOT EXISTS serial_pool_id UUID;
ALTER TABLE pur_receipt_item ADD COLUMN IF NOT EXISTS serial_count INT NOT NULL DEFAULT 0;
ALTER TABLE pur_return_item ADD COLUMN IF NOT EXISTS serial_pool_id UUID;
ALTER TABLE pur_return_item ADD COLUMN IF NOT EXISTS serial_count INT NOT NULL DEFAULT 0;
```

### 采购发运管理（`pur_shipment`）升级 SQL

已合并至 `server/modules/scm/pur/sql/{schema,seed,tenant}.sql`（可重复执行），已有数据库重新执行三份脚本即可启用 `pur_shipment` 表、菜单权限（`pur:shipment:*`）与租户隔离。

### 采购单据隐藏菜单路由（`seed.sql` 第 5 段）

全部 10 类采购单据（价目表、价目变更、采购申请、采购询价、供应商报价、采购订单、订单变更、采购入库、采购发运、采购退料）的新建、编辑、查看统一改为隐藏菜单专属页（无 `id` 为新建、`?id=xxx` 为编辑、`?id=xxx&mode=view` 为只读查看），隐藏菜单 ID 段 `00000000-0000-7000-8000-000000004201` ~ `420a`。已有库升级请重新执行 `server/modules/scm/pur/sql/seed.sql`（幂等插入隐藏菜单并自动按租户复制授权给已拥有对应列表菜单的角色）。

### 零散采购入库扩展升级 SQL

零散采购统一从采购收料单（`pur_receive`）发起（`purchase_mode = formal | sporadic`），审核后对需入库物料下推采购入库单（`pur_receipt`，禁止直接新建无来源收料单的零散入库单）。零散模式下 `supplier_id` 允许为空，记录购买渠道、店铺名、平台订单号（失焦防重）及明细商品链接（`product_url`）；采购人（`buyer_id`）与快递单号（`tracking_no`）作为收料通用可选字段；当前无财务模块，已移除 `payer_id` / `pay_method` / `reimburse_no` 财务字段及 `pur_pay_method` 字典；同时放宽 `pur_return.supplier_id` 为可空以支持零散入库下推退料。已有库升级请按序重新执行：

1. `server/modules/scm/pur/sql/schema.sql`（末尾幂等增量升级段，含 `DROP COLUMN IF EXISTS` 清理旧财务列）
2. `server/modules/scm/pur/sql/seed.sql`（维护 `pur_purchase_mode` / `pur_platform_type` 字典并清理 `pur_pay_method`）
3. `server/modules/bill/sql/seed.sql`（`bill_attachment_category` 新增 `ec_order` 电商订单 / `receipt_ticket` 实体小票）

### 采购收料单（`pur_receive`）与物料入库开关升级 SQL

在采购订单与采购入库单之间新增可选的「采购收料单（`pur_receive` / `pur_receive_item`）」，用于区分入库物料（`need_stock = true`）与非入库物料（`need_stock = false`，审核即完结不入仓），并将零散采购入口收口到收料单。已有库升级请按序重新执行：

1. `server/modules/mdm/sql/schema.sql`（末尾幂等增量升级段：`mdm_item.need_stock`）
2. `server/modules/bill/sql/seed.sql`（新增 `pur_po_to_receive` 与 `pur_receive_to_receipt` 转换规则）
3. `server/modules/scm/pur/sql/schema.sql`（新建 `pur_receive` / `pur_receive_item`，并在 `pur_receipt` / `pur_receipt_item` 追加 `receive_id` / `receive_item_id`）
4. `server/modules/scm/pur/sql/seed.sql`（新增「采购收料」菜单、按钮权限与隐藏编辑页 `420b`，并自动同步授权）
5. `server/modules/scm/pur/sql/tenant.sql`（为 `pur_receive` / `pur_receive_item` 追加 `tenant_id` 列、索引及租户内唯一索引）
