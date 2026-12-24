# BOTP 单据转换规则全链路接入与测试方案

> 适用范围：`e:\Golang\erp`（`bill` 单据中台 + `scm/{pur,sal,mfg}` 供应链域 + `web` 前端）  
> 目标：将真正具备业务配置价值的 BOTP 规则能力（路线开关 `enabled`、超量容差 `over_tolerance`、合单 `merge_policy`、分单 `split_policy`、字段映射 `field_mapping`）接入核心下推流程；将「源单必须已审核」固化为系统底线，移除无意义的逆向/固定流转配置项，并提供合单/分单 UI 设计与自动化正反向测试方案。

---

## 一、背景与现状盘点

### 1.1 业务背景
ERP 中采购、销售、生产单据之间存在多级流转（如请购 → 询价/报价 → 订单 → 收料/入库 → 退料；报价 → 订单 → 出库 → 发运/退货；生产订单 → 领料 → 退料/完工入库）。  
通过 `bill_convert_rule`（BOTP 转换规则）集中配置流转开关、源单审批要求、超量容差、合单/分单策略与字段映射，可以在不改动业务表结构的前提下统一管控各租户的单据流转纪律。

### 1.2 当前已完成与仍存在的缺口

| 能力维度 | 当前真实状态 | 遗留缺口 |
|---|---|---|
| **预设规则与编码对齐** | 已统一 [seed.sql](file:///e:/Golang/erp/server/modules/bill/sql/seed.sql)、[tenant_init.go](file:///e:/Golang/erp/server/modules/bill/internal/service/tenant_init.go)、[02_bill_wf_config.sql](file:///e:/Golang/erp/server/scripts/demo_seed/sql/02_bill_wf_config.sql) 共 17 条规则；已对齐 `pur`/`sal`/`mfg` 的 `RuleCode` | 变更单（`*_to_change`）、缺料补产/补采等系统内部关联暂未纳入前台规则维护列表 |
| **开关与状态校验** | `bill.Link` 已强制校验 `enabled`（停用拦截）与 `require_src_approved`（未审核源单拦截） | 「源单已审核」不应暴露为可关闭选项；`sal_outbound_to_shipment` 建单前也应强卡出库单已审；前端在点击下推前未预感知路线停用状态 |
| **超额容差** | `bill.Link` 与 `pur`（`validateOverReceipt` / `validateOverReceive` / `validateOverReturn`）已统一调用 `ResolvePushTolerance`，全局默认 `bill.push.over_tolerance = 0` | `sal_outbound` / `sal_return` 容差若设为 `> 0` 需补充与订单行价格/成本边界测试 |
| **合单策略 (`merge_policy`)** | 仅作为配置字段存储在 `bill_convert_rule`，列表/弹窗已支持中文化展示 | **未接入**：各模块仅有“单张上游 → 单张下游”下推接口，无多单批量合单入口及 `manual` 选行拼单能力 |
| **分单策略 (`split_policy`)** | 仅 `PushRFQToOrder` 硬编码按中标供应商拆单，其余均未读取 `split_policy` | **未接入**：`sal_order_to_outbound`、`mfg_order_to_pick`、`pur_req_to_po` 等尚未按 `split_policy` 自动分组拆成多张草稿单 |
| **字段映射 (`field_mapping`)** | `jsonb` 字段已建表并暴露接口 | **未接入**：前后端均未解析与配置具体字段映射规则 |
| **MTO 按单生产（`sal_order_to_mfg`）** | `mfg` 侧已实现 `CreateOrderDraft` 与 `planTrackNo` 跟踪号字段 | **仅完成接收端**：`sal` 未注入 `mfgapi.Service`，无 `push-mfg` 路由与销售单“下达生产”入口 |

### 1.3 规则能力精简分级（收口前端配置，固化合规底线）

1. **全系统固定底线（不可通过配置关闭）**：
   - **所有下推与源单关联必须源单已审核（`approved`）**：草稿、审批中、已驳回或已作废的源单严禁下推/关联生成下游单据（含 `sal_outbound_to_shipment` 物流发运关联出库单）。前端不再暴露「需上游已审核」开关，避免误关造成合规漏洞。
2. **转换规则按业务合理性分为三类**：

| 分级 | 包含规则（共 17 条） | 前端配置页是否展示 | 允许配置的能力 | 锁定/收口原因 |
|---|---|---|---|---|
| **A 类：多选一路线采购链路（4 条）** | `pur_req_to_po`（请购→采订）<br>`pur_po_to_receive`（采订→收料）<br>`pur_receive_to_receipt`（收料→入库）<br>`pur_po_to_receipt`（采订→入库） | **展示** | **路线开关 `enabled` + 合单 + 分单**<br>（收料/入库链路额外开放**超收容差**，`pur_req_to_po` 容差锁定 `0%`） | 企业存在路线二选一管理需求：<br>• 可关 `pur_po_to_receipt` 强制先收料后入库；<br>• 可关 `pur_req_to_po` 强制请购先走询比价 |
| **A/B 类：必需主链路（4 条）** | `sal_quote_to_order`（报价→销订）<br>`sal_order_to_outbound`（销订→出库）<br>`mfg_order_to_pick`（工单→领料）<br>`sal_outbound_to_shipment`（出库→发运） | **展示** | • `sal_quote_to_order` / `sal_order_to_outbound`：合单 + 分单<br>• `mfg_order_to_pick`：仅分单（锁定合单=`none`）<br>• `sal_outbound_to_shipment`：仅合单（锁定分单=`none`） | 均为唯一必需主链路，**锁定 `enabled=true` 不可停用**、**锁定容差=`0%`**（生产超领走专有参数 `mfg.pick.allow_over`） |
| **C 类：固定 1 对 1 / 逆向流转（9 条）** | **逆向退货/退料**：`pur_receipt_to_return`、`sal_outbound_to_return`、`mfg_pick_to_return`<br>**询价/定标/MTO/完工**：`pur_pr_to_rfq`、`pur_rfq_to_quote`、`pur_quote_to_po`、`sal_order_to_mfg`、`mfg_order_to_receipt`、`mfg_pick_to_receipt` | **隐藏（不开放配置）** | 无配置项，代码内固定按 **启用 + 源单已审核 + 1对1 + 0%容差** 执行 | 退货严禁超退且不应跨单合并；询报价与 MTO/完工入库绑定单据主干，不开放拆合单与开关，避免误操作 |

> 注：收口后，**前端「转换规则」页仅展示真正有配置意义的 8 条核心流转**；后端批量合单/分单引擎也仅围绕这 8 条落地，架构干净且零冗余风险。

### 1.4 未完工背景记录：MTO 按单生产下达（`sal_order_to_mfg`）链路现状

`sal_order_to_mfg` 目前在系统中处于 **“接收端契约与字段已预留、销售侧触发入口尚未接通”** 的未完工状态，后续排期或测试时需注意：

1. **已完成部分（`mfg` 接收端与字段）**：
   - `mfg` 模块在 [mfg/api/api.go](file:///e:/Golang/erp/server/modules/scm/mfg/api/api.go#L17-L58) 与 [mfg/internal/service/order.go](file:///e:/Golang/erp/server/modules/scm/mfg/internal/service/order.go#L237-L295) 已实现 `CreateOrderDraft` 及 `BuildOrderDraftSourceLink`，支持接收 `SrcType="sal_order"` 并写入 `bill_link`；
   - `sal_order`（[sal/views/order/form.vue](file:///e:/Golang/erp/web/src/modules/scm/sal/views/order/form.vue#L1198)）与 `mfg_order`（[mfg/views/order/form.vue](file:///e:/Golang/erp/web/src/modules/scm/mfg/views/order/form.vue#L974-L981)）均已预留 `planTrackNo`（MTO 计划跟踪号），且生产订单表单已支持当存在 `srcId / srcLineId` 时锁定产成品物料；
   - 目前实际调用 `CreateOrderDraft` 的仅有生产缺料子件补产（`CreateSubOrderFromShortage`，`mfg_order -> mfg_order`）和 MCP 工具 `erp.mfg.create_order_draft`（[mcp_tools.go](file:///e:/Golang/erp/server/modules/scm/mfg/mcp_tools.go#L404)，未传 `sal_order` 源单）。
2. **未完工断点（`sal` 发起端缺失）**：
   - **模块依赖未接**：[sal/module.go](file:///e:/Golang/erp/server/modules/scm/sal/module.go#L28) 尚未注入 `mfgapi.Service`；
   - **后端接口缺失**：`sal` 模块尚无 `POST /sal/orders/:id/push-mfg` 路由及按销售订单行生成生产订单草稿（含透传 `planTrackNo`、绑定 `SrcLineID` 与剩余可下达数量校验）的服务逻辑；
   - **前端入口缺失**：销售订单列表/详情页（[sal/views/order/index.vue](file:///e:/Golang/erp/web/src/modules/scm/sal/views/order/index.vue)）目前仅有「下推销售出库」，暂无「下达生产订单」按钮与交互弹窗。
3. **当前处理方式**：在 `sal_order_to_mfg` 发起端补全前，`bill_convert_rule` 中保留该规则定义（由 `CreateOrderDraft` 未来直接复用），不纳入前台可配置规则列表，也不阻断当前其他 8 条核心流转接入。

---

## 二、将所有规则接入业务流程的实施计划

### 2.1 总体架构原则（遵守 `AGENTS.md` 边界）
1. **依赖方向不变**：`bill` 中台不 import 业务模块、不直接读写业务表；`bill` 负责提供规则解析、通用分组器（纯函数）与行级关系/容差引擎；各业务模块（`pur`、`sal`、`mfg`）在自身事务内完成拆合单建单与 `s.bill.Link`。
2. **先合单、后分单**：当同时配置了合单与分单策略时，执行管线统一遵循：
   **校验规则与源单状态 → 汇总选中的所有未关闭剩余明细行 → 按 `merge_policy` 归集 → 按 `split_policy` 二次拆组 → 每组事务内创建 1 张下游草稿单并写 `bill_link`**。
3. **原子性**：一次批量/拆单下推请求必须在**同一个数据库事务**（`s.inTx`）内完成；任一组建单或 `bill.Link` 失败，整批回滚，不留半成品草稿。

```mermaid
flowchart TD
    A["前端发起下推 (单张或批量勾选源单/源行)"] --> B["查询转换规则 (ResolveConvertRule)"]
    B --> C{"规则是否启用 (enabled)?"}
    C -- "否" --> Z1["拦截报错: 转换规则已停用"]
    C -- "是" --> D{"存在未审核源单 (系统固定底线)?"}
    D -- "是" --> Z2["拦截报错: 上游单据未审核"]
    D -- "否" --> E["过滤 closed 行 & 计算剩余可下推量 (qty - linked_qty)"]
    E --> F{"有效下推明细 > 0?"}
    F -- "否" --> Z3["拦截报错: 无可下推剩余数量"]
    F -- "是" --> G["步骤1: 按 merge_policy 归集 (none / by_partner / by_warehouse / manual)"]
    G --> H["步骤2: 在各归集内按 split_policy 二次拆组 (none / by_supplier / by_warehouse / by_item_type)"]
    H --> I["步骤3: 应用 field_mapping 默认字段与备注"]
    I --> J["同一事务循环建单 + 写入 bill_link (校验容差)"]
    J --> K["返回生成的下游单据列表"]
```

---

### 2.2 阶段一：`bill` 中台策略引擎与通用分组器
**改造目标文件**：[api.go](file:///e:/Golang/erp/server/modules/bill/api/api.go)、[link.go](file:///e:/Golang/erp/server/modules/bill/internal/service/link.go)、新建 `server/modules/bill/internal/service/convert_engine.go`

1. **`ConvertRuleInfo` 补全字段**：
   - 在 `api.ConvertRuleInfo` 中暴露 `FieldMapping map[string]any`。
2. **新增纯函数分组器（零数据库依赖，供各业务模块复用）**：
   - 定义输入结构 `api.PushSourceRow`：`SrcID`、`SrcBillNo`、`SrcLineID`、`PartnerID`、`SupplierID`、`WarehouseID`、`ItemType`、`ManualGroupKey`、`Payload any`。
   - 提供 `api.PlanConvertGroups(rule *ConvertRuleInfo, rows []PushSourceRow) ([]PushTargetGroup, error)`：
     - **`merge_policy` 处理**：
       - `none`：按 `SrcID` 各自独立成组（1 张源单对应 1 个初始组，**不合并也不拦截**）。
       - `by_partner`：按 `PartnerID` 归组（无 `PartnerID` 的单据如 `mfg_order` 退化为按 `SrcID`）。
       - `by_warehouse`：按 `WarehouseID` 归组（行级仓库优先于单头仓库）。
       - `manual`：按前端传入的 `ManualGroupKey` 归组（空值默认并入同一组 `"default"`）；若同组内存在不同 `PartnerID` 且目标单据强约束单头单一往来单位，由业务层校验拦截。
     - **`split_policy` 处理**（在每个 Merge 组内继续细分）：
       - `none`：不再拆分。
       - `by_supplier`：按行 `SupplierID` 拆分（未指定供应商的行归入 `"unassigned"` 或按业务规则校验）。
       - `by_warehouse`：按行 `WarehouseID` 拆分（未指定仓库的行回退单头默认仓）。
       - `by_item_type`：按物料 `ItemType`（如 `goods` / `raw` / `service`）拆分。
3. **`field_mapping` 结构化约定**：
   采用白名单配置（JSONB），防止任意字段注入：
   ```json
   {
     "carryRemark": true,
     "carryPrice": true,
     "defaultWarehouseStrategy": "line_first",
     "expectedDateOffsetDays": 0
   }
   ```
   - `carryRemark`：是否将源单行备注带入下游行（默认 `true`）；
   - `carryPrice`：下推是否携带源单单价/税率（默认 `true`；设为 `false` 时下游重算最新价目表）；
   - `defaultWarehouseStrategy`：`line_first`（行仓优先，空则取单头仓）或 `header_first`。

---

### 2.3 阶段二：聚焦 A/B 类核心链路接入「分单 + 批量合单」与能力白名单守卫

#### 1) 规则配置保存守卫（`UpsertConvertRule`）与列表收口
在 [link.go](file:///e:/Golang/erp/server/modules/bill/internal/service/link.go) 的 `ListConvertRules` 与 `UpsertConvertRule` 中加入**规则能力白名单约束**：
- **默认展示收口**：`ListConvertRules` 支持 `configurableOnly=true`（前端管理页传参），仅返回上述 8 条可配置的核心规则，隐藏 9 条 C 类固定规则；
- **固定底线防篡改**：`UpsertConvertRule` 强制锁定 `requireSrcApproved = true`（拒绝接收 `false`）；
- **能力白名单校验**：
  - 对 **C 类 9 条固定规则**：禁止修改（拒绝设为停用、禁止非 `none` 策略或 `over_tolerance > 0`）；
  - 对 **4 条必需主链路**（`sal_quote_to_order`、`sal_order_to_outbound`、`sal_outbound_to_shipment`、`mfg_order_to_pick`）：禁止将 `enabled` 设为 `false`（唯一通路不允许停用）；
  - 对 **`mfg_order_to_pick`**：禁止配置 `merge_policy != "none"` 与 `over_tolerance > 0`；
  - 对 **`sal_outbound_to_shipment`**：禁止配置 `split_policy != "none"` 与 `over_tolerance > 0`；
  - 对 **`pur_req_to_po` / `sal_quote_to_order` / `sal_order_to_outbound`**：禁止配置 `over_tolerance > 0`；
- **全流转源单已审核对齐**：`bill.Link` 中对已配置规则统一强制要求源单为 `approved`（同步将 [02_bill_wf_config.sql](file:///e:/Golang/erp/server/scripts/demo_seed/sql/02_bill_wf_config.sql)、[seed.sql](file:///e:/Golang/erp/server/modules/bill/sql/seed.sql)、[tenant_init.go](file:///e:/Golang/erp/server/modules/bill/internal/service/tenant_init.go) 中的 `sal_outbound_to_shipment.require_src_approved` 改为 `true`，并在 `CreateShipment` / `UpdateShipment` 补齐已审出库单校验）。

#### 2) 统一返回契约与精简后的接口清单
现有单推接口保持向后兼容，新增或扩展批量返回字段：
- 保留原单推响应（当拆出多张单时，`bills` 返回全部单据摘要列表 `[{id, billNo, docStatus, warehouseId, supplierId, lineCount}]`，首张单作为主响应兼容旧前端调用）。
- **仅对 A/B 类（8 条核心流转）接入分单 / 批量合单接口**（C 类 9 条保持现有 1 对 1 接口，无需开发拆合单代码）：

| 业务链路（仅 A/B 类） | 规则编码 | 已有/新增接口 | 开放的合单维度 | 开放的分单维度 | 容差 |
|---|---|---|---|---|---|
| 采购申请 → 采购订单 | `pur_req_to_po` | 已有 `POST /pur/requisitions/:id/push-po`<br>新增 `POST /pur/requisitions/batch-push-po` | `none` / `by_partner`(建议供应商) / `manual` | `none` / `by_supplier` / `by_warehouse` / `by_item_type` | 锁定 `0%` |
| 采购订单 → 采购收料 | `pur_po_to_receive` | 已有 `POST /pur/orders/:id/push-receive`<br>新增 `POST /pur/orders/batch-push-receive` | `none` / `by_partner` / `manual` | `none` / `by_warehouse` / `by_item_type` | 支持配置 |
| 采购收料 → 采购入库 | `pur_receive_to_receipt` | 已有 `POST /pur/receives/:id/push-receipt`<br>新增 `POST /pur/receives/batch-push-receipt` | `none` / `by_partner` / `by_warehouse` / `manual` | `none` / `by_warehouse` | 支持配置 |
| 采购订单 → 采购入库 | `pur_po_to_receipt` | 已有 `POST /pur/orders/:id/push-receipt`<br>新增 `POST /pur/orders/batch-push-receipt` | `none` / `by_partner` / `by_warehouse` / `manual` | `none` / `by_warehouse` | 支持配置 |
| 销售报价 → 销售订单 | `sal_quote_to_order` | 已有 `POST /sal/quotations/:id/push-order`<br>新增 `POST /sal/quotations/batch-push-order` | `none` / `by_partner` / `manual` | `none` / `by_warehouse` / `by_item_type` | 锁定 `0%` |
| 销售订单 → 销售出库 | `sal_order_to_outbound` | 已有 `POST /sal/orders/:id/push-outbound`<br>新增 `POST /sal/orders/batch-push-outbound` | `none` / `by_partner` / `by_warehouse` / `manual` | `none` / `by_warehouse` / `by_item_type` | 锁定 `0%` |
| 销售出库 → 销售发运 | `sal_outbound_to_shipment` | 已有 `POST /sal/shipments` / 新增 `batch-push-shipment` | `by_partner` / `manual` | 锁定 `none` | 锁定 `0%` |
| 生产订单 → 生产领料 | `mfg_order_to_pick` | 已有 `POST /mfg/orders/:id/push-pick`（支持分单） | 锁定 `none` | `none` / `by_warehouse` / `by_item_type` | 锁定 `0%` |

#### 2) 关键细节与防呆约束
- **`pur_req_to_po` 按供应商分单**：若采购申请行未填 `suggested_supplier_id`，且下推弹窗未指定默认供应商，当 `split_policy = by_supplier` 时：
  - 若请求体传入了行级覆盖供应商，则按覆盖值拆分；
  - 若同一批既无行建议供应商又未指定默认供应商，在生成草稿单时拦截并提示「请购行第 N 行未指定供应商，无法按供应商分单」（或当目标订单允许暂存待定供应商时按空归组——因 `pur_order.supplier_id` 为 `NOT NULL`，必须拦截提示指定供应商）。
- **`sal_order_to_outbound` / `mfg_order_to_pick` 按仓库分单**：
  - 优先取明细行 `WarehouseID` / `IssueWhID`，为空时回退单头 `WarehouseID` / `TargetWhID`，再为空时取物料 `mdm_item.DefaultWhID`；
  - 若最终仍无仓库且规则为 `by_warehouse`，拦截提示「第 N 行未指定仓库」。
- **往来单位一致性守卫（针对 `manual` 手工合单）**：
  - 当目标单单头有单一客户/供应商（如 `pur_order`、`pur_receipt`、`sal_order`、`sal_outbound`）时，若操作员在 `manual` 模式下把**客户 A** 和 **客户 B** 的单据强行划入同一个目标分组，服务端返回 `400 Bad Request`：「手工合单组内存在多个往来单位（客户 A / 客户 B），同一张单据仅允许单一往来单位」。

---

### 2.4 阶段三：权限与接口清理
- 新增批量下推路由沿用各单据既有的 `Perm*Push` 权限码（如 `pur:requisition:push`、`pur:order:push`、`sal:order:push`、`mfg:pick:add`），不额外增加零散权限码。
- 在 [bill/module.go](file:///e:/Golang/erp/server/modules/bill/module.go) 补充只读路由 `GET /bill/convert-rules/resolve?ruleCode=...&srcType=...&tgtType=...`（权限 `bill:convert_rule:list` 或对已登录业务员开放查询当前生效规则的轻量接口），供前端下推弹窗实时展示当前命中的合单/分单/容差策略。

---

### 2.5 实施排期建议

| 阶段 | 工作内容 | 预计耗时 | 交付物 |
|---|---|---|---|
| **P1** | `bill` 中台纯函数分组器 `PlanConvertGroups`、`field_mapping` 解析、规则白名单守卫与单测 | 1 天 | `bill` 模块代码与单测 |
| **P2** | 8 条核心流转接入 `split_policy` 与批量合单 `batch-push-*` 接口 + 发运单关联出库强审 | 2~3 天 | `pur`/`sal`/`mfg` 服务层 + 路由 |
| **P3** | 前端 `PushConvertDrawer.vue`、列表批量下推按钮、`ConvertRuleView.vue` 收口与控件锁定 | 2 天 | 前端视图与公共组件 |
| **P4** | 自动化单元测试、集成事务测试与前端 E2E 回归（覆盖第 4 节全部 36 条用例） | 1~1.5 天 | 自动化测试集与对账报告 |

---

## 三、合单和分单 UI 设计

### 3.1 总体交互入口设计

1. **单据列表页（批量下推入口——仅限 A/B 类支持合单的列表）**
   - 适用页面：采购申请列表（[pur/requisition/index.vue](file:///e:/Golang/erp/web/src/modules/scm/pur/views/requisition/index.vue)）、采购订单列表（[pur/order/index.vue](file:///e:/Golang/erp/web/src/modules/scm/pur/views/order/index.vue)）、采购收料列表（[pur/receive/index.vue](file:///e:/Golang/erp/web/src/modules/scm/pur/views/receive/index.vue)）、销售报价列表（[sal/quotation/index.vue](file:///e:/Golang/erp/web/src/modules/scm/sal/views/quotation/index.vue)）、销售订单列表（[sal/order/index.vue](file:///e:/Golang/erp/web/src/modules/scm/sal/views/order/index.vue)）、销售出库列表（[sal/outbound/index.vue](file:///e:/Golang/erp/web/src/modules/scm/sal/views/outbound/index.vue) 仅批量生成发运）。
   - **生产订单（[mfg/order/index.vue](file:///e:/Golang/erp/web/src/modules/scm/mfg/views/order/index.vue)）与退货/退料入口**：不开放多单批量合并下推；生产订单保留单张点「下推领料」时按 `by_warehouse` 自动拆成多张领料单；退货/退料保留 1 对 1。
   - 交互变更：
     - 表格左侧增加复选框列（`type="selection"`），仅允许勾选「已审核、未关闭、剩余可下推数量 > 0」的行（不满足条件的行 `selectable` 禁用并 hover 提示原因）。
     - 工具栏增加「批量下推（已选 N 单）」按钮（单选 1 单或详情页点击原「下推」按钮时，复用同一个抽屉组件 `PushConvertDrawer.vue`）。
     - 页面加载时读取对应 `ruleCode` 的转换规则：若 `enabled === false`，按钮置灰并提示「当前转换规则已停用」。

2. **规则策略提示条（抽屉顶部）**
   - 抽屉打开时顶部固定展示当前命中的 BOTP 规则摘要 Tag：
     - 例如：`[规则已启用]  [合单：按伙伴合单 (by_partner)]  [分单：按仓库分单 (by_warehouse)]  [超额容差：5%]`
     - 若需人工补充参数（如 `pur_req_to_po` 缺失建议供应商、`sal_order_to_outbound` 缺失仓库），在顶部显示批量填充栏，一键补齐空值行。

---

### 3.2 通用下推确认抽屉（`PushConvertDrawer.vue`）原型布局

```text
+-----------------------------------------------------------------------------------+
| 下推生成采购订单 (规则: 采购申请转采购订单 pur_req_to_po)                        [X] |
+-----------------------------------------------------------------------------------+
| 策略标签: [合单: 按伙伴合单]  [分单: 按供应商分单]  [容差: 0%]                           |
| 提示: 已选 2 张采购申请（共 4 行明细），按当前规则将自动生成 【2 张】 采购订单草稿     |
+-----------------------------------------------------------------------------------+
| [ 模式切换（仅 manual 合单模式显示分组调整列；自动模式为实时只读预览） ]              |
|                                                                                   |
| ▼ 预览目标单 #1 —— 供应商：华强电子有限公司（预计合并自 PR-001, PR-002）              |
| +----+----------+----------+------+--------+--------+--------+------------------+ |
| | 选 | 源单号   | 物料     | 仓库 | 可推量 | 本次量 | 单价   | 目标分组 (manual) | |
| +----+----------+----------+------+--------+--------+--------+------------------+ |
| | ☑  | PR-001#1 | 电阻 10K | 主仓 | 100    | [100]  | [0.50] | [组 1 ▼]          | |
| | ☑  | PR-002#1 | 电容 1uF | 主仓 | 200    | [200]  | [0.80] | [组 1 ▼]          | |
| +----+----------+----------+------+--------+--------+--------+------------------+ |
|                                                                                   |
| ▼ 预览目标单 #2 —— 供应商：顺丰精密五金（来自 PR-001）                               |
| +----+----------+----------+------+--------+--------+--------+------------------+ |
| | ☑  | PR-001#2 | 外壳A    | 备仓 | 50     | [50 ]  | [12.0] | [组 2 ▼]          | |
| +----+----------+----------+------+--------+--------+--------+------------------+ |
|                                                                                   |
| [+ 新建目标分组 (仅 manual 模式)]                                                  |
+-----------------------------------------------------------------------------------+
|                                        [ 取消 ]  [ 确认下推生成 2 张草稿单 ]         |
+-----------------------------------------------------------------------------------+
```

#### 四种 `merge_policy` × `split_policy` 在抽屉里的行为差异

| 规则策略组合 | 选中多单（如 PR-001, PR-002）时的 UI 预览表现 | 用户可操作动作 |
|---|---|---|
| `merge=none` + `split=none` | 自动按源单号拆出 2 张预览卡片（PR-001 一张、PR-002 一张） | 可取消勾选部分行、修改「本次下推数量」 |
| `merge=by_partner` + `split=none` | 同供应商的 PR-001 与 PR-002 自动归入同一张预览卡片；不同供应商各自成卡 | 同上，卡片标题展示“合并自 PR-001, PR-002” |
| `merge=by_partner` + `split=by_warehouse` | 先按供应商合并，若同一供应商下明细行指向 A 仓与 B 仓，再拆成 2 张预览卡片（A 仓一张、B 仓一张） | 可在明细行切换目标仓库，卡片实时重算归组 |
| `merge=manual`（手工模式） | 默认按源单或单一初始组列出明细，每行右侧展示「目标分组」下拉（组 1 / 组 2 / + 新建分组） | 用户可自由勾选跨单据的部分行并分配到同一组，或拆分到新组；若同组存在不同供应商/客户，行内立即红色提示冲突 |

---

### 3.3 多单生成结果弹窗设计
当一次下推生成 **1 张** 下游草稿单时：保持现有体验，弹出 Toast 提示并直接跳转/打开该草稿编辑页。  
当一次下推生成 **≥ 2 张** 下游草稿单时：弹出「批量下推结果」弹窗：
- 列表展示每张新生成的单据：`单据编号`、`供应商/客户`、`仓库`、`明细行数`、`总数量`、`草稿状态`。
- 每行提供快捷操作按钮：**「去编辑」**（新标签页打开对应单据编辑页）、**「直接提交审批」**（若有提交权限）。
- 底部提供「关闭并刷新当前列表」。

---

### 3.4 转换规则配置页（`ConvertRuleView.vue`）UI 精简与防呆
在 [ConvertRuleView.vue](file:///e:/Golang/erp/web/src/modules/bill/views/ConvertRuleView.vue) 中做如下收口：
1. **列表只展示 8 条可配置核心流转**：传参 `configurableOnly=true`，隐藏 9 条固定 1 对 1 / 逆向流转，避免页面充斥不可修改或易误操作的规则；同步移除「新增规则」按钮（规则由系统预置，防止手工新建孤儿规则）。
2. **移除「需上游已审核」开关**：该项已固化为系统安全底线，不在页面中展示或允许关闭。
3. **能力白名单自动锁定控件**：
   - **路线开关 `enabled`**：仅 4 条采购多选一路径（`pur_req_to_po`、`pur_po_to_receive`、`pur_receive_to_receipt`、`pur_po_to_receipt`）允许切换启用/停用；4 条必需主链路锁定为「启用」；
   - **合/分单与容差控件**：按 1.3 节白名单自动锁定不支持的维度（如 `mfg_order_to_pick` 锁定 `合单=none` 与 `容差=0%`；`sal_outbound_to_shipment` 锁定 `分单=none` 与 `容差=0%`；`pur_req_to_po` / `sal_quote_to_order` / `sal_order_to_outbound` 锁定 `容差=0%`），在列表中对锁定的 `0%` 或无合分单列展示为 `-`。
4. **字段映射配置折叠面板（`fieldMapping`）**：
   - 用可视化开关/下拉替代裸 JSON 编辑：
     - 「携带源单单价与税率」（`carryPrice` 开关）
     - 「携带源单备注」（`carryRemark` 开关）
     - 「仓库取值优先级」（`line_first` 行仓优先 / `header_first` 单头优先）

---

## 四、自动化测试数据与正反向验证方案

### 4.1 标准化测试夹具数据（Fixture Seed）

测试环境统一在独立测试租户（如 `tenant_id = 00000099-...` 或测试事务内隔离租户）准备如下基准数据，避免污染正式数据：

#### 1) 基础资料（MDM）
| 实体 | 编码 / 标识 | 关键属性 | 用途 |
|---|---|---|---|
| 供应商 | `SUP-A`、`SUP-B` | 均已启用 | 验证 `by_partner` / `by_supplier` 合分单及冲突拦截 |
| 客户 | `CUS-A`、`CUS-B` | 均已启用 | 验证销售单据 `by_partner` 合单及混客户拦截 |
| 仓库 | `WH-01`（主仓）、`WH-02`（备仓） | 均已启用，测试用户具备权限 | 验证 `by_warehouse` 合分单 |
| 物料 | `ITM-G1` | `itemType = goods`、`needStock = true`、`defaultWh = WH-01` | 标准库存成品/原料 |
| 物料 | `ITM-G2` | `itemType = raw`、`needStock = true`、`defaultWh = WH-02` | 用于 `by_item_type` 与多仓库分单 |
| 物料 | `ITM-SRV` | `itemType = service`、`needStock = false` | 非入库物料（验证不可直推 `pur_receipt`） |

#### 2) 预设业务单据夹具
- **采购申请**：
  - `PR-OK-1`（已审核）：行 1（`ITM-G1`, qty=`100`, 建议 `SUP-A`, `WH-01`）、行 2（`ITM-G2`, qty=`50`, 建议 `SUP-B`, `WH-02`）
  - `PR-OK-2`（已审核）：行 1（`ITM-G1`, qty=`60`, 建议 `SUP-A`, `WH-01`）
  - `PR-NO-SUP`（已审核）：行 1（`ITM-G1`, qty=`20`, **无建议供应商**）
  - `PR-DRAFT`（草稿未审核）：行 1（`ITM-G1`, qty=`10`）
- **采购订单**：
  - `PO-A-1`（已审核, `SUP-A`）：行 1（`ITM-G1`, qty=`100`, `WH-01`）、行 2（`ITM-G2`, qty=`40`, `WH-02`）
  - `PO-A-2`（已审核, `SUP-A`）：行 1（`ITM-G1`, qty=`50`, `WH-01`）
  - `PO-B-1`（已审核, `SUP-B`）：行 1（`ITM-G1`, qty=`30`, `WH-01`）
  - `PO-CLOSED`（已审核且 `closed=true`）：行 1（`ITM-G1`, qty=`20`）
  - `PO-SRV`（已审核, `SUP-A`）：行 1（`ITM-SRV`, qty=`10`）
- **销售订单**：
  - `SO-C1-1`（已审核, `CUS-A`）：行 1（`ITM-G1`, qty=`100`, `WH-01`）、行 2（`ITM-G2`, qty=`30`, `WH-02`）
  - `SO-C1-2`（已审核, `CUS-A`）：行 1（`ITM-G1`, qty=`20`, `WH-01`）
  - `SO-C2-1`（已审核, `CUS-B`）：行 1（`ITM-G1`, qty=`15`, `WH-01`）
  - `SO-DRAFT`（草稿未审核, `CUS-A`）：行 1（`ITM-G1`, qty=`10`）
- **生产订单**：
  - `MO-1`（已审核已下达）：BOM 行 1（`ITM-G1`, 应领=`100`, `IssueWh=WH-01`）、BOM 行 2（`ITM-G2`, 应领=`50`, `IssueWh=WH-02`）

---

### 4.2 正向与反向测试用例矩阵（36 条）

#### A. 路线开关与源单已审底线校验（7 条）

| 用例编号 | 类型 | 测试场景 | 规则/参数配置 | 输入动作 | 预期结果 / 断言 |
|---|---|---|---|---|---|
| `TC-A01` | 正向 | 多选一采购路径启用且源单已审 | `pur_po_to_receipt`: `enabled=true` | `PO-A-1` 下推采购入库（qty=100） | 成功生成草稿 `GRN`，`bill_link` 写入成功，`PO-A-1.linked_qty=100` |
| `TC-A02` | 反向 | **禁用采购直推入库路线后拦截** | `pur_po_to_receipt`: `enabled=false`（强制先收料） | 调用 `PushOrderToReceipt(PO-A-1)` | 返回 400 错误「单据转换规则已停用」；DB 无新 `pur_receipt` 产生，事务完整回滚 |
| `TC-A03` | 反向 | **禁用请购直推采订路线后手工关联拦截** | `pur_req_to_po`: `enabled=false`（强制先询价） | 手工 `CreateOrder` 关联 `PR-OK-1#1` | 返回 400 错误「单据转换规则已停用」；无孤儿采购订单生成 |
| `TC-A04` | 正向 | 停用路线不影响已存在下游单作废/删除 | `pur_po_to_receipt`: `enabled=false` | 删除/作废此前已生成的草稿 `GRN` | 操作成功（`UnlinkTarget` 不受停用规则阻塞），`PO-A-1.linked_qty` 准确回退 |
| `TC-A05` | 反向 | **源单未审核被系统底线拦截** | 系统固定底线 | 手工 `CreateOutbound` 关联 `SO-DRAFT` | 返回 400 错误「上游单据未审核，禁止关联或下推」 |
| `TC-A06` | 反向 | **发运单关联草稿态出库单同样拦截** | 系统固定底线 | 调用 `CreateShipment` 关联草稿态销售出库单 | 返回 400 错误「上游出库单未审核，禁止发运关联」 |
| `TC-A07` | 反向 | **已关闭源单/源单行禁止下推** | 默认 | 对 `PO-CLOSED` 下推入库 | 返回 400 错误「单据已关闭」；`bill_link` 不新增记录 |

#### B. 超额容差与并发/换品拦截（7 条）

| 用例编号 | 类型 | 测试场景 | 规则/参数配置 | 输入动作 | 预期结果 / 断言 |
|---|---|---|---|---|---|
| `TC-B01` | 正向 | 容差范围内允许超收 | `pur_po_to_receipt`: `over_tolerance=5`, 全局=`0` | `PO-A-1#1`(qty=100) 入库 qty=`105` | 保存与审核过账均成功，`inv_stock` 增加 `105`，`PO-A-1.executed_qty=105` |
| `TC-B02` | 反向 | **超出规则容差被拦截** | `pur_po_to_receipt`: `over_tolerance=5` | `PO-A-1#1`(qty=100) 入库 qty=`105.01` | `validateOverReceipt` 与 `bill.Link` 均拦截报错，库存无变化 |
| `TC-B03` | 正向 | 分批累计恰好达到容差上限 | `pur_po_to_receipt`: `over_tolerance=5` | 第1批入 `60`，第2批入 `45`（累计 `105`） | 两批均成功，`PO-A-1#1.linked_qty=105` |
| `TC-B04` | 反向 | **分批累计超出容差被拦截** | `pur_po_to_receipt`: `over_tolerance=5` | 第1批入 `60`，第2批入 `46`（累计 `106`） | 第2批被拦截，提示「最大可关联 105，当前剩余可用 45」 |
| `TC-B05` | 反向 | **全局容差为 0 时退货/出库严禁超量** | 全局 `bill.push.over_tolerance=0`, `sal_order_to_outbound=0`, `pur_receipt_to_return=0` | `SO-C1-1#1`(100) 出库 `101`；`GRN`(100) 退料 `101` | 均被拦截报错（验证已修正旧版编码不匹配兜底放行 bug） |
| `TC-B06` | 反向 | **关联源单行禁止篡改物料或计量单位** | 默认 | 创建入库单传 `PO-A-1#1` 但改 `ItemID=ITM-G2` | `validateLinkSourceMatch` 拦截报错「禁止更换物料」 |
| `TC-B07` | 反向 | **并发下推防超关联（行锁验证）** | `pur_po_to_receipt`: `over_tolerance=0` | 两协程并发对 `PO-A-1#1`(100) 各入库 `60` | 仅 1 个成功，另 1 个在 `LockLines` 阻塞后被超额校验拦截，总 `linked_qty=60` |

#### C. 分单策略 (`split_policy`) 正反向（6 条）

| 用例编号 | 类型 | 测试场景 | 规则配置 | 输入动作 | 预期结果 / 断言 |
|---|---|---|---|---|---|
| `TC-C01` | 正向 | 生产领料按仓库自动分单 | `mfg_order_to_pick`: `split_policy=by_warehouse` | 对 `MO-1`（行1=`WH-01`, 行2=`WH-02`）点下推领料 | 生成 **2 张** 领料草稿：`MPK-1` 含 `ITM-G1`(`WH-01`)、`MPK-2` 含 `ITM-G2`(`WH-02`)；各自写入 `bill_link` |
| `TC-C02` | 正向 | 销售出库按仓库自动分单 | `sal_order_to_outbound`: `split_policy=by_warehouse` | 对 `SO-C1-1`（行1=`WH-01`, 行2=`WH-02`）点下推出库 | 生成 **2 张** 销售出库草稿，每张 `warehouse_id` 对应行仓库 |
| `TC-C03` | 正向 | 采购申请按供应商自动分单 | `pur_req_to_po`: `split_policy=by_supplier` | 对 `PR-OK-1`（行1=`SUP-A`, 行2=`SUP-B`）点下推订单 | 生成 **2 张** 采购订单草稿（`SUP-A` 1张、`SUP-B` 1张） |
| `TC-C04` | 正向 | `split_policy=none` 不拆单 | `mfg_order_to_pick`: `split_policy=none` | 对 `MO-1` 点下推领料 | 只生成 **1 张** 领料草稿，包含全部 2 行 BOM |
| `TC-C05` | 反向 | **按供应商分单时缺供应商拦截** | `pur_req_to_po`: `split_policy=by_supplier` | 对 `PR-NO-SUP` 直接点下推订单（不传默认供应商） | 返回 400 错误「未指定供应商，无法生成采购订单」；无草稿残留 |
| `TC-C06` | 反向 | **非入库物料直推采购入库拦截** | `pur_po_to_receipt`: `enabled=true` | 对 `PO-SRV`（含 `ITM-SRV`）直接下推采购入库 | 返回 400 错误「非入库物料不允许直接下推采购入库单」 |

#### D. 合单策略 (`merge_policy`) 正反向（6 条）

| 用例编号 | 类型 | 测试场景 | 规则配置 | 输入动作 | 预期结果 / 断言 |
|---|---|---|---|---|---|
| `TC-D01` | 正向 | `merge=none` 多单下推不合并也不拦截 | `pur_po_to_receipt`: `merge_policy=none`, `split_policy=none` | 批量勾选 `PO-A-1` 与 `PO-A-2`（同供应商）点批量下推 | 不报错、不合并，各自独立生成 **2 张** 入库单草稿 |
| `TC-D02` | 正向 | `by_partner` 同伙伴多单自动合并 | `sal_order_to_outbound`: `merge_policy=by_partner`, `split_policy=none` | 批量勾选 `SO-C1-1` 与 `SO-C1-2`（均为 `CUS-A`）批量下推 | 自动合并生成 **1 张** 销售出库草稿，包含两张订单的全部剩余行，`bill_link` 分别反写两张 SO |
| `TC-D03` | 正向 | `by_partner` 混选不同伙伴自动分组 | `sal_order_to_outbound`: `merge_policy=by_partner`, `split_policy=none` | 批量勾选 `SO-C1-1`(`CUS-A`)、`SO-C1-2`(`CUS-A`)、`SO-C2-1`(`CUS-B`) | 自动归组生成 **2 张** 出库草稿（`CUS-A` 合并为 1 张，`CUS-B` 1 张），**不报错** |
| `TC-D04` | 正向 | `by_warehouse` 同仓库多单合并 | `pur_po_to_receipt`: `merge_policy=by_warehouse`, `split_policy=none` | 批量勾选 `PO-A-1#1`(`WH-01`) 与 `PO-A-2#1`(`WH-01`) | 合并生成 1 张 `WH-01` 入库单 |
| `TC-D05` | 反向 | **批量勾选含未审核单据被整体拦截** | 系统固定底线 | 批量勾选 `[SO-C1-1, SO-DRAFT]` 点下推 | 返回 400 错误「`SO-DRAFT` 未审核」，`SO-C1-1` 也不应生成草稿（事务原子性） |
| `TC-D06` | 反向 | **所选单据已全部下推完毕无剩余量** | 默认 | `PO-A-2` 已全额入库后再点下推 | 返回 400 错误「无剩余可下推数量」 |

#### E. 「手工合单 (`manual`)」与「合单 + 分单组合」正反向（4 条）

| 用例编号 | 类型 | 测试场景 | 规则配置 | 输入动作 | 预期结果 / 断言 |
|---|---|---|---|---|---|
| `TC-E01` | 正向 | `manual` 手工跨单挑行合并 | `pur_po_to_receipt`: `merge_policy=manual`, `split_policy=none` | 勾选 `PO-A-1#1` 与 `PO-A-2#1` 指定为 `group="G1"` | 生成 1 张合并草稿，仅包含所选的 2 行 |
| `TC-E02` | 反向 | **`manual` 强行把不同伙伴并入同一组拦截** | `sal_order_to_outbound`: `merge_policy=manual` | 勾选 `SO-C1-1`(`CUS-A`) 与 `SO-C2-1`(`CUS-B`) 强行指定同一 `group="G1"` | 返回 400 错误「同组存在多个往来单位，禁止合并为同一张单据」 |
| `TC-E03` | 正向 | **合单 + 分单组合管线** | `sal_order_to_outbound`: `merge_policy=by_partner`, `split_policy=by_warehouse` | 批量勾选 `SO-C1-1`(`CUS-A`, 行1=`WH-01`, 行2=`WH-02`) 与 `SO-C1-2`(`CUS-A`, 行1=`WH-01`) | 先按 `CUS-A` 合并 3 行，再按仓库拆组，最终精确生成 **2 张** 出库单（`WH-01` 含 2 行、`WH-02` 含 1 行） |
| `TC-E04` | 正向 | `field_mapping` 开关生效 | `pur_req_to_po`: `field_mapping={"carryPrice":false,"carryRemark":true}` | `PR-OK-1` 下推采购订单 | 下推生成的 PO 行携带备注、但单价按当前价目表重算而非照搬请购估价 |

#### F. 事务回滚与全链路账实对账（2 条）

| 用例编号 | 类型 | 测试场景 | 预期结果 / 断言 |
|---|---|---|---|
| `TC-F01` | 反向 | **多单拆单中途异常整体回滚** | 批量/分单共 2 组，第 1 组成功创建、第 2 组因超额容差或无仓库失败 → 第 1 组生成的草稿与 `bill_link` 必须一并回滚（DB 计数不变） |
| `TC-F02` | 正向 | **全流程过账与删除部分拆分单后对账** | 合单/分单生成的下游单据部分审核过账、部分草稿作废后，执行 `go run ./cmd/dbinit -mode reconcile` 校验 `I1`~`I8` 差异全部为 `0` |

#### G. 规则能力白名单与底线防呆校验（4 条）

| 用例编号 | 类型 | 测试场景 | 输入动作 | 预期结果 / 断言 |
|---|---|---|---|---|
| `TC-G01` | 反向 | **禁止修改 C 类固定 1 对 1 规则（含退货/退料/询报价/完工）** | `UpsertConvertRule` 提交 `pur_receipt_to_return`（或 `sal_outbound_to_return`、`pur_rfq_to_quote`、`mfg_order_to_receipt`）设 `overTolerance=5`、`mergePolicy=by_partner` 或 `enabled=false` | 返回 400 错误拦截，保持 `enabled=true, none, 0%` |
| `TC-G02` | 反向 | **禁止为生产领料设置跨工单合单或通用容差** | `UpsertConvertRule` 提交 `mfg_order_to_pick` 设 `mergePolicy=by_partner` 或 `overTolerance=5` | 返回 400 错误拦截 |
| `TC-G03` | 反向 | **禁止关闭必需主链路的启用开关** | `UpsertConvertRule` 提交 `sal_order_to_outbound`、`sal_quote_to_order` 或 `mfg_order_to_pick` 设 `enabled=false` | 返回 400 错误「必需主链路不允许停用」 |
| `TC-G04` | 反向 | **禁止关闭「需源单已审核」底线** | `UpsertConvertRule` 提交任意规则传 `requireSrcApproved=false` | 返回 400 错误拦截（或服务端强制保持 `true`） |

---

### 4.3 自动化测试落地结构与执行命令

1. **后端纯函数单元测试**（无需外部 DB，毫秒级执行）：
   - `server/modules/bill/internal/service/convert_engine_test.go`：覆盖 `PlanConvertGroups`（全部 `merge_policy` × `split_policy` 组合、空键校验、字段映射解析）与现有 [link_test.go](file:///e:/Golang/erp/server/modules/bill/internal/service/link_test.go)。
2. **后端集成事务测试**（连接测试库事务回滚或测试租户隔离）：
   - `server/modules/scm/pur/internal/service/convert_integration_test.go`
   - `server/modules/scm/sal/internal/service/convert_integration_test.go`
   - `server/modules/scm/mfg/internal/service/convert_integration_test.go`
   - 覆盖 `TC-A01` ~ `TC-F02`（包含 `goroutine` 并发防超关联 `TC-B07`）。
3. **前端组件 / E2E 校验**：
   - `pnpm typecheck` 与 `pnpm build` 校验类型与打包；
   - 使用浏览器自动化（Playwright）验证「列表勾选多单 → `PushConvertDrawer` 分组预览数量与单据号 → 生成多单结果弹窗 → 禁用规则置灰提示」。
4. **标准执行命令**：
   ```powershell
   # 1. 后端编译、静态检查与全量单测
   cd server
   go build ./...
   go vet ./...
   go test ./modules/bill/... ./modules/scm/...

   # 2. 集成测试跑完后执行账实不变式对账
   go run ./cmd/dbinit -config config/config.yaml -mode reconcile

   # 3. 前端类型检查与构建
   cd ../web
   pnpm typecheck
   pnpm build
   ```
