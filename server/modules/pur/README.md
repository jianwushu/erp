# pur 采购管理模块（WP-11 + WP-12）

覆盖完整采购寻源与执行闭环（共 17 张表）：

## WP-11：寻源、价目表与货比三家
- **采购价目表（`pur_price_list` / `_item`）**：支持「供应商专属价目表（`scope = supplier`）」与「通用价目表（`scope = general`）」，按价格类型（`purchase/outsource/vmi`）、默认标记（`is_default`）、币种、含税口径、起订量阶梯与有效期维护；审核后锁定生效（**已移除反审核**），支持整表到期替换（`replaced_from_id`）与手动截止（`POST /pur/price-lists/:id/close`）。
- **采购价目变更单（`pur_price_change` / `_item`）**：针对已审核且未截止的采购价目表执行局部变更（调价 `modify` / 新增物料或阶梯 `add` / 停用行 `cancel`），支持提交审批/直审生效（**无反审核**）；审核通过后原子反写原价目表分录并写入 `pur_ppl_to_change`（`TraceOnly`）追溯链，价目表行展示变更状态与行变更历史下钻。
- **采购申请（`pur_requisition` / `_item`）**：部门/计划提报采购需求，支持审核、反审核、关闭，以及经 `bill_link` 下推询价单或直接下推采购订单。下推询价前校验申请行没有进行中（`rfq_status <> closed`、未删除）的询价单，避免重复生成；`PR → RFQ` 关系为 `count_qty = false`（仅追溯，不占用申请数量）。
- **询价单（`pur_rfq` / `_item` / `_supplier`）**：向多家候选供应商发出询价与关闭。
- **供应商报价单（`pur_quote` / `_item`）**：统一经 `erpkit/pricing` 计算未税/税额/含税总额，确认后回填询价供应商报价状态。
- **货比三家比价定标（`pur_compare` / `_item`）**：横向比价矩阵、拆单中标校验、非最低价理由与 `pur:compare:override_lowest` 权限控制，审核沉淀价目表，并支持一键按中标供应商拆单生成采购订单；下推带幂等守卫（同一 `source_compare_id` 存在未作废订单即拒绝），列表视图返回 `pushedOrderCount` / `pushedOrderBillNos` 供前端展示「已下推」。
- **候选供应商价格聚合（`pur/api.Service` & `GET /pur/best-price`）**：对外提供 `PriceCandidates`（未税/含税成本方案+通用价目表参考）与 `LookupBestPrice`（优先级：有效供应商价目表 → 有效通用价目表 → 历史采购订单价；**不再从基础资料 `mdm_item.ref_pur_price` 自动带入报价**，`ref_pur_price` 仅作只读参考）。

## WP-12：采购执行、任务预览与供需集成
- **采购订单（`pur_order` / `_item`）**：支持多单位换算、多币种汇率、含税/未税切换、运费杂费、强制比价门槛守卫（`pur.compare.enforce`）、关闭/反关闭、提交固化预估快照（`est_amount_with_tax` / `est_saving`）与预估 vs 实际执行偏差对比；已审核未关闭订单自动注册为 `inv.SupplyDemandProvider` 预计入库供应。
- **采购入库单（`pur_receipt` / `_item`）**：支持按 PO 分批下推与超收容差校验（`pur.receipt.over_tolerance`）、L4 仓库权限守卫、批次/效期/序列号录入；审核同事务调用 `inv.Post(in)`（按 `pur.tax.deductible` 决定未税/含税入账成本）、经 `bill_link` 反写 PO `executed_qty`/`exec_status` 与实际入库金额、记录准时交货标记，并通过 `bill_outbox` 发布 `bill.doc.approved` 事件；反审核自动调用 `inv.Reverse` 冲销。
- **采购退料单（`pur_return` / `_item`）**：关联原入库行校验可退量、L4 仓库权限守卫、质量退货标记；审核同事务调用 `inv.Post(out)` 按原入库成本冲减并反写入库单与订单退料量。
- **采购任务动态预览（`POST /api/v1/pur/preview`）**：纯读零落库、单次 `IN` 批量查询，动态计算总未税/税额/含税总花费、相对近 90 天均价节约/超支、距最低报价差距、到货后超储诊断、比价门槛提示与预计付款节奏，前端 `TaskPreviewPanel` 300ms 防抖实时联动。
- **导入导出（`impexp`）**：注册 `pur.price_list` 与 `pur.order` 导入导出 Provider，敏感价格列标注 `mask.PermPurPrice`。

## 审批流接入（对齐 `docs/10-核心机制/12-单据中台与业务流程编排.md` §5）

采购单据的提交/审核/反审核统一委托 `bill` 单据中台，不再各自维护状态机：

| 单据 | 流程定义 `code` | 提交接口 | 提交权限 | 直审权限 |
|---|---|---|---|---|
| 采购申请 | `pur_requisition` | `POST /pur/requisitions/:id/submit` | `pur:requisition:submit` | `pur:requisition:audit` |
| 采购价目表 | `pur_price_list` | `POST /pur/price-lists/:id/submit` | `pur:price_list:submit` | `pur:price_list:audit` |
| 采购价目变更单 | `pur_price_change` | `POST /pur/price-changes/:id/submit` | `pur:price_change:submit` | `pur:price_change:audit` |
| 采购订单 | `pur_order` | `POST /pur/orders/:id/submit` | `pur:order:submit` | `pur:order:audit` |
| 订单变更单 | `pur_order_change` | `POST /pur/order-changes/:id/submit` | `pur:order_change:submit` | `pur:order_change:audit` |

- 提交后单据进入 `pending` 并创建 `wf_instance`；`wf_definition` 未配置时按"无流程=直审"同事务通过（`workflow` 契约行为）。
- 审批通过由 `workflow` 同步回调 `bill.handleWorkflowApproved`，在同一事务内执行 `OnApprove`（入库 `inv.Post`、PO 反写、金额快照等）。
- 入库单/退料单属于实物过账，保留 `POST .../audit` 直审通道，但同样经 `bill` 引擎执行（含 `bill_doc_log` 与 `bill_link` 反写）。
- **采购价目表与价目变更单审核后均不支持反审核**：修改局部价格请新建「采购价目变更单（`pur_price_change`）」；整表到期或替换请「到期替换」新建下期价目表并对旧表执行「手动截止（`POST /pur/price-lists/:id/close`）」。
- **订单变更单审核后不支持反审核**（不提供 `unaudit` 接口与权限码）：变更已反写订单与申请单行明细，回滚会破坏追溯链；需要恢复时新增一张反向变更单。
- 变更单审核生效时同事务反写：订单行（数量/价格/交期/关闭）→ 上游采购申请行（数量/预计金额/关闭，数量归零自动关闭申请行）→ 订单与申请单主表合计；取消/关闭行以 `count_qty = false`（仅追溯）关系保留 `pur_requisition → pur_order` 链路，追溯不因变更断链。
- 被变更单反写的上游单据行展示变更状态并支持下钻：采购订单行 `changeStatus`（`none` 原始 / `add` 新增 / `modify` 变更 / `cancel` 取消）与采购申请行 `changeStatus`（`none` / `modify` / `cancel`，变更单新增行无申请来源故不产生 `add`），取该行最新一张已审核变更单；订单/申请单列表返回 `changed`、`lastChangeBillNo`、`lastChangeType` 标记。`GET /pur/line-changes?srcType=pur_order|pur_requisition&srcLineId=` 返回该行全部变更明细（变更前后数量/单价/税率/交期/关闭状态），价格字段按 `erp:field:pur_price` 脱敏，复用 `pur:order_change:list` 权限。
- 采购申请单对外展示「采购进度」而非 `exec_status`：`execStage` = `pending_order`(待下单) / `ordered`(已转订单) / `received`(已到货)，由行级 `qty/linked_qty/executed_qty/closed` 实时推导（`remainQty`、`receivedQty` 一并返回），列表支持 `?execStage=` 过滤。
- 全流程写 `bill_doc_log`，可通过 `GET /bill/doc-logs` 与 `GET /bill/trace` 追溯。
- 审批节点配置 `dedupeInitiator: true` 时，审批人与制单人相同会自动跳过，杜绝自审自批。

## 人工执行 SQL 顺序

1. 建表：`server/modules/pur/sql/schema.sql`
2. 菜单/权限/字典：`server/modules/pur/sql/seed.sql`（可重复执行）
3. 启用租户隔离（如启用 `tenant` 模块）：`server/modules/pur/sql/tenant.sql`
4. **既有库升级审批流**：`server/modules/pur/sql/wf_approval.sql`（补 `wf_instance_id` 字段与待审索引，可重复执行；全新库已含在 `schema.sql` 中，无需执行）
5. **既有库升级需求方信息**：`server/modules/pur/sql/requester_info.sql`（为 `pur_order` 补 `requester_id`、`requester_dept_id` 及索引，可重复执行；全新库已含在 `schema.sql` 中，无需执行）
6. **既有库升级价目表与价目变更单**：`server/modules/pur/sql/price_list_upgrade.sql`（扩展 `pur_price_list` / `pur_price_list_item`，新建 `pur_price_change` / `pur_price_change_item` 及清理 `pur:price_list:unaudit` 权限菜单，可重复执行；全新库已含在 `schema.sql` 中，无需执行）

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
