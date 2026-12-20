# `sal` 销售管理模块（WP-13 + WP-14）

覆盖从价目到退货的完整销售闭环（共 15 张表）：`销售价目表(SPL) / 销售价目变更单(SPC) → 销售报价(SQ) → 销售订单(SO) / 订单变更单(SOC) → 销售出库(SOT) / 发运(SHP) → 销售退货(SRT)`，并提供 4 级取价（含底价红线）、客户信用控制、数据权限隔离、多仓/库位校验、10w+ 序列号池与销售分析报表。

## 人工执行的 SQL

```powershell
psql $DSN -f server/modules/scm/sal/sql/schema.sql
psql $DSN -f server/modules/scm/sal/sql/seed.sql
# 多租户环境额外执行：
psql $DSN -f server/modules/scm/sal/sql/tenant.sql
```

### 存量库增量升级 SQL（已包含在 `schema.sql` 末尾）

```sql
ALTER TABLE sal_price_list ADD COLUMN IF NOT EXISTS replaced_from_id UUID;
ALTER TABLE sal_price_list_item ADD COLUMN IF NOT EXISTS closed BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE sal_outbound_item ADD COLUMN IF NOT EXISTS serial_pool_id UUID;
ALTER TABLE sal_outbound_item ADD COLUMN IF NOT EXISTS serial_count INT NOT NULL DEFAULT 0;
ALTER TABLE sal_return_item ADD COLUMN IF NOT EXISTS serial_pool_id UUID;
ALTER TABLE sal_return_item ADD COLUMN IF NOT EXISTS serial_count INT NOT NULL DEFAULT 0;
```

## 单据生命周期（与采购 `pur` 完全对齐）

| 单据 | 流程定义 `code` | 提交接口 | 提交权限 | 说明 |
|---|---|---|---|---|
| 销售价目表 | `sal_price_list` | `POST /sal/price-lists/:id/submit` | `sal:price_list:submit` | 统一走审批流（无直审、无反审），支持到期替换与截止 |
| 销售价目变更单 | `sal_price_change` | `POST /sal/price-changes/:id/submit` | `sal:price_change:submit` | 统一走审批流（无直审、无反审），审核原子反写原价目表 |
| 销售报价单 | `sal_quotation` | `POST /sal/quotations/:id/submit` | `sal:quotation:submit` | 统一走审批流（无直审），支持关闭与 `sal:quotation:reopen` 重新打开 |
| 销售订单 | `sal_order` | `POST /sal/orders/:id/submit` | `sal:order:submit` | 统一走审批流（无直审），支持关闭与 `sal:order:reopen` 重新打开 |
| 销售订单变更单 | `sal_order_change` | `POST /sal/order-changes/:id/submit` | `sal:order_change:submit` | 统一走审批流（无直审、无反审），支持 modify/add/cancel 行变更 |
| 销售出库单 | `sal_outbound` | 实物过账直审 `POST .../audit` | `sal:outbound:audit` | 接入 L4 多仓权限、库位归属校验与 `inv` 序列号池 |
| 销售退货单 | `sal_return` | 实物过账直审 `POST .../audit` | `sal:return:audit` | 接入 L4 多仓权限、库位归属校验与 `inv` 序列号池 |

- 全部 8 类业务单据（含发运管理 `sal_shipment`）均已接入 `docstate.Project` 统一状态投影与 `?status=` 筛选。
- 销售报价、销售订单、销售驾驶舱、订单导出与销售分析报表均已接入 `authz.DataScope`（按 `dept_id` / `owner_id` 隔离）。
- 关闭 / 重新打开均校验已审核状态、剩余可执行量与未完结下游单据草稿，并写入 `bill_doc_log`。

## 单据公用下拉选项（聚合只读）

`GET /api/v1/sal/org-options` 一次返回销售单据所需的下拉选项：`users` / `depts` 与 `customers` / `taxRates` / `currencies` / `paymentTerms`（经 `mdm/api.Service` 精简只读选项获取，不含联系人、银行、税号等敏感字段）。销售前端各页面统一从该接口取选项，不直接调用受 `mdm:*:list` 权限保护的基础资料列表接口。

## 销售分析报表

- `GET /api/v1/sal/analytics/price-trend`：销售价格趋势（按月/周，已关闭订单按已执行量折算）
- `GET /api/v1/sal/analytics/price-compare`：客户历史售价对比
- `GET /api/v1/sal/analytics/margin-analysis`：销售额与毛利分析（支持 `outbound_net` 实际出库净额与 `order` 订单口径，按客户/物料分组）

## 业务参数（`bill_param`）

| 键 | 默认值 | 说明 |
|---|---|---|
| `sal.credit.control` | `warn` | 信用控制：`off` / `warn` / `approve` / `block` |
| `sal.preview.cost_basis` | `avg` | 销售预览默认成本口径：`avg` / `bom_rollup` / `price_list` / `latest_pur` / `standard` |
| `sal.margin.min_rate` | `10` | 最低毛利率红线（%），低于红线标记 `lowMargin` 触发特批 |
| `sal.order.reserve_on_approve` | `true` | 销售订单审核时自动硬预留库存 |
| `sal.order.reserve_partial` | `true` | 现货不足时是否允许部分锁库 |

## 导入导出 Provider

- `sal.price_list`：销售价目表导入导出
- `sal.order`：销售订单导入导出（导出受 `authz.DataScope` 隔离，导入固定生成草稿）
