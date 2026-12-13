-- sal 销售管理模块多租户改造脚本（需在 tenant/sql/schema.sql 之后执行）
SELECT tenant_enable('sal_price_list');
SELECT tenant_enable('sal_price_list_item');
SELECT tenant_enable('sal_opportunity');
SELECT tenant_enable('sal_opportunity_item');
SELECT tenant_enable('sal_forecast');
SELECT tenant_enable('sal_forecast_item');
SELECT tenant_enable('sal_quotation');
SELECT tenant_enable('sal_quotation_item');
SELECT tenant_enable('sal_order');
SELECT tenant_enable('sal_order_item');
SELECT tenant_enable('sal_outbound');
SELECT tenant_enable('sal_outbound_item');
SELECT tenant_enable('sal_shipment');
SELECT tenant_enable('sal_return');
SELECT tenant_enable('sal_return_item');
SELECT tenant_enable('sal_customer_score');
SELECT tenant_enable('sal_customer_eval');
SELECT tenant_enable('sal_customer_incident');

-- 将单租户唯一索引重建为租户内唯一索引
DROP INDEX IF EXISTS ux_sal_price_list_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_price_list_no ON sal_price_list (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_sal_opportunity_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_opportunity_no ON sal_opportunity (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_sal_forecast_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_forecast_no ON sal_forecast (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_sal_quotation_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_quotation_no ON sal_quotation (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_sal_order_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_order_no ON sal_order (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_sal_outbound_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_outbound_no ON sal_outbound (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_sal_shipment_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_shipment_no ON sal_shipment (tenant_id, shipment_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_sal_return_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_return_no ON sal_return (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_sal_customer_score_period;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_customer_score_period ON sal_customer_score (tenant_id, customer_id, period_month);

DROP INDEX IF EXISTS ux_sal_customer_eval_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_customer_eval_no ON sal_customer_eval (tenant_id, bill_no) WHERE deleted_at IS NULL;
