# `pur` 采购管理子域

隶属 `erp` 聚合模块（`DependsOn = ["core", "bill", "mdm", "inv"]`），覆盖从价格体系、寻源比价定标到采购执行（订单/收料/入库/退料/发运）与采购分析的完整业务闭环（共 22 张租户表）。

## 核心能力

### 1. 价格体系与寻源比价
- **采购价目表（`pur_price_list` / `_item`）与价目变更单（`pur_price_change` / `_item`）**：支持供应商专属（`supplier`）与通用（`general`）价目表、阶梯量与有效期；审核后锁定（均不支持反审核），整表替换走到期替换 + 手动截止（`POST /pur/price-lists/:id/close`），局部调价/增行/停用走价目变更单。
- **候选供应商价格聚合（`pur/api.Service` & `GET /pur/best-price`）**：`PriceCandidates` 与 `LookupBestPrice` 按「有效供应商价目表 → 有效通用价目表 → 历史采购订单价」取价（不从 `mdm_item.ref_pur_price` 自动带价）。
- **采购申请（`pur_requisition` / `_item`）**：支持预估单价/金额（独立权限 `erp:field:pur_est_price`，与采购价 `erp:field:pur_price` 隔离）、下推询价（`count_qty = false` 仅追溯，拦截进行中重复询价）及单张/批量下推采购订单（`POST /pur/requisitions/batch-push-po`）。
- **采购询价（`pur_rfq` / `_item` / `_supplier`）、供应商报价（`pur_quote` / `_item`）与比价定标**：
  - 询价发布（`POST /pur/rfqs/:id/submit`）直通进入询价中，发布后未定标/未关闭前支持动态增补供应商（`POST /pur/rfqs/:id/suppliers`）或移出未报价供应商（`DELETE /pur/rfqs/:id/suppliers/:supplierId`）；
  - 详情内嵌横向比价定标抽屉（`CompareDrawer`），支持拆单中标、非最低价理由必填与 `pur_rfq_award` 定标审批流，定标后可沉淀价目表并一键拆单生成采购订单。

### 2. 采购执行与零散采购收口
- **采购订单（`pur_order` / `_item`）与订单变更单（`pur_order_change` / `_item`）**：支持多单位换算、多币种、含税/未税、运费杂费、关闭/反关闭，支持单张/批量下推收料单（`batch-push-receive`）或入库单（`batch-push-receipt`），支持按订单信息填充内嵌「紫辰微-采购合同模板.docx」下载 Word 合同（`GET /pur/orders/:id/contract`，合同编号取自单据附件中生成的合同/票据编号，未生成时拦截提示，文件名为 `采购合同_{合同编号}.docx`，签署日期默认为当天，明细表按实际行数输出，联系人/电话留空，自动执行 `DataScope`、采购价脱敏与供应商收款账号 S3 权限校验），订单详情/列表展示预估与实际执行偏差；变更单审核后不支持反审核，原子反写订单行与上游申请行并支持 `GET /pur/line-changes` 行级下钻。
- **采购收料单（`pur_receive` / `_item`）与零散采购收口**：
  - 位于 PO 与入库单之间，区分需入库物料（`need_stock = true`，审核后单张/批量下推入库）与非入库物料（`need_stock = false`，审核即完结不入仓）；
  - **零散采购（`purchase_mode = sporadic`）统一从收料单发起**（禁止直接新建无来源收料单的零散入库单）：`supplier_id` 允许为空，记录购买渠道、店铺名、平台订单号（`GET /pur/receives/check-ext-order` 防重）与商品链接（`product_url`），通用可选 `buyer_id` / `tracking_no`。
- **采购入库单（`pur_receipt` / `_item`）与采购退料单（`pur_return` / `_item`）**：
  - 支持 BOTP 转换规则超收容差校验、L4 仓库权限守卫、批次/效期与 `inv_bill_serial` 10w+ 序列号池、外部订单防重（`GET /pur/receipts/check-ext-order`）及 `qms` IQC 质检守卫回调；
  - 审核同事务调用 `inv.Post(in/out)`（入库成本按 `pur.tax.deductible` 决定未税或含税）并经 `bill_link` 反写上游执行量，反审核调用 `inv.Reverse` 冲销。
- **采购发运单（`pur_shipment`）**：跟踪供应商发货与签收（`dispatch / deliver`），前端菜单归并至「物流管理（`/logistics/pur-shipment`）」，采购订单列表/详情页提供快捷创建/查看发运入口。
- **采购分析报表**：`/api/v1/pur/analytics/{price-trend, price-compare, cost-analysis}`（已关闭订单在订单口径下按实际收货量折算）。

## 单据生命周期与审批流

| 单据 | 流程定义 `code` | 提交/审核入口 | 说明 |
|---|---|---|---|
| 采购申请 / 价目表 / 价目变更 / 采购订单 / 订单变更 | `pur_requisition` / `pur_price_list` / `pur_price_change` / `pur_order` / `pur_order_change` | `POST .../submit` | 统一经 `bill` 提交审批（无直审）；未启用流程时同事务直审通过；价目表/价目变更/订单变更无反审核 |
| 采购询价定标 | `pur_rfq_award` | `POST /pur/rfqs/:id/award` | 询价发布无需审批；比价定标走审批流 |
| 采购收料 / 入库 / 退料 | `pur_receive` / `pur_receipt` / `pur_return` | `POST .../audit` | 实物过账直审，经 `bill` 引擎记日志与反写 |

- 采购申请、询价、订单支持关闭与重新打开（权限分离：`pur:{requisition,rfq,order}:reopen`）；全类单据接入 `docstate.Project` 统一状态投影。
- 注册对账检查器（`I4_PUR`、`I8_PUR`）与驾驶舱指标 `DashboardMetrics`。

## 人工执行 SQL

```powershell
psql "$DB_DSN" -f server/modules/erp/pur/sql/schema.sql
psql "$DB_DSN" -f server/modules/erp/pur/sql/tenant.sql
psql "$DB_DSN" -f server/modules/erp/pur/sql/seed.sql
```

- **数据表（22 张，全部租户隔离）**：`pur_price_list` / `_item`、`pur_price_change` / `_item`、`pur_requisition` / `_item`、`pur_rfq` / `_item` / `_supplier`、`pur_quote` / `_item`、`pur_order` / `_item`、`pur_order_change` / `_item`、`pur_receive` / `_item`、`pur_receipt` / `_item`、`pur_return` / `_item`、`pur_shipment`。
- **隐藏编辑路由（11 条）**：全部 11 类采购单据的新建/编辑/查看均使用专属隐藏菜单页（`seed.sql` 菜单 ID `...4201~420b`）。

## 业务参数（`bill_param`）与敏感字段

| 参数键 | 默认值 | 说明 |
|---|---|---|
| `pur.tax.deductible` | `true` | 进项税是否可抵扣（决定入库成本取未税或含税） |
| `pur.compare.weight_price` | `60` | 比价综合评分：价格权重 |
| `pur.compare.weight_lead` | `20` | 比价综合评分：交期权重 |
| `pur.compare.weight_credit` | `20` | 比价综合评分：信誉权重 |

所有采购单价/金额标注 `erp:field:pur_price`（S2）、申请预估价标注 `erp:field:pur_est_price`、入账成本标注 `erp:field:inv_cost`，返回前统一经 `mask.Apply` 脱敏。前端统一从按需聚合只读接口 `GET /api/v1/pur/org-options?include=...` 与分页接口 `GET /api/v1/pur/options/{suppliers,items}` 拉取选项。

## 对外契约、权限码、导入导出、MCP 与前端

- **对外 `api` 契约（`pur/api/api.go`）**：`PriceCandidates`、`LookupBestPrice`、`CreateRequisitionDraft`、`RequisitionBriefs`、`ListReceiptOptions`、`GetReceiptOption`、`RegisterReceiptInspectGuard`。
- **权限码（共 67 个）**：覆盖 `pur:{price_list,price_change,requisition,rfq,quote,order,order_change,receive,receipt,return,shipment,analytics}:*`。
- **导入导出 Provider（3 个）**：`pur.price_list`、`pur.price_list_item`、`pur.order`。
- **MCP 工具（19 个）**：17 只读（`erp.pur.{order_list,order_get,requisition_list,requisition_get,price_list_list,price_list_get,best_price,price_candidates,price_change_list,price_change_get,order_change_list,order_change_get,line_changes,receipt_list,receipt_get,return_list,return_get}`）+ 2 写草稿（`erp.pur.{create_requisition_draft,create_order_draft}`）。
- **前端（`web/src/modules/erp/pur`）**：12 组视图目录（11 类单据列表+专属编辑页及 `analytics`）、`CompareDrawer.vue`、`QuickQuoteDrawer.vue`；`api/` 拆分为 13 个文件并经 `api/index.ts` 统一导出。
