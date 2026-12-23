-- pur 采购管理模块租户隔离补丁（注册 tenant 模块时人工执行）
SELECT tenant_enable('pur_price_list');
SELECT tenant_enable('pur_price_list_item');
SELECT tenant_enable('pur_price_change');
SELECT tenant_enable('pur_price_change_item');
SELECT tenant_enable('pur_requisition');
SELECT tenant_enable('pur_requisition_item');
SELECT tenant_enable('pur_order');
SELECT tenant_enable('pur_order_item');
SELECT tenant_enable('pur_order_change');
SELECT tenant_enable('pur_order_change_item');
SELECT tenant_enable('pur_receive');
SELECT tenant_enable('pur_receive_item');
SELECT tenant_enable('pur_receipt');
SELECT tenant_enable('pur_receipt_item');
SELECT tenant_enable('pur_return');
SELECT tenant_enable('pur_return_item');
SELECT tenant_enable('pur_rfq');
SELECT tenant_enable('pur_rfq_item');
SELECT tenant_enable('pur_rfq_supplier');
SELECT tenant_enable('pur_quote');
SELECT tenant_enable('pur_quote_item');
SELECT tenant_enable('pur_shipment');

-- 唯一索引改造为租户内唯一
DROP INDEX IF EXISTS ux_pur_price_list_bill_no;
CREATE UNIQUE INDEX ux_pur_price_list_bill_no
    ON pur_price_list (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_pur_price_change_bill_no;
CREATE UNIQUE INDEX ux_pur_price_change_bill_no
    ON pur_price_change (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_pur_requisition_bill_no;
CREATE UNIQUE INDEX ux_pur_requisition_bill_no
    ON pur_requisition (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_pur_order_bill_no;
CREATE UNIQUE INDEX ux_pur_order_bill_no
    ON pur_order (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_pur_order_change_bill_no;
CREATE UNIQUE INDEX ux_pur_order_change_bill_no
    ON pur_order_change (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_pur_receive_bill_no;
CREATE UNIQUE INDEX ux_pur_receive_bill_no
    ON pur_receive (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_pur_receipt_bill_no;
CREATE UNIQUE INDEX ux_pur_receipt_bill_no
    ON pur_receipt (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_pur_return_bill_no;
CREATE UNIQUE INDEX ux_pur_return_bill_no
    ON pur_return (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_pur_rfq_bill_no;
CREATE UNIQUE INDEX ux_pur_rfq_bill_no
    ON pur_rfq (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_pur_rfq_supplier_pair;
CREATE UNIQUE INDEX ux_pur_rfq_supplier_pair
    ON pur_rfq_supplier (tenant_id, rfq_id, supplier_id);

DROP INDEX IF EXISTS ux_pur_quote_bill_no;
CREATE UNIQUE INDEX ux_pur_quote_bill_no
    ON pur_quote (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_pur_shipment_no;
CREATE UNIQUE INDEX ux_pur_shipment_no
    ON pur_shipment (tenant_id, shipment_no) WHERE deleted_at IS NULL;
