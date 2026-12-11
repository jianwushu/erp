-- ============================================================================
-- 004_scm_purchase.sql
-- 采购管理：采购申请（PR）、采购订单（PO）、采购收货（GRN）、采购退货（PG18）
-- ============================================================================

CREATE SCHEMA IF NOT EXISTS erp;
SET search_path TO erp, public;

-- 1. 采购申请单（PR）
CREATE TABLE IF NOT EXISTS pur_requisition (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID         NOT NULL,
    req_no            VARCHAR(64)  NOT NULL,
    dept_id           UUID,
    applicant_id      UUID,
    required_date     DATE,
    urgency           VARCHAR(16)  NOT NULL DEFAULT 'normal',   -- normal / urgent
    status            VARCHAR(24)  NOT NULL DEFAULT 'draft',    -- draft / pending / approved / rejected / partial_converted / converted / closed
    wf_instance_id    UUID,
    submitted_at      TIMESTAMPTZ,
    approved_at       TIMESTAMPTZ,
    approved_by       VARCHAR(64)  NOT NULL DEFAULT '',
    remark            VARCHAR(500) NOT NULL DEFAULT '',
    version           INT          NOT NULL DEFAULT 1,
    created_by        VARCHAR(64)  NOT NULL DEFAULT '',
    updated_by        VARCHAR(64)  NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_pur_req_no
    ON pur_requisition (tenant_id, req_no) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS pur_requisition_item (
    id                   UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id            UUID           NOT NULL,
    req_id               UUID           NOT NULL,
    item_id              UUID           NOT NULL,
    unit_id              UUID           NOT NULL,
    qty                  NUMERIC(18, 4) NOT NULL,
    conversion_rate      NUMERIC(18, 6) NOT NULL DEFAULT 1,
    base_qty             NUMERIC(18, 4) NOT NULL,
    converted_qty        NUMERIC(18, 4) NOT NULL DEFAULT 0,     -- 已转 PO 的基本单位数量
    suggest_supplier_id  UUID,
    required_date        DATE,
    remark               VARCHAR(255)   NOT NULL DEFAULT '',
    created_at           TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_pur_req_item_req ON pur_requisition_item (tenant_id, req_id);

-- 2. 采购订单（PO）
CREATE TABLE IF NOT EXISTS pur_order (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    order_no          VARCHAR(64)    NOT NULL,
    supplier_id       UUID           NOT NULL,
    warehouse_id      UUID,                                     -- 默认收货仓
    buyer_id          UUID,
    dept_id           UUID,
    order_date        DATE           NOT NULL DEFAULT CURRENT_DATE,
    expected_date     DATE,
    currency_code     VARCHAR(8)     NOT NULL DEFAULT 'CNY',
    exchange_rate     NUMERIC(12, 6) NOT NULL DEFAULT 1,
    amount_excl_tax   NUMERIC(18, 2) NOT NULL DEFAULT 0,
    tax_amount        NUMERIC(18, 2) NOT NULL DEFAULT 0,
    amount_incl_tax   NUMERIC(18, 2) NOT NULL DEFAULT 0,
    status            VARCHAR(24)    NOT NULL DEFAULT 'draft',  -- draft / pending / approved / rejected / partial_received / completed / closed
    wf_instance_id    UUID,
    submitted_at      TIMESTAMPTZ,
    approved_at       TIMESTAMPTZ,
    approved_by       VARCHAR(64)    NOT NULL DEFAULT '',
    remark            VARCHAR(500)   NOT NULL DEFAULT '',
    version           INT            NOT NULL DEFAULT 1,
    created_by        VARCHAR(64)    NOT NULL DEFAULT '',
    updated_by        VARCHAR(64)    NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_pur_order_no
    ON pur_order (tenant_id, order_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_pur_order_supplier ON pur_order (tenant_id, supplier_id, order_date DESC);
CREATE INDEX IF NOT EXISTS idx_pur_order_dept ON pur_order (tenant_id, dept_id, status);

CREATE TABLE IF NOT EXISTS pur_order_item (
    id                  UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id           UUID           NOT NULL,
    order_id            UUID           NOT NULL,
    source_req_item_id  UUID,                                   -- 来源采购申请行追溯
    item_id             UUID           NOT NULL,
    warehouse_id        UUID,
    unit_id             UUID           NOT NULL,
    qty                 NUMERIC(18, 4) NOT NULL,
    conversion_rate     NUMERIC(18, 6) NOT NULL DEFAULT 1,
    base_qty            NUMERIC(18, 4) NOT NULL,
    received_qty        NUMERIC(18, 4) NOT NULL DEFAULT 0,      -- 已收货基本数量
    returned_qty        NUMERIC(18, 4) NOT NULL DEFAULT 0,      -- 已退货基本数量
    price_excl_tax      NUMERIC(18, 6) NOT NULL DEFAULT 0,
    tax_rate            NUMERIC(5, 2)  NOT NULL DEFAULT 13.00,
    price_incl_tax      NUMERIC(18, 6) NOT NULL DEFAULT 0,
    amount_excl_tax     NUMERIC(18, 2) NOT NULL DEFAULT 0,
    tax_amount          NUMERIC(18, 2) NOT NULL DEFAULT 0,
    amount_incl_tax     NUMERIC(18, 2) NOT NULL DEFAULT 0,
    expected_date       DATE,
    remark              VARCHAR(255)   NOT NULL DEFAULT '',
    created_at          TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_pur_order_item_order ON pur_order_item (tenant_id, order_id);

-- 3. 采购收货 / 入库单（GRN）
CREATE TABLE IF NOT EXISTS pur_receipt (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    receipt_no        VARCHAR(64)    NOT NULL,
    source_order_id   UUID,                                     -- 关联 PO（可为空支持无单直采）
    source_order_no   VARCHAR(64)    NOT NULL DEFAULT '',
    supplier_id       UUID           NOT NULL,
    warehouse_id      UUID           NOT NULL,
    receipt_date      DATE           NOT NULL DEFAULT CURRENT_DATE,
    currency_code     VARCHAR(8)     NOT NULL DEFAULT 'CNY',
    exchange_rate     NUMERIC(12, 6) NOT NULL DEFAULT 1,
    amount_excl_tax   NUMERIC(18, 2) NOT NULL DEFAULT 0,
    tax_amount        NUMERIC(18, 2) NOT NULL DEFAULT 0,
    amount_incl_tax   NUMERIC(18, 2) NOT NULL DEFAULT 0,
    status            VARCHAR(24)    NOT NULL DEFAULT 'draft',  -- draft / posted
    posted_at         TIMESTAMPTZ,
    posted_by         VARCHAR(64)    NOT NULL DEFAULT '',
    remark            VARCHAR(500)   NOT NULL DEFAULT '',
    version           INT            NOT NULL DEFAULT 1,
    created_by        VARCHAR(64)    NOT NULL DEFAULT '',
    updated_by        VARCHAR(64)    NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_pur_receipt_no
    ON pur_receipt (tenant_id, receipt_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_pur_receipt_source ON pur_receipt (tenant_id, source_order_id);

CREATE TABLE IF NOT EXISTS pur_receipt_item (
    id                    UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id             UUID           NOT NULL,
    receipt_id            UUID           NOT NULL,
    source_order_item_id  UUID,
    item_id               UUID           NOT NULL,
    warehouse_id          UUID           NOT NULL,
    location_id           UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    batch_no              VARCHAR(64)    NOT NULL DEFAULT '',
    prod_date             DATE,
    expiry_date           DATE,
    serial_nos            JSONB          NOT NULL DEFAULT '[]'::jsonb,
    unit_id               UUID           NOT NULL,
    qty                   NUMERIC(18, 4) NOT NULL,
    conversion_rate       NUMERIC(18, 6) NOT NULL DEFAULT 1,
    base_qty              NUMERIC(18, 4) NOT NULL,
    unit_cost_excl_tax    NUMERIC(18, 6) NOT NULL DEFAULT 0,    -- 未税基本单位入库成本
    tax_rate              NUMERIC(5, 2)  NOT NULL DEFAULT 13.00,
    price_incl_tax        NUMERIC(18, 6) NOT NULL DEFAULT 0,
    amount_excl_tax       NUMERIC(18, 2) NOT NULL DEFAULT 0,
    tax_amount            NUMERIC(18, 2) NOT NULL DEFAULT 0,
    amount_incl_tax       NUMERIC(18, 2) NOT NULL DEFAULT 0,
    remark                VARCHAR(255)   NOT NULL DEFAULT '',
    created_at            TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_pur_receipt_item_r ON pur_receipt_item (tenant_id, receipt_id);

-- 4. 采购退货单
CREATE TABLE IF NOT EXISTS pur_return (
    id                 UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id          UUID           NOT NULL,
    return_no          VARCHAR(64)    NOT NULL,
    source_receipt_id  UUID,
    source_order_id    UUID,
    supplier_id        UUID           NOT NULL,
    warehouse_id       UUID           NOT NULL,
    return_date        DATE           NOT NULL DEFAULT CURRENT_DATE,
    return_reason      VARCHAR(255)   NOT NULL DEFAULT '',
    amount_excl_tax    NUMERIC(18, 2) NOT NULL DEFAULT 0,
    tax_amount         NUMERIC(18, 2) NOT NULL DEFAULT 0,
    amount_incl_tax    NUMERIC(18, 2) NOT NULL DEFAULT 0,
    status             VARCHAR(24)    NOT NULL DEFAULT 'draft', -- draft / pending / approved / rejected / posted
    wf_instance_id     UUID,
    submitted_at       TIMESTAMPTZ,
    approved_at        TIMESTAMPTZ,
    approved_by        VARCHAR(64)    NOT NULL DEFAULT '',
    posted_at          TIMESTAMPTZ,
    posted_by          VARCHAR(64)    NOT NULL DEFAULT '',
    remark             VARCHAR(500)   NOT NULL DEFAULT '',
    version            INT            NOT NULL DEFAULT 1,
    created_by         VARCHAR(64)    NOT NULL DEFAULT '',
    updated_by         VARCHAR(64)    NOT NULL DEFAULT '',
    created_at         TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    deleted_at         TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_pur_return_no
    ON pur_return (tenant_id, return_no) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS pur_return_item (
    id                      UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id               UUID           NOT NULL,
    return_id               UUID           NOT NULL,
    source_receipt_item_id  UUID,
    source_order_item_id    UUID,
    item_id                 UUID           NOT NULL,
    location_id             UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    batch_id                UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    serial_nos              JSONB          NOT NULL DEFAULT '[]'::jsonb,
    unit_id                 UUID           NOT NULL,
    qty                     NUMERIC(18, 4) NOT NULL,
    conversion_rate         NUMERIC(18, 6) NOT NULL DEFAULT 1,
    base_qty                NUMERIC(18, 4) NOT NULL,
    unit_cost_excl_tax      NUMERIC(18, 6) NOT NULL DEFAULT 0,
    tax_rate                NUMERIC(5, 2)  NOT NULL DEFAULT 13.00,
    amount_excl_tax         NUMERIC(18, 2) NOT NULL DEFAULT 0,
    tax_amount              NUMERIC(18, 2) NOT NULL DEFAULT 0,
    amount_incl_tax         NUMERIC(18, 2) NOT NULL DEFAULT 0,
    remark                  VARCHAR(255)   NOT NULL DEFAULT '',
    created_at              TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_pur_return_item_r ON pur_return_item (tenant_id, return_id);

INSERT INTO sys_schema_version (version, description)
VALUES ('004', 'scm_purchase tables') ON CONFLICT DO NOTHING;
