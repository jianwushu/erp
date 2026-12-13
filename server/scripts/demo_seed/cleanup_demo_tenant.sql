-- ============================================================================
-- WP-22 演示租户安全清理脚本（一键零残留移除演示租户 00000000-0000-7000-8000-000000000099）
-- 绝对不污染平台内置租户（00000000-0000-7000-8000-000000000001）与其他业务租户
-- 事务内原子执行，失败自动回滚
-- ============================================================================

DO $$
DECLARE
    v_demo_tid uuid := '00000000-0000-7000-8000-000000000099';
    v_platform_tid uuid := '00000000-0000-7000-8000-000000000001';
    v_tbl text;
    v_cnt bigint;
    v_tables text[] := ARRAY[
        -- 1. fin
        'fin_voucher_item', 'fin_voucher', 'fin_voucher_tpl',
        'fin_settle', 'fin_collection', 'fin_payment', 'fin_ar', 'fin_ap',
        -- 2. mfg
        'mfg_cost_variance', 'mfg_receipt_item', 'mfg_receipt',
        'mfg_return_item', 'mfg_return', 'mfg_pick_item', 'mfg_pick',
        'mfg_shortage_log', 'mfg_order_bom', 'mfg_order',
        -- 3. plan
        'plan_order', 'plan_mrp_detail', 'plan_mrp_run', 'plan_demand',
        -- 4. sal
        'sal_customer_incident', 'sal_customer_eval', 'sal_customer_score',
        'sal_return_item', 'sal_return', 'sal_shipment',
        'sal_outbound_item', 'sal_outbound', 'sal_order_item', 'sal_order',
        'sal_quotation_item', 'sal_quotation', 'sal_forecast_item', 'sal_forecast',
        'sal_opportunity_item', 'sal_opportunity', 'sal_price_list_item', 'sal_price_list',
        -- 5. pur
        'pur_supplier_incident', 'pur_supplier_eval', 'pur_supplier_score',
        'pur_return_item', 'pur_return', 'pur_receipt_item', 'pur_receipt',
        'pur_order_item', 'pur_order', 'pur_compare_item', 'pur_compare',
        'pur_quote_item', 'pur_quote', 'pur_rfq_supplier', 'pur_rfq_item', 'pur_rfq',
        'pur_requisition_item', 'pur_requisition', 'pur_price_list_item', 'pur_price_list',
        -- 6. inv
        'inv_period_balance', 'inv_alert_log', 'inv_alert_rule',
        'inv_count_diff_item', 'inv_count_diff', 'inv_count_item', 'inv_count', 'inv_count_plan',
        'inv_transfer_item', 'inv_transfer', 'inv_other_out_item', 'inv_other_out',
        'inv_other_in_item', 'inv_other_in', 'inv_init_item', 'inv_init',
        'inv_freeze', 'inv_serial_trace', 'inv_serial', 'inv_batch',
        'inv_reserve', 'inv_ledger', 'inv_cost', 'inv_stock',
        -- 7. mdm
        'mdm_bom_image', 'mdm_bom_substitute', 'mdm_bom_item', 'mdm_bom',
        'mdm_role_warehouse', 'mdm_role_ext', 'mdm_location', 'mdm_warehouse',
        'mdm_partner_address', 'mdm_partner_contact', 'mdm_customer', 'mdm_supplier',
        'mdm_item_image', 'mdm_item_uom', 'mdm_item',
        'mdm_payment_term', 'mdm_currency', 'mdm_tax_rate', 'mdm_unit', 'mdm_category',
        -- 8. bill
        'bill_ai_draft', 'bill_reconcile_log', 'bill_outbox_consumed', 'bill_outbox',
        'bill_doc_log', 'bill_period', 'bill_param', 'bill_biz_flow',
        'bill_link', 'bill_convert_rule', 'bill_code_seq', 'bill_code_rule',
        -- 9. message / impexp / file / workflow / mcp / notice
        'msg_inbox', 'msg_channel_config',
        'impexp_job',
        'file_object',
        'wf_delegate', 'wf_cc', 'wf_history', 'wf_task', 'wf_instance', 'wf_definition',
        'mcp_token',
        'notice_item',
        -- 10. core 租户表
        'sys_oper_log', 'sys_login_log', 'sys_config',
        'sys_role_dept', 'sys_role_menu', 'sys_user_role',
        'sys_user', 'sys_role', 'sys_dept'
    ];
BEGIN
    IF v_demo_tid = v_platform_tid THEN
        RAISE EXCEPTION 'SAFETY GUARD: Refuse to delete platform tenant (%)!', v_platform_tid;
    END IF;

    FOREACH v_tbl IN ARRAY v_tables LOOP
        IF to_regclass(v_tbl) IS NOT NULL THEN
            EXECUTE format('DELETE FROM %I WHERE tenant_id = $1', v_tbl) USING v_demo_tid;
        END IF;
    END LOOP;

    DELETE FROM sys_tenant WHERE id = v_demo_tid;

    -- 零残留校验
    FOREACH v_tbl IN ARRAY v_tables LOOP
        IF to_regclass(v_tbl) IS NOT NULL THEN
            EXECUTE format('SELECT COUNT(*) FROM %I WHERE tenant_id = $1', v_tbl) INTO v_cnt USING v_demo_tid;
            IF v_cnt > 0 THEN
                RAISE EXCEPTION 'Cleanup verification failed: table % still has % rows for demo tenant', v_tbl, v_cnt;
            END IF;
        END IF;
    END LOOP;

    RAISE NOTICE 'Demo tenant (%) cleaned up cleanly with 0 residue.', v_demo_tid;
END $$;
