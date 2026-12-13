-- fin 财务接口模块 DDL（WP-19，共 8 张表；严禁包含 tenant_id 列）

-- 1. 应付单
CREATE TABLE IF NOT EXISTS fin_ap (
    id              UUID          PRIMARY KEY,
    bill_no         VARCHAR(64)   NOT NULL,
    bill_date       DATE          NOT NULL,
    supplier_id     UUID          NOT NULL,
    source_bill_type VARCHAR(32)  NOT NULL DEFAULT '',
    source_bill_id  UUID          NULL,
    source_bill_no  VARCHAR(64)   NOT NULL DEFAULT '',
    is_red          BOOLEAN       NOT NULL DEFAULT FALSE,
    currency_code   VARCHAR(16)   NOT NULL DEFAULT 'CNY',
    exchange_rate   NUMERIC(18,8) NOT NULL DEFAULT 1,
    amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
    tax_amount      NUMERIC(20,2) NOT NULL DEFAULT 0,
    amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
    settled_amount  NUMERIC(20,2) NOT NULL DEFAULT 0,
    balance_amount  NUMERIC(20,2) NOT NULL DEFAULT 0,
    due_date        DATE          NULL,
    doc_status      VARCHAR(16)   NOT NULL DEFAULT 'approved',
    voucher_id      UUID          NULL,
    approved_by     UUID          NULL,
    approved_at     TIMESTAMPTZ   NULL,
    remark          VARCHAR(500)  NOT NULL DEFAULT '',
    version         INT           NOT NULL DEFAULT 1,
    created_by      UUID          NULL,
    updated_by      UUID          NULL,
    created_at      TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ   NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS ux_fin_ap_no ON fin_ap (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ux_fin_ap_source ON fin_ap (source_bill_type, source_bill_id) WHERE source_bill_id IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_fin_ap_sup ON fin_ap (supplier_id, doc_status, due_date) WHERE deleted_at IS NULL;

-- 2. 应收单
CREATE TABLE IF NOT EXISTS fin_ar (
    id              UUID          PRIMARY KEY,
    bill_no         VARCHAR(64)   NOT NULL,
    bill_date       DATE          NOT NULL,
    customer_id     UUID          NOT NULL,
    source_bill_type VARCHAR(32)  NOT NULL DEFAULT '',
    source_bill_id  UUID          NULL,
    source_bill_no  VARCHAR(64)   NOT NULL DEFAULT '',
    is_red          BOOLEAN       NOT NULL DEFAULT FALSE,
    currency_code   VARCHAR(16)   NOT NULL DEFAULT 'CNY',
    exchange_rate   NUMERIC(18,8) NOT NULL DEFAULT 1,
    amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
    tax_amount      NUMERIC(20,2) NOT NULL DEFAULT 0,
    amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
    cost_amount     NUMERIC(20,2) NOT NULL DEFAULT 0,
    settled_amount  NUMERIC(20,2) NOT NULL DEFAULT 0,
    balance_amount  NUMERIC(20,2) NOT NULL DEFAULT 0,
    due_date        DATE          NULL,
    last_settled_at TIMESTAMPTZ   NULL,
    doc_status      VARCHAR(16)   NOT NULL DEFAULT 'approved',
    voucher_id      UUID          NULL,
    approved_by     UUID          NULL,
    approved_at     TIMESTAMPTZ   NULL,
    remark          VARCHAR(500)  NOT NULL DEFAULT '',
    version         INT           NOT NULL DEFAULT 1,
    created_by      UUID          NULL,
    updated_by      UUID          NULL,
    created_at      TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ   NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS ux_fin_ar_no ON fin_ar (bill_no) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ux_fin_ar_source ON fin_ar (source_bill_type, source_bill_id) WHERE source_bill_id IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_fin_ar_cust ON fin_ar (customer_id, doc_status, due_date) WHERE deleted_at IS NULL;

-- 3. 付款单
CREATE TABLE IF NOT EXISTS fin_payment (
    id               UUID          PRIMARY KEY,
    bill_no          VARCHAR(64)   NOT NULL,
    bill_date        DATE          NOT NULL,
    supplier_id      UUID          NOT NULL,
    pay_type         VARCHAR(16)   NOT NULL DEFAULT 'normal',
    bank_account     VARCHAR(128)  NOT NULL DEFAULT '',
    pay_method       VARCHAR(32)   NOT NULL DEFAULT 'bank_transfer',
    currency_code    VARCHAR(16)   NOT NULL DEFAULT 'CNY',
    exchange_rate    NUMERIC(18,8) NOT NULL DEFAULT 1,
    amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
    settled_amount   NUMERIC(20,2) NOT NULL DEFAULT 0,
    unsettled_amount NUMERIC(20,2) NOT NULL DEFAULT 0,
    attachment_ids   JSONB         NOT NULL DEFAULT '[]'::jsonb,
    doc_status       VARCHAR(16)   NOT NULL DEFAULT 'draft',
    voucher_id       UUID          NULL,
    approved_by      UUID          NULL,
    approved_at      TIMESTAMPTZ   NULL,
    remark           VARCHAR(500)  NOT NULL DEFAULT '',
    version          INT           NOT NULL DEFAULT 1,
    created_by       UUID          NULL,
    updated_by       UUID          NULL,
    created_at       TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    deleted_at       TIMESTAMPTZ   NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS ux_fin_payment_no ON fin_payment (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_fin_payment_sup ON fin_payment (supplier_id, doc_status) WHERE deleted_at IS NULL;

-- 4. 收款单
CREATE TABLE IF NOT EXISTS fin_collection (
    id               UUID          PRIMARY KEY,
    bill_no          VARCHAR(64)   NOT NULL,
    bill_date        DATE          NOT NULL,
    customer_id      UUID          NOT NULL,
    collect_type     VARCHAR(16)   NOT NULL DEFAULT 'normal',
    bank_account     VARCHAR(128)  NOT NULL DEFAULT '',
    pay_method       VARCHAR(32)   NOT NULL DEFAULT 'bank_transfer',
    currency_code    VARCHAR(16)   NOT NULL DEFAULT 'CNY',
    exchange_rate    NUMERIC(18,8) NOT NULL DEFAULT 1,
    amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
    settled_amount   NUMERIC(20,2) NOT NULL DEFAULT 0,
    unsettled_amount NUMERIC(20,2) NOT NULL DEFAULT 0,
    attachment_ids   JSONB         NOT NULL DEFAULT '[]'::jsonb,
    doc_status       VARCHAR(16)   NOT NULL DEFAULT 'draft',
    voucher_id       UUID          NULL,
    approved_by      UUID          NULL,
    approved_at      TIMESTAMPTZ   NULL,
    remark           VARCHAR(500)  NOT NULL DEFAULT '',
    version          INT           NOT NULL DEFAULT 1,
    created_by       UUID          NULL,
    updated_by       UUID          NULL,
    created_at       TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    deleted_at       TIMESTAMPTZ   NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS ux_fin_collection_no ON fin_collection (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_fin_collection_cust ON fin_collection (customer_id, doc_status) WHERE deleted_at IS NULL;

-- 5. 核销记录表
CREATE TABLE IF NOT EXISTS fin_settle (
    id             UUID          PRIMARY KEY,
    direction      VARCHAR(8)    NOT NULL,
    target_bill_id UUID          NOT NULL,
    target_bill_no VARCHAR(64)   NOT NULL DEFAULT '',
    fund_bill_id   UUID          NOT NULL,
    fund_bill_no   VARCHAR(64)   NOT NULL DEFAULT '',
    partner_id     UUID          NOT NULL,
    settle_date    DATE          NOT NULL,
    settle_amount  NUMERIC(20,2) NOT NULL DEFAULT 0,
    is_reversed    BOOLEAN       NOT NULL DEFAULT FALSE,
    remark         VARCHAR(500)  NOT NULL DEFAULT '',
    created_by     UUID          NULL,
    created_at     TIMESTAMPTZ   NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS ix_fin_settle_target ON fin_settle (direction, target_bill_id);
CREATE INDEX IF NOT EXISTS ix_fin_settle_fund ON fin_settle (direction, fund_bill_id);
CREATE INDEX IF NOT EXISTS ix_fin_settle_partner ON fin_settle (direction, partner_id, settle_date);

-- 6. 凭证模板
CREATE TABLE IF NOT EXISTS fin_voucher_tpl (
    id               UUID          PRIMARY KEY,
    code             VARCHAR(64)   NOT NULL,
    name             VARCHAR(128)  NOT NULL,
    source_bill_type VARCHAR(32)   NOT NULL,
    voucher_word     VARCHAR(16)   NOT NULL DEFAULT '记',
    summary_tpl      VARCHAR(255)  NOT NULL DEFAULT '',
    entries_json     JSONB         NOT NULL DEFAULT '[]'::jsonb,
    enabled          BOOLEAN       NOT NULL DEFAULT TRUE,
    remark           VARCHAR(500)  NOT NULL DEFAULT '',
    created_by       UUID          NULL,
    updated_by       UUID          NULL,
    created_at       TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    deleted_at       TIMESTAMPTZ   NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS ux_fin_voucher_tpl_code ON fin_voucher_tpl (code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_fin_voucher_tpl_type ON fin_voucher_tpl (source_bill_type, enabled) WHERE deleted_at IS NULL;

-- 7. 业务凭证主表
CREATE TABLE IF NOT EXISTS fin_voucher (
    id                  UUID          PRIMARY KEY,
    bill_no             VARCHAR(64)   NOT NULL,
    voucher_word        VARCHAR(16)   NOT NULL DEFAULT '记',
    voucher_date        DATE          NOT NULL,
    period_month        VARCHAR(7)    NOT NULL,
    source_bill_type    VARCHAR(32)   NOT NULL DEFAULT '',
    source_bill_id      UUID          NULL,
    source_bill_no      VARCHAR(64)   NOT NULL DEFAULT '',
    summary             VARCHAR(255)  NOT NULL DEFAULT '',
    total_debit         NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_credit        NUMERIC(20,2) NOT NULL DEFAULT 0,
    doc_status          VARCHAR(16)   NOT NULL DEFAULT 'draft',
    external_voucher_no VARCHAR(64)   NOT NULL DEFAULT '',
    exported_format     VARCHAR(32)   NOT NULL DEFAULT '',
    exported_at         TIMESTAMPTZ   NULL,
    approved_by         UUID          NULL,
    approved_at         TIMESTAMPTZ   NULL,
    remark              VARCHAR(500)  NOT NULL DEFAULT '',
    version             INT           NOT NULL DEFAULT 1,
    created_by          UUID          NULL,
    updated_by          UUID          NULL,
    created_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    deleted_at          TIMESTAMPTZ   NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS ux_fin_voucher_no ON fin_voucher (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_fin_voucher_period ON fin_voucher (period_month, doc_status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_fin_voucher_src ON fin_voucher (source_bill_type, source_bill_id) WHERE deleted_at IS NULL;

-- 8. 业务凭证分录表
CREATE TABLE IF NOT EXISTS fin_voucher_item (
    id               UUID          PRIMARY KEY,
    voucher_id       UUID          NOT NULL,
    line_no          INT           NOT NULL DEFAULT 1,
    summary          VARCHAR(255)  NOT NULL DEFAULT '',
    account_code     VARCHAR(64)   NOT NULL,
    account_name     VARCHAR(128)  NOT NULL DEFAULT '',
    direction        VARCHAR(8)    NOT NULL,
    debit_amount     NUMERIC(20,2) NOT NULL DEFAULT 0,
    credit_amount    NUMERIC(20,2) NOT NULL DEFAULT 0,
    aux_partner_type VARCHAR(16)   NOT NULL DEFAULT '',
    aux_partner_id   UUID          NULL,
    aux_partner_name VARCHAR(128)  NOT NULL DEFAULT '',
    aux_warehouse_id UUID          NULL,
    aux_dept_id      UUID          NULL,
    aux_item_id      UUID          NULL,
    source_bill_no   VARCHAR(64)   NOT NULL DEFAULT '',
    created_at       TIMESTAMPTZ   NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS ix_fin_voucher_item_hdr ON fin_voucher_item (voucher_id, line_no);
