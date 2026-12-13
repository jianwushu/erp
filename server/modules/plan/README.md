# plan — 计划管理与 MRP 模块（WP-15）

## 概述

连接销售需求（SO / 销售计划 / 高概率商机）→ 库存与在途供应 → 生产订单（MO）与采购申请（PR / RFQ）。
核心交付：需求池与同月同物料预测冲减、低层码（LLC）自顶向下 MRP 运算（MTO 跟踪号隔离 + MTS 公共池 + 批量规则）、计划订单确认/调整/合并投放、计划采购成本视图（三套未税/含税预算 + 供应商切换）、齐套分析与销售一键下达生产快捷通道。

## 人工执行 SQL

```powershell
psql -d base_admin -f server/modules/plan/sql/schema.sql
psql -d base_admin -f server/modules/plan/sql/seed.sql
# 多租户场景：
psql -d base_admin -f server/modules/plan/sql/tenant.sql
```

## 相关业务参数（`bill_param`）

- `plan.forecast.consume_mode`：预测冲减模式 `month`（默认，同月同物料 SO 冲减预测）/ `none`
- `plan.mrp.horizon_days`：全量 MRP 运算展望天数（默认 `90`）
