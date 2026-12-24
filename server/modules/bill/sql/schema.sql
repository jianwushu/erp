-- bill 单据中台模块表结构（PostgreSQL 16+，人工执行，严禁 AutoMigrate）
-- 不含 tenant_id，多租户隔离由 sql/tenant.sql 注入。

-- 1. 单据编码规则
CREATE TABLE IF NOT EXISTS bill_code_rule (
    id           uuid PRIMARY KEY,
    bill_type    varchar(40)  NOT NULL,
    name         varchar(64)  NOT NULL DEFAULT '',
    prefix       varchar(20)  NOT NULL,
    date_fmt     varchar(16)  NOT NULL DEFAULT 'yyyyMMdd',
    seq_len      smallint     NOT NULL DEFAULT 4,
    reset_policy varchar(16)  NOT NULL DEFAULT 'day', -- day | month | year | never
    allow_gap    boolean      NOT NULL DEFAULT false,
    remark       varchar(255) NOT NULL DEFAULT '',
    version      int          NOT NULL DEFAULT 1,
    created_by   uuid,
    created_at   timestamptz  NOT NULL DEFAULT now(),
    updated_by   uuid,
    updated_at   timestamptz  NOT NULL DEFAULT now(),
    deleted_at   timestamptz
);

-- bill_code_rule 字段备注
COMMENT ON COLUMN bill_code_rule.id           IS '主键ID（UUIDv7）';
COMMENT ON COLUMN bill_code_rule.bill_type    IS '单据类型（业务单据唯一标识）';
COMMENT ON COLUMN bill_code_rule.name         IS '编码规则名称';
COMMENT ON COLUMN bill_code_rule.prefix       IS '单号前缀';
COMMENT ON COLUMN bill_code_rule.date_fmt     IS '日期格式（如 yyyyMMdd）';
COMMENT ON COLUMN bill_code_rule.seq_len      IS '流水号位数';
COMMENT ON COLUMN bill_code_rule.reset_policy IS '流水号重置周期：day按日 / month按月 / year按年 / never不重置';
COMMENT ON COLUMN bill_code_rule.allow_gap    IS '是否允许流水号跳号';
COMMENT ON COLUMN bill_code_rule.remark       IS '备注';
COMMENT ON COLUMN bill_code_rule.version      IS '乐观锁版本号';
COMMENT ON COLUMN bill_code_rule.created_by   IS '创建人用户ID';
COMMENT ON COLUMN bill_code_rule.created_at   IS '创建时间';
COMMENT ON COLUMN bill_code_rule.updated_by   IS '更新人用户ID';
COMMENT ON COLUMN bill_code_rule.updated_at   IS '更新时间';
COMMENT ON COLUMN bill_code_rule.deleted_at   IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_code_rule_bill_type
    ON bill_code_rule (bill_type) WHERE deleted_at IS NULL;

-- 2. 单据编码序列
CREATE TABLE IF NOT EXISTS bill_code_seq (
    id         uuid PRIMARY KEY,
    rule_code  varchar(40) NOT NULL,
    scope_key  varchar(64) NOT NULL,
    seq        bigint      NOT NULL DEFAULT 0,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- bill_code_seq 字段备注
COMMENT ON COLUMN bill_code_seq.id         IS '主键ID（UUIDv7）';
COMMENT ON COLUMN bill_code_seq.rule_code  IS '编码规则编码（对应 bill_code_rule.bill_type）';
COMMENT ON COLUMN bill_code_seq.scope_key  IS '序列作用域键（按重置周期生成）';
COMMENT ON COLUMN bill_code_seq.seq        IS '当前已分配的最大流水号';
COMMENT ON COLUMN bill_code_seq.updated_at IS '更新时间';

CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_code_seq_rule_scope
    ON bill_code_seq (rule_code, scope_key);

-- 3. 单据转换规则（BOTP）
CREATE TABLE IF NOT EXISTS bill_convert_rule (
    id                   uuid PRIMARY KEY,
    rule_code            varchar(64)    NOT NULL,
    name                 varchar(80)    NOT NULL DEFAULT '',
    src_type             varchar(40)    NOT NULL,
    tgt_type             varchar(40)    NOT NULL,
    enabled              boolean        NOT NULL DEFAULT true,
    merge_policy         varchar(24)    NOT NULL DEFAULT 'none', -- none | by_partner | by_warehouse | manual
    split_policy         varchar(24)    NOT NULL DEFAULT 'none', -- none | by_supplier | by_warehouse | by_item_type
    over_tolerance       numeric(7,4)   NOT NULL DEFAULT 0,
    require_src_approved boolean        NOT NULL DEFAULT true,
    field_mapping        jsonb          NOT NULL DEFAULT '{}'::jsonb,
    remark               varchar(255)   NOT NULL DEFAULT '',
    version              int            NOT NULL DEFAULT 1,
    created_by           uuid,
    created_at           timestamptz    NOT NULL DEFAULT now(),
    updated_by           uuid,
    updated_at           timestamptz    NOT NULL DEFAULT now(),
    deleted_at           timestamptz
);

-- bill_convert_rule 字段备注
COMMENT ON COLUMN bill_convert_rule.id                   IS '主键ID（UUIDv7）';
COMMENT ON COLUMN bill_convert_rule.rule_code            IS '转换规则编码';
COMMENT ON COLUMN bill_convert_rule.name                 IS '规则名称';
COMMENT ON COLUMN bill_convert_rule.src_type             IS '源单据类型';
COMMENT ON COLUMN bill_convert_rule.tgt_type             IS '目标单据类型';
COMMENT ON COLUMN bill_convert_rule.enabled              IS '是否启用';
COMMENT ON COLUMN bill_convert_rule.merge_policy         IS '合并策略：none不合并 / by_partner按往来单位 / by_warehouse按仓库 / manual手工';
COMMENT ON COLUMN bill_convert_rule.split_policy         IS '拆分策略：none不拆分 / by_supplier按供应商 / by_warehouse按仓库 / by_item_type按物料类型';
COMMENT ON COLUMN bill_convert_rule.over_tolerance       IS '超量容差比例（小数）';
COMMENT ON COLUMN bill_convert_rule.require_src_approved IS '是否要求源单已审核';
COMMENT ON COLUMN bill_convert_rule.field_mapping        IS '字段映射配置 JSON';
COMMENT ON COLUMN bill_convert_rule.remark               IS '备注';
COMMENT ON COLUMN bill_convert_rule.version              IS '乐观锁版本号';
COMMENT ON COLUMN bill_convert_rule.created_by           IS '创建人用户ID';
COMMENT ON COLUMN bill_convert_rule.created_at           IS '创建时间';
COMMENT ON COLUMN bill_convert_rule.updated_by           IS '更新人用户ID';
COMMENT ON COLUMN bill_convert_rule.updated_at           IS '更新时间';
COMMENT ON COLUMN bill_convert_rule.deleted_at           IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_convert_rule_code
    ON bill_convert_rule (rule_code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_bill_convert_rule_src_tgt
    ON bill_convert_rule (src_type, tgt_type) WHERE deleted_at IS NULL;

-- 4. 单据行级关系（上下游反写与全链路追溯唯一事实来源）
CREATE TABLE IF NOT EXISTS bill_link (
    id          uuid PRIMARY KEY,
    src_type    varchar(40)    NOT NULL,
    src_id      uuid           NOT NULL,
    src_line_id uuid           NOT NULL,
    tgt_type    varchar(40)    NOT NULL,
    tgt_id      uuid           NOT NULL,
    tgt_line_id uuid           NOT NULL,
    qty         numeric(20,6)  NOT NULL,
    rule_code   varchar(64)    NOT NULL DEFAULT '',
    tgt_status  varchar(16)    NOT NULL DEFAULT 'draft',
    -- 是否计入上游行 linked_qty / executed_qty 并参与超额校验；
    -- false 表示仅用于全链路追溯（如采购申请→询价单，询价不消耗申请数量）
    count_qty   boolean        NOT NULL DEFAULT true,
    created_by  uuid,
    created_at  timestamptz    NOT NULL DEFAULT now(),
    updated_at  timestamptz    NOT NULL DEFAULT now()
);

-- bill_link 字段备注
COMMENT ON COLUMN bill_link.id          IS '主键ID（UUIDv7）';
COMMENT ON COLUMN bill_link.src_type    IS '来源单据类型';
COMMENT ON COLUMN bill_link.src_id      IS '来源单据ID';
COMMENT ON COLUMN bill_link.src_line_id IS '来源单据行ID';
COMMENT ON COLUMN bill_link.tgt_type    IS '目标单据类型';
COMMENT ON COLUMN bill_link.tgt_id      IS '目标单据ID';
COMMENT ON COLUMN bill_link.tgt_line_id IS '目标单据行ID';
COMMENT ON COLUMN bill_link.qty         IS '关联数量';
COMMENT ON COLUMN bill_link.rule_code   IS '转换规则编码';
COMMENT ON COLUMN bill_link.tgt_status  IS '目标单据状态';
COMMENT ON COLUMN bill_link.count_qty   IS '是否计入上游行 linked_qty / executed_qty 并参与超额校验；false 表示仅用于全链路追溯';
COMMENT ON COLUMN bill_link.created_by  IS '创建人用户ID';
COMMENT ON COLUMN bill_link.created_at  IS '创建时间';
COMMENT ON COLUMN bill_link.updated_at  IS '更新时间';

CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_link_tgt_src_line
    ON bill_link (tgt_type, tgt_line_id, src_line_id);
CREATE INDEX IF NOT EXISTS idx_bill_link_src_line
    ON bill_link (src_type, src_line_id);
CREATE INDEX IF NOT EXISTS idx_bill_link_src_doc
    ON bill_link (src_type, src_id);
CREATE INDEX IF NOT EXISTS idx_bill_link_tgt_doc
    ON bill_link (tgt_type, tgt_id);

-- 5. 业务流程编排（与审批流解耦：审核/反审核/关闭/缺料后的自动动作）
-- 6. 业务参数中心
CREATE TABLE IF NOT EXISTS bill_param (
    id          uuid PRIMARY KEY,
    param_key   varchar(80)  NOT NULL,
    module      varchar(32)  NOT NULL,
    name        varchar(80)  NOT NULL DEFAULT '',
    value_type  varchar(16)  NOT NULL DEFAULT 'string', -- bool | int | decimal | enum | string
    param_value varchar(500) NOT NULL DEFAULT '',
    options     jsonb        NOT NULL DEFAULT '[]'::jsonb,
    remark      varchar(255) NOT NULL DEFAULT '',
    version     int          NOT NULL DEFAULT 1,
    created_by  uuid,
    created_at  timestamptz  NOT NULL DEFAULT now(),
    updated_by  uuid,
    updated_at  timestamptz  NOT NULL DEFAULT now(),
    deleted_at  timestamptz
);

-- bill_param 字段备注
COMMENT ON COLUMN bill_param.id          IS '主键ID（UUIDv7）';
COMMENT ON COLUMN bill_param.param_key   IS '参数键（全局唯一）';
COMMENT ON COLUMN bill_param.module      IS '所属模块';
COMMENT ON COLUMN bill_param.name        IS '参数名称';
COMMENT ON COLUMN bill_param.value_type  IS '值类型：bool / int / decimal / enum / string';
COMMENT ON COLUMN bill_param.param_value IS '参数值（字符串存储）';
COMMENT ON COLUMN bill_param.options     IS '可选值列表 JSON';
COMMENT ON COLUMN bill_param.remark      IS '备注';
COMMENT ON COLUMN bill_param.version     IS '乐观锁版本号';
COMMENT ON COLUMN bill_param.created_by  IS '创建人用户ID';
COMMENT ON COLUMN bill_param.created_at  IS '创建时间';
COMMENT ON COLUMN bill_param.updated_by  IS '更新人用户ID';
COMMENT ON COLUMN bill_param.updated_at  IS '更新时间';
COMMENT ON COLUMN bill_param.deleted_at  IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_param_key
    ON bill_param (param_key) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_bill_param_module
    ON bill_param (module) WHERE deleted_at IS NULL;

-- 7. 会计期间与关账
-- 8. 单据动作日志
CREATE TABLE IF NOT EXISTS bill_doc_log (
    id             uuid PRIMARY KEY,
    bill_type      varchar(40)  NOT NULL,
    bill_id        uuid         NOT NULL,
    bill_no        varchar(40)  NOT NULL DEFAULT '',
    action         varchar(24)  NOT NULL,
    from_status    varchar(16)  NOT NULL DEFAULT '',
    to_status      varchar(16)  NOT NULL DEFAULT '',
    source_channel varchar(16)  NOT NULL DEFAULT 'manual',
    operator_id    uuid,
    operator_name  varchar(64)  NOT NULL DEFAULT '',
    comment        varchar(500) NOT NULL DEFAULT '',
    created_at     timestamptz  NOT NULL DEFAULT now()
);

-- bill_doc_log 字段备注
COMMENT ON COLUMN bill_doc_log.id             IS '主键ID（UUIDv7）';
COMMENT ON COLUMN bill_doc_log.bill_type      IS '单据类型';
COMMENT ON COLUMN bill_doc_log.bill_id        IS '单据ID';
COMMENT ON COLUMN bill_doc_log.bill_no        IS '单据编号';
COMMENT ON COLUMN bill_doc_log.action         IS '单据动作：save/submit/withdraw/approve/reject/audit/unaudit/void/close/reopen/push/import/confirm_ai 等';
COMMENT ON COLUMN bill_doc_log.from_status    IS '变更前状态';
COMMENT ON COLUMN bill_doc_log.to_status      IS '变更后状态';
COMMENT ON COLUMN bill_doc_log.source_channel IS '来源渠道：manual手工 / push推送 / import导入 / mcp MCP / system系统';
COMMENT ON COLUMN bill_doc_log.operator_id    IS '操作人用户ID';
COMMENT ON COLUMN bill_doc_log.operator_name  IS '操作人姓名';
COMMENT ON COLUMN bill_doc_log.comment        IS '操作说明/意见';
COMMENT ON COLUMN bill_doc_log.created_at     IS '创建时间';

CREATE INDEX IF NOT EXISTS idx_bill_doc_log_doc
    ON bill_doc_log (bill_type, bill_id, created_at DESC);

-- 9. 可靠事件 Outbox
-- 11. 每日对账日志（WP-21 不变式 I1~I10 自动对账报告）
CREATE TABLE IF NOT EXISTS bill_reconcile_log (
    id            uuid PRIMARY KEY,
    run_no        varchar(40)  NOT NULL,
    trigger_type  varchar(16)  NOT NULL DEFAULT 'manual', -- scheduled | manual | period_close
    status        varchar(16)  NOT NULL DEFAULT 'passed', -- passed | failed
    total_checks  int          NOT NULL DEFAULT 0,
    passed_checks int          NOT NULL DEFAULT 0,
    diff_count    int          NOT NULL DEFAULT 0,
    duration_ms   bigint       NOT NULL DEFAULT 0,
    items         jsonb        NOT NULL DEFAULT '[]'::jsonb,
    triggered_by  uuid,
    started_at    timestamptz  NOT NULL DEFAULT now(),
    finished_at   timestamptz  NOT NULL DEFAULT now(),
    created_by    uuid,
    created_at    timestamptz  NOT NULL DEFAULT now(),
    updated_by    uuid,
    updated_at    timestamptz  NOT NULL DEFAULT now(),
    deleted_at    timestamptz
);

-- bill_reconcile_log 字段备注
COMMENT ON COLUMN bill_reconcile_log.id            IS '主键ID（UUIDv7）';
COMMENT ON COLUMN bill_reconcile_log.run_no        IS '对账批次号';
COMMENT ON COLUMN bill_reconcile_log.trigger_type  IS '触发方式：scheduled定时 / manual手工 / period_close期末结账';
COMMENT ON COLUMN bill_reconcile_log.status        IS '对账结果：passed通过 / failed失败';
COMMENT ON COLUMN bill_reconcile_log.total_checks  IS '校验项总数';
COMMENT ON COLUMN bill_reconcile_log.passed_checks IS '通过校验项数';
COMMENT ON COLUMN bill_reconcile_log.diff_count    IS '差异项数';
COMMENT ON COLUMN bill_reconcile_log.duration_ms   IS '对账耗时（毫秒）';
COMMENT ON COLUMN bill_reconcile_log.items         IS '各校验项明细 JSON';
COMMENT ON COLUMN bill_reconcile_log.triggered_by  IS '触发人用户ID';
COMMENT ON COLUMN bill_reconcile_log.started_at    IS '开始时间';
COMMENT ON COLUMN bill_reconcile_log.finished_at   IS '结束时间';
COMMENT ON COLUMN bill_reconcile_log.created_by    IS '创建人用户ID';
COMMENT ON COLUMN bill_reconcile_log.created_at    IS '创建时间';
COMMENT ON COLUMN bill_reconcile_log.updated_by    IS '更新人用户ID';
COMMENT ON COLUMN bill_reconcile_log.updated_at    IS '更新时间';
COMMENT ON COLUMN bill_reconcile_log.deleted_at    IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_reconcile_log_run_no
    ON bill_reconcile_log (run_no) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_bill_reconcile_log_started
    ON bill_reconcile_log (started_at DESC) WHERE deleted_at IS NULL;

-- 12. AI 草稿箱（WP-20 MCP 写入草稿统一登记与人工确认留痕）
CREATE TABLE IF NOT EXISTS bill_ai_draft (
    id             uuid PRIMARY KEY,
    bill_type      varchar(40)  NOT NULL,
    bill_id        uuid         NOT NULL,
    bill_no        varchar(40)  NOT NULL DEFAULT '',
    title          varchar(200) NOT NULL DEFAULT '',
    tool_name      varchar(80)  NOT NULL DEFAULT '',
    token_name     varchar(64)  NOT NULL DEFAULT '',
    prompt_summary varchar(500) NOT NULL DEFAULT '',
    confirm_url    varchar(200) NOT NULL DEFAULT '',
    status         varchar(16)  NOT NULL DEFAULT 'pending', -- pending | confirmed | voided
    confirmed_by   uuid,
    confirmed_at   timestamptz,
    voided_by      uuid,
    voided_at      timestamptz,
    remark         varchar(500) NOT NULL DEFAULT '',
    created_by     uuid,
    created_at     timestamptz  NOT NULL DEFAULT now(),
    updated_by     uuid,
    updated_at     timestamptz  NOT NULL DEFAULT now(),
    deleted_at     timestamptz
);

-- bill_ai_draft 字段备注
COMMENT ON COLUMN bill_ai_draft.id             IS '主键ID（UUIDv7）';
COMMENT ON COLUMN bill_ai_draft.bill_type      IS '单据类型';
COMMENT ON COLUMN bill_ai_draft.bill_id        IS '草稿单据ID';
COMMENT ON COLUMN bill_ai_draft.bill_no        IS '草稿单据编号';
COMMENT ON COLUMN bill_ai_draft.title          IS '草稿标题';
COMMENT ON COLUMN bill_ai_draft.tool_name      IS '生成草稿的 MCP 工具名称';
COMMENT ON COLUMN bill_ai_draft.token_name     IS '调用使用的 MCP 令牌名称';
COMMENT ON COLUMN bill_ai_draft.prompt_summary IS '提示词摘要';
COMMENT ON COLUMN bill_ai_draft.confirm_url    IS '人工确认链接';
COMMENT ON COLUMN bill_ai_draft.status         IS '草稿状态：pending待确认 / confirmed已确认 / voided已作废';
COMMENT ON COLUMN bill_ai_draft.confirmed_by   IS '确认人用户ID';
COMMENT ON COLUMN bill_ai_draft.confirmed_at   IS '确认时间';
COMMENT ON COLUMN bill_ai_draft.voided_by      IS '作废人用户ID';
COMMENT ON COLUMN bill_ai_draft.voided_at      IS '作废时间';
COMMENT ON COLUMN bill_ai_draft.remark         IS '备注';
COMMENT ON COLUMN bill_ai_draft.created_by     IS '创建人用户ID';
COMMENT ON COLUMN bill_ai_draft.created_at     IS '创建时间';
COMMENT ON COLUMN bill_ai_draft.updated_by     IS '更新人用户ID';
COMMENT ON COLUMN bill_ai_draft.updated_at     IS '更新时间';
COMMENT ON COLUMN bill_ai_draft.deleted_at     IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_ai_draft_doc
    ON bill_ai_draft (bill_type, bill_id) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_bill_ai_draft_status
    ON bill_ai_draft (status, created_at DESC) WHERE deleted_at IS NULL;

-- 13. 单据凭证附件台账（合同、发票、物流回单、收付款凭证等）
CREATE TABLE IF NOT EXISTS bill_attachment (
    id               uuid PRIMARY KEY,
    bill_type        varchar(40)   NOT NULL,
    bill_id          uuid          NOT NULL,
    file_id          uuid          NOT NULL,
    category         varchar(32)   NOT NULL DEFAULT 'other', -- contract | invoice | delivery_note | payment_voucher | quality_cert | other
    doc_no           varchar(80)   NOT NULL DEFAULT '',
    doc_date         date,
    amount           numeric(20,2),
    file_name        varchar(255)  NOT NULL DEFAULT '',
    mime_type        varchar(128)  NOT NULL DEFAULT 'application/octet-stream',
    size_bytes       bigint        NOT NULL DEFAULT 0,
    has_thumb        boolean       NOT NULL DEFAULT false,
    remark           varchar(500)  NOT NULL DEFAULT '',
    uploaded_by      uuid,
    uploaded_by_name varchar(64)   NOT NULL DEFAULT '',
    created_by       uuid,
    created_at       timestamptz   NOT NULL DEFAULT now(),
    updated_by       uuid,
    updated_at       timestamptz   NOT NULL DEFAULT now(),
    deleted_at       timestamptz
);

-- bill_attachment 字段备注
COMMENT ON COLUMN bill_attachment.id               IS '主键ID（UUIDv7）';
COMMENT ON COLUMN bill_attachment.bill_type        IS '单据类型';
COMMENT ON COLUMN bill_attachment.bill_id          IS '单据ID';
COMMENT ON COLUMN bill_attachment.file_id          IS '文件ID';
COMMENT ON COLUMN bill_attachment.category         IS '附件类别：contract合同 / invoice发票 / delivery_note送货单 / payment_voucher收付款凭证 / quality_cert质量证明 / other其他';
COMMENT ON COLUMN bill_attachment.doc_no           IS '凭证/单据编号';
COMMENT ON COLUMN bill_attachment.doc_date         IS '凭证日期';
COMMENT ON COLUMN bill_attachment.amount           IS '凭证金额';
COMMENT ON COLUMN bill_attachment.file_name        IS '文件名';
COMMENT ON COLUMN bill_attachment.mime_type        IS 'MIME 类型';
COMMENT ON COLUMN bill_attachment.size_bytes       IS '文件大小（字节）';
COMMENT ON COLUMN bill_attachment.has_thumb        IS '是否有缩略图';
COMMENT ON COLUMN bill_attachment.remark           IS '备注';
COMMENT ON COLUMN bill_attachment.uploaded_by      IS '上传人用户ID';
COMMENT ON COLUMN bill_attachment.uploaded_by_name IS '上传人姓名';
COMMENT ON COLUMN bill_attachment.created_by       IS '创建人用户ID';
COMMENT ON COLUMN bill_attachment.created_at       IS '创建时间';
COMMENT ON COLUMN bill_attachment.updated_by       IS '更新人用户ID';
COMMENT ON COLUMN bill_attachment.updated_at       IS '更新时间';
COMMENT ON COLUMN bill_attachment.deleted_at       IS '软删除时间，为空表示未删除';

CREATE INDEX IF NOT EXISTS idx_bill_attachment_doc
    ON bill_attachment (bill_type, bill_id, created_at DESC) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_bill_attachment_file
    ON bill_attachment (file_id) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_bill_attachment_doc_no
    ON bill_attachment (doc_no) WHERE deleted_at IS NULL AND doc_no <> '';

-- 14. 票据与合同台账主表（支持先生成/登记合同编号、后补传扫描件，一证多单）
CREATE TABLE IF NOT EXISTS bill_voucher (
    id               uuid PRIMARY KEY,
    category         varchar(32)   NOT NULL DEFAULT 'other',       -- contract | invoice | delivery_note | payment_voucher | quality_cert | other
    doc_no           varchar(80)   NOT NULL DEFAULT '',
    code_mode        varchar(16)   NOT NULL DEFAULT 'manual',      -- auto | manual | none
    status           varchar(16)   NOT NULL DEFAULT 'pending_file', -- pending_file | archived | voided
    doc_date         date,
    amount           numeric(20,2),
    file_id          uuid,
    file_name        varchar(255)  NOT NULL DEFAULT '',
    mime_type        varchar(128)  NOT NULL DEFAULT '',
    size_bytes       bigint        NOT NULL DEFAULT 0,
    has_thumb        boolean       NOT NULL DEFAULT false,
    remark           varchar(500)  NOT NULL DEFAULT '',
    dept_id          uuid,
    uploaded_by      uuid,
    uploaded_by_name varchar(64)   NOT NULL DEFAULT '',
    created_by       uuid,
    created_at       timestamptz   NOT NULL DEFAULT now(),
    updated_by       uuid,
    updated_at       timestamptz   NOT NULL DEFAULT now(),
    deleted_at       timestamptz
);

-- bill_voucher 字段备注
COMMENT ON COLUMN bill_voucher.id               IS '主键ID（UUIDv7）';
COMMENT ON COLUMN bill_voucher.category         IS '票据类别：contract合同 / invoice发票 / delivery_note送货单 / payment_voucher收付款凭证 / quality_cert质量证明 / other其他';
COMMENT ON COLUMN bill_voucher.doc_no           IS '票据编号';
COMMENT ON COLUMN bill_voucher.code_mode        IS '编号生成方式：auto自动 / manual手工 / none无编号';
COMMENT ON COLUMN bill_voucher.status           IS '票据状态：pending_file待补件 / archived已归档 / voided已作废';
COMMENT ON COLUMN bill_voucher.doc_date         IS '票据日期';
COMMENT ON COLUMN bill_voucher.amount           IS '票据金额';
COMMENT ON COLUMN bill_voucher.file_id          IS '文件ID';
COMMENT ON COLUMN bill_voucher.file_name        IS '文件名';
COMMENT ON COLUMN bill_voucher.mime_type        IS 'MIME 类型';
COMMENT ON COLUMN bill_voucher.size_bytes       IS '文件大小（字节）';
COMMENT ON COLUMN bill_voucher.has_thumb        IS '是否有缩略图';
COMMENT ON COLUMN bill_voucher.remark           IS '备注';
COMMENT ON COLUMN bill_voucher.dept_id          IS '所属部门ID';
COMMENT ON COLUMN bill_voucher.uploaded_by      IS '上传人用户ID';
COMMENT ON COLUMN bill_voucher.uploaded_by_name IS '上传人姓名';
COMMENT ON COLUMN bill_voucher.created_by       IS '创建人用户ID';
COMMENT ON COLUMN bill_voucher.created_at       IS '创建时间';
COMMENT ON COLUMN bill_voucher.updated_by       IS '更新人用户ID';
COMMENT ON COLUMN bill_voucher.updated_at       IS '更新时间';
COMMENT ON COLUMN bill_voucher.deleted_at       IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_voucher_contract_no
    ON bill_voucher (doc_no)
    WHERE category = 'contract' AND status <> 'voided' AND doc_no <> '' AND deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_bill_voucher_list
    ON bill_voucher (category, status, created_at DESC) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_bill_voucher_doc_no
    ON bill_voucher (doc_no) WHERE deleted_at IS NULL AND doc_no <> '';

CREATE INDEX IF NOT EXISTS idx_bill_voucher_file
    ON bill_voucher (file_id) WHERE deleted_at IS NULL AND file_id IS NOT NULL;

ALTER TABLE bill_voucher ADD COLUMN IF NOT EXISTS dept_id uuid;
CREATE INDEX IF NOT EXISTS idx_bill_voucher_dept
    ON bill_voucher (dept_id, uploaded_by) WHERE deleted_at IS NULL;

-- 15. 票据与单据多对多关联表（冗余 bill_no 供台账检索与穿透）
CREATE TABLE IF NOT EXISTS bill_voucher_ref (
    id         uuid PRIMARY KEY,
    voucher_id uuid        NOT NULL,
    bill_type  varchar(40) NOT NULL,
    bill_id    uuid        NOT NULL,
    bill_no    varchar(40) NOT NULL DEFAULT '',
    created_by uuid,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- bill_voucher_ref 字段备注
COMMENT ON COLUMN bill_voucher_ref.id         IS '主键ID（UUIDv7）';
COMMENT ON COLUMN bill_voucher_ref.voucher_id IS '票据台账ID';
COMMENT ON COLUMN bill_voucher_ref.bill_type  IS '关联单据类型';
COMMENT ON COLUMN bill_voucher_ref.bill_id    IS '关联单据ID';
COMMENT ON COLUMN bill_voucher_ref.bill_no    IS '关联单据编号（冗余，便于检索）';
COMMENT ON COLUMN bill_voucher_ref.created_by IS '创建人用户ID';
COMMENT ON COLUMN bill_voucher_ref.created_at IS '创建时间';

CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_voucher_ref
    ON bill_voucher_ref (voucher_id, bill_type, bill_id);

CREATE INDEX IF NOT EXISTS idx_bill_voucher_ref_doc
    ON bill_voucher_ref (bill_type, bill_id);

CREATE INDEX IF NOT EXISTS idx_bill_voucher_ref_bill_no
    ON bill_voucher_ref (bill_no) WHERE bill_no <> '';

-- 存量 bill_attachment 幂等迁入 bill_voucher / bill_voucher_ref（单库非多租户模式；多租户模式由 tenant.sql 带 tenant_id 迁入）
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema() AND table_name = 'bill_attachment' AND column_name = 'tenant_id'
    ) THEN
        INSERT INTO bill_voucher (
            id, category, doc_no, code_mode, status, doc_date, amount,
            file_id, file_name, mime_type, size_bytes, has_thumb, remark,
            uploaded_by, uploaded_by_name, created_by, created_at, updated_by, updated_at, deleted_at
        )
        SELECT
            a.id, a.category, a.doc_no,
            CASE WHEN a.doc_no <> '' THEN 'manual' ELSE 'none' END,
            'archived', a.doc_date, a.amount,
            a.file_id, a.file_name, a.mime_type, a.size_bytes, a.has_thumb, a.remark,
            a.uploaded_by, a.uploaded_by_name, a.created_by, a.created_at, a.updated_by, a.updated_at, a.deleted_at
        FROM bill_attachment a
        WHERE a.deleted_at IS NULL
          AND NOT EXISTS (SELECT 1 FROM bill_voucher v WHERE v.id = a.id)
        ON CONFLICT DO NOTHING;

        INSERT INTO bill_voucher_ref (id, voucher_id, bill_type, bill_id, bill_no, created_by, created_at)
        SELECT
            a.id, a.id, a.bill_type, a.bill_id, '', a.created_by, a.created_at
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
