-- ============================================================================
-- 006_scm_production.sql
-- 轻量生产管理：生产工单（MO）、生产领料、生产退料、完工入库（PG18）
-- 说明：按租户开关启用，遵循「工单描述生产业务，库存核心记录物料变化」原则
-- ============================================================================

CREATE SCHEMA IF NOT EXISTS erp;
SET search_path TO erp, public;

-- 1. 生产工单主表与展开用料表
CREATE TABLE IF NOT EXISTS mfg_order (
    id                    UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id             UUID           NOT NULL,
    order_no              VARCHAR(64)    NOT NULL,
    item_id               UUID           NOT NULL,              -- 产成品 / 半成品 ID
    bom_id                UUID,                                 -- 引用 BOM ID
    warehouse_id          UUID           NOT NULL,              -- 默认完工入库仓
    dept_id               UUID,
    plan_qty              NUMERIC(18, 4) NOT NULL,              -- 计划生产基本数量
    completed_qty         NUMERIC(18, 4) NOT NULL DEFAULT 0,    -- 已完工入库基本数量
    plan_start_date       DATE,
    plan_end_date         DATE,
    actual_material_cost  NUMERIC(18, 2) NOT NULL DEFAULT 0,    -- 领料减退料累计材料成本
    labor_cost            NUMERIC(18, 2) NOT NULL DEFAULT 0,    -- 预留直接人工成本
    overhead_cost         NUMERIC(18, 2) NOT NULL DEFAULT 0,    -- 预留制造费用
    status                VARCHAR(24)    NOT NULL DEFAULT 'draft', -- draft / released / in_progress / completed / closed
    wf_instance_id        UUID,
    submitted_at          TIMESTAMPTZ,
    approved_at           TIMESTAMPTZ,
    approved_by           VARCHAR(64)    NOT NULL DEFAULT '',
    remark                VARCHAR(500)   NOT NULL DEFAULT '',
    version               INT            NOT NULL DEFAULT 1,
    created_by            VARCHAR(64)    NOT NULL DEFAULT '',
    updated_by            VARCHAR(64)    NOT NULL DEFAULT '',
    created_at            TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    deleted_at            TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_mfg_order_no
    ON mfg_order (tenant_id, order_no) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS mfg_order_bom (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    order_id          UUID           NOT NULL,
    child_item_id     UUID           NOT NULL,                  -- 原料 / 子件 ID
    warehouse_id      UUID,                                     -- 计划领料仓
    required_qty      NUMERIC(18, 4) NOT NULL,                  -- 计划应领基本数量（含损耗）
    issued_qty        NUMERIC(18, 4) NOT NULL DEFAULT 0,        -- 已领基本数量
    returned_qty      NUMERIC(18, 4) NOT NULL DEFAULT 0,        -- 已退基本数量
    remark            VARCHAR(255)   NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_mfg_order_bom_o ON mfg_order_bom (tenant_id, order_id);

-- 2. 生产领料单
CREATE TABLE IF NOT EXISTS mfg_material_issue (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    issue_no          VARCHAR(64)    NOT NULL,
    order_id          UUID           NOT NULL,
    order_no          VARCHAR(64)    NOT NULL DEFAULT '',
    warehouse_id      UUID           NOT NULL,
    issue_date        DATE           NOT NULL DEFAULT CURRENT_DATE,
    total_cost        NUMERIC(18, 2) NOT NULL DEFAULT 0,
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

CREATE UNIQUE INDEX IF NOT EXISTS uk_mfg_issue_no
    ON mfg_material_issue (tenant_id, issue_no) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS mfg_material_issue_item (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    issue_id          UUID           NOT NULL,
    order_bom_id      UUID,
    item_id           UUID           NOT NULL,
    location_id       UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    batch_id          UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    serial_nos        JSONB          NOT NULL DEFAULT '[]'::jsonb,
    unit_id           UUID           NOT NULL,
    qty               NUMERIC(18, 4) NOT NULL,
    conversion_rate   NUMERIC(18, 6) NOT NULL DEFAULT 1,
    base_qty          NUMERIC(18, 4) NOT NULL,
    unit_cost         NUMERIC(18, 6) NOT NULL DEFAULT 0,
    total_cost        NUMERIC(18, 2) NOT NULL DEFAULT 0,
    created_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_mfg_issue_item_i ON mfg_material_issue_item (tenant_id, issue_id);

-- 3. 生产退料单
CREATE TABLE IF NOT EXISTS mfg_material_return (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    return_no         VARCHAR(64)    NOT NULL,
    order_id          UUID           NOT NULL,
    order_no          VARCHAR(64)    NOT NULL DEFAULT '',
    warehouse_id      UUID           NOT NULL,
    return_date       DATE           NOT NULL DEFAULT CURRENT_DATE,
    total_cost        NUMERIC(18, 2) NOT NULL DEFAULT 0,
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

CREATE UNIQUE INDEX IF NOT EXISTS uk_mfg_return_no
    ON mfg_material_return (tenant_id, return_no) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS mfg_material_return_item (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    return_id         UUID           NOT NULL,
    order_bom_id      UUID,
    item_id           UUID           NOT NULL,
    location_id       UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    batch_no          VARCHAR(64)    NOT NULL DEFAULT '',
    serial_nos        JSONB          NOT NULL DEFAULT '[]'::jsonb,
    unit_id           UUID           NOT NULL,
    qty               NUMERIC(18, 4) NOT NULL,
    conversion_rate   NUMERIC(18, 6) NOT NULL DEFAULT 1,
    base_qty          NUMERIC(18, 4) NOT NULL,
    unit_cost         NUMERIC(18, 6) NOT NULL DEFAULT 0,
    total_cost        NUMERIC(18, 2) NOT NULL DEFAULT 0,
    created_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_mfg_return_item_r ON mfg_material_return_item (tenant_id, return_id);

-- 4. 生产完工入库单
CREATE TABLE IF NOT EXISTS mfg_receipt (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    receipt_no        VARCHAR(64)    NOT NULL,
    order_id          UUID           NOT NULL,
    order_no          VARCHAR(64)    NOT NULL DEFAULT '',
    item_id           UUID           NOT NULL,
    warehouse_id      UUID           NOT NULL,
    location_id       UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    batch_no          VARCHAR(64)    NOT NULL DEFAULT '',
    prod_date         DATE,
    expiry_date       DATE,
    serial_nos        JSONB          NOT NULL DEFAULT '[]'::jsonb,
    receipt_date      DATE           NOT NULL DEFAULT CURRENT_DATE,
    qty               NUMERIC(18, 4) NOT NULL,                  -- 本次完工入库基本数量
    unit_cost         NUMERIC(18, 6) NOT NULL DEFAULT 0,        -- 归集单位生产成本
    total_cost        NUMERIC(18, 2) NOT NULL DEFAULT 0,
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

CREATE UNIQUE INDEX IF NOT EXISTS uk_mfg_receipt_no
    ON mfg_receipt (tenant_id, receipt_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mfg_receipt_order ON mfg_receipt (tenant_id, order_id);

INSERT INTO sys_schema_version (version, description)
VALUES ('006', 'scm_production light tables') ON CONFLICT DO NOTHING;
