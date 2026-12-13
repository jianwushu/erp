# 34. AI 与 MCP 接入设计（ERP 业务工具与安全治理）

> 对应需求：**「因为有 MCP 功能，故后续会考虑支持 AI 录入采购或销售或生产计划等（非刚需，只是一个想法），需要解决数据敏感问题以及 MCP 录入的任务计划都只是草稿，需要人为确认后发起流程，即起辅助作用。不过针对数据查询问题，MCP 提供基础 ERP 数据查询（需要解决数据敏感问题）」**。
>
> 直接基于 base-admin 已有 `server/modules/mcp/` 与 `k.Ext.AgentTool / AgentResource` 扩展点实现，**零重写协议层与 PAT 认证**。

## 1. 四条安全铁律（服务端强约束，不依赖 Prompt 承诺）

1. **只查脱敏数据**：所有 ERP MCP 查询 Tool 的返回值强制经过 `erpkit/mask.ApplyMCP(ctx, resp)`。默认最高返回 **S1** 级数据（物料、数量、状态、交期、进度、等级）；**S2（单价/成本/毛利/信用额度）默认屏蔽**，仅当 PAT 显式授予 `maxSensitivity = S2` 且归属账号具备对应 `erp:field:*` 权限时才放行；**S3（手机号/银行账号/税号/详细地址）永久禁止通过 MCP 返回**。
2. **写操作只能落草稿**：ERP 注册的写入类 MCP Tool **只允许创建 `doc_status = 'draft'`、`source_channel = 'mcp'` 的单据**；**严禁**注册 `submit` / `approve` / `unaudit` / `post` / `close` / `delete` 类 Tool。
3. **草稿必须人工确认才能提交**：`bill.Submit` 内置硬守卫——若 `source_channel == 'mcp'` 且 `ai_meta.confirmed_by == nil`，直接拒绝提交；必须由人在 Web 端「AI 草稿箱」或单据详情页核对预览结果后点击「确认并提交」。
4. **继承完整权限与限流审计**：沿用 base-admin 权限交集公式（`账号 RBAC ∩ 部门 DataScope ∩ 仓库权限 ∩ MCP 准入 ∩ PAT 白名单`），每次调用写 `sys_oper_log` 并记录 `ai_meta`（`toolName`、`tokenName`、`promptSummary`）。

## 2. 敏感数据治理细节

### 2.1 PAT 令牌级敏感上限（RFC-04）

在 `mcp_token` 增加 `max_sensitivity varchar(4) NOT NULL DEFAULT 'S1'`（可选值 `S0` / `S1` / `S2`，不允许设 `S3`），并在 `mcp/api` 暴露 `MaxSensitivity(ctx) string` 供 `erpkit/mask` 读取。

### 2.2 分级过滤效果示例（以查询采购订单为例）

| 字段 | 敏感级 | 默认 PAT (`S1`) | 高权 PAT (`S2` + `pur_price`) |
|---|---|---|---|
| 单号、日期、状态、供应商名称、信誉等级、物料、数量、已入库量、预计交期 | S0/S1 | ✅ 返回 | ✅ 返回 |
| 未税单价、含税单价、订单总额、预估节约额 | S2 | ❌ 剔除（不返回字段） | ✅ 返回 |
| 供应商联系人电话、银行账号、税号 | S3 | ❌ 永久剔除 | ❌ 永久剔除 |

### 2.3 批量与防拖库保护

- 所有 MCP 查询 Tool 强制分页上限 `pageSize <= 50`（不支持全表导出）。
- 仅返回摘要字段，不返回大文本与文件二进制内容。

## 3. MCP 只读查询 Tool 清单（`ext.RiskRead`）

| Tool 名称 | 归属模块 | 复用权限码 | 用途 | 最高敏感级 |
|---|---|---|---|---|
| `erp.item.search` | `mdm` | `mdm:item:list` | 按关键词/编码/分类搜索物料及规格、单位、安全库存 | S0 |
| `erp.bom.get` | `mdm` | `mdm:bom:list` | 查询某成品的默认/全部 BOM 结构与子件用量 | S0 |
| `erp.partner.search` | `mdm` | `mdm:supplier:list` / `mdm:customer:list` | 查询供应商/客户基本信息与信誉等级（不含联系方式/银行） | S1 |
| `erp.inv.stock_query` | `inv` | `inv:stock:list` | 查询物料现存量、预留量、可用量、预计入/出 | S1（成本 S2） |
| `erp.inv.alerts` | `inv` | `inv:alert:list` | 查询当前未处理的低库存、近效期、呆滞预警 | S1 |
| `erp.inv.projection` | `inv` | `inv:stock:list` | 查询某物料未来 N 天的每日供需结余推演 | S1 |
| `erp.pur.order_list` | `pur` | `pur:order:list` | 查询采购订单及执行/交期进度 | S1（价格 S2） |
| `erp.pur.price_compare_hint` | `pur` | `pur:compare:list` | 查询某物料候选供应商数量、交期、信誉等级（S2 时含报价区间） | S1/S2 |
| `erp.sal.order_list` | `sal` | `sal:order:list` | 查询销售订单、发货进度与关联生产进度 | S1（价格 S2） |
| `erp.mfg.order_list` | `mfg` | `mfg:order:list` | 查询生产订单、齐套率、缺料明细与完工进度 | S1 |
| `erp.plan.kitting_check` | `plan` | `plan:order:list` | 对指定成品与数量做齐套模拟，返回缺料清单 | S1 |
| `erp.bill.trace` | `bill` | `bill:trace:view` | 查询任意单据的上下游全链路单据状态 | S0 |

另注册只读 `AgentResource`：`erp://dicts/all`（业务字典）、`erp://warehouses`（当前用户有权仓库列表），帮助 LLM 准确填写编码。

## 4. MCP 草稿录入 Tool 清单（`ext.RiskWrite`，仅当 PAT `allow_write=true` 可见）

| Tool 名称 | 归属模块 | 复用权限码 | 行为 |
|---|---|---|---|
| `erp.pur.create_requisition_draft` | `pur` | `pur:req:add` | 创建**采购申请单草稿**（按物料编码/名称匹配，自动带出默认单位与参考价，返回草稿单号、Web 确认链接、模糊匹配歧义提示） |
| `erp.pur.create_order_draft` | `pur` | `pur:order:add` | 创建**采购订单草稿**（自动套用价目表/价税重算，附带预估花费预览摘要） |
| `erp.sal.create_forecast_draft` | `sal` | `sal:forecast:add` | 创建**销售计划草稿** |
| `erp.sal.create_order_draft` | `sal` | `sal:order:add` | 创建**销售订单草稿**（自动套用客户价目表与库存可用提示） |
| `erp.plan.create_demand_draft` | `plan` | `plan:demand:add` | 创建**手工需求/生产计划草稿**（附带齐套率与缺料摘要） |
| `erp.mfg.create_order_draft` | `mfg` | `mfg:order:add` | 创建**生产订单草稿**（自动展开默认 BOM 与缺料提示） |

### 模糊匹配与容错设计

- AI 传参往往是自然语言名称（如“给张三公司下 50 个 304 螺丝”）而非 UUID：Tool 入参同时接受 `itemCode` / `itemKeyword`；
  - 精确命中 1 条 → 写入草稿；
  - 命中多条或 0 条 → **不瞎猜**，返回候选列表让 AI 追问用户确认后再调用。
- 返回结果始终包含 `confirmUrl`（如 `/pur/requisition/detail/{id}`）与 `status: "draft_awaiting_human_confirm"`，提醒用户前往页面核对并提交。

## 5. Web 端「AI 草稿箱」与人工确认流

```mermaid
flowchart LR
    AI["外部/内置 AI Agent"] -->|MCP Tool| DRAFT["落库草稿<br/>doc_status=draft<br/>source_channel=mcp"]
    DRAFT --> INBOX["Web 端「AI 草稿箱」<br/>标明 AI 来源、生成时间、对话摘要"]
    INBOX --> REVIEW["人工打开单据页<br/>核对明细 + 右侧任务预览(花多少/赚多少)"]
    REVIEW -->|修改/确认| CONFIRM["点击「确认并提交」<br/>写入 ai_meta.confirmed_by → 进入正常审批流"]
    REVIEW -->|不需要| VOID["一键作废"]
```

- 在工作台首页（`dashboard:cards` 插槽）展示「待确认 AI 草稿」数量卡片，防止草稿被遗忘。
- 未来若接入内置前端 AI 助手，直接复用 `mcp/api.Executor` 进程内直调，享受完全一致的脱敏、权限与草稿护栏。
