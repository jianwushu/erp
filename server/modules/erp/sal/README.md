# `sal` 销售管理子域

隶属 `erp` 聚合模块（`DependsOn = ["core", "bill", "mdm", "inv", "pur"]`），覆盖从价格体系、报价、订单（毛利监控与锁库）到出库/发运/退货与销售分析的完整闭环（共 15 张租户表）。

## 核心能力

- **销售价目表（`sal_price_list` / `_item`）与价目变更单（`sal_price_change` / `_item`）**：支持客户专属/价级/通用价目表与底价（`floor_price`）红线控制；审核后锁定（均无反审核），支持到期替换、手动截止（`POST /sal/price-lists/:id/close`）及局部价目变更。
- **4 级取价与历史售价**：对外提供 `POST /sal/price-lookup`、`GET /sal/history-prices` 及 `sal/api.Service`（`LookupPrice`、`CustomerHistoryPrices`）。
- **销售报价（`sal_quotation` / `_item`）、销售订单（`sal_order` / `_item`）与订单变更单（`sal_order_change` / `_item`）**：
  - 报价、订单、驾驶舱、订单导出与销售分析均接入 `authz.DataScope`（按 `dept_id / owner_id` 隔离）；
  - 订单保存/提交/审核计算 `est_cost / est_profit / est_margin_rate` 及 `low_margin` / `below_floor_price` 预警；审核时固化预估成本/毛利快照，按业务参数调用 `inv.Reserve(hard)` 锁库，反审核释放预留；
  - 支持单张/批量下推出库（`POST /sal/orders/batch-push-outbound`）、关闭与重新打开（`sal:{quotation,order}:reopen`）；订单变更单无反审核，支持 `GET /sal/line-changes` 行级变更下钻；
  - 录单库存查询：`GET /sal/order-stock`、`POST /sal/order-stock/batch`、`GET /sal/order-stock/options`（内部调用 `inv.QueryStockPick` 并遵循 L4 仓权，销售角色无需 `inv:stock:list` 权限即可选货）。
- **销售出库（`sal_outbound` / `_item`）、物流发运（`sal_shipment`）与销售退货（`sal_return` / `_item`）**：
  - 出库/退货接入 L4 仓库权限、库位归属校验与 `inv_bill_serial` 10w+ 序列号池，审核同事务调用 `inv.Post` 并核算实际出库成本/毛利、回写订单收入与成本；
  - 发运单支持发货（`dispatch`）与签收（`deliver`，均受 `sal:shipment:deliver` 控制），前端菜单归并至「物流管理（`/logistics/sal-shipment`）」。
- **销售分析报表**：`/api/v1/sal/analytics/{price-trend, price-compare, margin-analysis, customer-orders}`（支持 `outbound_net` 实际出库净额与 `order` 订单口径，以及指定客户指定时期的销售订单与销售退货单汇总/明细查询；支持在「销售毛利与业绩分析（按客户）」按已审核出库/退货口径打印对账单，以及在「客户订单/退单明细」严格按当前表格查出的订单/退货单明细调用 `sal.statement` 打印对账单）。

## 单据生命周期与审批流

| 单据 | 流程定义 `code` | 提交/审核入口 | 说明 |
|---|---|---|---|
| 销售价目表 / 价目变更单 / 订单变更单 | `sal_price_list` / `sal_price_change` / `sal_order_change` | `POST .../submit` | 统一经 `bill` 提交审批（无直审、无反审） |
| 销售报价单 / 销售订单 | `sal_quotation` / `sal_order` | `POST .../submit` | 统一经 `bill` 提交审批（无直审），支持关闭与 `reopen` |
| 销售出库单 / 销售退货单 | `sal_outbound` / `sal_return` | `POST .../audit` | 实物过账直审，经 `bill` 引擎记日志与反写 |

- 全部 8 类销售单据（含发运单）均接入 `docstate.Project` 统一状态投影。
- 注册对账检查器（`I4_SAL`、`I8_SAL`）与驾驶舱指标 `DashboardMetrics`。

## 人工执行 SQL

```powershell
psql "$DB_DSN" -f server/modules/erp/sal/sql/schema.sql
psql "$DB_DSN" -f server/modules/erp/sal/sql/tenant.sql
psql "$DB_DSN" -f server/modules/erp/sal/sql/seed.sql
```

- **数据表（15 张，全部租户隔离）**：`sal_price_list` / `_item`、`sal_price_change` / `_item`、`sal_quotation` / `_item`、`sal_order` / `_item`、`sal_order_change` / `_item`、`sal_outbound` / `_item`、`sal_shipment`、`sal_return` / `_item`。
- **隐藏编辑路由（8 条）**：全部 8 类销售单据均采用隐藏菜单专属页（`seed.sql` 菜单 ID `...50d0`、`...50e1~50e7`），新建/编辑/查看权限在页面内按 `add / edit / list` 校验（订单变更单仅需 `add` 或 `list`）。

## 业务参数（`bill_param`）与安全脱敏

| 参数键 | 默认值 | 说明 |
|---|---|---|
| `sal.margin.min_rate` | `10` | 最低毛利率红线（%），低于红线标记 `lowMargin` |
| `sal.order.reserve_on_approve` | `true` | 销售订单审核时自动硬预留库存 |
| `sal.order.reserve_partial` | `true` | 现货不足时是否允许部分锁库 |
| `sal.delivery.sender_company` | `""` | 销售出库/送货单打印默认送货单位（留空时自动回退当前租户或顶级部门名称） |
| `sal.delivery.sender_contact` | `""` | 销售出库/送货单打印默认送货联系人（留空时自动回退发货仓库负责人、租户/顶级部门联系人或制单人） |
| `sal.delivery.sender_phone` | `""` | 销售出库/送货单打印默认送货联系电话（留空时自动回退发货仓库负责人或租户/顶级部门联系电话） |
| `sal.delivery.sender_address` | `""` | 销售出库/送货单打印默认送货联系地址（留空时自动回退发货仓库地址） |

- 销售出库单打印（`sal.outbound`）自动解析收货方信息（优先关联发运单，缺失项回退客户主数据默认收货地址与默认联系人，电话遵循 `erp:field:partner_contact` 脱敏）与送货方信息（优先上述 `sal.delivery.sender_*` 业务参数，缺失项依次回退发货仓库、当前租户/顶级部门与制单人）。

- 销售价标注 `erp:field:sal_price`、成本标注 `erp:field:inv_cost`、毛利标注 `erp:field:margin`（均 S2）统一脱敏。
- 前端只读选项采用按需聚合 + 分页增量加载：
  - `GET /api/v1/sal/org-options` 支持 `?include=warehouses,currencies,taxRates,depts,users,paymentTerms,...` 按需裁剪（并发查库，不传参数时保持全量兼容）；
  - `GET /api/v1/sal/options/customers` 与 `GET /api/v1/sal/options/items` 提供关键词检索与分页增量加载（默认每页 10 条），配合前端通用组件 `RemoteSelect` 实现懒加载与触底翻页；
  - 销售订单列表接口（`GET /api/v1/sal/orders`）仅返回轻量 `OrderListItemDTO`（表格展示与行操作所需字段，批量解析客户/仓库/部门名称，消除 N+1），列表页首屏零 `org-options` 请求，筛选下拉按需/分页加载；
  - 销售订单查看详情（`mode=view`）由 `GetOrder` 直接回填展示名称（`customerName`/`warehouseName`/`deptName`/`ownerName`/`paymentTermName`），进入详情页零 `org-options` 请求。

## 权限码、导入导出、MCP 与前端

- **权限码（共 56 个）**：覆盖 `sal:{price_list,price_change,quotation,order,order_change,outbound,shipment,return}:*` 与 `sal:analytics:view`。
- **导入导出 Provider（2 个）**：`sal.price_list`、`sal.order`（导出受 `authz.DataScope` 隔离）。
- **MCP 工具（19 个）**：18 只读（`erp.sal.{order_list,order_get,order_stock,price_list_list,price_list_get,price_lookup,history_prices,quotation_list,quotation_get,order_change_list,order_change_get,line_changes,outbound_list,outbound_get,shipment_list,shipment_get,return_list,return_get}`）+ 1 写草稿（`erp.sal.create_order_draft`）。
- **前端（`web/src/modules/erp/sal`）**：9 组视图目录（8 类单据列表+专属编辑页及 `analytics`）；`api/` 拆分为 10 个文件并经 `api/index.ts` 统一导出。
