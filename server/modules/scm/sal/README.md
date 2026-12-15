# `sal` 销售管理模块（WP-13 + WP-14）

覆盖从商机到退货的完整销售闭环：`商机(OPP) / 销售计划(SFC) → 销售报价(SQ) → 销售订单(SO) → 销售出库(SOT) / 发运(SHP) → 销售退货(SRT)`，并提供销售价目表（含底价）、4 级取价、客户信用控制与销售任务动态预览（赚多少钱）。

## 人工执行的 SQL

```powershell
psql $DSN -f server/modules/sal/sql/schema.sql
psql $DSN -f server/modules/sal/sql/seed.sql
# 多租户环境额外执行：
psql $DSN -f server/modules/sal/sql/tenant.sql
```

## 业务参数（`bill_param`）

| 键 | 默认值 | 说明 |
|---|---|---|
| `sal.credit.control` | `warn` | 信用控制：`off` / `warn` / `approve` / `block` |
| `sal.preview.cost_basis` | `avg` | 销售预览默认成本口径：`avg` / `bom_rollup` / `price_list` / `latest_pur` / `standard` |
| `sal.margin.min_rate` | `10` | 最低毛利率红线（%），低于红线标记 `lowMargin` 触发特批 |
| `sal.opp.min_prob_for_plan` | `70` | 商机允许发起预投生产的最低赢单概率（%） |
| `sal.order.reserve_on_approve` | `true` | 销售订单审核时自动硬预留库存 |
| `sal.order.reserve_partial` | `true` | 现货不足时是否允许部分锁库 |

## 单据生命周期（与采购 pur 对齐）

| 单据 | 流程定义 `code` | 提交接口 | 提交权限 | 直审权限 |
|---|---|---|---|---|
| 销售价目表 | `sal_price_list` | `POST /sal/price-lists/:id/submit` | `sal:price_list:submit` | `sal:price_list:audit`（另有 `POST /sal/price-lists/:id/close` 手动截止） |
| 销售报价单 | `sal_quotation` | `POST /sal/quotations/:id/submit` | `sal:quotation:submit` | `sal:quotation:audit` |
| 销售订单 | `sal_order` | `POST /sal/orders/:id/submit` | `sal:order:submit` | `sal:order:audit` |
| 销售订单变更单 | `sal_order_change` | `POST /sal/order-changes/:id/submit` | `sal:order_change:submit` | `sal:order_change:audit` |
| 销售出库单 | `sal_outbound` | 实物过账直审 | — | `sal:outbound:audit` |
| 销售退货单 | `sal_return` | 实物过账直审 | — | `sal:return:audit` |

- 提交/审核/反审核统一委托 `bill` 引擎；销售价目表审核后不可反审核（已移除 `sal:price_list:unaudit`），改用「新建下期价目表 + 截止旧表」；销售订单变更单审核后不可反审核。
- 订单审核固化预估成本/毛利快照；订单行返回 `changeStatus` 并支持 `GET /sal/line-changes?srcType=sal_order&srcLineId=` 下钻变更历史。
- 存量库升级 SQL：`server/modules/scm/sal/sql/upgrade_20261215_lifecycle.sql`。

## 导入导出 Provider

- `sal.price_list`：销售价目表导入导出
- `sal.order`：销售订单导入导出（导入固定生成草稿）
