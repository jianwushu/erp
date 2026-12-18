
-- ==================== inv/tenant.sql ====================
-- inv 库存管理模块租户隔离补丁（注册 tenant 模块时人工执行）
SELECT tenant_enable('inv_stock');
SELECT tenant_enable('inv_cost');
SELECT tenant_enable('inv_ledger');
SELECT tenant_enable('inv_reserve');
SELECT tenant_enable('inv_batch');
SELECT tenant_enable('inv_serial');
SELECT tenant_enable('inv_serial_trace');
SELECT tenant_enable('inv_freeze');

-- WP-10 库内单据、盘点、预警与月结快照
SELECT tenant_enable('inv_init');
SELECT tenant_enable('inv_init_item');
SELECT tenant_enable('inv_other_in');
SELECT tenant_enable('inv_other_in_item');
SELECT tenant_enable('inv_other_out');
SELECT tenant_enable('inv_other_out_item');
SELECT tenant_enable('inv_transfer');
SELECT tenant_enable('inv_transfer_item');
SELECT tenant_enable('inv_count_plan');
SELECT tenant_enable('inv_count');
SELECT tenant_enable('inv_count_item');
SELECT tenant_enable('inv_count_diff');
SELECT tenant_enable('inv_count_diff_item');

-- 唯一索引改造为租户内唯一
DROP INDEX IF EXISTS uk_inv_stock_dim;
CREATE UNIQUE INDEX uk_inv_stock_dim
    ON inv_stock (tenant_id, warehouse_id, location_id, item_id, batch_id, stock_status);

DROP INDEX IF EXISTS uk_inv_cost_scope_item;
CREATE UNIQUE INDEX uk_inv_cost_scope_item
    ON inv_cost (tenant_id, scope_id, item_id);

DROP INDEX IF EXISTS uk_inv_ledger_no;
CREATE UNIQUE INDEX uk_inv_ledger_no
    ON inv_ledger (tenant_id, ledger_no);

DROP INDEX IF EXISTS uk_inv_ledger_idempotent;
CREATE UNIQUE INDEX uk_inv_ledger_idempotent
    ON inv_ledger (tenant_id, bill_type, bill_id, post_seq, bill_line_id, direction)
    WHERE reversal_of IS NULL;

DROP INDEX IF EXISTS uk_inv_ledger_reversal_of;
CREATE UNIQUE INDEX uk_inv_ledger_reversal_of
    ON inv_ledger (tenant_id, reversal_of)
    WHERE reversal_of IS NOT NULL;

DROP INDEX IF EXISTS uk_inv_batch_item_no;
CREATE UNIQUE INDEX uk_inv_batch_item_no
    ON inv_batch (tenant_id, item_id, batch_no);

DROP INDEX IF EXISTS uk_inv_serial_no;
CREATE UNIQUE INDEX uk_inv_serial_no
    ON inv_serial (tenant_id, serial_no);

DROP INDEX IF EXISTS uk_inv_init_bill_no;
CREATE UNIQUE INDEX uk_inv_init_bill_no
    ON inv_init (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_inv_other_in_bill_no;
CREATE UNIQUE INDEX uk_inv_other_in_bill_no
    ON inv_other_in (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_inv_other_out_bill_no;
CREATE UNIQUE INDEX uk_inv_other_out_bill_no
    ON inv_other_out (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_inv_transfer_bill_no;
CREATE UNIQUE INDEX uk_inv_transfer_bill_no
    ON inv_transfer (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_inv_count_plan_no;
CREATE UNIQUE INDEX uk_inv_count_plan_no
    ON inv_count_plan (tenant_id, plan_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_inv_count_no;
CREATE UNIQUE INDEX uk_inv_count_no
    ON inv_count (tenant_id, count_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_inv_count_diff_bill_no;
CREATE UNIQUE INDEX uk_inv_count_diff_bill_no
    ON inv_count_diff (tenant_id, bill_no) WHERE deleted_at IS NULL;

-- ==================== pur/tenant.sql ====================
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
SELECT tenant_enable('pur_receipt');
SELECT tenant_enable('pur_receipt_item');
SELECT tenant_enable('pur_return');
SELECT tenant_enable('pur_return_item');
SELECT tenant_enable('pur_rfq');
SELECT tenant_enable('pur_rfq_item');
SELECT tenant_enable('pur_rfq_supplier');
SELECT tenant_enable('pur_quote');
SELECT tenant_enable('pur_quote_item');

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

-- ==================== sal/tenant.sql ====================
-- sal 销售管理模块多租户改造脚本（需在 tenant/sql/schema.sql 之后执行）
SELECT tenant_enable('sal_price_list');
SELECT tenant_enable('sal_price_list_item');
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

-- ==================== mfg/tenant.sql ====================
-- mfg 生产管理模块多租户接入脚本（WP-16 + WP-17）

SELECT tenant_enable('mfg_order');
SELECT tenant_enable('mfg_order_bom');
SELECT tenant_enable('mfg_order_change');
SELECT tenant_enable('mfg_order_change_item');
SELECT tenant_enable('mfg_shortage_log');
SELECT tenant_enable('mfg_pick');
SELECT tenant_enable('mfg_pick_item');
SELECT tenant_enable('mfg_return');
SELECT tenant_enable('mfg_return_item');
SELECT tenant_enable('mfg_receipt');
SELECT tenant_enable('mfg_receipt_item');

-- 唯一索引改造为租户内唯一
DROP INDEX IF EXISTS uq_mfg_order_bill_no;
CREATE UNIQUE INDEX IF NOT EXISTS uq_mfg_order_bill_no ON mfg_order (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uq_mfg_order_change_bill_no;
CREATE UNIQUE INDEX IF NOT EXISTS uq_mfg_order_change_bill_no ON mfg_order_change (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uq_mfg_pick_bill_no;
CREATE UNIQUE INDEX IF NOT EXISTS uq_mfg_pick_bill_no ON mfg_pick (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uq_mfg_return_bill_no;
CREATE UNIQUE INDEX IF NOT EXISTS uq_mfg_return_bill_no ON mfg_return (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uq_mfg_receipt_bill_no;
CREATE UNIQUE INDEX IF NOT EXISTS uq_mfg_receipt_bill_no ON mfg_receipt (tenant_id, bill_no) WHERE deleted_at IS NULL;
