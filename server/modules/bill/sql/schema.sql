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

CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_link_tgt_src_line
    ON bill_link (tgt_type, tgt_line_id, src_line_id);
CREATE INDEX IF NOT EXISTS idx_bill_link_src_line
    ON bill_link (src_type, src_line_id);
CREATE INDEX IF NOT EXISTS idx_bill_link_src_doc
    ON bill_link (src_type, src_id);
CREATE INDEX IF NOT EXISTS idx_bill_link_tgt_doc
    ON bill_link (tgt_type, tgt_id);

-- 5. 业务流程编排（与审批流解耦：审核/反审核/关闭/缺料后的自动动作）
CREATE TABLE IF NOT EXISTS bill_biz_flow (
    id            uuid PRIMARY KEY,
    bill_type     varchar(40)  NOT NULL,
    trigger_event varchar(32)  NOT NULL, -- on_approve | on_unaudit | on_close | on_shortage
    name          varchar(80)  NOT NULL DEFAULT '',
    actions       jsonb        NOT NULL DEFAULT '[]'::jsonb,
    enabled       boolean      NOT NULL DEFAULT true,
    remark        varchar(255) NOT NULL DEFAULT '',
    version       int          NOT NULL DEFAULT 1,
    created_by    uuid,
    created_at    timestamptz  NOT NULL DEFAULT now(),
    updated_by    uuid,
    updated_at    timestamptz  NOT NULL DEFAULT now(),
    deleted_at    timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_biz_flow_type_event
    ON bill_biz_flow (bill_type, trigger_event) WHERE deleted_at IS NULL;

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

CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_param_key
    ON bill_param (param_key) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_bill_param_module
    ON bill_param (module) WHERE deleted_at IS NULL;

-- 7. 会计期间与关账
CREATE TABLE IF NOT EXISTS bill_period (
    id            uuid PRIMARY KEY,
    year          smallint    NOT NULL,
    month         smallint    NOT NULL,
    inv_status    varchar(16) NOT NULL DEFAULT 'open', -- open | closed
    fin_status    varchar(16) NOT NULL DEFAULT 'open', -- open | closed
    inv_closed_at timestamptz,
    inv_closed_by uuid,
    fin_closed_at timestamptz,
    fin_closed_by uuid,
    remark        varchar(255) NOT NULL DEFAULT '',
    version       int          NOT NULL DEFAULT 1,
    created_by    uuid,
    created_at    timestamptz  NOT NULL DEFAULT now(),
    updated_by    uuid,
    updated_at    timestamptz  NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_period_ym
    ON bill_period (year, month);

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

CREATE INDEX IF NOT EXISTS idx_bill_doc_log_doc
    ON bill_doc_log (bill_type, bill_id, created_at DESC);

-- 9. 可靠事件 Outbox
CREATE TABLE IF NOT EXISTS bill_outbox (
    id            uuid PRIMARY KEY,
    topic         varchar(64)  NOT NULL,
    payload       jsonb        NOT NULL DEFAULT '{}'::jsonb,
    status        varchar(16)  NOT NULL DEFAULT 'pending', -- pending | sent | dead
    retry_count   int          NOT NULL DEFAULT 0,
    next_retry_at timestamptz  NOT NULL DEFAULT now(),
    last_error    text         NOT NULL DEFAULT '',
    created_at    timestamptz  NOT NULL DEFAULT now(),
    updated_at    timestamptz  NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_bill_outbox_pending
    ON bill_outbox (status, next_retry_at) WHERE status = 'pending';

-- 10. Outbox 消费去重表
CREATE TABLE IF NOT EXISTS bill_outbox_consumed (
    id          uuid PRIMARY KEY,
    event_id    uuid        NOT NULL,
    consumer    varchar(64) NOT NULL,
    consumed_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_outbox_consumed
    ON bill_outbox_consumed (event_id, consumer);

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

CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_ai_draft_doc
    ON bill_ai_draft (bill_type, bill_id) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_bill_ai_draft_status
    ON bill_ai_draft (status, created_at DESC) WHERE deleted_at IS NULL;
