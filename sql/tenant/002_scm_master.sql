-- ============================================================================
-- 002_scm_master.sql
-- 基础资料中心：物料、单位/多单位换算、BOM、供应商、客户、仓库/库位（PG18）
-- ============================================================================

CREATE SCHEMA IF NOT EXISTS erp;
SET search_path TO erp, public;

-- 1. 物料分类（树形）
CREATE TABLE IF NOT EXISTS scm_category (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id       UUID         NOT NULL,
    parent_id       UUID,
    cat_code        VARCHAR(64)  NOT NULL,
    cat_name        VARCHAR(128) NOT NULL,
    tree_path       VARCHAR(512) NOT NULL DEFAULT '/',
    sort            INT          NOT NULL DEFAULT 0,
    status          SMALLINT     NOT NULL DEFAULT 1,
    created_by      VARCHAR(64)  NOT NULL DEFAULT '',
    updated_by      VARCHAR(64)  NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_scm_category_code
    ON scm_category (tenant_id, cat_code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_scm_category_tree ON scm_category (tenant_id, tree_path);

-- 2. 计量单位
CREATE TABLE IF NOT EXISTS scm_unit (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id       UUID         NOT NULL,
    unit_code       VARCHAR(32)  NOT NULL,
    unit_name       VARCHAR(64)  NOT NULL,
    precision       SMALLINT     NOT NULL DEFAULT 0,            -- 0~4 小数位
    status          SMALLINT     NOT NULL DEFAULT 1,
    created_by      VARCHAR(64)  NOT NULL DEFAULT '',
    updated_by      VARCHAR(64)  NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_scm_unit_code
    ON scm_unit (tenant_id, unit_code) WHERE deleted_at IS NULL;

-- 3. 物料 / 商品 SKU 主表
CREATE TABLE IF NOT EXISTS scm_item (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    category_id       UUID,
    item_code         VARCHAR(64)    NOT NULL,
    item_name         VARCHAR(200)   NOT NULL,
    spec              VARCHAR(200)   NOT NULL DEFAULT '',
    barcode           VARCHAR(64)    NOT NULL DEFAULT '',
    item_type         VARCHAR(16)    NOT NULL DEFAULT 'goods',  -- goods / raw / semi / service
    base_unit_id      UUID           NOT NULL,                  -- 基本库存单位（有流水后锁定不可改）
    track_mode        VARCHAR(16)    NOT NULL DEFAULT 'none',   -- none / batch / serial
    enable_expiry     BOOLEAN        NOT NULL DEFAULT FALSE,
    shelf_life_days   INT            NOT NULL DEFAULT 0,
    min_stock         NUMERIC(18, 4) NOT NULL DEFAULT 0,
    max_stock         NUMERIC(18, 4) NOT NULL DEFAULT 0,
    ref_pur_price     NUMERIC(18, 6) NOT NULL DEFAULT 0,
    ref_sal_price     NUMERIC(18, 6) NOT NULL DEFAULT 0,
    default_tax_rate  NUMERIC(5, 2)  NOT NULL DEFAULT 13.00,
    ext_attrs         JSONB          NOT NULL DEFAULT '{}'::jsonb,
    status            SMALLINT       NOT NULL DEFAULT 1,
    remark            VARCHAR(500)   NOT NULL DEFAULT '',
    created_by        VARCHAR(64)    NOT NULL DEFAULT '',
    updated_by        VARCHAR(64)    NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_scm_item_code
    ON scm_item (tenant_id, item_code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_scm_item_barcode ON scm_item (tenant_id, barcode) WHERE barcode <> '';
CREATE INDEX IF NOT EXISTS idx_scm_item_cat ON scm_item (tenant_id, category_id);
CREATE INDEX IF NOT EXISTS idx_scm_item_ext ON scm_item USING GIN (ext_attrs);

-- 4. 物料多单位换算表（1 辅助单位 = conversion_rate * 基本单位）
CREATE TABLE IF NOT EXISTS scm_item_uom (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    item_id           UUID           NOT NULL,
    unit_id           UUID           NOT NULL,
    conversion_rate   NUMERIC(18, 6) NOT NULL DEFAULT 1,
    barcode           VARCHAR(64)    NOT NULL DEFAULT '',
    is_pur_default    BOOLEAN        NOT NULL DEFAULT FALSE,
    is_sal_default    BOOLEAN        NOT NULL DEFAULT FALSE,
    created_by        VARCHAR(64)    NOT NULL DEFAULT '',
    updated_by        VARCHAR(64)    NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_scm_item_uom
    ON scm_item_uom (tenant_id, item_id, unit_id) WHERE deleted_at IS NULL;

-- 5. BOM 物料清单主表与明细表
CREATE TABLE IF NOT EXISTS scm_bom (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    bom_code          VARCHAR(64)    NOT NULL,
    parent_item_id    UUID           NOT NULL,                  -- 产成品 / 半成品 ID
    version           VARCHAR(32)    NOT NULL DEFAULT 'V1.0',
    base_qty          NUMERIC(18, 4) NOT NULL DEFAULT 1,        -- 基准产出数量（基本单位）
    is_default        BOOLEAN        NOT NULL DEFAULT TRUE,
    status            SMALLINT       NOT NULL DEFAULT 1,
    remark            VARCHAR(500)   NOT NULL DEFAULT '',
    created_by        VARCHAR(64)    NOT NULL DEFAULT '',
    updated_by        VARCHAR(64)    NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_scm_bom_code
    ON scm_bom (tenant_id, bom_code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_scm_bom_parent ON scm_bom (tenant_id, parent_item_id);

CREATE TABLE IF NOT EXISTS scm_bom_item (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    bom_id            UUID           NOT NULL,
    child_item_id     UUID           NOT NULL,                  -- 子件 / 原材料 ID
    unit_id           UUID           NOT NULL,
    qty               NUMERIC(18, 4) NOT NULL,
    conversion_rate   NUMERIC(18, 6) NOT NULL DEFAULT 1,
    base_qty          NUMERIC(18, 4) NOT NULL,
    scrap_rate        NUMERIC(5, 2)  NOT NULL DEFAULT 0,        -- 损耗率(%)
    sort              INT            NOT NULL DEFAULT 0,
    remark            VARCHAR(255)   NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_scm_bom_item_bom ON scm_bom_item (tenant_id, bom_id);

-- 6. 供应商档案
CREATE TABLE IF NOT EXISTS scm_supplier (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID          NOT NULL,
    supplier_code     VARCHAR(64)   NOT NULL,
    supplier_name     VARCHAR(200)  NOT NULL,
    short_name        VARCHAR(100)  NOT NULL DEFAULT '',
    level             VARCHAR(16)   NOT NULL DEFAULT 'B',
    contact_name      VARCHAR(64)   NOT NULL DEFAULT '',
    phone             VARCHAR(32)   NOT NULL DEFAULT '',
    email             VARCHAR(128)  NOT NULL DEFAULT '',
    address           VARCHAR(300)  NOT NULL DEFAULT '',
    tax_no            VARCHAR(64)   NOT NULL DEFAULT '',
    default_tax_rate  NUMERIC(5, 2) NOT NULL DEFAULT 13.00,
    currency_code     VARCHAR(8)    NOT NULL DEFAULT 'CNY',
    payment_terms     VARCHAR(64)   NOT NULL DEFAULT '',
    status            SMALLINT      NOT NULL DEFAULT 1,
    remark            VARCHAR(500)  NOT NULL DEFAULT '',
    created_by        VARCHAR(64)   NOT NULL DEFAULT '',
    updated_by        VARCHAR(64)   NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_scm_supplier_code
    ON scm_supplier (tenant_id, supplier_code) WHERE deleted_at IS NULL;

-- 7. 客户档案
CREATE TABLE IF NOT EXISTS scm_customer (
    id                  UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id           UUID           NOT NULL,
    customer_code       VARCHAR(64)    NOT NULL,
    customer_name       VARCHAR(200)   NOT NULL,
    short_name          VARCHAR(100)   NOT NULL DEFAULT '',
    level               VARCHAR(16)    NOT NULL DEFAULT 'B',
    contact_name        VARCHAR(64)    NOT NULL DEFAULT '',
    phone               VARCHAR(32)    NOT NULL DEFAULT '',
    email               VARCHAR(128)   NOT NULL DEFAULT '',
    shipping_addresses  JSONB          NOT NULL DEFAULT '[]'::jsonb,
    salesman_id         UUID,
    dept_id             UUID,
    tax_no              VARCHAR(64)    NOT NULL DEFAULT '',
    currency_code       VARCHAR(8)     NOT NULL DEFAULT 'CNY',
    payment_terms       VARCHAR(64)    NOT NULL DEFAULT '',
    credit_limit        NUMERIC(18, 2) NOT NULL DEFAULT 0,
    status              SMALLINT       NOT NULL DEFAULT 1,
    remark              VARCHAR(500)   NOT NULL DEFAULT '',
    created_by          VARCHAR(64)    NOT NULL DEFAULT '',
    updated_by          VARCHAR(64)    NOT NULL DEFAULT '',
    created_at          TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    deleted_at          TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_scm_customer_code
    ON scm_customer (tenant_id, customer_code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_scm_customer_dept ON scm_customer (tenant_id, dept_id);

-- 8. 仓库与库位
CREATE TABLE IF NOT EXISTS scm_warehouse (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID         NOT NULL,
    wh_code           VARCHAR(64)  NOT NULL,
    wh_name           VARCHAR(128) NOT NULL,
    wh_type           VARCHAR(16)  NOT NULL DEFAULT 'normal',   -- normal / defect / virtual
    manager_id        UUID,
    address           VARCHAR(300) NOT NULL DEFAULT '',
    allow_negative    BOOLEAN      NOT NULL DEFAULT FALSE,
    enable_location   BOOLEAN      NOT NULL DEFAULT FALSE,
    is_default        BOOLEAN      NOT NULL DEFAULT FALSE,
    status            SMALLINT     NOT NULL DEFAULT 1,
    remark            VARCHAR(500) NOT NULL DEFAULT '',
    created_by        VARCHAR(64)  NOT NULL DEFAULT '',
    updated_by        VARCHAR(64)  NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_scm_warehouse_code
    ON scm_warehouse (tenant_id, wh_code) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS scm_location (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID         NOT NULL,
    warehouse_id      UUID         NOT NULL,
    zone_code         VARCHAR(32)  NOT NULL DEFAULT '',
    loc_code          VARCHAR(64)  NOT NULL,
    loc_name          VARCHAR(128) NOT NULL,
    status            SMALLINT     NOT NULL DEFAULT 1,
    created_by        VARCHAR(64)  NOT NULL DEFAULT '',
    updated_by        VARCHAR(64)  NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_scm_location_code
    ON scm_location (tenant_id, warehouse_id, loc_code) WHERE deleted_at IS NULL;

INSERT INTO sys_schema_version (version, description)
VALUES ('002', 'scm_master tables') ON CONFLICT DO NOTHING;
