-- plan 计划管理模块表结构（WP-15：需求池、MRP 运算批次与过程明细、计划订单）
-- 注意：严禁出现 tenant_id 列；多租户改造见 sql/tenant.sql。

CREATE TABLE IF NOT EXISTS plan_demand (
    id            UUID PRIMARY KEY,
    bill_no       VARCHAR(64) NOT NULL,
    demand_type   VARCHAR(32) NOT NULL,
    source_type   VARCHAR(40) NOT NULL DEFAULT '',
    source_id     UUID,
    source_line_id UUID,
    source_bill_no VARCHAR(64) NOT NULL DEFAULT '',
    customer_id   UUID,
    item_id       UUID NOT NULL,
    unit_id       UUID NOT NULL,
    qty           NUMERIC(20,6) NOT NULL DEFAULT 0,
    consumed_qty  NUMERIC(20,6) NOT NULL DEFAULT 0,
    net_qty       NUMERIC(20,6) NOT NULL DEFAULT 0,
    required_date DATE NOT NULL,
    plan_strategy VARCHAR(16) NOT NULL DEFAULT 'mts',
    plan_track_no VARCHAR(64) NOT NULL DEFAULT '',
    priority      INT NOT NULL DEFAULT 5,
    status        VARCHAR(20) NOT NULL DEFAULT 'open',
    remark        TEXT NOT NULL DEFAULT '',
    created_by    UUID,
    updated_by    UUID,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at    TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_plan_demand_bill_no ON plan_demand (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_plan_demand_item_date ON plan_demand (item_id, required_date, status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_plan_demand_src ON plan_demand (source_type, source_line_id) WHERE deleted_at IS NULL AND source_line_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS plan_mrp_run (
    id           UUID PRIMARY KEY,
    run_no       VARCHAR(64) NOT NULL,
    run_mode     VARCHAR(16) NOT NULL DEFAULT 'mts',
    scope_desc   VARCHAR(255) NOT NULL DEFAULT '',
    params_json  JSONB NOT NULL DEFAULT '{}'::jsonb,
    status       VARCHAR(20) NOT NULL DEFAULT 'done',
    demand_count INT NOT NULL DEFAULT 0,
    order_count  INT NOT NULL DEFAULT 0,
    make_count   INT NOT NULL DEFAULT 0,
    buy_count    INT NOT NULL DEFAULT 0,
    duration_ms  BIGINT NOT NULL DEFAULT 0,
    error_msg    TEXT NOT NULL DEFAULT '',
    started_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at  TIMESTAMPTZ,
    created_by   UUID,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_plan_mrp_run_no ON plan_mrp_run (run_no);

CREATE TABLE IF NOT EXISTS plan_mrp_detail (
    id               UUID PRIMARY KEY,
    run_id           UUID NOT NULL REFERENCES plan_mrp_run(id) ON DELETE CASCADE,
    llc              INT NOT NULL DEFAULT 0,
    item_id          UUID NOT NULL,
    plan_strategy    VARCHAR(16) NOT NULL DEFAULT 'mts',
    plan_track_no    VARCHAR(64) NOT NULL DEFAULT '',
    supply_type      VARCHAR(20) NOT NULL DEFAULT 'buy',
    gross_qty        NUMERIC(20,6) NOT NULL DEFAULT 0,
    avail_stock_qty  NUMERIC(20,6) NOT NULL DEFAULT 0,
    expected_in_qty  NUMERIC(20,6) NOT NULL DEFAULT 0,
    reserved_qty     NUMERIC(20,6) NOT NULL DEFAULT 0,
    safety_stock_qty NUMERIC(20,6) NOT NULL DEFAULT 0,
    net_qty          NUMERIC(20,6) NOT NULL DEFAULT 0,
    planned_qty      NUMERIC(20,6) NOT NULL DEFAULT 0,
    required_date    DATE NOT NULL,
    source_demands   JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_plan_mrp_detail_run ON plan_mrp_detail (run_id, llc, item_id);

CREATE TABLE IF NOT EXISTS plan_order (
    id               UUID PRIMARY KEY,
    bill_no          VARCHAR(64) NOT NULL,
    mrp_run_id       UUID REFERENCES plan_mrp_run(id) ON DELETE SET NULL,
    supply_type      VARCHAR(20) NOT NULL,
    item_id          UUID NOT NULL,
    bom_id           UUID,
    unit_id          UUID NOT NULL,
    qty              NUMERIC(20,6) NOT NULL DEFAULT 0,
    plan_start_date  DATE NOT NULL,
    plan_end_date    DATE NOT NULL,
    plan_strategy    VARCHAR(16) NOT NULL DEFAULT 'mts',
    plan_track_no    VARCHAR(64) NOT NULL DEFAULT '',
    priority         INT NOT NULL DEFAULT 5,
    status           VARCHAR(20) NOT NULL DEFAULT 'suggested',
    target_bill_type VARCHAR(40) NOT NULL DEFAULT '',
    target_bill_id   UUID,
    target_bill_no   VARCHAR(64) NOT NULL DEFAULT '',
    source_demands   JSONB NOT NULL DEFAULT '[]'::jsonb,
    remark           TEXT NOT NULL DEFAULT '',
    created_by       UUID,
    updated_by       UUID,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at       TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_plan_order_bill_no ON plan_order (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_plan_order_run_status ON plan_order (mrp_run_id, status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_plan_order_track ON plan_order (plan_track_no) WHERE deleted_at IS NULL AND plan_track_no <> '';
