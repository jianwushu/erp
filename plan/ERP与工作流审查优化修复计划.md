# ERP 与工作流审查优化修复计划

> 生成日期：2026-12-21  
> 来源：全量只读代码审查（涵盖 `bill`、`scm/{inv,pur,sal,mfg}`、`workflow`、`mdm`、`dbinit`、`demo_seed` 与历史迁移脚本）  
> 基线验证：`go build ./...`、`go vet ./...`、`go test ./pkg/erpkit/... ./modules/bill/... ./modules/scm/... ./modules/workflow/...`、`pnpm typecheck` 均已通过（未启动 PostgreSQL 执行 `--check` 与端到端联调）。  
> 铁律核对：未发现绕过 `inv` 写库存表、未发现 `AutoMigrate`、未发现硬编码 `tenant_id`、未发现 `float` 参与价税/金额/数量计算。

为避免单次改动过大或额度中断，所有修复拆分为 **7 个可独立编译验证的小批次（Batch 1 ~ Batch 7）**，按优先级从 P0 → P1 → P2 顺序推进。每完成一批即运行对应校验并更新勾选状态。

---

## Batch 1（P0 · 单据反审核阻断与审批流配置修复）— 已完成

**目标**：以最小改动解除当前直接阻断业务的核心缺陷。

- [x] **1.1 修复 `SalOutbound` 与 `SalReturn` 反审核必定失败**
  - 文件：`server/modules/scm/sal/internal/service/lifecycle.go:458-469`、`server/modules/scm/sal/internal/service/outbound.go:605-607`、`server/modules/scm/sal/internal/service/return.go:552-554`
  - 方案：移除 `onOutboundUnaudit` / `onReturnUnaudit` 内对 `DocStatus == Approved` 的重复断言（`bill.Unaudit` 已先更新状态为 `draft` 再调用 `OnUnaudit`）。
- [x] **1.2 修复 `workflow` 退回节点前后端契约断裂**
  - 文件：`web/src/modules/workflow/api/index.ts:304-307`、`web/src/modules/workflow/components/InstanceDetailDrawer.vue:237,508`、`web/src/modules/workflow/views/TodoView.vue:94,247`
  - 方案：前端 `ReturnableNode` 统一对齐后端 `nodeId` / `nodeName`。
- [x] **1.3 修复 `demo_seed/sql/02_bill_wf_config.sql` 缺失 `biz_type` 与编码规则**
  - 文件：`server/scripts/demo_seed/sql/02_bill_wf_config.sql:7-41,73-347`
  - 方案：为 9 条 `wf_definition` 补齐 `biz_type`（并在 `ON CONFLICT` 时支持回填）；补齐 `pur_shipment`（`PSH`）与 `sal_price_change`（`SPC`）编码规则。
- **验证**：`go build ./...`、`go test ./modules/scm/sal/... ./modules/bill/... ./modules/workflow/...`、`pnpm typecheck` 均通过（2026-12-21）。

---

## Batch 2（P0 · 路由权限补全与越权修复）— 核心已完成（待补细项见下）

**目标**：堵住未挂权限码的写/删接口和遗漏的数据/仓库权限过滤。

- [x] **2.1 `bill` 凭证附件写/删路由补齐 `r.Perm(...)` 与编辑日志**
  - 文件：`server/modules/bill/module.go:184-187`、`server/modules/bill/internal/service/attachment.go:28-32,385-404`
  - 已完成：写/删路由挂载 `PermAttachmentUpload` / `PermAttachmentDelete`；`UpdateAttachment` 纳入 `runInTx` 并补 `ActionAttachEdit` 日志。
  - 待续：读接口与单据编辑态/归属校验视后续权限策略进一步收紧。
- [x] **2.2 `inv` 序列号池并发锁、事务包裹与仓库校验修复**
  - 文件：`server/modules/scm/inv/internal/service/serial_pool.go:271-285,380-405,516-556`
  - 已完成：新增 `pg_advisory_xact_lock` 消除 `MAX(seq_no)` 竞态；`RemoveSerialPoolItems` 纳入 `tx.InTx` + 池锁；`PickInStockSerials` 将 `AllowsWarehouse` 提前到 `req.SerialNos` 分支之前。
  - 待续：`/serial-pools/*` 因被 `pur`/`sal`/`mfg`/`inv` 跨模块复用暂保留 `r.Authed`；后续补已审核单据引用 `poolId` 锁定。
- [x] **2.3 `inv` 审/反审补 `checkWarehousePerm`**
  - 文件：`server/modules/scm/inv/internal/service/doc_init.go`、`doc_other.go`、`count.go`
  - 已完成：`AuditInit`/`UnauditInit`、`AuditOtherIn`/`UnauditOtherIn`、`AuditOtherOut`/`UnauditOtherOut`、`AuditCountDiff` 均已补齐 `checkWarehousePerm`。
- [ ] **2.4 `sal`/`pur` 分析与变更接口补数据权限**
  - 已完成：`sal/internal/service/analytics.go` 的 `basis="outbound_net"` 已补齐 `ApplyWarehouseScope`。
  - 待续：`basis="order"` 成本口径、`reconcile_dashboard` 及 `pur`/`sal` `order_change` 的源订单 `DataScope` 校验。
- **验证**：`go build ./...`、`go vet ./modules/bill/... ./modules/scm/...`、`go test ./modules/bill/... ./modules/scm/...` 均通过（2026-12-21）。

---

## Batch 3（P0 · 工作流并发锁与核心稳定性）— 核心已完成（待补细项见下）

**目标**：消除多租户并发审批下的死锁/卡死/重复推进与唯一键误判。

- [x] **3.1 `workflow` 核心审批操作加 `wf_instance FOR UPDATE` 行锁**
  - 文件：`server/modules/workflow/internal/service/task.go:17,724-750`
  - 已完成：`loadPendingTask` 对 `wf_instance` 加 `FOR UPDATE` 行锁，并在加锁后重读校验 `task.Status`/`AssigneeID`，覆盖 `ApproveTask`/`RejectTask`/`ReturnTask`/`AddSignTask`/`TransferTask`。
- [x] **3.2 修复并行汇聚网关 `parallel_gateway` 提前穿透与重复推进**
  - 文件：`server/modules/workflow/internal/service/task.go:799-829`
  - 已完成：进入多入边汇聚网关时，先检查内存 `queue` 中是否仍有可到达本汇聚节点的待推进支路，再检查数据库中 `pending/waiting` 任务，杜绝兄弟支路尚未入库时提前穿透与重复触发。
  - 待续：后续可按需将 `advanceGraph` 进一步拆至独立 `advance.go` 并补并发单测。
- [x] **3.3 修复 `definition.go` 唯一索引冲突误判与启停竞态**
  - 文件：`server/modules/workflow/internal/service/definition.go:257-263,329-335,368-395,500-516`
  - 已完成：新增 `mapDefUniqueConflict(err, code)` 区分 `uk_wf_definition_code`（返回 `workflow.definition_code_exists`）与 `uk_wf_definition_biz_active`；`SetDefinitionStatus` 启用切换同 `biz_type` 时增加 `pg_advisory_xact_lock` 互斥锁。
- [x] **3.4 修复退回目标节点 `AllowRejectTo` 过滤与 `FlowCanvas` 排除 `start` 节点**
  - 文件：`server/modules/workflow/internal/service/instance.go:315-345`、`web/src/modules/workflow/components/FlowCanvas.vue:93-97`。
- **验证**：`go build ./...`、`go vet ./modules/workflow/...`、`go test ./modules/workflow/...`、`pnpm typecheck` 均通过（2026-12-21）。

---

## Batch 4（P0/P1 · 基础资料 `mdm` 安全与数据完整性）— 部分已完成（待续见下）

**目标**：修复状态污染、敏感字段误清、成本泄漏与越权问题。

- [x] **4.1 前后端统一停用状态为 `"inactive"`**
  - 已完成：`web/src/modules/mdm/api.ts:55`、`views/item/index.vue:427,546,818`（`BOM_SUB_STATUS_OPTIONS` 与 `BomMindMap.vue` 替代料状态待核对后端后统一）。
- [ ] **4.2 防止无字段权限编辑/导入更新清空敏感列、子表与归属字段**
  - 文件：`server/modules/mdm/internal/service/{item,partner,warehouse,base}.go`、`internal/impexp/impexp.go`、`web/src/modules/mdm/views/{item,supplier,customer,warehouse}/*`。
  - 方案：敏感字段与可选归属字段改指针 + `mask.HasFieldPerm` 保留原值；`contacts`/`addresses` 为 `nil` 时跳过替换；导入更新改为增量 patch 或禁止覆盖未授权列。
- [ ] **4.3 补齐成本与地址 `mask` 脱敏**
  - 已完成：`server/modules/mdm/internal/service/partner.go:39-40`（`PartnerAddressResp.Address`/`Receiver` 补 `mask:"erp:field:partner_contact"`）。
  - 待续：`BomExplodeLine.RefCost`/`RefAmount` 改为 `*decimal.Decimal` 并加 `mask` 标签，在 `ExplodeBom` 中调 `mask.Apply`。
- [x] **4.4b 前端权限码与按钮权限修正**
  - 已完成：`web/src/modules/mdm/views/bom/BomMindMap.vue`（`mdm:bom:create`→`add`、`delete`→`remove`）；`views/item/index.vue:681` 状态标签补 `hasPerm('mdm:item:edit')`。
  - 待续（4.4a）：`server/modules/mdm/internal/handler/warehouse.go` L4 仓库权限默认生效。
- [x] **4.5 MCP 参数描述修正 + 核心外键/删除保护**
  - 已完成：`server/modules/mdm/mcp_tools.go:59`（`supplyType` 改为 `buy/make/outsource`）；`base.go`（`DeleteUnit` 补校验 `mdm_bom_item`、`DeleteCurrency` 禁删 `is_base=true` 本位币）、`warehouse.go`（`DeleteWarehouse` 补校验物料默认仓与 BOM 发料仓）、`bom.go`（`DeleteBom` 补校验子件 BOM 引用与衍生版本）。
  - 待续：其他次要主档外键存在性校验与跨模块引用删除钩子。
- **验证**：`go build ./...`、`go vet ./modules/mdm/...`、`go test ./modules/mdm/...`、`pnpm typecheck` 均通过（2026-12-21）。

---

## Batch 5（P1 · ERP 单据流转完整性收口）— 核心已完成（待续见下）

**目标**：修复所有剩余的上下游关联、关闭态与状态机错位问题。

- [x] **5.1 `HasActiveDownstream` 排除 `TraceOnly` 关联**
  - 文件：`server/modules/bill/internal/service/link.go:442-453`（仅 `lk.CountQty == true` 计为阻塞下游，解除挂接发运单/询价单永久锁死上游）。
- [x] **5.2 关闭态禁止反审核**
  - 文件：`server/modules/bill/internal/service/lifecycle.go:442-447`（统一在 `bill.Unaudit` 拦截 `st.Closed == true`）。
- [x] **5.3 销售出库/退货编辑清空源单时调用 `UnlinkTarget`**
  - 文件：`server/modules/scm/sal/internal/service/outbound.go:732-734`、`return.go:589-591`。
- [x] **5.4 销售订单回写排除已关闭行 `l.Closed`**
  - 文件：`server/modules/scm/sal/internal/service/order.go:1264-1273`。
- [ ] **5.5 采购询价/报价与销售价目表替换断链修复**
  - 已完成：`pur/internal/service/quote.go:816-847`（`RejectQuote` 严格限制仅 `QuoteStatusConfirmed` 可退回，并调 `s.bill.Execute(..., docstate.Rejected)` 同步 `bill_link.tgt_status`）；`sal/internal/service/price_list.go:254`（`UpdatePriceList` 补更新 `replaced_from_id`）。
  - 待续：`pur/internal/service/rfq.go:803-876`（重建明细后重链）、`sal/internal/service/lifecycle.go:40-47`（`SalPriceList` `OnApprove` 写替换追溯）。
- [ ] **5.6 发运单与库存单据状态机收敛**
  - 已完成：`bill/lifecycle.go:626-630,681-685`（`Close`/`Reopen` 发布状态变更事件）；`sal/internal/service/quotation.go:268-270`、`order.go:407-409`（创建未传 `DeptID` 时按 `OwnerID` 回填 `auditmeta.UserDeptID`）；`sal/internal/service/shipment.go` 与 `pur/internal/service/shipment.go`（`FOR UPDATE` 锁、前置状态校验、`version` 更新、`LogAction`、`UpdateShipment` 拦截 `shipped`/`delivered`/`cancelled`）。
  - 待续：发运单 `Cancel` 接口与 `FreightAmount` 指针脱敏、对齐 `inv` 单据与 `docstate.AllowedActions`。
- **验证**：`go build ./...`、`go vet ./modules/bill/... ./modules/scm/...`、`go test ./modules/bill/... ./modules/scm/...` 均通过（2026-12-21）。

---

## Batch 6（P1 · SQL 清理、对账口径与模块元数据修复）— 核心已完成

**目标**：确保新库初始化、演示租户清理与对账口径准确无误。

- [x] **6.1 修复 `dbinit` 对账口径缺失 `AND count_qty = true`**
  - 文件：`server/cmd/dbinit/main.go:357,377`。
- [x] **6.2 补全 demo 清理脚本漏表**
  - `server/scripts/demo_seed/cleanup_demo_tenant.sql` 已补 5 张表：`bill_attachment`、`inv_bill_serial`、`pur_shipment`、`sal_price_change_item`、`sal_price_change`。
  - `server/scripts/demo_seed/cleanup_biz_data.sql` 已补 10 张表：`pur_quote_item`、`pur_quote`、`pur_rfq_supplier`、`pur_rfq_item`、`pur_rfq`、`pur_shipment`、`sal_price_change_item`、`sal_price_change`、`inv_bill_serial`、`bill_attachment`。
- [x] **6.3 修正模块 `Schema()` 声明路径与一致性校验**
  - 已修正 `server/modules/scm/{inv,pur,sal,mfg}/module.go` 中的旧路径（补 `scm/` 前缀）；
  - 已增强 `server/modules/modules_consistency_test.go` 支持 `{a,b,c}` 花括号展开校验，`TestAllModulesTenantSQLAndUniqueIndexes` 全绿通过；
  - 已删除合并前残留的 `server/modules/platform/{file,impexp,message}/sql/` 三个冗余目录。
- [x] **6.4 清理历史迁移脚本（已全部清空）**
  - 用户确认当前均为测试数据、后续删库重初始化，全部 6 个 `upgrade_*.sql` 已清理完毕：
    - `server/modules/scm/sql/upgrade_20261218_pur_data_scope.sql`
    - `server/modules/scm/sal/sql/upgrade_20261215_lifecycle.sql`
    - `server/modules/scm/sql/upgrade_20261218_pur_menu_sort.sql`（幂等 `UPDATE` 已合入 `pur/sql/seed.sql`）
    - `server/modules/scm/mfg/sql/upgrade_20261215_fix_submo_link.sql`
    - `server/modules/scm/pur/sql/upgrade_20261217_price_trace_backfill.sql`
    - `server/modules/scm/pur/sql/upgrade_20261218_rfq_po_trace_backfill.sql`
  - 空目录 `server/modules/scm/sql/` 已移除。
- **验证**：`go build ./...`、`go test ./modules ./modules/scm/... ./cmd/...` 均通过（2026-12-21）。

---

## Batch 7（P2 · 架构规范、死代码与精简重构）

**目标**：消除跨模块直调违规、冗余代码与前后端细节瑕疵。

- [x] **7.1 跨模块下拉统一收敛（已全量落地）**
  - 已完成：
    - `server/modules/mdm/api/api.go` 与 `internal/service/options.go` 新增 `ListActiveItems`、`ListActiveCategories`、`ListActiveLocations`（精简只读、不含价格/成本/联系人，库位强制应用 L4 仓库数据权限）；
    - **`inv` 域**：新增 `GET /api/v1/inv/options` 与 `getInvOptions()`；全部 9 个视图（`count`/`init`/`ledger`/`other-in`/`other-out`/`stock`/`summary`/`trace`/`transfer`）零残留切换；
    - **`mfg` 域**：`GET /mfg/org-options` 聚合 `items`/`warehouses`（L4 过滤）/`locations`，`order`/`pick`/`receipt`/`return`/`order-change` 5 个视图完成切换（仅 `order` 暂留 `listBomsByParent`）；
    - **`pur` 域**：`GET /pur/org-options` 聚合 `items`/`warehouses`（L4 过滤）/`locations`，`rfq`/`QuickQuoteDrawer`/`analytics`/`receipt`/`return`/`order`（仓库）完成切换；
    - **`sal` 域**：`GET /sal/org-options` 聚合 `items`/`warehouses`（L4 过滤）/`locations`，`analytics`/`quotation`/`order`（仓库）/`outbound`（仓位）/`return`（仓位）完成切换。
  - 刻意保留项：因 `mdmapi.ItemOption` 按规范不含价格/单位名/交期（`refPurPrice`/`refSalPrice`/`baseUnitName`/`leadTimeDays`），涉及自动带价或交期提示的页面暂保留 `listItems`（清单见 Swarm 汇报 #11/#12）。
- [x] **7.3 `workflow` 动态表单与核心体验收口**
  - 已完成：`MineView.vue` 补齐 `dict`/`user`/`dept` 渲染控件、修复 `null` 必填漏判并去除硬编码英文 `"is required"`；`task.go` 拆出独立 `advance.go`；`resolveDefinitionGraph` 抽取复用；`DefinitionImportDialog` 体积与类型校验；`return_to` 与去重跳过 i18n 补齐；导出文件名白名单清洗；合并 `pur`/`sal` 重复 `warehouse_helper.go` 至 `scm/internal/whhelper`。
- **验证**：全量 `go build ./...`、`go vet ./...`、`go test ./...`、`pnpm typecheck`、`pnpm build`。
