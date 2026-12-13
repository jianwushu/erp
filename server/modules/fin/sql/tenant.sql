-- fin 财务接口模块多租户隔离补丁（注册 tenant 模块时人工执行）
SELECT tenant_enable('fin_ap');
SELECT tenant_enable('fin_ar');
SELECT tenant_enable('fin_payment');
SELECT tenant_enable('fin_collection');
SELECT tenant_enable('fin_settle');
SELECT tenant_enable('fin_voucher_tpl');
SELECT tenant_enable('fin_voucher');
SELECT tenant_enable('fin_voucher_item');

-- 唯一索引改造为租户内唯一
DROP INDEX IF EXISTS ux_fin_ap_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_fin_ap_no
    ON fin_ap (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_fin_ap_source;
CREATE UNIQUE INDEX IF NOT EXISTS ux_fin_ap_source
    ON fin_ap (tenant_id, source_bill_type, source_bill_id) WHERE source_bill_id IS NOT NULL AND deleted_at IS NULL;

DROP INDEX IF EXISTS ux_fin_ar_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_fin_ar_no
    ON fin_ar (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_fin_ar_source;
CREATE UNIQUE INDEX IF NOT EXISTS ux_fin_ar_source
    ON fin_ar (tenant_id, source_bill_type, source_bill_id) WHERE source_bill_id IS NOT NULL AND deleted_at IS NULL;

DROP INDEX IF EXISTS ux_fin_payment_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_fin_payment_no
    ON fin_payment (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_fin_collection_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_fin_collection_no
    ON fin_collection (tenant_id, bill_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_fin_voucher_tpl_code;
CREATE UNIQUE INDEX IF NOT EXISTS ux_fin_voucher_tpl_code
    ON fin_voucher_tpl (tenant_id, code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS ux_fin_voucher_no;
CREATE UNIQUE INDEX IF NOT EXISTS ux_fin_voucher_no
    ON fin_voucher (tenant_id, bill_no) WHERE deleted_at IS NULL;
