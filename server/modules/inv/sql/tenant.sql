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
SELECT tenant_enable('inv_alert_rule');
SELECT tenant_enable('inv_alert_log');
SELECT tenant_enable('inv_period_balance');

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

DROP INDEX IF EXISTS uk_inv_alert_log_active;
CREATE UNIQUE INDEX uk_inv_alert_log_active
    ON inv_alert_log (tenant_id, warehouse_id, item_id, alert_type) WHERE status = 'active';

DROP INDEX IF EXISTS uk_inv_period_balance_dim;
CREATE UNIQUE INDEX uk_inv_period_balance_dim
    ON inv_period_balance (tenant_id, year, month, warehouse_id, item_id);
