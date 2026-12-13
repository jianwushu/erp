-- bill 单据中台租户隔离补丁（注册 tenant 模块时人工执行）
SELECT tenant_enable('bill_code_rule');
SELECT tenant_enable('bill_code_seq');
SELECT tenant_enable('bill_convert_rule');
SELECT tenant_enable('bill_link');
SELECT tenant_enable('bill_biz_flow');
SELECT tenant_enable('bill_param');
SELECT tenant_enable('bill_period');
SELECT tenant_enable('bill_doc_log');
SELECT tenant_enable('bill_outbox');
SELECT tenant_enable('bill_outbox_consumed');
SELECT tenant_enable('bill_reconcile_log');
SELECT tenant_enable('bill_ai_draft');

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

DROP INDEX IF EXISTS uk_bill_biz_flow_type_event;
CREATE UNIQUE INDEX uk_bill_biz_flow_type_event
    ON bill_biz_flow (tenant_id, bill_type, trigger_event) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_bill_param_key;
CREATE UNIQUE INDEX uk_bill_param_key
    ON bill_param (tenant_id, param_key) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_bill_period_ym;
CREATE UNIQUE INDEX uk_bill_period_ym
    ON bill_period (tenant_id, year, month);

DROP INDEX IF EXISTS uk_bill_outbox_consumed;
CREATE UNIQUE INDEX uk_bill_outbox_consumed
    ON bill_outbox_consumed (tenant_id, event_id, consumer);

DROP INDEX IF EXISTS uk_bill_reconcile_log_run_no;
CREATE UNIQUE INDEX uk_bill_reconcile_log_run_no
    ON bill_reconcile_log (tenant_id, run_no) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_bill_ai_draft_doc;
CREATE UNIQUE INDEX uk_bill_ai_draft_doc
    ON bill_ai_draft (tenant_id, bill_type, bill_id) WHERE deleted_at IS NULL;
