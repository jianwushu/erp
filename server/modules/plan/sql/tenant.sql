-- plan 计划管理模块多租户接入脚本（WP-15）

SELECT tenant_enable('plan_demand');
SELECT tenant_enable('plan_mrp_run');
SELECT tenant_enable('plan_mrp_detail');
SELECT tenant_enable('plan_order');

-- 唯一索引改造为租户内唯一
DROP INDEX IF EXISTS uq_plan_demand_bill_no;
CREATE UNIQUE INDEX IF NOT EXISTS uq_plan_demand_bill_no ON plan_demand (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uq_plan_mrp_run_no;
CREATE UNIQUE INDEX IF NOT EXISTS uq_plan_mrp_run_no ON plan_mrp_run (tenant_id, run_no);

DROP INDEX IF EXISTS uq_plan_order_bill_no;
CREATE UNIQUE INDEX IF NOT EXISTS uq_plan_order_bill_no ON plan_order (tenant_id, bill_no) WHERE deleted_at IS NULL;
