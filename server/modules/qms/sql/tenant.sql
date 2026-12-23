-- qms 质量管理模块租户隔离补丁（注册 tenant 模块时在 erp 模式下人工执行）
SELECT tenant_enable('qms_iqc_inspection_template');
SELECT tenant_enable('qms_iqc_rule');
SELECT tenant_enable('qms_iqc_order');

-- 唯一索引改造为租户内唯一
DROP INDEX IF EXISTS uk_qms_iqc_template_item_code;
CREATE UNIQUE INDEX uk_qms_iqc_template_item_code
    ON qms_iqc_inspection_template (tenant_id, item_code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_qms_iqc_rule_sup_item;
CREATE UNIQUE INDEX uk_qms_iqc_rule_sup_item
    ON qms_iqc_rule (tenant_id, COALESCE(supplier_id, '00000000-0000-0000-0000-000000000000'::uuid), item_id)
    WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_qms_iqc_order_no;
CREATE UNIQUE INDEX uk_qms_iqc_order_no
    ON qms_iqc_order (tenant_id, order_no) WHERE deleted_at IS NULL;
