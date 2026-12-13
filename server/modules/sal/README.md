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

## 导入导出 Provider

- `sal.price_list`：销售价目表导入导出
- `sal.order`：销售订单导入导出（导入固定生成草稿）
