-- bill 单据中台租户隔离补丁（注册 tenant 模块时人工执行）
SELECT tenant_enable('bill_code_rule');
SELECT tenant_enable('bill_code_seq');
SELECT tenant_enable('bill_convert_rule');
SELECT tenant_enable('bill_link');
SELECT tenant_enable('bill_param');
SELECT tenant_enable('bill_doc_log');
SELECT tenant_enable('bill_reconcile_log');
SELECT tenant_enable('bill_ai_draft');
SELECT tenant_enable('bill_voucher');
SELECT tenant_enable('bill_voucher_ref');

-- 唯一索引改造为租户内唯一
DROP INDEX IF EXISTS uk_bill_code_rule_bill_type;
CREATE UNIQUE INDEX uk_bill_code_rule_bill_type
    ON bill_code_rule (tenant_id, bill_type) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_bill_code_seq_rule_scope;
CREATE UNIQUE INDEX uk_bill_code_seq_rule_scope
    ON bill_code_seq (tenant_id, rule_code, scope_key);

DROP INDEX IF EXISTS uk_bill_convert_rule_code;
CREATE UNIQUE INDEX uk_bill_convert_rule_code
    ON bill_convert_rule (tenant_id, rule_code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_bill_link_tgt_src_line;
CREATE UNIQUE INDEX uk_bill_link_tgt_src_line
    ON bill_link (tenant_id, tgt_type, tgt_line_id, src_line_id);

DROP INDEX IF EXISTS uk_bill_param_key;
CREATE UNIQUE INDEX uk_bill_param_key
    ON bill_param (tenant_id, param_key) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_bill_reconcile_log_run_no;
CREATE UNIQUE INDEX uk_bill_reconcile_log_run_no
    ON bill_reconcile_log (tenant_id, run_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_bill_ai_draft_doc;
CREATE UNIQUE INDEX uk_bill_ai_draft_doc
    ON bill_ai_draft (tenant_id, bill_type, bill_id) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_bill_voucher_contract_no;
CREATE UNIQUE INDEX uk_bill_voucher_contract_no
    ON bill_voucher (tenant_id, doc_no)
    WHERE category = 'contract' AND status <> 'voided' AND doc_no <> '' AND deleted_at IS NULL;

DROP INDEX IF EXISTS uk_bill_voucher_ref;
CREATE UNIQUE INDEX uk_bill_voucher_ref
    ON bill_voucher_ref (tenant_id, voucher_id, bill_type, bill_id);

-- 若存量库仍存在历史 bill_attachment 表，幂等迁入 bill_voucher / bill_voucher_ref（保留原 tenant_id）
DO $$
BEGIN
    IF to_regclass('bill_attachment') IS NOT NULL THEN
        INSERT INTO bill_voucher (
            id, tenant_id, category, doc_no, code_mode, status, doc_date, amount,
            file_id, file_name, mime_type, size_bytes, has_thumb, remark,
            uploaded_by, uploaded_by_name, created_by, created_at, updated_by, updated_at, deleted_at
        )
        SELECT
            a.id, a.tenant_id, a.category, a.doc_no,
            CASE WHEN a.doc_no <> '' THEN 'manual' ELSE 'none' END,
            'archived', a.doc_date, a.amount,
            a.file_id, a.file_name, a.mime_type, a.size_bytes, a.has_thumb, a.remark,
            a.uploaded_by, a.uploaded_by_name, a.created_by, a.created_at, a.updated_by, a.updated_at, a.deleted_at
        FROM bill_attachment a
        WHERE a.deleted_at IS NULL
          AND NOT EXISTS (SELECT 1 FROM bill_voucher v WHERE v.id = a.id)
        ON CONFLICT DO NOTHING;

        INSERT INTO bill_voucher_ref (id, tenant_id, voucher_id, bill_type, bill_id, bill_no, created_by, created_at)
        SELECT
            a.id, a.tenant_id, a.id, a.bill_type, a.bill_id, '', a.created_by, a.created_at
        FROM bill_attachment a
        WHERE a.deleted_at IS NULL
          AND EXISTS (SELECT 1 FROM bill_voucher v WHERE v.id = a.id)
          AND NOT EXISTS (
              SELECT 1 FROM bill_voucher_ref r
              WHERE r.voucher_id = a.id AND r.bill_type = a.bill_type AND r.bill_id = a.bill_id
          )
        ON CONFLICT DO NOTHING;
    END IF;
END $$;
