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
SELECT tenant_enable('mfg_mes_config');
SELECT tenant_enable('mfg_mes_push_log');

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
