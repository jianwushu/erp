-- ============================================================================
-- 003_scm_inventory.sql
-- 库存业务核心（实时库存、不可变台账、预留、批次/序列号与追溯）及库内作业单（PG18）
-- 铁律：仅允许库存核心引擎写入 inv_stock / inv_stock_ledger
-- ============================================================================

CREATE SCHEMA IF NOT EXISTS erp;
SET search_path TO erp, public;

-- 1. 实时库存汇总表（未启用库位/批次时以全零 UUID 占位，保证唯一索引严格生效）
CREATE TABLE IF NOT EXISTS inv_stock (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    warehouse_id      UUID           NOT NULL,
    location_id       UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    item_id           UUID           NOT NULL,
    batch_id          UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    on_hand_qty       NUMERIC(18, 4) NOT NULL DEFAULT 0,        -- 现有库存（基本单位）
    locked_qty        NUMERIC(18, 4) NOT NULL DEFAULT 0,        -- 预留/锁定数量
    in_transit_qty    NUMERIC(18, 4) NOT NULL DEFAULT 0,        -- 在途数量（两步调拨）
    avg_cost          NUMERIC(18, 6) NOT NULL DEFAULT 0,        -- 移动加权平均单位成本
    version           INT            NOT NULL DEFAULT 1,        -- 乐观锁版本
    updated_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_stock_dim
    ON inv_stock (tenant_id, warehouse_id, location_id, item_id, batch_id);
CREATE INDEX IF NOT EXISTS idx_inv_stock_item ON inv_stock (tenant_id, item_id);

-- 2. 不可变库存流水账（Append-Only，单一事实来源）
CREATE TABLE IF NOT EXISTS inv_stock_ledger (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    ledger_no         VARCHAR(64)    NOT NULL,
    warehouse_id      UUID           NOT NULL,
    location_id       UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    item_id           UUID           NOT NULL,
    batch_id          UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    biz_type          VARCHAR(32)    NOT NULL,                  -- pur_in/pur_ret/sal_out/sal_ret/tr_out/tr_in/st_gain/st_loss/other_in/other_out/mfg_issue/mfg_return/mfg_receipt
    biz_id            UUID           NOT NULL,
    biz_no            VARCHAR(64)    NOT NULL,
    biz_item_id       UUID           NOT NULL,
    direction         VARCHAR(8)     NOT NULL,                  -- in / out
    change_qty        NUMERIC(18, 4) NOT NULL,                  -- 入库为正，出库为负
    before_qty        NUMERIC(18, 4) NOT NULL,
    after_qty         NUMERIC(18, 4) NOT NULL,
    unit_cost         NUMERIC(18, 6) NOT NULL DEFAULT 0,
    total_cost        NUMERIC(18, 2) NOT NULL DEFAULT 0,
    posted_at         TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    posted_by         VARCHAR(64)    NOT NULL DEFAULT '',
    remark            VARCHAR(255)   NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_inv_ledger_dim_time ON inv_stock_ledger (tenant_id, warehouse_id, item_id, posted_at DESC);
CREATE INDEX IF NOT EXISTS idx_inv_ledger_biz ON inv_stock_ledger (tenant_id, biz_type, biz_id);
CREATE INDEX IF NOT EXISTS idx_inv_ledger_batch ON inv_stock_ledger (tenant_id, batch_id)
    WHERE batch_id <> '00000000-0000-0000-0000-000000000000'::uuid;

-- 3. 库存预留 / 锁库明细表
CREATE TABLE IF NOT EXISTS inv_stock_lock (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    biz_type          VARCHAR(32)    NOT NULL,                  -- sal_order / mfg_order / inv_transfer
    biz_id            UUID           NOT NULL,
    biz_no            VARCHAR(64)    NOT NULL,
    biz_item_id       UUID           NOT NULL,
    warehouse_id      UUID           NOT NULL,
    location_id       UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    item_id           UUID           NOT NULL,
    batch_id          UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    locked_qty        NUMERIC(18, 4) NOT NULL,
    consumed_qty      NUMERIC(18, 4) NOT NULL DEFAULT 0,        -- 已随出库核销数量
    released_qty      NUMERIC(18, 4) NOT NULL DEFAULT 0,        -- 取消/结案释放数量
    status            VARCHAR(16)    NOT NULL DEFAULT 'active', -- active / partial / consumed / released
    created_by        VARCHAR(64)    NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_inv_lock_biz ON inv_stock_lock (tenant_id, biz_type, biz_id, status);
CREATE INDEX IF NOT EXISTS idx_inv_lock_stock ON inv_stock_lock (tenant_id, warehouse_id, item_id, status);

-- 4. 批次与保质期档案
CREATE TABLE IF NOT EXISTS inv_batch (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID         NOT NULL,
    item_id           UUID         NOT NULL,
    batch_no          VARCHAR(64)  NOT NULL,
    prod_date         DATE,
    expiry_date       DATE,
    supplier_id       UUID,
    status            SMALLINT     NOT NULL DEFAULT 1,
    remark            VARCHAR(255) NOT NULL DEFAULT '',
    created_by        VARCHAR(64)  NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_batch_no ON inv_batch (tenant_id, item_id, batch_no);
CREATE INDEX IF NOT EXISTS idx_inv_batch_expiry ON inv_batch (tenant_id, expiry_date) WHERE expiry_date IS NOT NULL;

-- 5. 序列号（SN）主表与全生命周期追溯表
CREATE TABLE IF NOT EXISTS inv_serial (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID         NOT NULL,
    item_id           UUID         NOT NULL,
    serial_no         VARCHAR(100) NOT NULL,
    batch_id          UUID         NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    warehouse_id      UUID,
    location_id       UUID         NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    status            VARCHAR(16)  NOT NULL DEFAULT 'in_stock', -- in_stock / locked / shipped / consumed / scrapped
    source_in_no      VARCHAR(64)  NOT NULL DEFAULT '',
    last_out_no       VARCHAR(64)  NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_serial_no ON inv_serial (tenant_id, item_id, serial_no);
CREATE INDEX IF NOT EXISTS idx_inv_serial_wh ON inv_serial (tenant_id, warehouse_id, status);

CREATE TABLE IF NOT EXISTS inv_serial_trace (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID         NOT NULL,
    serial_id         UUID         NOT NULL,
    serial_no         VARCHAR(100) NOT NULL,
    item_id           UUID         NOT NULL,
    biz_type          VARCHAR(32)  NOT NULL,
    biz_id            UUID         NOT NULL,
    biz_no            VARCHAR(64)  NOT NULL,
    warehouse_id      UUID,
    partner_name      VARCHAR(200) NOT NULL DEFAULT '',
    operated_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    operated_by       VARCHAR(64)  NOT NULL DEFAULT '',
    remark            VARCHAR(255) NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_inv_serial_trace_sn ON inv_serial_trace (tenant_id, serial_no, operated_at);

-- 6. 其他出入库单（期初导入 / 领用 / 报废 / 赠品）
CREATE TABLE IF NOT EXISTS inv_other_io (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    io_no             VARCHAR(64)    NOT NULL,
    direction         VARCHAR(8)     NOT NULL,                  -- in / out
    reason_code       VARCHAR(32)    NOT NULL,                  -- init / consume / scrap / gift / adjust
    warehouse_id      UUID           NOT NULL,
    biz_date          DATE           NOT NULL DEFAULT CURRENT_DATE,
    total_cost        NUMERIC(18, 2) NOT NULL DEFAULT 0,
    status            VARCHAR(24)    NOT NULL DEFAULT 'draft',  -- draft / pending / approved / rejected / posted
    wf_instance_id    UUID,
    submitted_at      TIMESTAMPTZ,
    approved_at       TIMESTAMPTZ,
    approved_by       VARCHAR(64)    NOT NULL DEFAULT '',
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

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_other_io_no
    ON inv_other_io (tenant_id, io_no) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS inv_other_io_item (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    io_id             UUID           NOT NULL,
    item_id           UUID           NOT NULL,
    location_id       UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    batch_no          VARCHAR(64)    NOT NULL DEFAULT '',
    prod_date         DATE,
    expiry_date       DATE,
    serial_nos        JSONB          NOT NULL DEFAULT '[]'::jsonb,
    unit_id           UUID           NOT NULL,
    qty               NUMERIC(18, 4) NOT NULL,
    conversion_rate   NUMERIC(18, 6) NOT NULL DEFAULT 1,
    base_qty          NUMERIC(18, 4) NOT NULL,
    unit_cost         NUMERIC(18, 6) NOT NULL DEFAULT 0,
    total_cost        NUMERIC(18, 2) NOT NULL DEFAULT 0,
    remark            VARCHAR(255)   NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_inv_other_io_item_io ON inv_other_io_item (tenant_id, io_id);

-- 7. 库存调拨单（一步调拨 / 两步在途调拨）
CREATE TABLE IF NOT EXISTS inv_transfer (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID         NOT NULL,
    transfer_no       VARCHAR(64)  NOT NULL,
    mode              VARCHAR(16)  NOT NULL DEFAULT 'one_step', -- one_step / two_step
    from_wh_id        UUID         NOT NULL,
    to_wh_id          UUID         NOT NULL,
    transfer_date     DATE         NOT NULL DEFAULT CURRENT_DATE,
    status            VARCHAR(24)  NOT NULL DEFAULT 'draft',    -- draft / pending / approved / in_transit / completed / rejected
    wf_instance_id    UUID,
    submitted_at      TIMESTAMPTZ,
    approved_at       TIMESTAMPTZ,
    approved_by       VARCHAR(64)  NOT NULL DEFAULT '',
    shipped_at        TIMESTAMPTZ,
    received_at       TIMESTAMPTZ,
    remark            VARCHAR(500) NOT NULL DEFAULT '',
    version           INT          NOT NULL DEFAULT 1,
    created_by        VARCHAR(64)  NOT NULL DEFAULT '',
    updated_by        VARCHAR(64)  NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_transfer_no
    ON inv_transfer (tenant_id, transfer_no) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS inv_transfer_item (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    transfer_id       UUID           NOT NULL,
    item_id           UUID           NOT NULL,
    from_location_id  UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    to_location_id    UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    batch_id          UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    serial_nos        JSONB          NOT NULL DEFAULT '[]'::jsonb,
    unit_id           UUID           NOT NULL,
    qty               NUMERIC(18, 4) NOT NULL,
    conversion_rate   NUMERIC(18, 6) NOT NULL DEFAULT 1,
    base_qty          NUMERIC(18, 4) NOT NULL,
    unit_cost         NUMERIC(18, 6) NOT NULL DEFAULT 0,
    remark            VARCHAR(255)   NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_inv_transfer_item_tr ON inv_transfer_item (tenant_id, transfer_id);

-- 8. 库存盘点单（支持盲盘/明盘）
CREATE TABLE IF NOT EXISTS inv_stocktake (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    stocktake_no      VARCHAR(64)    NOT NULL,
    warehouse_id      UUID           NOT NULL,
    scope_type        VARCHAR(16)    NOT NULL DEFAULT 'all',    -- all / category / partial
    blind_mode        BOOLEAN        NOT NULL DEFAULT FALSE,
    stocktake_date    DATE           NOT NULL DEFAULT CURRENT_DATE,
    diff_total_cost   NUMERIC(18, 2) NOT NULL DEFAULT 0,
    status            VARCHAR(24)    NOT NULL DEFAULT 'draft',  -- draft / counting / pending / approved / rejected / posted
    wf_instance_id    UUID,
    submitted_at      TIMESTAMPTZ,
    approved_at       TIMESTAMPTZ,
    approved_by       VARCHAR(64)    NOT NULL DEFAULT '',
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

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_stocktake_no
    ON inv_stocktake (tenant_id, stocktake_no) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS inv_stocktake_item (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id         UUID           NOT NULL,
    stocktake_id      UUID           NOT NULL,
    item_id           UUID           NOT NULL,
    location_id       UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    batch_id          UUID           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'::uuid,
    book_qty          NUMERIC(18, 4) NOT NULL DEFAULT 0,        -- 账面快照数量
    actual_qty        NUMERIC(18, 4) NOT NULL DEFAULT 0,        -- 实盘数量
    diff_qty          NUMERIC(18, 4) NOT NULL DEFAULT 0,        -- actual - book
    unit_cost         NUMERIC(18, 6) NOT NULL DEFAULT 0,
    diff_cost         NUMERIC(18, 2) NOT NULL DEFAULT 0,
    remark            VARCHAR(255)   NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_inv_stocktake_item_st ON inv_stocktake_item (tenant_id, stocktake_id);

INSERT INTO sys_schema_version (version, description)
VALUES ('003', 'scm_inventory core and ops tables') ON CONFLICT DO NOTHING;
