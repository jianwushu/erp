-- mfg 鐢熶骇绠＄悊妯″潡琛ㄧ粨鏋勶紙WP-16锛氱敓浜ц鍗曘€佸伐鍗曠敤鏂?BOM銆佺己鏂欒窡韪棩蹇楋級
-- 娉ㄦ剰锛氫弗绂佸嚭鐜?tenant_id 鍒楋紱澶氱鎴锋敼閫犺 sql/tenant.sql銆?

CREATE TABLE IF NOT EXISTS mfg_order (
    id                   UUID PRIMARY KEY,
    bill_no              VARCHAR(64) NOT NULL,
    bill_date            DATE NOT NULL,
    item_id              UUID NOT NULL,
    bom_id               UUID,
    bom_version          VARCHAR(32) NOT NULL DEFAULT '',
    bom_cover_file_id    UUID,
    unit_id              UUID NOT NULL,
    plan_qty             NUMERIC(20,6) NOT NULL DEFAULT 0,
    completed_qty        NUMERIC(20,6) NOT NULL DEFAULT 0,
    scrap_qty            NUMERIC(20,6) NOT NULL DEFAULT 0,
    plan_start_date      DATE,
    plan_end_date        DATE,
    plan_track_no        VARCHAR(64) NOT NULL DEFAULT '',
    target_wh_id         UUID,
    owner_id             UUID,
    dept_id              UUID,
    priority             INT NOT NULL DEFAULT 5,
    doc_status           VARCHAR(20) NOT NULL DEFAULT 'draft',
    mfg_status           VARCHAR(20) NOT NULL DEFAULT 'planned',
    exec_status          VARCHAR(20) NOT NULL DEFAULT 'none',
    closed               BOOLEAN NOT NULL DEFAULT FALSE,
    closed_by            UUID,
    closed_at            TIMESTAMPTZ,
    close_reason         TEXT NOT NULL DEFAULT '',
    source_channel       VARCHAR(20) NOT NULL DEFAULT 'manual',
    src_type             VARCHAR(40) NOT NULL DEFAULT '',
    src_id               UUID,
    src_line_id          UUID,
    kitting_rate         NUMERIC(7,4) NOT NULL DEFAULT 0,
    shortage_count       INT NOT NULL DEFAULT 0,
    est_material_cost    NUMERIC(20,2) NOT NULL DEFAULT 0,
    est_labor_cost       NUMERIC(20,2) NOT NULL DEFAULT 0,
    est_overhead_cost    NUMERIC(20,2) NOT NULL DEFAULT 0,
    est_total_cost       NUMERIC(20,2) NOT NULL DEFAULT 0,
    est_unit_cost        NUMERIC(20,6) NOT NULL DEFAULT 0,
    actual_material_cost NUMERIC(20,2) NOT NULL DEFAULT 0,
    actual_labor_cost    NUMERIC(20,2) NOT NULL DEFAULT 0,
    actual_overhead_cost NUMERIC(20,2) NOT NULL DEFAULT 0,
    actual_total_cost    NUMERIC(20,2) NOT NULL DEFAULT 0,
    actual_receipt_cost  NUMERIC(20,2) NOT NULL DEFAULT 0,
    remark               TEXT NOT NULL DEFAULT '',
    version              INT NOT NULL DEFAULT 1,
    wf_instance_id       UUID,
    approved_by          UUID,
    approved_at          TIMESTAMPTZ,
    released_by          UUID,
    released_at          TIMESTAMPTZ,
    created_by           UUID,
    updated_by           UUID,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at           TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_mfg_order_bill_no ON mfg_order (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mfg_order_item_status ON mfg_order (item_id, mfg_status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mfg_order_track ON mfg_order (plan_track_no) WHERE deleted_at IS NULL AND plan_track_no <> '';
-- 增量升级（可重复执行）：生产订单接入 bill 审批流实例字段
ALTER TABLE mfg_order ADD COLUMN IF NOT EXISTS wf_instance_id UUID;

CREATE TABLE IF NOT EXISTS mfg_order_bom (
    id             UUID PRIMARY KEY,
    order_id       UUID NOT NULL REFERENCES mfg_order(id) ON DELETE CASCADE,
    line_no        INT NOT NULL DEFAULT 1,
    bom_item_id    UUID,
    child_item_id  UUID NOT NULL,
    unit_id        UUID NOT NULL,
    qty_per        NUMERIC(20,6) NOT NULL DEFAULT 0,
    scrap_rate     NUMERIC(7,4) NOT NULL DEFAULT 0,
    required_qty   NUMERIC(20,6) NOT NULL DEFAULT 0,
    reserved_qty   NUMERIC(20,6) NOT NULL DEFAULT 0,
    issued_qty     NUMERIC(20,6) NOT NULL DEFAULT 0,
    returned_qty   NUMERIC(20,6) NOT NULL DEFAULT 0,
    shortage_qty   NUMERIC(20,6) NOT NULL DEFAULT 0,
    pr_qty         NUMERIC(20,6) NOT NULL DEFAULT 0,
    issue_wh_id    UUID,
    is_key         BOOLEAN NOT NULL DEFAULT FALSE,
    is_substituted BOOLEAN NOT NULL DEFAULT FALSE,
    orig_item_id   UUID,
    remark         TEXT NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_mfg_order_bom_order ON mfg_order_bom (order_id, line_no);
CREATE INDEX IF NOT EXISTS idx_mfg_order_bom_item ON mfg_order_bom (child_item_id);

CREATE TABLE IF NOT EXISTS mfg_shortage_log (
    id                  UUID PRIMARY KEY,
    order_id            UUID NOT NULL REFERENCES mfg_order(id) ON DELETE CASCADE,
    order_bom_id        UUID NOT NULL,
    order_bill_no       VARCHAR(64) NOT NULL DEFAULT '',
    item_id             UUID NOT NULL,
    warehouse_id        UUID,
    plan_track_no       VARCHAR(64) NOT NULL DEFAULT '',
    required_qty        NUMERIC(20,6) NOT NULL DEFAULT 0,
    available_qty       NUMERIC(20,6) NOT NULL DEFAULT 0,
    in_transit_qty      NUMERIC(20,6) NOT NULL DEFAULT 0,
    shortage_qty        NUMERIC(20,6) NOT NULL DEFAULT 0,
    pr_qty              NUMERIC(20,6) NOT NULL DEFAULT 0,
    action_taken        VARCHAR(24) NOT NULL DEFAULT 'notify',
    pr_id               UUID,
    pr_bill_no          VARCHAR(64) NOT NULL DEFAULT '',
    est_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
    est_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
    notified            BOOLEAN NOT NULL DEFAULT FALSE,
    resolved            BOOLEAN NOT NULL DEFAULT FALSE,
    resolved_at         TIMESTAMPTZ,
    remark              TEXT NOT NULL DEFAULT '',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_mfg_shortage_order ON mfg_shortage_log (order_id, resolved);
CREATE INDEX IF NOT EXISTS idx_mfg_shortage_item ON mfg_shortage_log (item_id, resolved);

-- ============================================================================
-- WP-17锛氱敓浜ч鏂欍€佺敓浜ч€€鏂欍€佺敓浜у叆搴撱€佸伐鍗曠粨妗堟垚鏈樊寮?
-- ============================================================================

CREATE TABLE IF NOT EXISTS mfg_pick (
    id                UUID PRIMARY KEY,
    bill_no           VARCHAR(64) NOT NULL,
    bill_date         DATE NOT NULL,
    order_id          UUID NOT NULL REFERENCES mfg_order(id),
    order_bill_no     VARCHAR(64) NOT NULL DEFAULT '',
    warehouse_id      UUID,
    pick_type         VARCHAR(20) NOT NULL DEFAULT 'kit',
    kit_qty           NUMERIC(20,6) NOT NULL DEFAULT 0,
    is_over_pick      BOOLEAN NOT NULL DEFAULT FALSE,
    over_reason       TEXT NOT NULL DEFAULT '',
    plan_track_no     VARCHAR(64) NOT NULL DEFAULT '',
    source_channel    VARCHAR(20) NOT NULL DEFAULT 'manual',
    doc_status        VARCHAR(20) NOT NULL DEFAULT 'draft',
    post_seq          INT NOT NULL DEFAULT 0,
    total_qty         NUMERIC(20,6) NOT NULL DEFAULT 0,
    total_cost_amount NUMERIC(20,2) NOT NULL DEFAULT 0,
    remark            TEXT NOT NULL DEFAULT '',
    version           INT NOT NULL DEFAULT 1,
    approved_by       UUID,
    approved_at       TIMESTAMPTZ,
    created_by        UUID,
    updated_by        UUID,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_mfg_pick_bill_no ON mfg_pick (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mfg_pick_order ON mfg_pick (order_id, doc_status) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS mfg_pick_item (
    id              UUID PRIMARY KEY,
    pick_id         UUID NOT NULL REFERENCES mfg_pick(id) ON DELETE CASCADE,
    line_no         INT NOT NULL DEFAULT 1,
    order_id        UUID NOT NULL,
    order_bom_id    UUID,
    item_id         UUID NOT NULL,
    unit_id         UUID NOT NULL,
    qty             NUMERIC(20,6) NOT NULL DEFAULT 0,
    base_qty        NUMERIC(20,6) NOT NULL DEFAULT 0,
    over_qty        NUMERIC(20,6) NOT NULL DEFAULT 0,
    warehouse_id    UUID NOT NULL,
    location_id     UUID,
    batch_no        VARCHAR(64) NOT NULL DEFAULT '',
    serial_nos      TEXT NOT NULL DEFAULT '',
    cost_unit_price NUMERIC(20,6) NOT NULL DEFAULT 0,
    cost_amount     NUMERIC(20,2) NOT NULL DEFAULT 0,
    remark          TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_mfg_pick_item_pick ON mfg_pick_item (pick_id, line_no);

CREATE TABLE IF NOT EXISTS mfg_return (
    id                UUID PRIMARY KEY,
    bill_no           VARCHAR(64) NOT NULL,
    bill_date         DATE NOT NULL,
    order_id          UUID NOT NULL REFERENCES mfg_order(id),
    order_bill_no     VARCHAR(64) NOT NULL DEFAULT '',
    warehouse_id      UUID,
    return_type       VARCHAR(20) NOT NULL DEFAULT 'surplus',
    return_reason     TEXT NOT NULL DEFAULT '',
    plan_track_no     VARCHAR(64) NOT NULL DEFAULT '',
    source_channel    VARCHAR(20) NOT NULL DEFAULT 'manual',
    doc_status        VARCHAR(20) NOT NULL DEFAULT 'draft',
    post_seq          INT NOT NULL DEFAULT 0,
    total_qty         NUMERIC(20,6) NOT NULL DEFAULT 0,
    total_cost_amount NUMERIC(20,2) NOT NULL DEFAULT 0,
    remark            TEXT NOT NULL DEFAULT '',
    version           INT NOT NULL DEFAULT 1,
    approved_by       UUID,
    approved_at       TIMESTAMPTZ,
    created_by        UUID,
    updated_by        UUID,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_mfg_return_bill_no ON mfg_return (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mfg_return_order ON mfg_return (order_id, doc_status) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS mfg_return_item (
    id              UUID PRIMARY KEY,
    return_id       UUID NOT NULL REFERENCES mfg_return(id) ON DELETE CASCADE,
    line_no         INT NOT NULL DEFAULT 1,
    order_id        UUID NOT NULL,
    order_bom_id    UUID,
    item_id         UUID NOT NULL,
    unit_id         UUID NOT NULL,
    qty             NUMERIC(20,6) NOT NULL DEFAULT 0,
    base_qty        NUMERIC(20,6) NOT NULL DEFAULT 0,
    warehouse_id    UUID NOT NULL,
    location_id     UUID,
    batch_no        VARCHAR(64) NOT NULL DEFAULT '',
    serial_nos      TEXT NOT NULL DEFAULT '',
    cost_unit_price NUMERIC(20,6) NOT NULL DEFAULT 0,
    cost_amount     NUMERIC(20,2) NOT NULL DEFAULT 0,
    remark          TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 增量升级（可重复执行）：生产退料明细补序列号列，支持序列号物料退料过账
ALTER TABLE mfg_return_item ADD COLUMN IF NOT EXISTS serial_nos TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_mfg_return_item_return ON mfg_return_item (return_id, line_no);

CREATE TABLE IF NOT EXISTS mfg_receipt (
    id                UUID PRIMARY KEY,
    bill_no           VARCHAR(64) NOT NULL,
    bill_date         DATE NOT NULL,
    order_id          UUID NOT NULL REFERENCES mfg_order(id),
    order_bill_no     VARCHAR(64) NOT NULL DEFAULT '',
    warehouse_id      UUID,
    plan_track_no     VARCHAR(64) NOT NULL DEFAULT '',
    source_channel    VARCHAR(20) NOT NULL DEFAULT 'manual',
    doc_status        VARCHAR(20) NOT NULL DEFAULT 'draft',
    post_seq          INT NOT NULL DEFAULT 0,
    total_good_qty    NUMERIC(20,6) NOT NULL DEFAULT 0,
    total_scrap_qty   NUMERIC(20,6) NOT NULL DEFAULT 0,
    total_cost_amount NUMERIC(20,2) NOT NULL DEFAULT 0,
    remark            TEXT NOT NULL DEFAULT '',
    version           INT NOT NULL DEFAULT 1,
    approved_by       UUID,
    approved_at       TIMESTAMPTZ,
    created_by        UUID,
    updated_by        UUID,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_mfg_receipt_bill_no ON mfg_receipt (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mfg_receipt_order ON mfg_receipt (order_id, doc_status) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS mfg_receipt_item (
    id              UUID PRIMARY KEY,
    receipt_id      UUID NOT NULL REFERENCES mfg_receipt(id) ON DELETE CASCADE,
    line_no         INT NOT NULL DEFAULT 1,
    order_id        UUID NOT NULL,
    item_id         UUID NOT NULL,
    unit_id         UUID NOT NULL,
    good_qty        NUMERIC(20,6) NOT NULL DEFAULT 0,
    scrap_qty       NUMERIC(20,6) NOT NULL DEFAULT 0,
    warehouse_id    UUID NOT NULL,
    location_id     UUID,
    batch_no        VARCHAR(64) NOT NULL DEFAULT '',
    serial_nos      TEXT NOT NULL DEFAULT '',
    cost_unit_price NUMERIC(20,6) NOT NULL DEFAULT 0,
    cost_amount     NUMERIC(20,2) NOT NULL DEFAULT 0,
    remark          TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_mfg_receipt_item_receipt ON mfg_receipt_item (receipt_id, line_no);

-- 生产订单变更单（MOC）
CREATE TABLE IF NOT EXISTS mfg_order_change (
    id                  UUID PRIMARY KEY,
    bill_no             VARCHAR(40)   NOT NULL,
    bill_date           DATE          NOT NULL,
    order_id            UUID          NOT NULL REFERENCES mfg_order(id),
    order_bill_no       VARCHAR(40)   NOT NULL DEFAULT '',
    item_id             UUID          NOT NULL,
    change_seq          INT           NOT NULL DEFAULT 1,
    change_reason       VARCHAR(500)  NOT NULL DEFAULT '',
    doc_status          VARCHAR(16)   NOT NULL DEFAULT 'draft',
    old_plan_qty        NUMERIC(20,6) NOT NULL DEFAULT 0,
    new_plan_qty        NUMERIC(20,6) NOT NULL DEFAULT 0,
    completed_qty       NUMERIC(20,6) NOT NULL DEFAULT 0,
    old_plan_start_date DATE,
    new_plan_start_date DATE,
    old_plan_end_date   DATE,
    new_plan_end_date   DATE,
    remark              VARCHAR(500)  NOT NULL DEFAULT '',
    version             INT           NOT NULL DEFAULT 1,
    approved_by         UUID,
    approved_at         TIMESTAMPTZ,
    created_by          UUID,
    updated_by          UUID,
    created_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    deleted_at          TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_mfg_order_change_bill_no ON mfg_order_change (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mfg_order_change_order ON mfg_order_change (order_id, doc_status) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS mfg_order_change_item (
    id               UUID PRIMARY KEY,
    change_id        UUID          NOT NULL REFERENCES mfg_order_change(id) ON DELETE CASCADE,
    line_no          INT           NOT NULL DEFAULT 1,
    change_type      VARCHAR(16)   NOT NULL DEFAULT 'modify',
    order_bom_id     UUID,
    child_item_id    UUID          NOT NULL,
    unit_id          UUID          NOT NULL,
    old_required_qty NUMERIC(20,6) NOT NULL DEFAULT 0,
    new_required_qty NUMERIC(20,6) NOT NULL DEFAULT 0,
    issued_qty       NUMERIC(20,6) NOT NULL DEFAULT 0,
    old_issue_wh_id  UUID,
    new_issue_wh_id  UUID,
    remark           VARCHAR(255)  NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_mfg_order_change_item_head ON mfg_order_change_item (change_id, line_no);

-- ============================================================================
-- 增量升级（可重复执行）：生产领料/退料/完工入库同步存储价税四元组
-- ============================================================================
ALTER TABLE mfg_pick ADD COLUMN IF NOT EXISTS total_tax_amount NUMERIC(20,2) NOT NULL DEFAULT 0;
ALTER TABLE mfg_pick ADD COLUMN IF NOT EXISTS total_cost_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0;
ALTER TABLE mfg_pick_item ADD COLUMN IF NOT EXISTS tax_rate NUMERIC(8,4) NOT NULL DEFAULT 0;
ALTER TABLE mfg_pick_item ADD COLUMN IF NOT EXISTS cost_unit_price_with_tax NUMERIC(20,6) NOT NULL DEFAULT 0;
ALTER TABLE mfg_pick_item ADD COLUMN IF NOT EXISTS tax_amount NUMERIC(20,2) NOT NULL DEFAULT 0;
ALTER TABLE mfg_pick_item ADD COLUMN IF NOT EXISTS cost_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0;

ALTER TABLE mfg_return ADD COLUMN IF NOT EXISTS total_tax_amount NUMERIC(20,2) NOT NULL DEFAULT 0;
ALTER TABLE mfg_return ADD COLUMN IF NOT EXISTS total_cost_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0;
ALTER TABLE mfg_return_item ADD COLUMN IF NOT EXISTS tax_rate NUMERIC(8,4) NOT NULL DEFAULT 0;
ALTER TABLE mfg_return_item ADD COLUMN IF NOT EXISTS cost_unit_price_with_tax NUMERIC(20,6) NOT NULL DEFAULT 0;
ALTER TABLE mfg_return_item ADD COLUMN IF NOT EXISTS tax_amount NUMERIC(20,2) NOT NULL DEFAULT 0;
ALTER TABLE mfg_return_item ADD COLUMN IF NOT EXISTS cost_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0;

ALTER TABLE mfg_receipt ADD COLUMN IF NOT EXISTS total_tax_amount NUMERIC(20,2) NOT NULL DEFAULT 0;
ALTER TABLE mfg_receipt ADD COLUMN IF NOT EXISTS total_cost_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0;
ALTER TABLE mfg_receipt_item ADD COLUMN IF NOT EXISTS tax_rate NUMERIC(8,4) NOT NULL DEFAULT 0;
ALTER TABLE mfg_receipt_item ADD COLUMN IF NOT EXISTS cost_unit_price_with_tax NUMERIC(20,6) NOT NULL DEFAULT 0;
ALTER TABLE mfg_receipt_item ADD COLUMN IF NOT EXISTS tax_amount NUMERIC(20,2) NOT NULL DEFAULT 0;
ALTER TABLE mfg_receipt_item ADD COLUMN IF NOT EXISTS cost_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0;

-- ============================================================================
-- 增量升级（可重复执行）：生产领料/退料/完工入库接入序列号池（支持 10w+ 批量序列号）
-- ============================================================================
ALTER TABLE mfg_pick_item ADD COLUMN IF NOT EXISTS serial_pool_id UUID;
ALTER TABLE mfg_pick_item ADD COLUMN IF NOT EXISTS serial_count INT NOT NULL DEFAULT 0;
ALTER TABLE mfg_return_item ADD COLUMN IF NOT EXISTS serial_pool_id UUID;
ALTER TABLE mfg_return_item ADD COLUMN IF NOT EXISTS serial_count INT NOT NULL DEFAULT 0;
ALTER TABLE mfg_receipt_item ADD COLUMN IF NOT EXISTS serial_pool_id UUID;
ALTER TABLE mfg_receipt_item ADD COLUMN IF NOT EXISTS serial_count INT NOT NULL DEFAULT 0;

