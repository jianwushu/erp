-- inv 库存管理核心表结构（PostgreSQL 16+，人工执行，严禁 AutoMigrate）
-- 多租户隔离由 sql/tenant.sql 通过 tenant_enable(...) 注入。
-- 哨兵 UUID '00000000-0000-0000-0000-000000000000' 表示未启用库位/批次或租户级成本范围。

-- 1. 实时库存余额表
CREATE TABLE IF NOT EXISTS inv_stock (
    id             uuid           PRIMARY KEY,
    warehouse_id   uuid           NOT NULL,
    location_id    uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    item_id        uuid           NOT NULL,
    batch_id       uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    stock_status   varchar(16)    NOT NULL DEFAULT 'normal', -- normal | inspect | frozen
    on_hand_qty    numeric(20,6)  NOT NULL DEFAULT 0,
    reserved_qty   numeric(20,6)  NOT NULL DEFAULT 0,
    in_transit_qty numeric(20,6)  NOT NULL DEFAULT 0,
    version        int            NOT NULL DEFAULT 1,
    updated_at     timestamptz    NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_stock_dim
    ON inv_stock (warehouse_id, location_id, item_id, batch_id, stock_status);
CREATE INDEX IF NOT EXISTS idx_inv_stock_item_wh
    ON inv_stock (item_id, warehouse_id);

-- 2. 金额制移动加权成本表
CREATE TABLE IF NOT EXISTS inv_cost (
    id                     uuid           PRIMARY KEY,
    scope_id               uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000', -- tenant级为哨兵UUID，warehouse级为warehouse_id
    item_id                uuid           NOT NULL,
    qty                    numeric(20,6)  NOT NULL DEFAULT 0,
    amount                 numeric(20,2)  NOT NULL DEFAULT 0,
    tax_amount             numeric(20,2)  NOT NULL DEFAULT 0,
    amount_with_tax        numeric(20,2)  NOT NULL DEFAULT 0,
    last_unit_cost         numeric(20,6)  NOT NULL DEFAULT 0,
    last_unit_cost_with_tax numeric(20,6) NOT NULL DEFAULT 0,
    version                int            NOT NULL DEFAULT 1,
    updated_at             timestamptz    NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_cost_scope_item
    ON inv_cost (scope_id, item_id);

-- 3. 不可变库存流水表（只追加不删改，单一事实来源）
CREATE TABLE IF NOT EXISTS inv_ledger (
    id            uuid           PRIMARY KEY,
    ledger_no     varchar(40)    NOT NULL,
    warehouse_id  uuid           NOT NULL,
    location_id   uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    item_id       uuid           NOT NULL,
    batch_id      uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    stock_status  varchar(16)    NOT NULL DEFAULT 'normal',
    bill_type     varchar(40)    NOT NULL,
    bill_id       uuid           NOT NULL,
    bill_no       varchar(40)    NOT NULL DEFAULT '',
    bill_line_id  uuid           NOT NULL,
    post_seq      int            NOT NULL DEFAULT 1,
    direction     varchar(8)     NOT NULL, -- in | out
    qty           numeric(20,6)  NOT NULL,
    before_qty    numeric(20,6)  NOT NULL DEFAULT 0,
    after_qty     numeric(20,6)  NOT NULL DEFAULT 0,
    unit_cost          numeric(20,6)  NOT NULL DEFAULT 0,
    amount             numeric(20,2)  NOT NULL DEFAULT 0,
    tax_rate           numeric(8,4)   NOT NULL DEFAULT 0,
    unit_cost_with_tax numeric(20,6)  NOT NULL DEFAULT 0,
    tax_amount         numeric(20,2)  NOT NULL DEFAULT 0,
    amount_with_tax    numeric(20,2)  NOT NULL DEFAULT 0,
    cost_method        varchar(16)    NOT NULL DEFAULT 'mwa',
    cost_scope_id uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    reversal_of   uuid,
    reserve_meta  jsonb          NOT NULL DEFAULT '[]'::jsonb,
    remark        varchar(255)   NOT NULL DEFAULT '',
    posted_at     timestamptz    NOT NULL DEFAULT now(),
    posted_by     uuid
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_ledger_no
    ON inv_ledger (ledger_no);
CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_ledger_idempotent
    ON inv_ledger (bill_type, bill_id, post_seq, bill_line_id, direction)
    WHERE reversal_of IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_ledger_reversal_of
    ON inv_ledger (reversal_of)
    WHERE reversal_of IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_inv_ledger_bill
    ON inv_ledger (bill_type, bill_id, post_seq);
CREATE INDEX IF NOT EXISTS idx_inv_ledger_item_wh_time
    ON inv_ledger (item_id, warehouse_id, posted_at DESC);

-- 4. 库存预留明细表
CREATE TABLE IF NOT EXISTS inv_reserve (
    id            uuid           PRIMARY KEY,
    reserve_type  varchar(16)    NOT NULL DEFAULT 'hard', -- hard | soft
    bill_type     varchar(40)    NOT NULL,
    bill_id       uuid           NOT NULL,
    bill_no       varchar(40)    NOT NULL DEFAULT '',
    bill_line_id  uuid           NOT NULL,
    plan_track_no varchar(64)    NOT NULL DEFAULT '', -- MTO 计划跟踪号
    warehouse_id  uuid           NOT NULL,
    location_id   uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    item_id       uuid           NOT NULL,
    batch_id      uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    stock_status  varchar(16)    NOT NULL DEFAULT 'normal',
    qty           numeric(20,6)  NOT NULL,
    consumed_qty  numeric(20,6)  NOT NULL DEFAULT 0,
    released_qty  numeric(20,6)  NOT NULL DEFAULT 0,
    status        varchar(16)    NOT NULL DEFAULT 'active', -- active | partial | consumed | released
    created_by    uuid,
    created_at    timestamptz    NOT NULL DEFAULT now(),
    updated_at    timestamptz    NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_inv_reserve_bill
    ON inv_reserve (bill_type, bill_id, status);
CREATE INDEX IF NOT EXISTS idx_inv_reserve_dim
    ON inv_reserve (warehouse_id, item_id, status);
CREATE INDEX IF NOT EXISTS idx_inv_reserve_track
    ON inv_reserve (plan_track_no) WHERE plan_track_no <> '';

-- 5. 批次档案表
CREATE TABLE IF NOT EXISTS inv_batch (
    id          uuid          PRIMARY KEY,
    item_id     uuid          NOT NULL,
    batch_no    varchar(64)   NOT NULL,
    prod_date   date,
    expiry_date date,
    supplier_id uuid,
    status      varchar(16)   NOT NULL DEFAULT 'normal', -- normal | frozen | expired
    remark      varchar(255)  NOT NULL DEFAULT '',
    created_by  uuid,
    created_at  timestamptz   NOT NULL DEFAULT now(),
    updated_at  timestamptz   NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_batch_item_no
    ON inv_batch (item_id, batch_no);
CREATE INDEX IF NOT EXISTS idx_inv_batch_expiry
    ON inv_batch (expiry_date) WHERE expiry_date IS NOT NULL;

-- 6. 序列号档案表
CREATE TABLE IF NOT EXISTS inv_serial (
    id             uuid         PRIMARY KEY,
    serial_no      varchar(80)  NOT NULL,
    item_id        uuid         NOT NULL,
    batch_id       uuid         NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    warehouse_id   uuid         NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    location_id    uuid         NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    status         varchar(16)  NOT NULL DEFAULT 'in_stock', -- in_stock | out_stock | in_transit | scrapped
    last_bill_type varchar(40)  NOT NULL DEFAULT '',
    last_bill_id   uuid,
    last_bill_no   varchar(40)  NOT NULL DEFAULT '',
    created_at     timestamptz  NOT NULL DEFAULT now(),
    updated_at     timestamptz  NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_serial_no
    ON inv_serial (serial_no);
CREATE INDEX IF NOT EXISTS idx_inv_serial_item_wh
    ON inv_serial (item_id, warehouse_id, status);

-- 7. 序列号全生命周期追踪流水表
CREATE TABLE IF NOT EXISTS inv_serial_trace (
    id           uuid         PRIMARY KEY,
    serial_id    uuid         NOT NULL,
    serial_no    varchar(80)  NOT NULL,
    item_id      uuid         NOT NULL,
    warehouse_id uuid         NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    location_id  uuid         NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    bill_type    varchar(40)  NOT NULL,
    bill_id      uuid         NOT NULL,
    bill_no      varchar(40)  NOT NULL DEFAULT '',
    action       varchar(24)  NOT NULL, -- in | out | reverse_in | reverse_out
    occurred_at  timestamptz  NOT NULL DEFAULT now(),
    operator_id  uuid
);

CREATE INDEX IF NOT EXISTS idx_inv_serial_trace_serial
    ON inv_serial_trace (serial_id, occurred_at ASC);
CREATE INDEX IF NOT EXISTS idx_inv_serial_trace_no
    ON inv_serial_trace (serial_no, occurred_at ASC);

-- 8. 盘点库存冻结记录表
CREATE TABLE IF NOT EXISTS inv_freeze (
    id           uuid         PRIMARY KEY,
    plan_id      uuid         NOT NULL,
    warehouse_id uuid         NOT NULL,
    location_id  uuid         NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    item_id      uuid         NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    created_by   uuid,
    created_at   timestamptz  NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_inv_freeze_plan
    ON inv_freeze (plan_id);
CREATE INDEX IF NOT EXISTS idx_inv_freeze_wh_item_loc
    ON inv_freeze (warehouse_id, item_id, location_id);


-- ============================================================================
-- WP-10: 库内作业单据、6 类盘点体系、多维度预警与月结快照表
-- ============================================================================

-- 9. 期初库存单主表与明细表
CREATE TABLE IF NOT EXISTS inv_init (
    id             uuid           PRIMARY KEY,
    bill_no        varchar(40)    NOT NULL,
    bill_date      date           NOT NULL,
    warehouse_id   uuid           NOT NULL,
    doc_status     varchar(16)    NOT NULL DEFAULT 'draft',
    post_seq       int            NOT NULL DEFAULT 0,
    total_qty             numeric(20,6)  NOT NULL DEFAULT 0,
    total_amount          numeric(20,2)  NOT NULL DEFAULT 0,
    tax_included          boolean        NOT NULL DEFAULT false,
    total_tax_amount      numeric(20,2)  NOT NULL DEFAULT 0,
    total_amount_with_tax numeric(20,2)  NOT NULL DEFAULT 0,
    source_channel        varchar(16)    NOT NULL DEFAULT 'manual',
    remark         varchar(500)   NOT NULL DEFAULT '',
    version        int            NOT NULL DEFAULT 1,
    approved_by    uuid,
    approved_at    timestamptz,
    created_by     uuid,
    updated_by     uuid,
    created_at     timestamptz    NOT NULL DEFAULT now(),
    updated_at     timestamptz    NOT NULL DEFAULT now(),
    deleted_at     timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_init_bill_no
    ON inv_init (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_inv_init_wh_status
    ON inv_init (warehouse_id, doc_status) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS inv_init_item (
    id           uuid           PRIMARY KEY,
    init_id      uuid           NOT NULL,
    line_no      int            NOT NULL,
    item_id      uuid           NOT NULL,
    location_id  uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    batch_no     varchar(64)    NOT NULL DEFAULT '',
    prod_date    date,
    expiry_date  date,
    stock_status varchar(16)    NOT NULL DEFAULT 'normal',
    qty                numeric(20,6)  NOT NULL,
    unit_cost          numeric(20,6)  NOT NULL DEFAULT 0,
    amount             numeric(20,2)  NOT NULL DEFAULT 0,
    tax_rate           numeric(8,4)   NOT NULL DEFAULT 0,
    unit_cost_with_tax numeric(20,6)  NOT NULL DEFAULT 0,
    tax_amount         numeric(20,2)  NOT NULL DEFAULT 0,
    amount_with_tax    numeric(20,2)  NOT NULL DEFAULT 0,
    serial_nos         jsonb          NOT NULL DEFAULT '[]'::jsonb,
    remark       varchar(255)   NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_inv_init_item_init ON inv_init_item (init_id, line_no);

-- 10. 其他入库单主表与明细表
CREATE TABLE IF NOT EXISTS inv_other_in (
    id             uuid           PRIMARY KEY,
    bill_no        varchar(40)    NOT NULL,
    bill_date      date           NOT NULL,
    warehouse_id   uuid           NOT NULL,
    reason_code    varchar(32)    NOT NULL DEFAULT '',
    dept_id        uuid,
    handler_id     uuid,
    doc_status     varchar(16)    NOT NULL DEFAULT 'draft',
    post_seq       int            NOT NULL DEFAULT 0,
    total_qty             numeric(20,6)  NOT NULL DEFAULT 0,
    total_amount          numeric(20,2)  NOT NULL DEFAULT 0,
    tax_included          boolean        NOT NULL DEFAULT false,
    total_tax_amount      numeric(20,2)  NOT NULL DEFAULT 0,
    total_amount_with_tax numeric(20,2)  NOT NULL DEFAULT 0,
    source_channel        varchar(16)    NOT NULL DEFAULT 'manual',
    remark         varchar(500)   NOT NULL DEFAULT '',
    version        int            NOT NULL DEFAULT 1,
    approved_by    uuid,
    approved_at    timestamptz,
    created_by     uuid,
    updated_by     uuid,
    created_at     timestamptz    NOT NULL DEFAULT now(),
    updated_at     timestamptz    NOT NULL DEFAULT now(),
    deleted_at     timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_other_in_bill_no
    ON inv_other_in (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_inv_other_in_wh_status
    ON inv_other_in (warehouse_id, doc_status) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS inv_other_in_item (
    id           uuid           PRIMARY KEY,
    other_in_id  uuid           NOT NULL,
    line_no      int            NOT NULL,
    item_id      uuid           NOT NULL,
    location_id  uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    batch_no     varchar(64)    NOT NULL DEFAULT '',
    prod_date    date,
    expiry_date  date,
    stock_status varchar(16)    NOT NULL DEFAULT 'normal',
    qty                numeric(20,6)  NOT NULL,
    unit_cost          numeric(20,6)  NOT NULL DEFAULT 0,
    amount             numeric(20,2)  NOT NULL DEFAULT 0,
    tax_rate           numeric(8,4)   NOT NULL DEFAULT 0,
    unit_cost_with_tax numeric(20,6)  NOT NULL DEFAULT 0,
    tax_amount         numeric(20,2)  NOT NULL DEFAULT 0,
    amount_with_tax    numeric(20,2)  NOT NULL DEFAULT 0,
    serial_nos         jsonb          NOT NULL DEFAULT '[]'::jsonb,
    remark       varchar(255)   NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_inv_other_in_item_doc ON inv_other_in_item (other_in_id, line_no);

-- 11. 其他出库单主表与明细表
CREATE TABLE IF NOT EXISTS inv_other_out (
    id             uuid           PRIMARY KEY,
    bill_no        varchar(40)    NOT NULL,
    bill_date      date           NOT NULL,
    warehouse_id   uuid           NOT NULL,
    reason_code    varchar(32)    NOT NULL DEFAULT '',
    dept_id        uuid,
    handler_id     uuid,
    doc_status     varchar(16)    NOT NULL DEFAULT 'draft',
    post_seq       int            NOT NULL DEFAULT 0,
    total_qty             numeric(20,6)  NOT NULL DEFAULT 0,
    total_amount          numeric(20,2)  NOT NULL DEFAULT 0,
    tax_included          boolean        NOT NULL DEFAULT false,
    total_tax_amount      numeric(20,2)  NOT NULL DEFAULT 0,
    total_amount_with_tax numeric(20,2)  NOT NULL DEFAULT 0,
    source_channel        varchar(16)    NOT NULL DEFAULT 'manual',
    remark         varchar(500)   NOT NULL DEFAULT '',
    version        int            NOT NULL DEFAULT 1,
    approved_by    uuid,
    approved_at    timestamptz,
    created_by     uuid,
    updated_by     uuid,
    created_at     timestamptz    NOT NULL DEFAULT now(),
    updated_at     timestamptz    NOT NULL DEFAULT now(),
    deleted_at     timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_other_out_bill_no
    ON inv_other_out (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_inv_other_out_wh_status
    ON inv_other_out (warehouse_id, doc_status) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS inv_other_out_item (
    id           uuid           PRIMARY KEY,
    other_out_id uuid           NOT NULL,
    line_no      int            NOT NULL,
    item_id      uuid           NOT NULL,
    location_id  uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    batch_id     uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    batch_no     varchar(64)    NOT NULL DEFAULT '',
    stock_status varchar(16)    NOT NULL DEFAULT 'normal',
    qty                numeric(20,6)  NOT NULL,
    unit_cost          numeric(20,6)  NOT NULL DEFAULT 0,
    amount             numeric(20,2)  NOT NULL DEFAULT 0,
    tax_rate           numeric(8,4)   NOT NULL DEFAULT 0,
    unit_cost_with_tax numeric(20,6)  NOT NULL DEFAULT 0,
    tax_amount         numeric(20,2)  NOT NULL DEFAULT 0,
    amount_with_tax    numeric(20,2)  NOT NULL DEFAULT 0,
    serial_nos         jsonb          NOT NULL DEFAULT '[]'::jsonb,
    remark       varchar(255)   NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_inv_other_out_item_doc ON inv_other_out_item (other_out_id, line_no);

-- 12. 调拨单主表与明细表
CREATE TABLE IF NOT EXISTS inv_transfer (
    id               uuid           PRIMARY KEY,
    bill_no          varchar(40)    NOT NULL,
    bill_date        date           NOT NULL,
    from_wh_id       uuid           NOT NULL,
    to_wh_id         uuid           NOT NULL,
    transfer_mode    varchar(16)    NOT NULL DEFAULT 'one_step', -- one_step | two_step
    in_status        varchar(16)    NOT NULL DEFAULT 'none',     -- none | in_transit | received
    doc_status       varchar(16)    NOT NULL DEFAULT 'draft',
    post_seq         int            NOT NULL DEFAULT 0,
    receive_post_seq int            NOT NULL DEFAULT 0,
    total_qty             numeric(20,6)  NOT NULL DEFAULT 0,
    total_amount          numeric(20,2)  NOT NULL DEFAULT 0,
    total_tax_amount      numeric(20,2)  NOT NULL DEFAULT 0,
    total_amount_with_tax numeric(20,2)  NOT NULL DEFAULT 0,
    source_channel        varchar(16)    NOT NULL DEFAULT 'manual',
    remark           varchar(500)   NOT NULL DEFAULT '',
    version          int            NOT NULL DEFAULT 1,
    approved_by      uuid,
    approved_at      timestamptz,
    received_by      uuid,
    received_at      timestamptz,
    created_by       uuid,
    updated_by       uuid,
    created_at       timestamptz    NOT NULL DEFAULT now(),
    updated_at       timestamptz    NOT NULL DEFAULT now(),
    deleted_at       timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_transfer_bill_no
    ON inv_transfer (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_inv_transfer_wh_status
    ON inv_transfer (from_wh_id, to_wh_id, doc_status, in_status) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS inv_transfer_item (
    id               uuid           PRIMARY KEY,
    transfer_id      uuid           NOT NULL,
    line_no          int            NOT NULL,
    item_id          uuid           NOT NULL,
    from_location_id uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    to_location_id   uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    batch_id         uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    batch_no         varchar(64)    NOT NULL DEFAULT '',
    stock_status     varchar(16)    NOT NULL DEFAULT 'normal',
    qty              numeric(20,6)  NOT NULL,
    unit_cost        numeric(20,6)  NOT NULL DEFAULT 0,
    amount           numeric(20,2)  NOT NULL DEFAULT 0,
    serial_nos       jsonb          NOT NULL DEFAULT '[]'::jsonb,
    remark           varchar(255)   NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_inv_transfer_item_doc ON inv_transfer_item (transfer_id, line_no);

-- 13. 6 类盘点体系（盘点方案、盘点单、盘点明细、盘盈盘亏单、盘盈盘亏明细）
CREATE TABLE IF NOT EXISTS inv_count_plan (
    id                     uuid           PRIMARY KEY,
    plan_no                varchar(40)    NOT NULL,
    plan_name              varchar(120)   NOT NULL,
    warehouse_id           uuid           NOT NULL,
    count_type             varchar(16)    NOT NULL, -- full | cycle | spot | moved | location | category
    blind_mode             boolean        NOT NULL DEFAULT false,
    freeze_stock           boolean        NOT NULL DEFAULT true,
    filter_config          jsonb          NOT NULL DEFAULT '{}'::jsonb,
    recount_rate_threshold numeric(8,4)   NOT NULL DEFAULT 0.05,
    recount_amt_threshold  numeric(20,2)  NOT NULL DEFAULT 1000,
    status                 varchar(20)    NOT NULL DEFAULT 'draft',
    snapshot_at            timestamptz,
    remark                 varchar(500)   NOT NULL DEFAULT '',
    version                int            NOT NULL DEFAULT 1,
    created_by             uuid,
    updated_by             uuid,
    created_at             timestamptz    NOT NULL DEFAULT now(),
    updated_at             timestamptz    NOT NULL DEFAULT now(),
    deleted_at             timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_count_plan_no
    ON inv_count_plan (plan_no) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS inv_count (
    id            uuid           PRIMARY KEY,
    count_no      varchar(40)    NOT NULL,
    plan_id       uuid           NOT NULL,
    warehouse_id  uuid           NOT NULL,
    count_type    varchar(16)    NOT NULL,
    blind_mode    boolean        NOT NULL DEFAULT false,
    freeze_stock  boolean        NOT NULL DEFAULT true,
    snapshot_at   timestamptz    NOT NULL,
    status        varchar(20)    NOT NULL DEFAULT 'counting',
    total_items   int            NOT NULL DEFAULT 0,
    diff_items    int            NOT NULL DEFAULT 0,
    recount_items int            NOT NULL DEFAULT 0,
    remark        varchar(500)   NOT NULL DEFAULT '',
    version       int            NOT NULL DEFAULT 1,
    created_by    uuid,
    updated_by    uuid,
    created_at    timestamptz    NOT NULL DEFAULT now(),
    updated_at    timestamptz    NOT NULL DEFAULT now(),
    deleted_at    timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_count_no
    ON inv_count (count_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_inv_count_plan ON inv_count (plan_id);

CREATE TABLE IF NOT EXISTS inv_count_item (
    id           uuid           PRIMARY KEY,
    count_id     uuid           NOT NULL,
    line_no      int            NOT NULL,
    item_id      uuid           NOT NULL,
    location_id  uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    batch_id     uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    stock_status varchar(16)    NOT NULL DEFAULT 'normal',
    book_qty     numeric(20,6)  NOT NULL DEFAULT 0,
    first_qty    numeric(20,6),
    recount_qty  numeric(20,6),
    final_qty    numeric(20,6),
    diff_qty     numeric(20,6)  NOT NULL DEFAULT 0,
    diff_rate    numeric(10,4)  NOT NULL DEFAULT 0,
    unit_cost          numeric(20,6)  NOT NULL DEFAULT 0,
    diff_amount        numeric(20,2)  NOT NULL DEFAULT 0,
    tax_rate           numeric(8,4)   NOT NULL DEFAULT 0,
    unit_cost_with_tax numeric(20,6)  NOT NULL DEFAULT 0,
    diff_tax_amount    numeric(20,2)  NOT NULL DEFAULT 0,
    diff_amount_with_tax numeric(20,2) NOT NULL DEFAULT 0,
    need_recount       boolean        NOT NULL DEFAULT false,
    serial_nos   text           NOT NULL DEFAULT '',
    remark       varchar(255)   NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_inv_count_item_count ON inv_count_item (count_id, line_no);

CREATE TABLE IF NOT EXISTS inv_count_diff (
    id            uuid           PRIMARY KEY,
    bill_no       varchar(40)    NOT NULL,
    bill_date     date           NOT NULL,
    plan_id       uuid           NOT NULL,
    count_id      uuid           NOT NULL,
    warehouse_id  uuid           NOT NULL,
    doc_status    varchar(16)    NOT NULL DEFAULT 'draft',
    post_seq      int            NOT NULL DEFAULT 0,
    profit_qty             numeric(20,6)  NOT NULL DEFAULT 0,
    profit_amount          numeric(20,2)  NOT NULL DEFAULT 0,
    profit_tax_amount      numeric(20,2)  NOT NULL DEFAULT 0,
    profit_amount_with_tax numeric(20,2)  NOT NULL DEFAULT 0,
    loss_qty               numeric(20,6)  NOT NULL DEFAULT 0,
    loss_amount            numeric(20,2)  NOT NULL DEFAULT 0,
    loss_tax_amount        numeric(20,2)  NOT NULL DEFAULT 0,
    loss_amount_with_tax   numeric(20,2)  NOT NULL DEFAULT 0,
    remark        varchar(500)   NOT NULL DEFAULT '',
    version       int            NOT NULL DEFAULT 1,
    approved_by   uuid,
    approved_at   timestamptz,
    created_by    uuid,
    updated_by    uuid,
    created_at    timestamptz    NOT NULL DEFAULT now(),
    updated_at    timestamptz    NOT NULL DEFAULT now(),
    deleted_at    timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_count_diff_bill_no
    ON inv_count_diff (bill_no) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS inv_count_diff_item (
    id            uuid           PRIMARY KEY,
    diff_id       uuid           NOT NULL,
    count_item_id uuid           NOT NULL,
    line_no       int            NOT NULL,
    item_id       uuid           NOT NULL,
    location_id   uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    batch_id      uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    stock_status  varchar(16)    NOT NULL DEFAULT 'normal',
    direction     varchar(8)     NOT NULL, -- in | out
    qty           numeric(20,6)  NOT NULL,
    unit_cost          numeric(20,6)  NOT NULL DEFAULT 0,
    amount             numeric(20,2)  NOT NULL DEFAULT 0,
    tax_rate           numeric(8,4)   NOT NULL DEFAULT 0,
    unit_cost_with_tax numeric(20,6)  NOT NULL DEFAULT 0,
    tax_amount         numeric(20,2)  NOT NULL DEFAULT 0,
    amount_with_tax    numeric(20,2)  NOT NULL DEFAULT 0,
    serial_nos         text           NOT NULL DEFAULT '',
    remark        varchar(255)   NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_inv_count_diff_item_diff ON inv_count_diff_item (diff_id, line_no);

-- ============================================================================
-- 增量升级（可重复执行）：盘点单 / 盘盈亏单明细补序列号列
-- 已有数据库请在人工执行 schema.sql 时一并执行，平台不做自动迁移。
-- ============================================================================
ALTER TABLE inv_count_item ADD COLUMN IF NOT EXISTS serial_nos text NOT NULL DEFAULT '';
ALTER TABLE inv_count_diff_item ADD COLUMN IF NOT EXISTS serial_nos text NOT NULL DEFAULT '';

-- ============================================================================
-- 增量升级（可重复执行）：库存成本、流水及库内单据同步存储价税四元组（未税/含税/税率/税额）
-- ============================================================================
ALTER TABLE inv_cost ADD COLUMN IF NOT EXISTS tax_amount numeric(20,2) NOT NULL DEFAULT 0;
ALTER TABLE inv_cost ADD COLUMN IF NOT EXISTS amount_with_tax numeric(20,2) NOT NULL DEFAULT 0;
ALTER TABLE inv_cost ADD COLUMN IF NOT EXISTS last_unit_cost_with_tax numeric(20,6) NOT NULL DEFAULT 0;

ALTER TABLE inv_ledger ADD COLUMN IF NOT EXISTS tax_rate numeric(8,4) NOT NULL DEFAULT 0;
ALTER TABLE inv_ledger ADD COLUMN IF NOT EXISTS unit_cost_with_tax numeric(20,6) NOT NULL DEFAULT 0;
ALTER TABLE inv_ledger ADD COLUMN IF NOT EXISTS tax_amount numeric(20,2) NOT NULL DEFAULT 0;
ALTER TABLE inv_ledger ADD COLUMN IF NOT EXISTS amount_with_tax numeric(20,2) NOT NULL DEFAULT 0;

ALTER TABLE inv_init ADD COLUMN IF NOT EXISTS tax_included boolean NOT NULL DEFAULT false;
ALTER TABLE inv_init ADD COLUMN IF NOT EXISTS total_tax_amount numeric(20,2) NOT NULL DEFAULT 0;
ALTER TABLE inv_init ADD COLUMN IF NOT EXISTS total_amount_with_tax numeric(20,2) NOT NULL DEFAULT 0;
ALTER TABLE inv_init_item ADD COLUMN IF NOT EXISTS tax_rate numeric(8,4) NOT NULL DEFAULT 0;
ALTER TABLE inv_init_item ADD COLUMN IF NOT EXISTS unit_cost_with_tax numeric(20,6) NOT NULL DEFAULT 0;
ALTER TABLE inv_init_item ADD COLUMN IF NOT EXISTS tax_amount numeric(20,2) NOT NULL DEFAULT 0;
ALTER TABLE inv_init_item ADD COLUMN IF NOT EXISTS amount_with_tax numeric(20,2) NOT NULL DEFAULT 0;

ALTER TABLE inv_other_in ADD COLUMN IF NOT EXISTS tax_included boolean NOT NULL DEFAULT false;
ALTER TABLE inv_other_in ADD COLUMN IF NOT EXISTS total_tax_amount numeric(20,2) NOT NULL DEFAULT 0;
ALTER TABLE inv_other_in ADD COLUMN IF NOT EXISTS total_amount_with_tax numeric(20,2) NOT NULL DEFAULT 0;
ALTER TABLE inv_other_in_item ADD COLUMN IF NOT EXISTS tax_rate numeric(8,4) NOT NULL DEFAULT 0;
ALTER TABLE inv_other_in_item ADD COLUMN IF NOT EXISTS unit_cost_with_tax numeric(20,6) NOT NULL DEFAULT 0;
ALTER TABLE inv_other_in_item ADD COLUMN IF NOT EXISTS tax_amount numeric(20,2) NOT NULL DEFAULT 0;
ALTER TABLE inv_other_in_item ADD COLUMN IF NOT EXISTS amount_with_tax numeric(20,2) NOT NULL DEFAULT 0;

ALTER TABLE inv_other_out ADD COLUMN IF NOT EXISTS tax_included boolean NOT NULL DEFAULT false;
ALTER TABLE inv_other_out ADD COLUMN IF NOT EXISTS total_tax_amount numeric(20,2) NOT NULL DEFAULT 0;
ALTER TABLE inv_other_out ADD COLUMN IF NOT EXISTS total_amount_with_tax numeric(20,2) NOT NULL DEFAULT 0;
ALTER TABLE inv_other_out_item ADD COLUMN IF NOT EXISTS tax_rate numeric(8,4) NOT NULL DEFAULT 0;
ALTER TABLE inv_other_out_item ADD COLUMN IF NOT EXISTS unit_cost_with_tax numeric(20,6) NOT NULL DEFAULT 0;
ALTER TABLE inv_other_out_item ADD COLUMN IF NOT EXISTS tax_amount numeric(20,2) NOT NULL DEFAULT 0;
ALTER TABLE inv_other_out_item ADD COLUMN IF NOT EXISTS amount_with_tax numeric(20,2) NOT NULL DEFAULT 0;

ALTER TABLE inv_transfer ADD COLUMN IF NOT EXISTS total_tax_amount numeric(20,2) NOT NULL DEFAULT 0;
ALTER TABLE inv_transfer ADD COLUMN IF NOT EXISTS total_amount_with_tax numeric(20,2) NOT NULL DEFAULT 0;
ALTER TABLE inv_transfer_item ADD COLUMN IF NOT EXISTS tax_rate numeric(8,4) NOT NULL DEFAULT 0;
ALTER TABLE inv_transfer_item ADD COLUMN IF NOT EXISTS unit_cost_with_tax numeric(20,6) NOT NULL DEFAULT 0;
ALTER TABLE inv_transfer_item ADD COLUMN IF NOT EXISTS tax_amount numeric(20,2) NOT NULL DEFAULT 0;
ALTER TABLE inv_transfer_item ADD COLUMN IF NOT EXISTS amount_with_tax numeric(20,2) NOT NULL DEFAULT 0;

ALTER TABLE inv_count_item ADD COLUMN IF NOT EXISTS tax_rate numeric(8,4) NOT NULL DEFAULT 0;
ALTER TABLE inv_count_item ADD COLUMN IF NOT EXISTS unit_cost_with_tax numeric(20,6) NOT NULL DEFAULT 0;
ALTER TABLE inv_count_item ADD COLUMN IF NOT EXISTS diff_tax_amount numeric(20,2) NOT NULL DEFAULT 0;
ALTER TABLE inv_count_item ADD COLUMN IF NOT EXISTS diff_amount_with_tax numeric(20,2) NOT NULL DEFAULT 0;

ALTER TABLE inv_count_diff ADD COLUMN IF NOT EXISTS profit_tax_amount numeric(20,2) NOT NULL DEFAULT 0;
ALTER TABLE inv_count_diff ADD COLUMN IF NOT EXISTS profit_amount_with_tax numeric(20,2) NOT NULL DEFAULT 0;
ALTER TABLE inv_count_diff ADD COLUMN IF NOT EXISTS loss_tax_amount numeric(20,2) NOT NULL DEFAULT 0;
ALTER TABLE inv_count_diff ADD COLUMN IF NOT EXISTS loss_amount_with_tax numeric(20,2) NOT NULL DEFAULT 0;
ALTER TABLE inv_count_diff_item ADD COLUMN IF NOT EXISTS tax_rate numeric(8,4) NOT NULL DEFAULT 0;
ALTER TABLE inv_count_diff_item ADD COLUMN IF NOT EXISTS unit_cost_with_tax numeric(20,6) NOT NULL DEFAULT 0;
ALTER TABLE inv_count_diff_item ADD COLUMN IF NOT EXISTS tax_amount numeric(20,2) NOT NULL DEFAULT 0;
ALTER TABLE inv_count_diff_item ADD COLUMN IF NOT EXISTS amount_with_tax numeric(20,2) NOT NULL DEFAULT 0;

-- 历史存量数据回填（可重复执行）：将此前未落库四元组的采购入库流水与库存成本表按源单补齐
-- 注意：全新建库按 inv → pur 顺序执行时 pur_receipt_item 尚未创建，需先判表存在
DO $$
BEGIN
  IF to_regclass('pur_receipt_item') IS NOT NULL THEN
    UPDATE inv_ledger l
    SET
        tax_rate           = ri.tax_rate,
        amount_with_tax    = ri.base_amount_with_tax,
        tax_amount         = ri.base_amount_with_tax - l.amount,
        unit_cost_with_tax = CASE WHEN l.qty > 0 THEN ROUND(ri.base_amount_with_tax / l.qty, 6) ELSE 0 END
    FROM pur_receipt_item ri
    WHERE l.bill_type = 'pur_receipt'
      AND l.bill_line_id = ri.id
      AND l.amount_with_tax = 0
      AND ri.base_amount_with_tax > 0;
  END IF;
END $$;

UPDATE inv_cost c
SET
    amount_with_tax         = agg.sum_awt,
    tax_amount              = agg.sum_awt - c.amount,
    last_unit_cost_with_tax = CASE WHEN c.qty > 0 THEN ROUND(agg.sum_awt / c.qty, 6) ELSE c.last_unit_cost END
FROM (
    SELECT
        cost_scope_id,
        item_id,
        SUM(CASE WHEN direction = 'in' THEN CASE WHEN amount_with_tax > 0 THEN amount_with_tax ELSE amount END
                 ELSE -(CASE WHEN amount_with_tax > 0 THEN amount_with_tax ELSE amount END) END) AS sum_awt
    FROM inv_ledger
    GROUP BY cost_scope_id, item_id
) agg
WHERE c.scope_id = agg.cost_scope_id
  AND c.item_id = agg.item_id
  AND c.amount_with_tax = 0
  AND c.amount > 0;

-- 8.1 单据序列号池表（支持大批量序列号草稿暂存、分页检索与批量过账）
CREATE TABLE IF NOT EXISTS inv_bill_serial (
    id          uuid         PRIMARY KEY,
    pool_id     uuid         NOT NULL,
    seq_no      int          NOT NULL,
    serial_no   varchar(80)  NOT NULL,
    created_at  timestamptz  NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_bill_serial_pool_sn
    ON inv_bill_serial (pool_id, serial_no);
CREATE INDEX IF NOT EXISTS idx_inv_bill_serial_pool_seq
    ON inv_bill_serial (pool_id, seq_no);

-- 8.2 增量升级（可重复执行）：库存作业单据与盘点明细接入序列号池（支持 10w+ 批量序列号）
ALTER TABLE inv_init_item ADD COLUMN IF NOT EXISTS serial_pool_id uuid;
ALTER TABLE inv_init_item ADD COLUMN IF NOT EXISTS serial_count int NOT NULL DEFAULT 0;
ALTER TABLE inv_other_in_item ADD COLUMN IF NOT EXISTS serial_pool_id uuid;
ALTER TABLE inv_other_in_item ADD COLUMN IF NOT EXISTS serial_count int NOT NULL DEFAULT 0;
ALTER TABLE inv_other_out_item ADD COLUMN IF NOT EXISTS serial_pool_id uuid;
ALTER TABLE inv_other_out_item ADD COLUMN IF NOT EXISTS serial_count int NOT NULL DEFAULT 0;
ALTER TABLE inv_transfer_item ADD COLUMN IF NOT EXISTS serial_pool_id uuid;
ALTER TABLE inv_transfer_item ADD COLUMN IF NOT EXISTS serial_count int NOT NULL DEFAULT 0;
ALTER TABLE inv_count_item ADD COLUMN IF NOT EXISTS serial_pool_id uuid;
ALTER TABLE inv_count_item ADD COLUMN IF NOT EXISTS serial_count int NOT NULL DEFAULT 0;
ALTER TABLE inv_count_diff_item ADD COLUMN IF NOT EXISTS serial_pool_id uuid;
ALTER TABLE inv_count_diff_item ADD COLUMN IF NOT EXISTS serial_count int NOT NULL DEFAULT 0;
