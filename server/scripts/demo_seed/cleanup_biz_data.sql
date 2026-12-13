-- ============================================================================
-- 清理 ERP 业务单据、库存账实、审批实例与运行日志（保留系统底座、组织权限、配置与 MDM 基础资料）
-- 保留范围：
--   1. 系统底座与组织权限：sys_tenant*, sys_dept, sys_role*, sys_user*, sys_menu, sys_dict_*, sys_config, mcp_token, job_definition, msg_channel_config, notice_item
--   2. 单据与流程基础配置：bill_code_rule, bill_convert_rule, bill_param, bill_biz_flow, bill_period, wf_definition, wf_delegate, inv_alert_rule, fin_voucher_tpl
--   3. MDM 基础资料与图纸附件：mdm_*, file_object (biz_type IN ('mdm_item', 'mdm_bom'))
-- 清理范围：
--   全部 fin / mfg / plan / sal / pur 业务表、inv 库存账实与单据表、bill 运行时流水与单据关系、
--   wf 审批实例/任务/历史/抄送、msg_inbox、impexp_job、非基础资料附件、操作/登录/任务日志
-- 事务内原子执行，失败自动回滚
-- ============================================================================

DO $$
DECLARE
    v_tbl text;
    v_cnt bigint;
    v_biz_tables text[] := ARRAY[
        -- 1. fin 业务单据与凭证（保留 fin_voucher_tpl）
        'fin_voucher_item', 'fin_voucher',
        'fin_settle', 'fin_collection', 'fin_payment', 'fin_ar', 'fin_ap',
        -- 2. mfg 生产单据与成本差异（注意子表/引用表先于 mfg_order 删除）
        'mfg_cost_variance', 'mfg_receipt_item', 'mfg_receipt',
        'mfg_return_item', 'mfg_return', 'mfg_pick_item', 'mfg_pick',
        'mfg_shortage_log', 'mfg_order_bom', 'mfg_order',
        -- 3. plan 计划与 MRP
        'plan_order', 'plan_mrp_detail', 'plan_mrp_run', 'plan_demand',
        -- 4. sal 销售业务与客户评价
        'sal_customer_incident', 'sal_customer_eval', 'sal_customer_score',
        'sal_return_item', 'sal_return', 'sal_shipment',
        'sal_outbound_item', 'sal_outbound', 'sal_order_item', 'sal_order',
        'sal_quotation_item', 'sal_quotation', 'sal_forecast_item', 'sal_forecast',
        'sal_opportunity_item', 'sal_opportunity', 'sal_price_list_item', 'sal_price_list',
        -- 5. pur 采购业务与供应商考评
        'pur_supplier_incident', 'pur_supplier_eval', 'pur_supplier_score',
        'pur_return_item', 'pur_return', 'pur_receipt_item', 'pur_receipt',
        'pur_order_item', 'pur_order', 'pur_compare_item', 'pur_compare',
        'pur_quote_item', 'pur_quote', 'pur_rfq_supplier', 'pur_rfq_item', 'pur_rfq',
        'pur_requisition_item', 'pur_requisition', 'pur_price_list_item', 'pur_price_list',
        -- 6. inv 库存账实、流水、预留、盘点、预警日志（保留 inv_alert_rule）
        'inv_period_balance', 'inv_alert_log',
        'inv_count_diff_item', 'inv_count_diff', 'inv_count_item', 'inv_count', 'inv_count_plan',
        'inv_transfer_item', 'inv_transfer', 'inv_other_out_item', 'inv_other_out',
        'inv_other_in_item', 'inv_other_in', 'inv_init_item', 'inv_init',
        'inv_freeze', 'inv_serial_trace', 'inv_serial', 'inv_batch',
        'inv_reserve', 'inv_ledger', 'inv_cost', 'inv_stock',
        -- 7. bill 运行时表（保留 bill_code_rule / bill_convert_rule / bill_param / bill_biz_flow / bill_period）
        'bill_ai_draft', 'bill_reconcile_log', 'bill_outbox_consumed', 'bill_outbox',
        'bill_doc_log', 'bill_link', 'bill_code_seq',
        -- 8. workflow 审批运行数据（保留 wf_definition / wf_delegate）
        'wf_cc', 'wf_history', 'wf_task', 'wf_instance',
        -- 9. message / impexp / scheduler / core 运行日志
        'msg_inbox',
        'impexp_job',
        'job_run_log',
        'sys_oper_log', 'sys_login_log'
    ];
BEGIN
    FOREACH v_tbl IN ARRAY v_biz_tables LOOP
        IF to_regclass(v_tbl) IS NOT NULL THEN
            EXECUTE format('DELETE FROM %I', v_tbl);
        END IF;
    END LOOP;

    -- 仅清理非物料/BOM 的业务附件记录
    IF to_regclass('file_object') IS NOT NULL THEN
        DELETE FROM file_object WHERE biz_type NOT IN ('mdm_item', 'mdm_bom');
    END IF;

    -- 重置定时任务与 MCP 令牌运行状态
    IF to_regclass('job_definition') IS NOT NULL THEN
        UPDATE job_definition
        SET last_run_at = NULL, last_status = '', last_duration_ms = 0, last_error = '';
    END IF;
    IF to_regclass('mcp_token') IS NOT NULL THEN
        UPDATE mcp_token SET last_used_at = NULL;
    END IF;

    -- 清零校验
    FOREACH v_tbl IN ARRAY v_biz_tables LOOP
        IF to_regclass(v_tbl) IS NOT NULL THEN
            EXECUTE format('SELECT COUNT(*) FROM %I', v_tbl) INTO v_cnt;
            IF v_cnt > 0 THEN
                RAISE EXCEPTION 'Cleanup verification failed: table % still has % rows', v_tbl, v_cnt;
            END IF;
        END IF;
    END LOOP;

    RAISE NOTICE 'ERP transactional data, ledgers, workflow instances, and logs cleaned up cleanly.';
END $$;
