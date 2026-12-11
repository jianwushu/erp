-- ============================================================================
-- 005_scm_sales.sql
-- 销售与发货：销售订单（SO）、销售出库单（DN）、发货记录、客户退货单（PG18）
-- ============================================================================

CREATE SCHEMA IF NOT EXISTS erp;
SET search_path TO erp, public;

-- 1. 销售订单（SO）
CREATE TABLE IF NOT EXISTS sal_order (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    order_no          VARCHAR(64)    NOT NULL,
    customer_id       UUID           NOT NULL,
    warehouse_id      UUID,                                     -- 默认发货仓
    salesman_id       UUID,
    dept_id           UUID,
    order_date        DATE           NOT NULL DEFAULT CURRENT_DATE,
    delivery_date     DATE,
    shipping_address  JSONB          NOT NULL DEFAULT '{}'::jsonb, -- 收货地址快照
    currency_code     VARCHAR(8)     NOT NULL DEFAULT 'CNY',
    exchange_rate     NUMERIC(12, 6) NOT NULL DEFAULT 1,
    amount_excl_tax   NUMERIC(18, 2) NOT NULL DEFAULT 0,
    tax_amount        NUMERIC(18, 2) NOT NULL DEFAULT 0,
    amount_incl_tax   NUMERIC(18, 2) NOT NULL DEFAULT 0,
    lock_stock        BOOLEAN        NOT NULL DEFAULT TRUE,     -- 审核通过是否自动锁库
    status            VARCHAR(24)    NOT NULL DEFAULT 'draft',  -- draft / pending / approved / rejected / partial_shipped / completed / closed / cancelled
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

CREATE UNIQUE INDEX IF NOT EXISTS uk_sal_order_no
    ON sal_order (tenant_id, order_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_sal_order_customer ON sal_order (tenant_id, customer_id, order_date DESC);
CREATE INDEX IF NOT EXISTS idx_sal_order_dept ON sal_order (tenant_id, dept_id, status);

CREATE TABLE IF NOT EXISTS sal_order_item (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    order_id          UUID           NOT NULL,
    warehouse_id      UUID           NOT NULL,
    item_id           UUID           NOT NULL,
    unit_id           UUID           NOT NULL,
    qty               NUMERIC(18, 4) NOT NULL,
    conversion_rate   NUMERIC(18, 6) NOT NULL DEFAULT 1,
    base_qty          NUMERIC(18, 4) NOT NULL,
    shipped_qty       NUMERIC(18, 4) NOT NULL DEFAULT 0,        -- 已出库基本数量
    returned_qty      NUMERIC(18, 4) NOT NULL DEFAULT 0,        -- 已退货基本数量
    price_excl_tax    NUMERIC(18, 6) NOT NULL DEFAULT 0,
    discount_rate     NUMERIC(5, 2)  NOT NULL DEFAULT 0,        -- 折扣率(%)
    tax_rate          NUMERIC(5, 2)  NOT NULL DEFAULT 13.00,
    price_incl_tax    NUMERIC(18, 6) NOT NULL DEFAULT 0,
    amount_excl_tax   NUMERIC(18, 2) NOT NULL DEFAULT 0,
    tax_amount        NUMERIC(18, 2) NOT NULL DEFAULT 0,
    amount_incl_tax   NUMERIC(18, 2) NOT NULL DEFAULT 0,
    remark            VARCHAR(255)   NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_sal_order_item_order ON sal_order_item (tenant_id, order_id);

-- 2. 销售出库单（DN）
CREATE TABLE IF NOT EXISTS sal_delivery (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    delivery_no       VARCHAR(64)    NOT NULL,
    source_order_id   UUID           NOT NULL,
    source_order_no   VARCHAR(64)    NOT NULL DEFAULT '',
    customer_id       UUID           NOT NULL,
    warehouse_id      UUID           NOT NULL,
    delivery_date     DATE           NOT NULL DEFAULT CURRENT_DATE,
    shipping_address  JSONB          NOT NULL DEFAULT '{}'::jsonb,
    amount_excl_tax   NUMERIC(18, 2) NOT NULL DEFAULT 0,
    tax_amount        NUMERIC(18, 2) NOT NULL DEFAULT 0,
    amount_incl_tax   NUMERIC(18, 2) NOT NULL DEFAULT 0,
    total_cost        NUMERIC(18, 2) NOT NULL DEFAULT 0,        -- 过账时汇总库存结转成本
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

CREATE UNIQUE INDEX IF NOT EXISTS uk_sal_delivery_no
    ON sal_delivery (tenant_id, delivery_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_sal_delivery_source ON sal_delivery (tenant_id, source_order_id);

CREATE TABLE IF NOT EXISTS sal_delivery_item (
    id                    UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id             UUID           NOT NULL,
    delivery_id           UUID           NOT NULL,
    source_order_item_id  UUID           NOT NULL,
    item_id               UUID           NOT NULL,
    warehouse_id          UUID           NOT NULL,
    location_id           UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    batch_id              UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    serial_nos            JSONB          NOT NULL DEFAULT '[]'::jsonb,
    unit_id               UUID           NOT NULL,
    qty                   NUMERIC(18, 4) NOT NULL,
    conversion_rate       NUMERIC(18, 6) NOT NULL DEFAULT 1,
    base_qty              NUMERIC(18, 4) NOT NULL,
    sale_price_excl_tax   NUMERIC(18, 6) NOT NULL DEFAULT 0,
    tax_rate              NUMERIC(5, 2)  NOT NULL DEFAULT 13.00,
    amount_excl_tax       NUMERIC(18, 2) NOT NULL DEFAULT 0,
    tax_amount            NUMERIC(18, 2) NOT NULL DEFAULT 0,
    amount_incl_tax       NUMERIC(18, 2) NOT NULL DEFAULT 0,
    cost_unit_price       NUMERIC(18, 6) NOT NULL DEFAULT 0,    -- 过账由库存核心回写的移动加权成本
    cost_total            NUMERIC(18, 2) NOT NULL DEFAULT 0,
    remark                VARCHAR(255)   NOT NULL DEFAULT '',
    created_at            TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_sal_delivery_item_d ON sal_delivery_item (tenant_id, delivery_id);

-- 3. 发货物流记录表（支持一单多包裹或多单合发）
CREATE TABLE IF NOT EXISTS sal_shipment (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID         NOT NULL,
    shipment_no       VARCHAR(64)  NOT NULL,
    delivery_id       UUID         NOT NULL,
    delivery_no       VARCHAR(64)  NOT NULL DEFAULT '',
    customer_id       UUID         NOT NULL,
    carrier_name      VARCHAR(100) NOT NULL DEFAULT '',         -- 物流/快递公司
    tracking_no       VARCHAR(100) NOT NULL DEFAULT '',         -- 运单号
    package_count     INT          NOT NULL DEFAULT 1,
    shipped_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    signed_at         TIMESTAMPTZ,
    signed_by         VARCHAR(64)  NOT NULL DEFAULT '',
    status            VARCHAR(16)  NOT NULL DEFAULT 'shipped',  -- shipped / in_transit / signed / exception
    remark            VARCHAR(500) NOT NULL DEFAULT '',
    created_by        VARCHAR(64)  NOT NULL DEFAULT '',
    updated_by        VARCHAR(64)  NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_sal_shipment_no
    ON sal_shipment (tenant_id, shipment_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_sal_shipment_delivery ON sal_shipment (tenant_id, delivery_id);
CREATE INDEX IF NOT EXISTS idx_sal_shipment_tracking ON sal_shipment (tenant_id, tracking_no) WHERE tracking_no <> '';

-- 4. 客户退货单
CREATE TABLE IF NOT EXISTS sal_return (
    id                  UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id           UUID           NOT NULL,
    return_no           VARCHAR(64)    NOT NULL,
    source_delivery_id  UUID,
    source_order_id     UUID,
    customer_id         UUID           NOT NULL,
    warehouse_id        UUID           NOT NULL,                -- 默认退入仓库
    return_date         DATE           NOT NULL DEFAULT CURRENT_DATE,
    return_reason       VARCHAR(255)   NOT NULL DEFAULT '',
    amount_excl_tax     NUMERIC(18, 2) NOT NULL DEFAULT 0,
    tax_amount          NUMERIC(18, 2) NOT NULL DEFAULT 0,
    amount_incl_tax     NUMERIC(18, 2) NOT NULL DEFAULT 0,
    status              VARCHAR(24)    NOT NULL DEFAULT 'draft',-- draft / pending / approved / rejected / posted
    wf_instance_id      UUID,
    submitted_at        TIMESTAMPTZ,
    approved_at         TIMESTAMPTZ,
    approved_by         VARCHAR(64)    NOT NULL DEFAULT '',
    posted_at           TIMESTAMPTZ,
    posted_by           VARCHAR(64)    NOT NULL DEFAULT '',
    remark              VARCHAR(500)   NOT NULL DEFAULT '',
    version             INT            NOT NULL DEFAULT 1,
    created_by          VARCHAR(64)    NOT NULL DEFAULT '',
    updated_by          VARCHAR(64)    NOT NULL DEFAULT '',
    created_at          TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    deleted_at          TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_sal_return_no
    ON sal_return (tenant_id, return_no) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS sal_return_item (
    id                       UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id                UUID           NOT NULL,
    return_id                UUID           NOT NULL,
    source_delivery_item_id  UUID,
    source_order_item_id     UUID,
    item_id                  UUID           NOT NULL,
    quality_grade            VARCHAR(16)    NOT NULL DEFAULT 'good', -- good(良品入正常仓) / defect(次品入残次仓)
    target_warehouse_id      UUID           NOT NULL,
    location_id              UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    batch_no                 VARCHAR(64)    NOT NULL DEFAULT '',
    serial_nos               JSONB          NOT NULL DEFAULT '[]'::jsonb,
    unit_id                  UUID           NOT NULL,
    qty                      NUMERIC(18, 4) NOT NULL,
    conversion_rate          NUMERIC(18, 6) NOT NULL DEFAULT 1,
    base_qty                 NUMERIC(18, 4) NOT NULL,
    cost_unit_price          NUMERIC(18, 6) NOT NULL DEFAULT 0,      -- 冲回库存成本（默认沿用原出库成本）
    tax_rate                 NUMERIC(5, 2)  NOT NULL DEFAULT 13.00,
    amount_excl_tax          NUMERIC(18, 2) NOT NULL DEFAULT 0,
    tax_amount               NUMERIC(18, 2) NOT NULL DEFAULT 0,
    amount_incl_tax          NUMERIC(18, 2) NOT NULL DEFAULT 0,
    remark                   VARCHAR(255)   NOT NULL DEFAULT '',
    created_at               TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_sal_return_item_r ON sal_return_item (tenant_id, return_id);

INSERT INTO sys_schema_version (version, description)
VALUES ('005', 'scm_sales tables') ON CONFLICT DO NOTHING;
