-- =============================================================================
-- 存量库去租户化迁移脚本（多租户 -> 单体无租户模式）
-- =============================================================================
-- 适用场景：已取消 server/modules/registry.go 中的 tenant 模块注册，
--           需要将既有启用过 tenant.sql 的 PostgreSQL 数据库恢复为单体无租户结构。
--
-- 执行前必读：
--   1. 请先备份数据库！
--   2. 若当前库中存在多个租户的数据（例如平台租户 + 业务/演示租户），
--      请先根据实际需要修改下方 STEP 1 中的 v_keep_tenant_id 并取消注释，
--      删除不需要保留的租户数据，否则重建唯一索引时会因编码/用户名重复而失败。
--      （如果库中只有一个租户的数据，可直接跳过 STEP 1。）
--   3. 执行完成后，请清空 Redis 缓存并重启后端服务（旧缓存带 t:{tid}: 前缀），
--      然后运行 `go run ./cmd/server --check` 验证零异常。
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- STEP 1（按需启用）：多租户存量数据裁剪（仅保留一个租户的数据）
-- -----------------------------------------------------------------------------
-- 如需保留平台租户，填 '00000000-0000-7000-8000-000000000001'；
-- 如需保留演示/业务租户 demo_mfg，填 '00000000-0000-7000-8000-000000000099'；
-- 取消以下 DO 块注释并替换为实际要保留的 tenant_id：
/*
DO $$
DECLARE
    v_keep_tenant_id uuid := '00000000-0000-7000-8000-000000000099'::uuid;
    r record;
BEGIN
    FOR r IN
        SELECT c.table_name
        FROM information_schema.columns c
        JOIN information_schema.tables t
          ON t.table_schema = c.table_schema AND t.table_name = c.table_name
        WHERE c.table_schema = current_schema()
          AND c.column_name = 'tenant_id'
          AND t.table_type = 'BASE TABLE'
    LOOP
        EXECUTE format('DELETE FROM %I WHERE tenant_id <> %L', r.table_name, v_keep_tenant_id);
    END LOOP;
END $$;
*/

-- -----------------------------------------------------------------------------
-- STEP 2：清理 tenant 模块菜单、表与辅助函数
-- -----------------------------------------------------------------------------
DELETE FROM sys_role_menu
WHERE menu_id IN (SELECT id FROM sys_menu WHERE module = 'tenant');

DELETE FROM sys_menu WHERE module = 'tenant';

DROP TABLE IF EXISTS sys_tenant CASCADE;
DROP TABLE IF EXISTS sys_tenant_package CASCADE;

DROP FUNCTION IF EXISTS tenant_enable(text, uuid);
DROP FUNCTION IF EXISTS erp_seed_tenant_common(uuid);
DROP FUNCTION IF EXISTS erp_seed_tenant_common_by_code(text);

-- -----------------------------------------------------------------------------
-- STEP 3：移除当前 schema 下全部业务表的 tenant_id 列
--         （会自动级联删除 idx_<table>_tenant 及含 tenant_id 的复合唯一索引）
-- -----------------------------------------------------------------------------
DO $$
DECLARE
    r record;
BEGIN
    FOR r IN
        SELECT c.table_name
        FROM information_schema.columns c
        JOIN information_schema.tables t
          ON t.table_schema = c.table_schema AND t.table_name = c.table_name
        WHERE c.table_schema = current_schema()
          AND c.column_name = 'tenant_id'
          AND t.table_type = 'BASE TABLE'
        ORDER BY c.table_name
    LOOP
        EXECUTE format('ALTER TABLE %I DROP COLUMN IF EXISTS tenant_id', r.table_name);
    END LOOP;
END $$;

-- -----------------------------------------------------------------------------
-- STEP 4：按各模块 schema.sql 重建原不带 tenant_id 的唯一索引
-- -----------------------------------------------------------------------------

-- core
CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_user_username ON sys_user (username) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_role_code ON sys_role (code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_config_key ON sys_config (key) WHERE deleted_at IS NULL;

-- mcp
CREATE UNIQUE INDEX IF NOT EXISTS uk_mcp_token_hash ON mcp_token (token_hash) WHERE deleted_at IS NULL;

-- platform
CREATE UNIQUE INDEX IF NOT EXISTS uk_msg_scene_route_code ON msg_scene_route (scene_code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_watermark_config_key ON sys_watermark_config (config_key) WHERE deleted_at IS NULL;

-- scheduler
CREATE UNIQUE INDEX IF NOT EXISTS uk_job_definition_key ON job_definition (job_key) WHERE deleted_at IS NULL;

-- workflow
CREATE UNIQUE INDEX IF NOT EXISTS uk_wf_definition_code ON wf_definition (code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_wf_definition_biz_active ON wf_definition (biz_type) WHERE deleted_at IS NULL AND status = 1 AND biz_type <> '';

-- erp/bill
CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_code_rule_bill_type ON bill_code_rule (bill_type) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_code_seq_rule_scope ON bill_code_seq (rule_code, scope_key);
CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_convert_rule_code ON bill_convert_rule (rule_code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_link_tgt_src_line ON bill_link (tgt_type, tgt_line_id, src_line_id);
CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_param_key ON bill_param (param_key) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_reconcile_log_run_no ON bill_reconcile_log (run_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_ai_draft_doc ON bill_ai_draft (bill_type, bill_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_voucher_contract_no ON bill_voucher (doc_no) WHERE category = 'contract' AND status <> 'voided' AND doc_no <> '' AND deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_voucher_ref ON bill_voucher_ref (voucher_id, bill_type, bill_id);

-- erp/mdm
CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_category_code ON mdm_category (COALESCE(parent_id, '00000000-0000-0000-0000-000000000000'::uuid), cat_code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_category_code_seq_cat_scope ON mdm_category_code_seq (category_id, scope_key);
CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_unit_code ON mdm_unit (unit_code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_tax_rate_code ON mdm_tax_rate (tax_code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_currency_code ON mdm_currency (currency_code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_payment_term_code ON mdm_payment_term (term_code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_item_code ON mdm_item (item_code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_item_uom_item_unit ON mdm_item_uom (item_id, unit_id);
CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_supplier_code ON mdm_supplier (supplier_code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_customer_code ON mdm_customer (customer_code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_warehouse_code ON mdm_warehouse (wh_code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_location_wh_code ON mdm_location (warehouse_id, loc_code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_role_ext_role ON mdm_role_ext (role_id);
CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_role_warehouse_pair ON mdm_role_warehouse (role_id, warehouse_id);
CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_bom_code ON mdm_bom (bom_code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_bom_default_parent ON mdm_bom (parent_item_id) WHERE is_default AND doc_status = 'approved' AND deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_bom_substitute_item_sub ON mdm_bom_substitute (bom_item_id, sub_item_id);

-- erp/inv
CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_stock_dim ON inv_stock (warehouse_id, location_id, item_id, batch_id, stock_status);
CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_cost_scope_item ON inv_cost (scope_id, item_id);
CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_ledger_no ON inv_ledger (ledger_no);
CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_ledger_idempotent ON inv_ledger (bill_type, bill_id, post_seq, bill_line_id, direction) WHERE reversal_of IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_ledger_reversal_of ON inv_ledger (reversal_of) WHERE reversal_of IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_batch_item_no ON inv_batch (item_id, batch_no);
CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_serial_no ON inv_serial (serial_no);
CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_bill_serial_pool_sn ON inv_bill_serial (pool_id, serial_no);
CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_init_bill_no ON inv_init (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_other_in_bill_no ON inv_other_in (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_other_out_bill_no ON inv_other_out (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_transfer_bill_no ON inv_transfer (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_count_plan_no ON inv_count_plan (plan_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_count_no ON inv_count (count_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_count_diff_bill_no ON inv_count_diff (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_alert_log_active ON inv_alert_log (warehouse_id, item_id, batch_id, alert_type) WHERE status = 'active';
CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_requisition_bill_no ON inv_requisition (bill_no) WHERE deleted_at IS NULL;

-- erp/pur
CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_price_list_bill_no ON pur_price_list (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_price_change_bill_no ON pur_price_change (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_requisition_bill_no ON pur_requisition (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_order_bill_no ON pur_order (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_order_change_bill_no ON pur_order_change (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_receive_bill_no ON pur_receive (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_receipt_bill_no ON pur_receipt (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_return_bill_no ON pur_return (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_rfq_bill_no ON pur_rfq (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_rfq_supplier_pair ON pur_rfq_supplier (rfq_id, supplier_id);
CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_quote_bill_no ON pur_quote (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_shipment_no ON pur_shipment (shipment_no) WHERE deleted_at IS NULL;

-- erp/sal
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_price_list_no ON sal_price_list (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_price_change_no ON sal_price_change (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_quotation_no ON sal_quotation (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_order_no ON sal_order (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_order_change_no ON sal_order_change (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_outbound_no ON sal_outbound (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_shipment_no ON sal_shipment (shipment_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_return_no ON sal_return (bill_no) WHERE deleted_at IS NULL;

-- erp/mfg
CREATE UNIQUE INDEX IF NOT EXISTS uq_mfg_order_bill_no ON mfg_order (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_mfg_order_change_bill_no ON mfg_order_change (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_mfg_pick_bill_no ON mfg_pick (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_mfg_return_bill_no ON mfg_return (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_mfg_receipt_bill_no ON mfg_receipt (bill_no) WHERE deleted_at IS NULL;

-- erp/qms
CREATE UNIQUE INDEX IF NOT EXISTS uk_qms_iqc_template_item_code ON qms_iqc_inspection_template (item_code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_qms_iqc_rule_sup_item ON qms_iqc_rule (COALESCE(supplier_id, '00000000-0000-0000-0000-000000000000'::uuid), item_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_qms_iqc_order_no ON qms_iqc_order (order_no) WHERE deleted_at IS NULL;

COMMIT;
