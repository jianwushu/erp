
-- ==================== inv/schema.sql ====================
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
    id             uuid           PRIMARY KEY,
    scope_id       uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000', -- tenant级为哨兵UUID，warehouse级为warehouse_id
    item_id        uuid           NOT NULL,
    qty            numeric(20,6)  NOT NULL DEFAULT 0,
    amount         numeric(20,2)  NOT NULL DEFAULT 0,
    last_unit_cost numeric(20,6)  NOT NULL DEFAULT 0,
    version        int            NOT NULL DEFAULT 1,
    updated_at     timestamptz    NOT NULL DEFAULT now()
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
    unit_cost     numeric(20,6)  NOT NULL DEFAULT 0,
    amount        numeric(20,2)  NOT NULL DEFAULT 0,
    cost_method   varchar(16)    NOT NULL DEFAULT 'mwa',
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
    total_qty      numeric(20,6)  NOT NULL DEFAULT 0,
    total_amount   numeric(20,2)  NOT NULL DEFAULT 0,
    source_channel varchar(16)    NOT NULL DEFAULT 'manual',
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
    qty          numeric(20,6)  NOT NULL,
    unit_cost    numeric(20,6)  NOT NULL DEFAULT 0,
    amount       numeric(20,2)  NOT NULL DEFAULT 0,
    serial_nos   jsonb          NOT NULL DEFAULT '[]'::jsonb,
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
    total_qty      numeric(20,6)  NOT NULL DEFAULT 0,
    total_amount   numeric(20,2)  NOT NULL DEFAULT 0,
    source_channel varchar(16)    NOT NULL DEFAULT 'manual',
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
    qty          numeric(20,6)  NOT NULL,
    unit_cost    numeric(20,6)  NOT NULL DEFAULT 0,
    amount       numeric(20,2)  NOT NULL DEFAULT 0,
    serial_nos   jsonb          NOT NULL DEFAULT '[]'::jsonb,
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
    total_qty      numeric(20,6)  NOT NULL DEFAULT 0,
    total_amount   numeric(20,2)  NOT NULL DEFAULT 0,
    source_channel varchar(16)    NOT NULL DEFAULT 'manual',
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
    qty          numeric(20,6)  NOT NULL,
    unit_cost    numeric(20,6)  NOT NULL DEFAULT 0,
    amount       numeric(20,2)  NOT NULL DEFAULT 0,
    serial_nos   jsonb          NOT NULL DEFAULT '[]'::jsonb,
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
    total_qty        numeric(20,6)  NOT NULL DEFAULT 0,
    total_amount     numeric(20,2)  NOT NULL DEFAULT 0,
    source_channel   varchar(16)    NOT NULL DEFAULT 'manual',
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
    unit_cost    numeric(20,6)  NOT NULL DEFAULT 0,
    diff_amount  numeric(20,2)  NOT NULL DEFAULT 0,
    need_recount boolean        NOT NULL DEFAULT false,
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
    profit_qty    numeric(20,6)  NOT NULL DEFAULT 0,
    profit_amount numeric(20,2)  NOT NULL DEFAULT 0,
    loss_qty      numeric(20,6)  NOT NULL DEFAULT 0,
    loss_amount   numeric(20,2)  NOT NULL DEFAULT 0,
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
    unit_cost     numeric(20,6)  NOT NULL DEFAULT 0,
    amount        numeric(20,2)  NOT NULL DEFAULT 0,
    serial_nos    text           NOT NULL DEFAULT '',
    remark        varchar(255)   NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_inv_count_diff_item_diff ON inv_count_diff_item (diff_id, line_no);

-- ==================== pur/schema.sql ====================
-- pur 閲囪喘绠＄悊妯″潡琛ㄧ粨鏋勶紙PostgreSQL锛岀鎴烽殧绂荤敱 sql/tenant.sql 缁熶竴鍚敤锛?
-- 瑕嗙洊 WP-11锛氶噰璐环鐩〃銆侀噰璐敵璇枫€佽浠峰崟銆佷緵搴斿晢鎶ヤ环鍗曘€佹瘮浠峰畾鏍囧崟锛堝叡 11 寮犺〃锛?

-- 1. 采购价目表
CREATE TABLE IF NOT EXISTS pur_price_list (
  id               UUID PRIMARY KEY,
  bill_no          VARCHAR(40)  NOT NULL,
  name             VARCHAR(128) NOT NULL DEFAULT '',
  scope            VARCHAR(16)  NOT NULL DEFAULT 'supplier', -- supplier | general
  supplier_id      UUID,
  price_type       VARCHAR(16)  NOT NULL DEFAULT 'purchase', -- purchase | outsource | vmi
  is_default       BOOLEAN      NOT NULL DEFAULT FALSE,
  currency_code    VARCHAR(10)  NOT NULL DEFAULT 'CNY',
  tax_included     BOOLEAN      NOT NULL DEFAULT TRUE,
  effective_from   DATE         NOT NULL,
  effective_to     DATE,
  doc_status       VARCHAR(16)  NOT NULL DEFAULT 'draft',
  closed           BOOLEAN      NOT NULL DEFAULT FALSE,
  closed_by        UUID,
  closed_at        TIMESTAMPTZ,
  close_reason     VARCHAR(500) NOT NULL DEFAULT '',
  replaced_from_id UUID,
  remark           VARCHAR(500) NOT NULL DEFAULT '',
  version          INT          NOT NULL DEFAULT 1,
  wf_instance_id   UUID,
  approved_by      UUID,
  approved_at      TIMESTAMPTZ,
  created_by       UUID,
  updated_by       UUID,
  created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
  updated_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
  deleted_at       TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_price_list_bill_no ON pur_price_list (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_price_list_supplier ON pur_price_list (scope, supplier_id, price_type, doc_status, closed, effective_from) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS pur_price_list_item (
  id             UUID PRIMARY KEY,
  price_list_id  UUID           NOT NULL REFERENCES pur_price_list(id) ON DELETE CASCADE,
  line_no        INT            NOT NULL,
  item_id        UUID           NOT NULL,
  unit_id        UUID           NOT NULL,
  min_qty        NUMERIC(20,6)  NOT NULL DEFAULT 0,
  price          NUMERIC(20,6)  NOT NULL DEFAULT 0,
  tax_rate       NUMERIC(10,4)  NOT NULL DEFAULT 0,
  price_with_tax NUMERIC(20,6)  NOT NULL DEFAULT 0,
  lead_time_days INT            NOT NULL DEFAULT 0,
  closed         BOOLEAN        NOT NULL DEFAULT FALSE,
  remark         VARCHAR(500)   NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS ix_pur_price_list_item_head ON pur_price_list_item (price_list_id, line_no);
CREATE INDEX IF NOT EXISTS ix_pur_price_list_item_item ON pur_price_list_item (item_id);

-- 2. 閲囪喘鐢宠鍗?
CREATE TABLE IF NOT EXISTS pur_requisition (
  id                  UUID PRIMARY KEY,
  bill_no             VARCHAR(40)   NOT NULL,
  bill_date           DATE          NOT NULL,
  dept_id             UUID,
  applicant_id        UUID,
  required_date       DATE,
  doc_status          VARCHAR(16)   NOT NULL DEFAULT 'draft',
  exec_status         VARCHAR(16)   NOT NULL DEFAULT 'none',
  closed              BOOLEAN       NOT NULL DEFAULT FALSE,
  closed_by           UUID,
  closed_at           TIMESTAMPTZ,
  close_reason        VARCHAR(500)  NOT NULL DEFAULT '',
  source_channel      VARCHAR(16)   NOT NULL DEFAULT 'manual',
  total_qty           NUMERIC(20,6) NOT NULL DEFAULT 0,
  est_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
  est_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
  remark              VARCHAR(500)  NOT NULL DEFAULT '',
  version             INT           NOT NULL DEFAULT 1,
  wf_instance_id      UUID,
  approved_by         UUID,
  approved_at         TIMESTAMPTZ,
  created_by          UUID,
  updated_by          UUID,
  created_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  updated_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  deleted_at          TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_requisition_bill_no ON pur_requisition (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_requisition_status ON pur_requisition (doc_status, exec_status, closed) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_requisition_applicant ON pur_requisition (applicant_id, dept_id) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS pur_requisition_item (
  id                    UUID PRIMARY KEY,
  requisition_id        UUID          NOT NULL REFERENCES pur_requisition(id) ON DELETE CASCADE,
  line_no               INT           NOT NULL,
  item_id               UUID          NOT NULL,
  unit_id               UUID          NOT NULL,
  qty                   NUMERIC(20,6) NOT NULL DEFAULT 0,
  linked_qty            NUMERIC(20,6) NOT NULL DEFAULT 0,
  executed_qty          NUMERIC(20,6) NOT NULL DEFAULT 0,
  suggested_supplier_id UUID,
  est_price             NUMERIC(20,6) NOT NULL DEFAULT 0,
  tax_rate              NUMERIC(10,4) NOT NULL DEFAULT 0,
  est_price_with_tax    NUMERIC(20,6) NOT NULL DEFAULT 0,
  est_amount            NUMERIC(20,2) NOT NULL DEFAULT 0,
  est_amount_with_tax   NUMERIC(20,2) NOT NULL DEFAULT 0,
  required_date         DATE,
  closed                BOOLEAN       NOT NULL DEFAULT FALSE,
  remark                VARCHAR(500)  NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS ix_pur_requisition_item_head ON pur_requisition_item (requisition_id, line_no);
CREATE INDEX IF NOT EXISTS ix_pur_requisition_item_item ON pur_requisition_item (item_id);


-- ============================================================================
-- WP-12锛氶噰璐墽琛岋紙閲囪喘璁㈠崟銆侀噰璐叆搴撳崟銆侀噰璐€€鏂欏崟锛屾柊澧?6 寮犺〃锛?
-- ============================================================================

-- 6. 閲囪喘璁㈠崟
CREATE TABLE IF NOT EXISTS pur_order (
  id                             UUID PRIMARY KEY,
  bill_no                        VARCHAR(40)   NOT NULL,
  bill_date                      DATE          NOT NULL,
  supplier_id                    UUID          NOT NULL,
  buyer_id                       UUID,
  dept_id                        UUID,
  requester_id                   UUID,
  requester_dept_id              UUID,
  warehouse_id                   UUID,
  currency_code                  VARCHAR(10)   NOT NULL DEFAULT 'CNY',
  exchange_rate                  NUMERIC(18,8) NOT NULL DEFAULT 1,
  tax_included                   BOOLEAN       NOT NULL DEFAULT TRUE,
  expected_date                  DATE,
  source_pr_id                   UUID,
  source_channel                 VARCHAR(16)   NOT NULL DEFAULT 'manual',
  doc_status                     VARCHAR(16)   NOT NULL DEFAULT 'draft',
  exec_status                    VARCHAR(16)   NOT NULL DEFAULT 'none',
  closed                         BOOLEAN       NOT NULL DEFAULT FALSE,
  closed_by                      UUID,
  closed_at                      TIMESTAMPTZ,
  close_reason                   VARCHAR(500)  NOT NULL DEFAULT '',
  total_qty                      NUMERIC(20,6) NOT NULL DEFAULT 0,
  total_amount                   NUMERIC(20,2) NOT NULL DEFAULT 0,
  total_tax_amount               NUMERIC(20,2) NOT NULL DEFAULT 0,
  total_amount_with_tax          NUMERIC(20,2) NOT NULL DEFAULT 0,
  base_amount                    NUMERIC(20,2) NOT NULL DEFAULT 0,
  base_amount_with_tax           NUMERIC(20,2) NOT NULL DEFAULT 0,
  extra_fee                      NUMERIC(20,2) NOT NULL DEFAULT 0,
  est_amount_with_tax            NUMERIC(20,2) NOT NULL DEFAULT 0,
  actual_receipt_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
  actual_receipt_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
  actual_return_amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
  actual_return_amount_with_tax  NUMERIC(20,2) NOT NULL DEFAULT 0,
  remark                         VARCHAR(500)  NOT NULL DEFAULT '',
  version                        INT           NOT NULL DEFAULT 1,
  wf_instance_id                 UUID,
  approved_by                    UUID,
  approved_at                    TIMESTAMPTZ,
  created_by                     UUID,
  updated_by                     UUID,
  created_at                     TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  updated_at                     TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  deleted_at                     TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_order_bill_no ON pur_order (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_order_supplier ON pur_order (supplier_id, doc_status, bill_date) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_order_exec ON pur_order (doc_status, exec_status, closed) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_order_requester ON pur_order (requester_id, requester_dept_id) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS pur_order_item (
  id                   UUID PRIMARY KEY,
  order_id             UUID          NOT NULL REFERENCES pur_order(id) ON DELETE CASCADE,
  line_no              INT           NOT NULL,
  item_id              UUID          NOT NULL,
  unit_id              UUID          NOT NULL,
  qty                  NUMERIC(20,6) NOT NULL DEFAULT 0,
  base_qty             NUMERIC(20,6) NOT NULL DEFAULT 0,
  linked_qty           NUMERIC(20,6) NOT NULL DEFAULT 0,
  executed_qty         NUMERIC(20,6) NOT NULL DEFAULT 0,
  returned_qty         NUMERIC(20,6) NOT NULL DEFAULT 0,
  price                NUMERIC(20,6) NOT NULL DEFAULT 0,
  tax_rate             NUMERIC(10,4) NOT NULL DEFAULT 0,
  price_with_tax       NUMERIC(20,6) NOT NULL DEFAULT 0,
  discount_rate        NUMERIC(10,4) NOT NULL DEFAULT 0,
  amount               NUMERIC(20,2) NOT NULL DEFAULT 0,
  tax_amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
  amount_with_tax      NUMERIC(20,2) NOT NULL DEFAULT 0,
  base_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
  base_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
  price_source         VARCHAR(20)   NOT NULL DEFAULT 'manual',
  expected_date        DATE,
  warehouse_id         UUID,
  src_type             VARCHAR(40)   NOT NULL DEFAULT '',
  src_id               UUID,
  src_line_id          UUID,
  closed               BOOLEAN       NOT NULL DEFAULT FALSE,
  remark               VARCHAR(500)  NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS ix_pur_order_item_head ON pur_order_item (order_id, line_no);
CREATE INDEX IF NOT EXISTS ix_pur_order_item_item ON pur_order_item (item_id);

-- 7. 閲囪喘鍏ュ簱鍗?
CREATE TABLE IF NOT EXISTS pur_receipt (
  id                    UUID PRIMARY KEY,
  bill_no               VARCHAR(40)   NOT NULL,
  bill_date             DATE          NOT NULL,
  supplier_id           UUID          NOT NULL,
  warehouse_id          UUID          NOT NULL,
  order_id              UUID,
  currency_code         VARCHAR(10)   NOT NULL DEFAULT 'CNY',
  exchange_rate         NUMERIC(18,8) NOT NULL DEFAULT 1,
  tax_included          BOOLEAN       NOT NULL DEFAULT TRUE,
  source_channel        VARCHAR(16)   NOT NULL DEFAULT 'manual',
  doc_status            VARCHAR(16)   NOT NULL DEFAULT 'draft',
  exec_status           VARCHAR(16)   NOT NULL DEFAULT 'none',
  post_seq              INT           NOT NULL DEFAULT 0,
  total_qty             NUMERIC(20,6) NOT NULL DEFAULT 0,
  total_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
  total_tax_amount      NUMERIC(20,2) NOT NULL DEFAULT 0,
  total_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
  base_amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
  base_amount_with_tax  NUMERIC(20,2) NOT NULL DEFAULT 0,
  on_time_delivery      BOOLEAN,
  remark                VARCHAR(500)  NOT NULL DEFAULT '',
  version               INT           NOT NULL DEFAULT 1,
  wf_instance_id        UUID,
  approved_by           UUID,
  approved_at           TIMESTAMPTZ,
  created_by            UUID,
  updated_by            UUID,
  created_at            TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  updated_at            TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  deleted_at            TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_receipt_bill_no ON pur_receipt (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_receipt_supplier ON pur_receipt (supplier_id, doc_status, bill_date) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_receipt_wh ON pur_receipt (warehouse_id, doc_status) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS pur_receipt_item (
  id                   UUID PRIMARY KEY,
  receipt_id           UUID          NOT NULL REFERENCES pur_receipt(id) ON DELETE CASCADE,
  line_no              INT           NOT NULL,
  po_id                UUID,
  po_item_id           UUID,
  item_id              UUID          NOT NULL,
  unit_id              UUID          NOT NULL,
  qty                  NUMERIC(20,6) NOT NULL DEFAULT 0,
  base_qty             NUMERIC(20,6) NOT NULL DEFAULT 0,
  linked_qty           NUMERIC(20,6) NOT NULL DEFAULT 0,
  returned_qty         NUMERIC(20,6) NOT NULL DEFAULT 0,
  warehouse_id         UUID          NOT NULL,
  location_id          UUID          NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
  batch_no             VARCHAR(64)   NOT NULL DEFAULT '',
  prod_date            DATE,
  expiry_date          DATE,
  serial_nos           JSONB,
  price                NUMERIC(20,6) NOT NULL DEFAULT 0,
  tax_rate             NUMERIC(10,4) NOT NULL DEFAULT 0,
  price_with_tax       NUMERIC(20,6) NOT NULL DEFAULT 0,
  amount               NUMERIC(20,2) NOT NULL DEFAULT 0,
  tax_amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
  amount_with_tax      NUMERIC(20,2) NOT NULL DEFAULT 0,
  base_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
  base_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
  inv_unit_cost        NUMERIC(20,6) NOT NULL DEFAULT 0,
  inv_amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
  on_time              BOOLEAN,
  remark               VARCHAR(500)  NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS ix_pur_receipt_item_head ON pur_receipt_item (receipt_id, line_no);
CREATE INDEX IF NOT EXISTS ix_pur_receipt_item_po ON pur_receipt_item (po_id, po_item_id);

-- 8. 閲囪喘閫€鏂欏崟
CREATE TABLE IF NOT EXISTS pur_return (
  id                    UUID PRIMARY KEY,
  bill_no               VARCHAR(40)   NOT NULL,
  bill_date             DATE          NOT NULL,
  supplier_id           UUID          NOT NULL,
  warehouse_id          UUID          NOT NULL,
  receipt_id            UUID,
  order_id              UUID,
  currency_code         VARCHAR(10)   NOT NULL DEFAULT 'CNY',
  exchange_rate         NUMERIC(18,8) NOT NULL DEFAULT 1,
  tax_included          BOOLEAN       NOT NULL DEFAULT TRUE,
  return_reason         VARCHAR(500)  NOT NULL DEFAULT '',
  is_quality_issue      BOOLEAN       NOT NULL DEFAULT FALSE,
  source_channel        VARCHAR(16)   NOT NULL DEFAULT 'manual',
  doc_status            VARCHAR(16)   NOT NULL DEFAULT 'draft',
  post_seq              INT           NOT NULL DEFAULT 0,
  total_qty             NUMERIC(20,6) NOT NULL DEFAULT 0,
  total_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
  total_tax_amount      NUMERIC(20,2) NOT NULL DEFAULT 0,
  total_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
  base_amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
  base_amount_with_tax  NUMERIC(20,2) NOT NULL DEFAULT 0,
  remark                VARCHAR(500)  NOT NULL DEFAULT '',
  version               INT           NOT NULL DEFAULT 1,
  wf_instance_id        UUID,
  approved_by           UUID,
  approved_at           TIMESTAMPTZ,
  created_by            UUID,
  updated_by            UUID,
  created_at            TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  updated_at            TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  deleted_at            TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_return_bill_no ON pur_return (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_return_supplier ON pur_return (supplier_id, doc_status, bill_date) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_return_wh ON pur_return (warehouse_id, doc_status) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS pur_return_item (
  id                   UUID PRIMARY KEY,
  return_id            UUID          NOT NULL REFERENCES pur_return(id) ON DELETE CASCADE,
  line_no              INT           NOT NULL,
  receipt_id           UUID,
  receipt_item_id      UUID,
  po_id                UUID,
  po_item_id           UUID,
  item_id              UUID          NOT NULL,
  unit_id              UUID          NOT NULL,
  qty                  NUMERIC(20,6) NOT NULL DEFAULT 0,
  base_qty             NUMERIC(20,6) NOT NULL DEFAULT 0,
  warehouse_id         UUID          NOT NULL,
  location_id          UUID          NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
  batch_no             VARCHAR(64)   NOT NULL DEFAULT '',
  serial_nos           JSONB,
  price                NUMERIC(20,6) NOT NULL DEFAULT 0,
  tax_rate             NUMERIC(10,4) NOT NULL DEFAULT 0,
  price_with_tax       NUMERIC(20,6) NOT NULL DEFAULT 0,
  amount               NUMERIC(20,2) NOT NULL DEFAULT 0,
  tax_amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
  amount_with_tax      NUMERIC(20,2) NOT NULL DEFAULT 0,
  base_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
  base_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
  inv_unit_cost        NUMERIC(20,6) NOT NULL DEFAULT 0,
  inv_amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
  remark               VARCHAR(500)  NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS ix_pur_return_item_head ON pur_return_item (return_id, line_no);
CREATE INDEX IF NOT EXISTS ix_pur_return_item_receipt ON pur_return_item (receipt_id, receipt_item_id);

-- 9. 采购订单变更单
CREATE TABLE IF NOT EXISTS pur_order_change (
  id                  UUID PRIMARY KEY,
  bill_no             VARCHAR(40)   NOT NULL,
  bill_date           DATE          NOT NULL,
  order_id            UUID          NOT NULL REFERENCES pur_order(id),
  order_bill_no       VARCHAR(40)   NOT NULL DEFAULT '',
  supplier_id         UUID          NOT NULL,
  change_seq          INT           NOT NULL DEFAULT 1,
  change_reason       VARCHAR(500)  NOT NULL DEFAULT '',
  doc_status          VARCHAR(16)   NOT NULL DEFAULT 'draft',
  old_total_qty       NUMERIC(20,6) NOT NULL DEFAULT 0,
  new_total_qty       NUMERIC(20,6) NOT NULL DEFAULT 0,
  old_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
  new_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
  remark              VARCHAR(500)  NOT NULL DEFAULT '',
  version             INT           NOT NULL DEFAULT 1,
  wf_instance_id      UUID,
  approved_by         UUID,
  approved_at         TIMESTAMPTZ,
  created_by          UUID,
  updated_by          UUID,
  created_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  updated_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  deleted_at          TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_order_change_bill_no ON pur_order_change (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_order_change_order ON pur_order_change (order_id, doc_status) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS pur_order_change_item (
  id                 UUID PRIMARY KEY,
  change_id          UUID          NOT NULL REFERENCES pur_order_change(id) ON DELETE CASCADE,
  line_no            INT           NOT NULL,
  change_type        VARCHAR(16)   NOT NULL DEFAULT 'modify',
  order_item_id      UUID,
  item_id            UUID          NOT NULL,
  unit_id            UUID          NOT NULL,
  old_qty            NUMERIC(20,6) NOT NULL DEFAULT 0,
  new_qty            NUMERIC(20,6) NOT NULL DEFAULT 0,
  executed_qty       NUMERIC(20,6) NOT NULL DEFAULT 0,
  old_price          NUMERIC(20,6) NOT NULL DEFAULT 0,
  new_price          NUMERIC(20,6) NOT NULL DEFAULT 0,
  old_price_with_tax NUMERIC(20,6) NOT NULL DEFAULT 0,
  new_price_with_tax NUMERIC(20,6) NOT NULL DEFAULT 0,
  old_tax_rate       NUMERIC(7,4)  NOT NULL DEFAULT 0,
  new_tax_rate       NUMERIC(7,4)  NOT NULL DEFAULT 0,
  old_expected_date  DATE,
  new_expected_date  DATE,
  old_closed         BOOLEAN       NOT NULL DEFAULT FALSE,
  new_closed         BOOLEAN       NOT NULL DEFAULT FALSE,
  remark             VARCHAR(255)  NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS ix_pur_order_change_item_head ON pur_order_change_item (change_id, line_no);

-- 10. 采购价目变更单（针对已审核生效的采购价目表进行局部调价/增行/停用留痕，审核后不可反审核）
CREATE TABLE IF NOT EXISTS pur_price_change (
  id                 UUID PRIMARY KEY,
  bill_no            VARCHAR(40)  NOT NULL,
  bill_date          DATE         NOT NULL,
  price_list_id      UUID         NOT NULL REFERENCES pur_price_list(id),
  price_list_bill_no VARCHAR(40)  NOT NULL DEFAULT '',
  scope              VARCHAR(16)  NOT NULL DEFAULT 'supplier',
  supplier_id        UUID,
  price_type         VARCHAR(16)  NOT NULL DEFAULT 'purchase',
  currency_code      VARCHAR(10)  NOT NULL DEFAULT 'CNY',
  tax_included       BOOLEAN      NOT NULL DEFAULT TRUE,
  change_seq         INT          NOT NULL DEFAULT 1,
  change_reason      VARCHAR(500) NOT NULL DEFAULT '',
  doc_status         VARCHAR(16)  NOT NULL DEFAULT 'draft',
  remark             VARCHAR(500) NOT NULL DEFAULT '',
  version            INT          NOT NULL DEFAULT 1,
  wf_instance_id     UUID,
  approved_by        UUID,
  approved_at        TIMESTAMPTZ,
  created_by         UUID,
  updated_by         UUID,
  created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
  updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
  deleted_at         TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_price_change_bill_no ON pur_price_change (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_price_change_pl ON pur_price_change (price_list_id, doc_status) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS pur_price_change_item (
  id                 UUID PRIMARY KEY,
  change_id          UUID          NOT NULL REFERENCES pur_price_change(id) ON DELETE CASCADE,
  line_no            INT           NOT NULL,
  change_type        VARCHAR(16)   NOT NULL DEFAULT 'modify', -- modify | add | cancel
  price_list_item_id UUID,
  item_id            UUID          NOT NULL,
  unit_id            UUID          NOT NULL,
  min_qty            NUMERIC(20,6) NOT NULL DEFAULT 0,
  old_price          NUMERIC(20,6) NOT NULL DEFAULT 0,
  new_price          NUMERIC(20,6) NOT NULL DEFAULT 0,
  old_tax_rate       NUMERIC(10,4) NOT NULL DEFAULT 0,
  new_tax_rate       NUMERIC(10,4) NOT NULL DEFAULT 0,
  old_price_with_tax NUMERIC(20,6) NOT NULL DEFAULT 0,
  new_price_with_tax NUMERIC(20,6) NOT NULL DEFAULT 0,
  old_lead_time_days INT           NOT NULL DEFAULT 0,
  new_lead_time_days INT           NOT NULL DEFAULT 0,
  old_closed         BOOLEAN       NOT NULL DEFAULT FALSE,
  new_closed         BOOLEAN       NOT NULL DEFAULT FALSE,
  remark             VARCHAR(255)  NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS ix_pur_price_change_item_head ON pur_price_change_item (change_id, line_no);

-- 采购询价 / 报价管理（5 张表）
CREATE TABLE IF NOT EXISTS pur_rfq (
  id             UUID PRIMARY KEY,
  bill_no        VARCHAR(40)  NOT NULL,
  title          VARCHAR(128) NOT NULL DEFAULT '',
  bill_date      DATE         NOT NULL,
  deadline_at    TIMESTAMPTZ,
  buyer_id       UUID,
  dept_id        UUID,
  currency_code  VARCHAR(10)  NOT NULL DEFAULT 'CNY',
  tax_included   BOOLEAN      NOT NULL DEFAULT TRUE,
  source_pr_id   UUID,
  doc_status     VARCHAR(16)  NOT NULL DEFAULT 'draft',
  rfq_status     VARCHAR(16)  NOT NULL DEFAULT 'draft',
  awarded_at     TIMESTAMPTZ,
  award_reason   VARCHAR(500) NOT NULL DEFAULT '',
  closed         BOOLEAN      NOT NULL DEFAULT FALSE,
  closed_by      UUID,
  closed_at      TIMESTAMPTZ,
  close_reason   VARCHAR(500) NOT NULL DEFAULT '',
  remark         VARCHAR(500) NOT NULL DEFAULT '',
  version        INT          NOT NULL DEFAULT 1,
  wf_instance_id UUID,
  approved_by    UUID,
  approved_at    TIMESTAMPTZ,
  created_by     UUID,
  updated_by     UUID,
  created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
  updated_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
  deleted_at     TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_rfq_bill_no ON pur_rfq (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_rfq_status ON pur_rfq (doc_status, rfq_status, closed) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS pur_rfq_item (
  id                    UUID PRIMARY KEY,
  rfq_id                UUID          NOT NULL REFERENCES pur_rfq(id) ON DELETE CASCADE,
  line_no               INT           NOT NULL,
  item_id               UUID          NOT NULL,
  unit_id               UUID          NOT NULL,
  qty                   NUMERIC(20,6) NOT NULL DEFAULT 0,
  required_date         DATE,
  target_price          NUMERIC(20,6) NOT NULL DEFAULT 0,
  src_type              VARCHAR(40)   NOT NULL DEFAULT '',
  src_id                UUID,
  src_line_id           UUID,
  awarded_quote_item_id UUID,
  awarded_supplier_id   UUID,
  awarded_price         NUMERIC(20,6),
  remark                VARCHAR(500)  NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS ix_pur_rfq_item_head ON pur_rfq_item (rfq_id, line_no);
CREATE INDEX IF NOT EXISTS ix_pur_rfq_item_item ON pur_rfq_item (item_id);

CREATE TABLE IF NOT EXISTS pur_rfq_supplier (
  id            UUID PRIMARY KEY,
  rfq_id        UUID         NOT NULL REFERENCES pur_rfq(id) ON DELETE CASCADE,
  supplier_id   UUID         NOT NULL,
  invite_status VARCHAR(16)  NOT NULL DEFAULT 'invited',
  quote_id      UUID,
  quoted_at     TIMESTAMPTZ,
  contact_name  VARCHAR(64)  NOT NULL DEFAULT '',
  contact_phone VARCHAR(64)  NOT NULL DEFAULT '',
  remark        VARCHAR(255) NOT NULL DEFAULT ''
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_rfq_supplier_pair ON pur_rfq_supplier (rfq_id, supplier_id);

CREATE TABLE IF NOT EXISTS pur_quote (
  id                    UUID PRIMARY KEY,
  bill_no               VARCHAR(40)   NOT NULL,
  rfq_id                UUID,
  rfq_bill_no           VARCHAR(40)   NOT NULL DEFAULT '',
  supplier_id           UUID          NOT NULL,
  quote_date            DATE          NOT NULL,
  valid_from            DATE          NOT NULL,
  valid_to              DATE,
  currency_code         VARCHAR(10)   NOT NULL DEFAULT 'CNY',
  exchange_rate         NUMERIC(18,8) NOT NULL DEFAULT 1,
  tax_included          BOOLEAN       NOT NULL DEFAULT TRUE,
  doc_status            VARCHAR(16)   NOT NULL DEFAULT 'draft',
  quote_status          VARCHAR(16)   NOT NULL DEFAULT 'draft',
  total_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
  total_tax_amount      NUMERIC(20,2) NOT NULL DEFAULT 0,
  total_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
  base_amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
  base_amount_with_tax  NUMERIC(20,2) NOT NULL DEFAULT 0,
  remark                VARCHAR(500)  NOT NULL DEFAULT '',
  version               INT           NOT NULL DEFAULT 1,
  wf_instance_id        UUID,
  approved_by           UUID,
  approved_at           TIMESTAMPTZ,
  created_by            UUID,
  updated_by            UUID,
  created_at            TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  updated_at            TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  deleted_at            TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_quote_bill_no ON pur_quote (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_quote_rfq ON pur_quote (rfq_id, supplier_id, quote_status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_quote_supplier ON pur_quote (supplier_id, quote_date DESC) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS pur_quote_item (
  id              UUID PRIMARY KEY,
  quote_id        UUID          NOT NULL REFERENCES pur_quote(id) ON DELETE CASCADE,
  rfq_item_id     UUID,
  line_no         INT           NOT NULL,
  item_id         UUID          NOT NULL,
  unit_id         UUID          NOT NULL,
  qty             NUMERIC(20,6) NOT NULL DEFAULT 0,
  min_qty         NUMERIC(20,6) NOT NULL DEFAULT 1,
  price           NUMERIC(20,6) NOT NULL DEFAULT 0,
  tax_rate        NUMERIC(10,4) NOT NULL DEFAULT 13,
  price_with_tax  NUMERIC(20,6) NOT NULL DEFAULT 0,
  amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
  tax_amount      NUMERIC(20,2) NOT NULL DEFAULT 0,
  amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
  lead_time_days  INT           NOT NULL DEFAULT 0,
  is_winner       BOOLEAN       NOT NULL DEFAULT FALSE,
  win_qty         NUMERIC(20,6) NOT NULL DEFAULT 0,
  remark          VARCHAR(500)  NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS ix_pur_quote_item_head ON pur_quote_item (quote_id, line_no);
CREATE INDEX IF NOT EXISTS ix_pur_quote_item_item ON pur_quote_item (item_id);


-- ==================== sal/schema.sql ====================
-- ============================================================================
-- sal 閿€鍞鐞嗘ā鍧?DDL锛圥ostgreSQL锛岀鎴锋棤鎰燂細涓ョ鍖呭惈 tenant_id 鍒楋級
-- 瑕嗙洊锛氬晢鏈恒€侀攢鍞鍒掋€侀攢鍞环鐩〃銆侀攢鍞姤浠枫€侀攢鍞鍗曘€侀攢鍞嚭搴撱€佸彂杩愩€侀攢鍞€€璐?
-- ============================================================================

-- 1. 閿€鍞环鐩〃涓昏〃
CREATE TABLE IF NOT EXISTS sal_price_list (
    id             UUID PRIMARY KEY,
    bill_no        VARCHAR(64) NOT NULL,
    name           VARCHAR(128) NOT NULL DEFAULT '',
    customer_id    UUID NULL,
    price_level    VARCHAR(32) NOT NULL DEFAULT '',
    currency_code  VARCHAR(16) NOT NULL DEFAULT 'CNY',
    tax_included   BOOLEAN NOT NULL DEFAULT TRUE,
    effective_from DATE NOT NULL,
    effective_to   DATE NULL,
    doc_status     VARCHAR(20) NOT NULL DEFAULT 'draft',
    remark         TEXT NOT NULL DEFAULT '',
    version        INT NOT NULL DEFAULT 1,
    approved_by    UUID NULL,
    approved_at    TIMESTAMPTZ NULL,
    closed         BOOLEAN NOT NULL DEFAULT FALSE,
    closed_by      UUID NULL,
    closed_at      TIMESTAMPTZ NULL,
    close_reason   TEXT NOT NULL DEFAULT '',
    wf_instance_id UUID NULL,
    created_by     UUID NULL,
    updated_by     UUID NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at     TIMESTAMPTZ NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_price_list_no ON sal_price_list (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_sal_price_list_cust ON sal_price_list (customer_id, price_level, doc_status) WHERE deleted_at IS NULL;

-- 2. 閿€鍞环鐩〃鏄庣粏
CREATE TABLE IF NOT EXISTS sal_price_list_item (
    id                   UUID PRIMARY KEY,
    price_list_id        UUID NOT NULL,
    line_no              INT NOT NULL DEFAULT 1,
    item_id              UUID NOT NULL,
    unit_id              UUID NOT NULL,
    min_qty              NUMERIC(20,6) NOT NULL DEFAULT 1,
    price                NUMERIC(20,6) NOT NULL DEFAULT 0,
    tax_rate             NUMERIC(7,4) NOT NULL DEFAULT 13,
    price_with_tax       NUMERIC(20,6) NOT NULL DEFAULT 0,
    floor_price          NUMERIC(20,6) NOT NULL DEFAULT 0,
    floor_price_with_tax NUMERIC(20,6) NOT NULL DEFAULT 0,
    remark               TEXT NOT NULL DEFAULT '',
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS ix_sal_price_list_item_hdr ON sal_price_list_item (price_list_id);
CREATE INDEX IF NOT EXISTS ix_sal_price_list_item_item ON sal_price_list_item (item_id);


-- 7. 閿€鍞姤浠峰崟涓昏〃
CREATE TABLE IF NOT EXISTS sal_quotation (
    id                    UUID PRIMARY KEY,
    bill_no               VARCHAR(64) NOT NULL,
    bill_date             DATE NOT NULL,
    customer_id           UUID NOT NULL,
    owner_id              UUID NULL,
    dept_id               UUID NULL,
    source_opp_id         UUID NULL,
    quote_version         INT NOT NULL DEFAULT 1,
    valid_from            DATE NOT NULL,
    valid_to              DATE NOT NULL,
    currency_code         VARCHAR(16) NOT NULL DEFAULT 'CNY',
    exchange_rate         NUMERIC(18,8) NOT NULL DEFAULT 1,
    tax_included          BOOLEAN NOT NULL DEFAULT TRUE,
    payment_term_id       UUID NULL,
    below_floor_price     BOOLEAN NOT NULL DEFAULT FALSE,
    low_margin            BOOLEAN NOT NULL DEFAULT FALSE,
    source_channel        VARCHAR(20) NOT NULL DEFAULT 'manual',
    doc_status            VARCHAR(20) NOT NULL DEFAULT 'draft',
    exec_status           VARCHAR(20) NOT NULL DEFAULT 'none',
    closed                BOOLEAN NOT NULL DEFAULT FALSE,
    closed_by             UUID NULL,
    closed_at             TIMESTAMPTZ NULL,
    close_reason          TEXT NOT NULL DEFAULT '',
    total_qty             NUMERIC(20,6) NOT NULL DEFAULT 0,
    total_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_tax_amount      NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
    base_amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
    base_amount_with_tax  NUMERIC(20,2) NOT NULL DEFAULT 0,
    est_cost              NUMERIC(20,2) NOT NULL DEFAULT 0,
    est_profit            NUMERIC(20,2) NOT NULL DEFAULT 0,
    est_margin_rate       NUMERIC(7,4) NOT NULL DEFAULT 0,
    remark                TEXT NOT NULL DEFAULT '',
    version               INT NOT NULL DEFAULT 1,
    wf_instance_id UUID NULL,
    approved_by           UUID NULL,
    approved_at           TIMESTAMPTZ NULL,
    created_by            UUID NULL,
    updated_by            UUID NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at            TIMESTAMPTZ NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_quotation_no ON sal_quotation (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_sal_quotation_cust ON sal_quotation (customer_id, doc_status) WHERE deleted_at IS NULL;

-- 8. 閿€鍞姤浠峰崟鏄庣粏
CREATE TABLE IF NOT EXISTS sal_quotation_item (
    id                   UUID PRIMARY KEY,
    quotation_id         UUID NOT NULL,
    line_no              INT NOT NULL DEFAULT 1,
    item_id              UUID NOT NULL,
    unit_id              UUID NOT NULL,
    qty                  NUMERIC(20,6) NOT NULL DEFAULT 0,
    base_qty             NUMERIC(20,6) NOT NULL DEFAULT 0,
    linked_qty           NUMERIC(20,6) NOT NULL DEFAULT 0,
    executed_qty         NUMERIC(20,6) NOT NULL DEFAULT 0,
    price                NUMERIC(20,6) NOT NULL DEFAULT 0,
    tax_rate             NUMERIC(7,4) NOT NULL DEFAULT 13,
    price_with_tax       NUMERIC(20,6) NOT NULL DEFAULT 0,
    discount_rate        NUMERIC(7,4) NOT NULL DEFAULT 0,
    amount               NUMERIC(20,2) NOT NULL DEFAULT 0,
    tax_amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
    amount_with_tax      NUMERIC(20,2) NOT NULL DEFAULT 0,
    base_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
    base_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
    price_source         VARCHAR(32) NOT NULL DEFAULT 'manual',
    floor_price          NUMERIC(20,6) NOT NULL DEFAULT 0,
    below_floor          BOOLEAN NOT NULL DEFAULT FALSE,
    delivery_date        DATE NULL,
    src_type             VARCHAR(40) NOT NULL DEFAULT '',
    src_id               UUID NULL,
    src_line_id          UUID NULL,
    closed               BOOLEAN NOT NULL DEFAULT FALSE,
    remark               TEXT NOT NULL DEFAULT '',
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS ix_sal_quotation_item_hdr ON sal_quotation_item (quotation_id);
CREATE INDEX IF NOT EXISTS ix_sal_quotation_item_item ON sal_quotation_item (item_id);

-- 9. 閿€鍞鍗曚富琛?
CREATE TABLE IF NOT EXISTS sal_order (
    id                              UUID PRIMARY KEY,
    bill_no                         VARCHAR(64) NOT NULL,
    bill_date                       DATE NOT NULL,
    customer_id                     UUID NOT NULL,
    owner_id                        UUID NULL,
    dept_id                         UUID NULL,
    warehouse_id                    UUID NULL,
    currency_code                   VARCHAR(16) NOT NULL DEFAULT 'CNY',
    exchange_rate                   NUMERIC(18,8) NOT NULL DEFAULT 1,
    tax_included                    BOOLEAN NOT NULL DEFAULT TRUE,
    payment_term_id                 UUID NULL,
    expected_date                   DATE NULL,
    source_quote_id                 UUID NULL,
    source_opp_id                   UUID NULL,
    plan_track_no                   VARCHAR(64) NOT NULL DEFAULT '',
    credit_exceeded                 BOOLEAN NOT NULL DEFAULT FALSE,
    credit_warning                  TEXT NOT NULL DEFAULT '',
    below_floor_price               BOOLEAN NOT NULL DEFAULT FALSE,
    low_margin                      BOOLEAN NOT NULL DEFAULT FALSE,
    reserved                        BOOLEAN NOT NULL DEFAULT FALSE,
    source_channel                  VARCHAR(20) NOT NULL DEFAULT 'manual',
    doc_status                      VARCHAR(20) NOT NULL DEFAULT 'draft',
    exec_status                     VARCHAR(20) NOT NULL DEFAULT 'none',
    closed                          BOOLEAN NOT NULL DEFAULT FALSE,
    closed_by                       UUID NULL,
    closed_at                       TIMESTAMPTZ NULL,
    close_reason                    TEXT NOT NULL DEFAULT '',
    total_qty                       NUMERIC(20,6) NOT NULL DEFAULT 0,
    total_amount                    NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_tax_amount                NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_amount_with_tax           NUMERIC(20,2) NOT NULL DEFAULT 0,
    base_amount                     NUMERIC(20,2) NOT NULL DEFAULT 0,
    base_amount_with_tax            NUMERIC(20,2) NOT NULL DEFAULT 0,
    est_revenue                     NUMERIC(20,2) NOT NULL DEFAULT 0,
    est_cost                        NUMERIC(20,2) NOT NULL DEFAULT 0,
    est_profit                      NUMERIC(20,2) NOT NULL DEFAULT 0,
    est_margin_rate                 NUMERIC(7,4) NOT NULL DEFAULT 0,
    actual_out_revenue              NUMERIC(20,2) NOT NULL DEFAULT 0,
    actual_out_revenue_with_tax     NUMERIC(20,2) NOT NULL DEFAULT 0,
    actual_out_cost                 NUMERIC(20,2) NOT NULL DEFAULT 0,
    actual_return_revenue           NUMERIC(20,2) NOT NULL DEFAULT 0,
    actual_return_revenue_with_tax  NUMERIC(20,2) NOT NULL DEFAULT 0,
    actual_return_cost              NUMERIC(20,2) NOT NULL DEFAULT 0,
    remark                          TEXT NOT NULL DEFAULT '',
    version                         INT NOT NULL DEFAULT 1,
    wf_instance_id UUID NULL,
    approved_by                     UUID NULL,
    approved_at                     TIMESTAMPTZ NULL,
    created_by                      UUID NULL,
    updated_by                      UUID NULL,
    created_at                      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at                      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at                      TIMESTAMPTZ NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_order_no ON sal_order (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_sal_order_cust ON sal_order (customer_id, doc_status, exec_status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_sal_order_date ON sal_order (bill_date DESC) WHERE deleted_at IS NULL;

-- 10. 閿€鍞鍗曟槑缁?
CREATE TABLE IF NOT EXISTS sal_order_item (
    id                   UUID PRIMARY KEY,
    order_id             UUID NOT NULL,
    line_no              INT NOT NULL DEFAULT 1,
    item_id              UUID NOT NULL,
    unit_id              UUID NOT NULL,
    qty                  NUMERIC(20,6) NOT NULL DEFAULT 0,
    base_qty             NUMERIC(20,6) NOT NULL DEFAULT 0,
    planned_qty          NUMERIC(20,6) NOT NULL DEFAULT 0,
    linked_qty           NUMERIC(20,6) NOT NULL DEFAULT 0,
    executed_qty         NUMERIC(20,6) NOT NULL DEFAULT 0,
    returned_qty         NUMERIC(20,6) NOT NULL DEFAULT 0,
    reserved_qty         NUMERIC(20,6) NOT NULL DEFAULT 0,
    price                NUMERIC(20,6) NOT NULL DEFAULT 0,
    tax_rate             NUMERIC(7,4) NOT NULL DEFAULT 13,
    price_with_tax       NUMERIC(20,6) NOT NULL DEFAULT 0,
    discount_rate        NUMERIC(7,4) NOT NULL DEFAULT 0,
    amount               NUMERIC(20,2) NOT NULL DEFAULT 0,
    tax_amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
    amount_with_tax      NUMERIC(20,2) NOT NULL DEFAULT 0,
    base_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
    base_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
    price_source         VARCHAR(32) NOT NULL DEFAULT 'manual',
    floor_price          NUMERIC(20,6) NOT NULL DEFAULT 0,
    below_floor          BOOLEAN NOT NULL DEFAULT FALSE,
    expected_date        DATE NULL,
    warehouse_id         UUID NULL,
    src_type             VARCHAR(40) NOT NULL DEFAULT '',
    src_id               UUID NULL,
    src_line_id          UUID NULL,
    closed               BOOLEAN NOT NULL DEFAULT FALSE,
    remark               TEXT NOT NULL DEFAULT '',
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS ix_sal_order_item_hdr ON sal_order_item (order_id);
CREATE INDEX IF NOT EXISTS ix_sal_order_item_item ON sal_order_item (item_id);

-- 11. 閿€鍞嚭搴撳崟涓昏〃
CREATE TABLE IF NOT EXISTS sal_outbound (
    id                    UUID PRIMARY KEY,
    bill_no               VARCHAR(64) NOT NULL,
    bill_date             DATE NOT NULL,
    customer_id           UUID NOT NULL,
    warehouse_id          UUID NOT NULL,
    order_id              UUID NULL,
    currency_code         VARCHAR(16) NOT NULL DEFAULT 'CNY',
    exchange_rate         NUMERIC(18,8) NOT NULL DEFAULT 1,
    tax_included          BOOLEAN NOT NULL DEFAULT TRUE,
    source_channel        VARCHAR(20) NOT NULL DEFAULT 'manual',
    doc_status            VARCHAR(20) NOT NULL DEFAULT 'draft',
    exec_status           VARCHAR(20) NOT NULL DEFAULT 'none',
    post_seq              INT NOT NULL DEFAULT 0,
    total_qty             NUMERIC(20,6) NOT NULL DEFAULT 0,
    total_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_tax_amount      NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
    base_amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
    base_amount_with_tax  NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_cost_amount     NUMERIC(20,2) NOT NULL DEFAULT 0,
    actual_profit         NUMERIC(20,2) NOT NULL DEFAULT 0,
    actual_margin_rate    NUMERIC(7,4) NOT NULL DEFAULT 0,
    on_time_delivery      BOOLEAN NULL,
    remark                TEXT NOT NULL DEFAULT '',
    version               INT NOT NULL DEFAULT 1,
    wf_instance_id UUID NULL,
    approved_by           UUID NULL,
    approved_at           TIMESTAMPTZ NULL,
    created_by            UUID NULL,
    updated_by            UUID NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at            TIMESTAMPTZ NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_outbound_no ON sal_outbound (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_sal_outbound_cust ON sal_outbound (customer_id, doc_status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_sal_outbound_order ON sal_outbound (order_id) WHERE deleted_at IS NULL;

-- 12. 閿€鍞嚭搴撳崟鏄庣粏
CREATE TABLE IF NOT EXISTS sal_outbound_item (
    id                   UUID PRIMARY KEY,
    outbound_id          UUID NOT NULL,
    line_no              INT NOT NULL DEFAULT 1,
    so_id                UUID NULL,
    so_item_id           UUID NULL,
    item_id              UUID NOT NULL,
    unit_id              UUID NOT NULL,
    qty                  NUMERIC(20,6) NOT NULL DEFAULT 0,
    base_qty             NUMERIC(20,6) NOT NULL DEFAULT 0,
    linked_qty           NUMERIC(20,6) NOT NULL DEFAULT 0,
    returned_qty         NUMERIC(20,6) NOT NULL DEFAULT 0,
    warehouse_id         UUID NOT NULL,
    location_id          UUID NULL,
    batch_no             VARCHAR(64) NOT NULL DEFAULT '',
    serial_nos           TEXT NOT NULL DEFAULT '',
    price                NUMERIC(20,6) NOT NULL DEFAULT 0,
    tax_rate             NUMERIC(7,4) NOT NULL DEFAULT 13,
    price_with_tax       NUMERIC(20,6) NOT NULL DEFAULT 0,
    amount               NUMERIC(20,2) NOT NULL DEFAULT 0,
    tax_amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
    amount_with_tax      NUMERIC(20,2) NOT NULL DEFAULT 0,
    base_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
    base_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
    cost_unit_price      NUMERIC(20,6) NOT NULL DEFAULT 0,
    cost_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
    line_profit          NUMERIC(20,2) NOT NULL DEFAULT 0,
    on_time              BOOLEAN NULL,
    remark               TEXT NOT NULL DEFAULT '',
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS ix_sal_outbound_item_hdr ON sal_outbound_item (outbound_id);
CREATE INDEX IF NOT EXISTS ix_sal_outbound_item_so ON sal_outbound_item (so_item_id);

-- 13. 鍙戣繍璁板綍锛堝叧鑱斿嚭搴撳崟锛?
CREATE TABLE IF NOT EXISTS sal_shipment (
    id               UUID PRIMARY KEY,
    shipment_no      VARCHAR(64) NOT NULL,
    customer_id      UUID NOT NULL,
    outbound_ids     TEXT NOT NULL DEFAULT '[]',
    outbound_nos     TEXT NOT NULL DEFAULT '',
    carrier          VARCHAR(100) NOT NULL DEFAULT '',
    tracking_no      VARCHAR(100) NOT NULL DEFAULT '',
    ship_status      VARCHAR(20) NOT NULL DEFAULT 'pending',
    shipped_at       TIMESTAMPTZ NULL,
    delivered_at     TIMESTAMPTZ NULL,
    receiver_name    VARCHAR(64) NOT NULL DEFAULT '',
    receiver_phone   VARCHAR(32) NOT NULL DEFAULT '',
    shipping_address TEXT NOT NULL DEFAULT '',
    freight_amount   NUMERIC(20,2) NOT NULL DEFAULT 0,
    receipt_note     TEXT NOT NULL DEFAULT '',
    remark           TEXT NOT NULL DEFAULT '',
    version          INT NOT NULL DEFAULT 1,
    created_by       UUID NULL,
    updated_by       UUID NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at       TIMESTAMPTZ NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_shipment_no ON sal_shipment (shipment_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_sal_shipment_cust ON sal_shipment (customer_id, ship_status) WHERE deleted_at IS NULL;

-- 14. 閿€鍞€€璐у崟涓昏〃
CREATE TABLE IF NOT EXISTS sal_return (
    id                    UUID PRIMARY KEY,
    bill_no               VARCHAR(64) NOT NULL,
    bill_date             DATE NOT NULL,
    customer_id           UUID NOT NULL,
    warehouse_id          UUID NOT NULL,
    return_type           VARCHAR(20) NOT NULL DEFAULT 'good',
    outbound_id           UUID NULL,
    order_id              UUID NULL,
    currency_code         VARCHAR(16) NOT NULL DEFAULT 'CNY',
    exchange_rate         NUMERIC(18,8) NOT NULL DEFAULT 1,
    tax_included          BOOLEAN NOT NULL DEFAULT TRUE,
    return_reason         TEXT NOT NULL DEFAULT '',
    is_quality_issue      BOOLEAN NOT NULL DEFAULT FALSE,
    source_channel        VARCHAR(20) NOT NULL DEFAULT 'manual',
    doc_status            VARCHAR(20) NOT NULL DEFAULT 'draft',
    post_seq              INT NOT NULL DEFAULT 0,
    total_qty             NUMERIC(20,6) NOT NULL DEFAULT 0,
    total_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_tax_amount      NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
    base_amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
    base_amount_with_tax  NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_cost_amount     NUMERIC(20,2) NOT NULL DEFAULT 0,
    remark                TEXT NOT NULL DEFAULT '',
    version               INT NOT NULL DEFAULT 1,
    wf_instance_id UUID NULL,
    approved_by           UUID NULL,
    approved_at           TIMESTAMPTZ NULL,
    created_by            UUID NULL,
    updated_by            UUID NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at            TIMESTAMPTZ NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_return_no ON sal_return (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_sal_return_cust ON sal_return (customer_id, doc_status) WHERE deleted_at IS NULL;

-- 15. 閿€鍞€€璐у崟鏄庣粏
CREATE TABLE IF NOT EXISTS sal_return_item (
    id                   UUID PRIMARY KEY,
    return_id            UUID NOT NULL,
    line_no              INT NOT NULL DEFAULT 1,
    outbound_id          UUID NULL,
    outbound_item_id     UUID NULL,
    so_id                UUID NULL,
    so_item_id           UUID NULL,
    item_id              UUID NOT NULL,
    unit_id              UUID NOT NULL,
    qty                  NUMERIC(20,6) NOT NULL DEFAULT 0,
    base_qty             NUMERIC(20,6) NOT NULL DEFAULT 0,
    warehouse_id         UUID NOT NULL,
    location_id          UUID NULL,
    batch_no             VARCHAR(64) NOT NULL DEFAULT '',
    serial_nos           TEXT NOT NULL DEFAULT '',
    price                NUMERIC(20,6) NOT NULL DEFAULT 0,
    tax_rate             NUMERIC(7,4) NOT NULL DEFAULT 13,
    price_with_tax       NUMERIC(20,6) NOT NULL DEFAULT 0,
    amount               NUMERIC(20,2) NOT NULL DEFAULT 0,
    tax_amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
    amount_with_tax      NUMERIC(20,2) NOT NULL DEFAULT 0,
    base_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
    base_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
    cost_unit_price      NUMERIC(20,6) NOT NULL DEFAULT 0,
    cost_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
    remark               TEXT NOT NULL DEFAULT '',
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS ix_sal_return_item_hdr ON sal_return_item (return_id);
CREATE INDEX IF NOT EXISTS ix_sal_return_item_out ON sal_return_item (outbound_item_id);

-- 销售订单变更单
CREATE TABLE IF NOT EXISTS sal_order_change (
    id                  UUID PRIMARY KEY,
    bill_no             VARCHAR(40)   NOT NULL,
    bill_date           DATE          NOT NULL,
    order_id            UUID          NOT NULL REFERENCES sal_order(id),
    order_bill_no       VARCHAR(40)   NOT NULL DEFAULT '',
    customer_id         UUID          NOT NULL,
    change_seq          INT           NOT NULL DEFAULT 1,
    change_reason       VARCHAR(500)  NOT NULL DEFAULT '',
    doc_status          VARCHAR(16)   NOT NULL DEFAULT 'draft',
    old_total_qty       NUMERIC(20,6) NOT NULL DEFAULT 0,
    new_total_qty       NUMERIC(20,6) NOT NULL DEFAULT 0,
    old_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
    new_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
    remark              VARCHAR(500)  NOT NULL DEFAULT '',
    version             INT           NOT NULL DEFAULT 1,
    wf_instance_id UUID NULL,
    approved_by         UUID,
    approved_at         TIMESTAMPTZ,
    created_by          UUID,
    updated_by          UUID,
    created_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    deleted_at          TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_order_change_no ON sal_order_change (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_sal_order_change_order ON sal_order_change (order_id, doc_status) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS sal_order_change_item (
    id                 UUID PRIMARY KEY,
    change_id          UUID          NOT NULL REFERENCES sal_order_change(id) ON DELETE CASCADE,
    line_no            INT           NOT NULL,
    change_type        VARCHAR(16)   NOT NULL DEFAULT 'modify',
    order_item_id      UUID,
    item_id            UUID          NOT NULL,
    unit_id            UUID          NOT NULL,
    old_qty            NUMERIC(20,6) NOT NULL DEFAULT 0,
    new_qty            NUMERIC(20,6) NOT NULL DEFAULT 0,
    executed_qty       NUMERIC(20,6) NOT NULL DEFAULT 0,
    old_price          NUMERIC(20,6) NOT NULL DEFAULT 0,
    new_price          NUMERIC(20,6) NOT NULL DEFAULT 0,
    old_price_with_tax NUMERIC(20,6) NOT NULL DEFAULT 0,
    new_price_with_tax NUMERIC(20,6) NOT NULL DEFAULT 0,
    old_tax_rate       NUMERIC(7,4)  NOT NULL DEFAULT 0,
    new_tax_rate       NUMERIC(7,4)  NOT NULL DEFAULT 0,
    old_expected_date  DATE,
    new_expected_date  DATE,
    old_closed         BOOLEAN       NOT NULL DEFAULT FALSE,
    new_closed         BOOLEAN       NOT NULL DEFAULT FALSE,
    remark             VARCHAR(255)  NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS ix_sal_order_change_item_hdr ON sal_order_change_item (change_id, line_no);

-- ============================================================================
-- WP-18 瀹㈡埛 360锛氭湀搴︿俊瑾夎瘎鍒嗗揩鐓с€佽瘎浠峰崟銆佸紓甯镐簨浠惰褰?
-- ============================================================================

-- ==================== mfg/schema.sql ====================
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
-- Incremental upgrade (idempotent): serial_nos for count/diff/return detail
-- ============================================================================
ALTER TABLE inv_count_item ADD COLUMN IF NOT EXISTS serial_nos TEXT NOT NULL DEFAULT '';
ALTER TABLE inv_count_diff_item ADD COLUMN IF NOT EXISTS serial_nos TEXT NOT NULL DEFAULT '';
ALTER TABLE mfg_return_item ADD COLUMN IF NOT EXISTS serial_nos TEXT NOT NULL DEFAULT '';

