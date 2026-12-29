-- sal 销售管理模块多租户改造脚本（需在 tenant/sql/schema.sql 之后执行）
SELECT tenant_enable('sal_price_list');
SELECT tenant_enable('sal_price_list_item');
SELECT tenant_enable('sal_price_change');
SELECT tenant_enable('sal_price_change_item');
SELECT tenant_enable('sal_quotation');
SELECT tenant_enable('sal_quotation_item');
SELECT tenant_enable('sal_order');
SELECT tenant_enable('sal_order_item');
SELECT tenant_enable('sal_order_change');
SELECT tenant_enable('sal_order_change_item');
SELECT tenant_enable('sal_outbound');
SELECT tenant_enable('sal_outbound_item');
SELECT tenant_enable('sal_shipment');
SELECT tenant_enable('sal_return');
SELECT tenant_enable('sal_return_item');

-- 将单租户唯一索引重建为租户内唯一索引
DROP INDEX IF EXISTS ux_sal_price_list_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_price_list_no ON sal_price_list (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_sal_price_change_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_price_change_no ON sal_price_change (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_sal_quotation_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_quotation_no ON sal_quotation (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_sal_order_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_order_no ON sal_order (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_sal_order_change_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_order_change_no ON sal_order_change (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_sal_outbound_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_outbound_no ON sal_outbound (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_sal_shipment_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_shipment_no ON sal_shipment (tenant_id, shipment_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_sal_return_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_return_no ON sal_return (tenant_id, bill_no) WHERE deleted_at IS NULL;
