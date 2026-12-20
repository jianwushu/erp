-- bill 鍗曟嵁涓彴妯″潡琛ㄧ粨鏋勶紙PostgreSQL 16+锛屼汉宸ユ墽琛岋紝涓ョ AutoMigrate锛?
-- 涓嶅惈 tenant_id锛屽绉熸埛闅旂鐢?sql/tenant.sql 娉ㄥ叆銆?

-- 1. 鍗曟嵁缂栫爜瑙勫垯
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

-- 2. 鍗曟嵁缂栫爜搴忓垪
CREATE TABLE IF NOT EXISTS bill_code_seq (
    id         uuid PRIMARY KEY,
    rule_code  varchar(40) NOT NULL,
    scope_key  varchar(64) NOT NULL,
    seq        bigint      NOT NULL DEFAULT 0,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_bill_code_seq_rule_scope
    ON bill_code_seq (rule_code, scope_key);

-- 3. 鍗曟嵁杞崲瑙勫垯锛圔OTP锛?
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

-- 4. 鍗曟嵁琛岀骇鍏崇郴锛堜笂涓嬫父鍙嶅啓涓庡叏閾捐矾杩芥函鍞竴浜嬪疄鏉ユ簮锛?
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
    -- 鏄惁璁″叆涓婃父琛?linked_qty / executed_qty 骞跺弬涓庤秴棰濇牎楠岋紱
    -- false 琛ㄧず浠呯敤浜庡叏閾捐矾杩芥函锛堝閲囪喘鐢宠鈫掕浠峰崟锛岃浠蜂笉娑堣€楃敵璇锋暟閲忥級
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

-- 5. 涓氬姟娴佺▼缂栨帓锛堜笌瀹℃壒娴佽В鑰︼細瀹℃牳/鍙嶅鏍?鍏抽棴/缂烘枡鍚庣殑鑷姩鍔ㄤ綔锛?
-- 6. 涓氬姟鍙傛暟涓績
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

-- 7. 浼氳鏈熼棿涓庡叧璐?
-- 8. 鍗曟嵁鍔ㄤ綔鏃ュ織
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

-- 9. 鍙潬浜嬩欢 Outbox
-- 11. 姣忔棩瀵硅处鏃ュ織锛圵P-21 涓嶅彉寮?I1~I10 鑷姩瀵硅处鎶ュ憡锛?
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

-- 12. AI 鑽夌绠憋紙WP-20 MCP 鍐欏叆鑽夌缁熶竴鐧昏涓庝汉宸ョ‘璁ょ暀鐥曪級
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

CREATE INDEX IF NOT EXISTS idx_bill_attachment_doc
    ON bill_attachment (bill_type, bill_id, created_at DESC) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_bill_attachment_file
    ON bill_attachment (file_id) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_bill_attachment_doc_no
    ON bill_attachment (doc_no) WHERE deleted_at IS NULL AND doc_no <> '';
