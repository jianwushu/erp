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

-- inv_stock 字段备注
COMMENT ON COLUMN inv_stock.id             IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_stock.warehouse_id   IS '仓库ID';
COMMENT ON COLUMN inv_stock.location_id    IS '库位ID（全零 UUID 表示未启用库位）';
COMMENT ON COLUMN inv_stock.item_id        IS '物料ID';
COMMENT ON COLUMN inv_stock.batch_id       IS '批次ID（全零 UUID 表示未启用批次）';
COMMENT ON COLUMN inv_stock.stock_status   IS '库存状态：normal正常 / inspect待检 / frozen冻结';
COMMENT ON COLUMN inv_stock.on_hand_qty    IS '现存量';
COMMENT ON COLUMN inv_stock.reserved_qty   IS '预留量';
COMMENT ON COLUMN inv_stock.in_transit_qty IS '在途量';
COMMENT ON COLUMN inv_stock.version        IS '乐观锁版本号';
COMMENT ON COLUMN inv_stock.updated_at     IS '更新时间';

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

-- inv_cost 字段备注
COMMENT ON COLUMN inv_cost.id                      IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_cost.scope_id                IS '成本核算范围ID（全零 UUID 表示租户级，否则为仓库ID）';
COMMENT ON COLUMN inv_cost.item_id                 IS '物料ID';
COMMENT ON COLUMN inv_cost.qty                     IS '结存数量';
COMMENT ON COLUMN inv_cost.amount                  IS '结存金额（未税）';
COMMENT ON COLUMN inv_cost.tax_amount              IS '结存税额';
COMMENT ON COLUMN inv_cost.amount_with_tax         IS '结存金额（含税）';
COMMENT ON COLUMN inv_cost.last_unit_cost          IS '最近移动加权单位成本（未税）';
COMMENT ON COLUMN inv_cost.last_unit_cost_with_tax IS '最近移动加权单位成本（含税）';
COMMENT ON COLUMN inv_cost.version                 IS '乐观锁版本号';
COMMENT ON COLUMN inv_cost.updated_at              IS '更新时间';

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

-- inv_ledger 字段备注
COMMENT ON COLUMN inv_ledger.id                 IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_ledger.ledger_no          IS '库存流水号';
COMMENT ON COLUMN inv_ledger.warehouse_id       IS '仓库ID';
COMMENT ON COLUMN inv_ledger.location_id        IS '库位ID（全零 UUID 表示未启用库位）';
COMMENT ON COLUMN inv_ledger.item_id            IS '物料ID';
COMMENT ON COLUMN inv_ledger.batch_id           IS '批次ID（全零 UUID 表示未启用批次）';
COMMENT ON COLUMN inv_ledger.stock_status       IS '库存状态：normal正常 / inspect待检 / frozen冻结';
COMMENT ON COLUMN inv_ledger.bill_type          IS '来源单据类型';
COMMENT ON COLUMN inv_ledger.bill_id            IS '来源单据ID';
COMMENT ON COLUMN inv_ledger.bill_no            IS '来源单据编号';
COMMENT ON COLUMN inv_ledger.bill_line_id       IS '来源单据行ID';
COMMENT ON COLUMN inv_ledger.post_seq           IS '过账序号（同一单据多次过账时递增）';
COMMENT ON COLUMN inv_ledger.direction          IS '出入库方向：in入库 / out出库';
COMMENT ON COLUMN inv_ledger.qty                IS '数量';
COMMENT ON COLUMN inv_ledger.before_qty         IS '变动前数量';
COMMENT ON COLUMN inv_ledger.after_qty          IS '变动后数量';
COMMENT ON COLUMN inv_ledger.unit_cost          IS '单位成本（未税）';
COMMENT ON COLUMN inv_ledger.amount             IS '金额（未税）';
COMMENT ON COLUMN inv_ledger.tax_rate           IS '税率';
COMMENT ON COLUMN inv_ledger.unit_cost_with_tax IS '单位成本（含税）';
COMMENT ON COLUMN inv_ledger.tax_amount         IS '税额';
COMMENT ON COLUMN inv_ledger.amount_with_tax    IS '金额（含税）';
COMMENT ON COLUMN inv_ledger.cost_method        IS '成本核算方法（mwa 移动加权平均）';
COMMENT ON COLUMN inv_ledger.cost_scope_id      IS '成本核算范围ID（全零 UUID 表示租户级）';
COMMENT ON COLUMN inv_ledger.reversal_of        IS '冲销的原流水ID';
COMMENT ON COLUMN inv_ledger.reserve_meta       IS '预留冲销明细 JSON';
COMMENT ON COLUMN inv_ledger.remark             IS '备注';
COMMENT ON COLUMN inv_ledger.posted_at          IS '过账时间';
COMMENT ON COLUMN inv_ledger.posted_by          IS '过账人用户ID';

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

-- inv_reserve 字段备注
COMMENT ON COLUMN inv_reserve.id            IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_reserve.reserve_type  IS '预留类型：hard硬预留 / soft软预留';
COMMENT ON COLUMN inv_reserve.bill_type     IS '来源单据类型';
COMMENT ON COLUMN inv_reserve.bill_id       IS '来源单据ID';
COMMENT ON COLUMN inv_reserve.bill_no       IS '来源单据编号';
COMMENT ON COLUMN inv_reserve.bill_line_id  IS '来源单据行ID';
COMMENT ON COLUMN inv_reserve.plan_track_no IS '计划跟踪号（MTO）';
COMMENT ON COLUMN inv_reserve.warehouse_id  IS '仓库ID';
COMMENT ON COLUMN inv_reserve.location_id   IS '库位ID（全零 UUID 表示未启用库位）';
COMMENT ON COLUMN inv_reserve.item_id       IS '物料ID';
COMMENT ON COLUMN inv_reserve.batch_id      IS '批次ID（全零 UUID 表示未启用批次）';
COMMENT ON COLUMN inv_reserve.stock_status  IS '库存状态';
COMMENT ON COLUMN inv_reserve.qty           IS '预留数量';
COMMENT ON COLUMN inv_reserve.consumed_qty  IS '已消耗数量';
COMMENT ON COLUMN inv_reserve.released_qty  IS '已释放数量';
COMMENT ON COLUMN inv_reserve.status        IS '预留状态：active生效 / partial部分消耗 / consumed已消耗 / released已释放';
COMMENT ON COLUMN inv_reserve.created_by    IS '创建人用户ID';
COMMENT ON COLUMN inv_reserve.created_at    IS '创建时间';
COMMENT ON COLUMN inv_reserve.updated_at    IS '更新时间';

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

-- inv_batch 字段备注
COMMENT ON COLUMN inv_batch.id          IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_batch.item_id     IS '物料ID';
COMMENT ON COLUMN inv_batch.batch_no    IS '批次号';
COMMENT ON COLUMN inv_batch.prod_date   IS '生产日期';
COMMENT ON COLUMN inv_batch.expiry_date IS '有效期至';
COMMENT ON COLUMN inv_batch.supplier_id IS '供应商ID';
COMMENT ON COLUMN inv_batch.status      IS '批次状态：normal正常 / frozen冻结 / expired已过期';
COMMENT ON COLUMN inv_batch.remark      IS '备注';
COMMENT ON COLUMN inv_batch.created_by  IS '创建人用户ID';
COMMENT ON COLUMN inv_batch.created_at  IS '创建时间';
COMMENT ON COLUMN inv_batch.updated_at  IS '更新时间';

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

-- inv_serial 字段备注
COMMENT ON COLUMN inv_serial.id             IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_serial.serial_no      IS '序列号';
COMMENT ON COLUMN inv_serial.item_id        IS '物料ID';
COMMENT ON COLUMN inv_serial.batch_id       IS '批次ID（全零 UUID 表示无批次）';
COMMENT ON COLUMN inv_serial.warehouse_id   IS '当前仓库ID';
COMMENT ON COLUMN inv_serial.location_id    IS '当前库位ID';
COMMENT ON COLUMN inv_serial.status         IS '序列号状态：in_stock在库 / out_stock已出库 / in_transit在途 / scrapped已报废';
COMMENT ON COLUMN inv_serial.last_bill_type IS '最近来源单据类型';
COMMENT ON COLUMN inv_serial.last_bill_id   IS '最近来源单据ID';
COMMENT ON COLUMN inv_serial.last_bill_no   IS '最近来源单据编号';
COMMENT ON COLUMN inv_serial.created_at     IS '创建时间';
COMMENT ON COLUMN inv_serial.updated_at     IS '更新时间';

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

-- inv_serial_trace 字段备注
COMMENT ON COLUMN inv_serial_trace.id           IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_serial_trace.serial_id    IS '序列号档案ID';
COMMENT ON COLUMN inv_serial_trace.serial_no    IS '序列号';
COMMENT ON COLUMN inv_serial_trace.item_id      IS '物料ID';
COMMENT ON COLUMN inv_serial_trace.warehouse_id IS '仓库ID';
COMMENT ON COLUMN inv_serial_trace.location_id  IS '库位ID';
COMMENT ON COLUMN inv_serial_trace.bill_type    IS '单据类型';
COMMENT ON COLUMN inv_serial_trace.bill_id      IS '单据ID';
COMMENT ON COLUMN inv_serial_trace.bill_no      IS '单据编号';
COMMENT ON COLUMN inv_serial_trace.action       IS '动作：in入库 / out出库 / reverse_in冲销入库 / reverse_out冲销出库';
COMMENT ON COLUMN inv_serial_trace.occurred_at  IS '发生时间';
COMMENT ON COLUMN inv_serial_trace.operator_id  IS '操作人用户ID';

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

-- inv_freeze 字段备注
COMMENT ON COLUMN inv_freeze.id           IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_freeze.plan_id      IS '盘点方案ID';
COMMENT ON COLUMN inv_freeze.warehouse_id IS '仓库ID';
COMMENT ON COLUMN inv_freeze.location_id  IS '库位ID';
COMMENT ON COLUMN inv_freeze.item_id      IS '物料ID';
COMMENT ON COLUMN inv_freeze.created_by   IS '创建人用户ID';
COMMENT ON COLUMN inv_freeze.created_at   IS '创建时间';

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

-- inv_init 字段备注
COMMENT ON COLUMN inv_init.id                    IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_init.bill_no               IS '单据编号';
COMMENT ON COLUMN inv_init.bill_date             IS '单据日期';
COMMENT ON COLUMN inv_init.warehouse_id          IS '仓库ID';
COMMENT ON COLUMN inv_init.doc_status            IS '单据状态：draft草稿 / pending审批中 / rejected已驳回 / approved已审核 / voided已作废';
COMMENT ON COLUMN inv_init.post_seq              IS '过账序号';
COMMENT ON COLUMN inv_init.total_qty             IS '总数量';
COMMENT ON COLUMN inv_init.total_amount          IS '总金额（未税）';
COMMENT ON COLUMN inv_init.tax_included          IS '是否含税';
COMMENT ON COLUMN inv_init.total_tax_amount      IS '总税额';
COMMENT ON COLUMN inv_init.total_amount_with_tax IS '总金额（含税）';
COMMENT ON COLUMN inv_init.source_channel        IS '来源渠道：manual手工 / push推送 / import导入 / mcp MCP / system系统';
COMMENT ON COLUMN inv_init.remark                IS '备注';
COMMENT ON COLUMN inv_init.version               IS '乐观锁版本号';
COMMENT ON COLUMN inv_init.approved_by           IS '审核人用户ID';
COMMENT ON COLUMN inv_init.approved_at           IS '审核时间';
COMMENT ON COLUMN inv_init.created_by            IS '创建人用户ID';
COMMENT ON COLUMN inv_init.updated_by            IS '更新人用户ID';
COMMENT ON COLUMN inv_init.created_at            IS '创建时间';
COMMENT ON COLUMN inv_init.updated_at            IS '更新时间';
COMMENT ON COLUMN inv_init.deleted_at            IS '软删除时间，为空表示未删除';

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
    serial_pool_id     uuid,
    serial_count       int            NOT NULL DEFAULT 0,
    remark       varchar(255)   NOT NULL DEFAULT ''
);

-- inv_init_item 字段备注
COMMENT ON COLUMN inv_init_item.id                 IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_init_item.init_id            IS '期初库存单ID';
COMMENT ON COLUMN inv_init_item.line_no            IS '行号';
COMMENT ON COLUMN inv_init_item.item_id            IS '物料ID';
COMMENT ON COLUMN inv_init_item.location_id        IS '库位ID（全零 UUID 表示未启用库位）';
COMMENT ON COLUMN inv_init_item.batch_no           IS '批次号';
COMMENT ON COLUMN inv_init_item.prod_date          IS '生产日期';
COMMENT ON COLUMN inv_init_item.expiry_date        IS '有效期至';
COMMENT ON COLUMN inv_init_item.stock_status       IS '库存状态：normal正常 / inspect待检 / frozen冻结';
COMMENT ON COLUMN inv_init_item.qty                IS '数量';
COMMENT ON COLUMN inv_init_item.unit_cost          IS '单位成本（未税）';
COMMENT ON COLUMN inv_init_item.amount             IS '金额（未税）';
COMMENT ON COLUMN inv_init_item.tax_rate           IS '税率';
COMMENT ON COLUMN inv_init_item.unit_cost_with_tax IS '单位成本（含税）';
COMMENT ON COLUMN inv_init_item.tax_amount         IS '税额';
COMMENT ON COLUMN inv_init_item.amount_with_tax    IS '金额（含税）';
COMMENT ON COLUMN inv_init_item.serial_pool_id     IS '序列号池ID';
COMMENT ON COLUMN inv_init_item.serial_count       IS '序列号数量';
COMMENT ON COLUMN inv_init_item.remark             IS '备注';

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

-- inv_other_in 字段备注
COMMENT ON COLUMN inv_other_in.id                    IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_other_in.bill_no               IS '单据编号';
COMMENT ON COLUMN inv_other_in.bill_date             IS '单据日期';
COMMENT ON COLUMN inv_other_in.warehouse_id          IS '仓库ID';
COMMENT ON COLUMN inv_other_in.reason_code           IS '其他入库原因编码';
COMMENT ON COLUMN inv_other_in.dept_id               IS '经办部门ID';
COMMENT ON COLUMN inv_other_in.handler_id            IS '经办人用户ID';
COMMENT ON COLUMN inv_other_in.doc_status            IS '单据状态：draft草稿 / pending审批中 / rejected已驳回 / approved已审核 / voided已作废';
COMMENT ON COLUMN inv_other_in.post_seq              IS '过账序号';
COMMENT ON COLUMN inv_other_in.total_qty             IS '总数量';
COMMENT ON COLUMN inv_other_in.total_amount          IS '总金额（未税）';
COMMENT ON COLUMN inv_other_in.tax_included          IS '是否含税';
COMMENT ON COLUMN inv_other_in.total_tax_amount      IS '总税额';
COMMENT ON COLUMN inv_other_in.total_amount_with_tax IS '总金额（含税）';
COMMENT ON COLUMN inv_other_in.source_channel        IS '来源渠道：manual手工 / push推送 / import导入 / mcp MCP / system系统';
COMMENT ON COLUMN inv_other_in.remark                IS '备注';
COMMENT ON COLUMN inv_other_in.version               IS '乐观锁版本号';
COMMENT ON COLUMN inv_other_in.approved_by           IS '审核人用户ID';
COMMENT ON COLUMN inv_other_in.approved_at           IS '审核时间';
COMMENT ON COLUMN inv_other_in.created_by            IS '创建人用户ID';
COMMENT ON COLUMN inv_other_in.updated_by            IS '更新人用户ID';
COMMENT ON COLUMN inv_other_in.created_at            IS '创建时间';
COMMENT ON COLUMN inv_other_in.updated_at            IS '更新时间';
COMMENT ON COLUMN inv_other_in.deleted_at            IS '软删除时间，为空表示未删除';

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
    serial_pool_id     uuid,
    serial_count       int            NOT NULL DEFAULT 0,
    remark       varchar(255)   NOT NULL DEFAULT ''
);

-- inv_other_in_item 字段备注
COMMENT ON COLUMN inv_other_in_item.id                 IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_other_in_item.other_in_id        IS '其他入库单ID';
COMMENT ON COLUMN inv_other_in_item.line_no            IS '行号';
COMMENT ON COLUMN inv_other_in_item.item_id            IS '物料ID';
COMMENT ON COLUMN inv_other_in_item.location_id        IS '库位ID（全零 UUID 表示未启用库位）';
COMMENT ON COLUMN inv_other_in_item.batch_no           IS '批次号';
COMMENT ON COLUMN inv_other_in_item.prod_date          IS '生产日期';
COMMENT ON COLUMN inv_other_in_item.expiry_date        IS '有效期至';
COMMENT ON COLUMN inv_other_in_item.stock_status       IS '库存状态：normal正常 / inspect待检 / frozen冻结';
COMMENT ON COLUMN inv_other_in_item.qty                IS '数量';
COMMENT ON COLUMN inv_other_in_item.unit_cost          IS '单位成本（未税）';
COMMENT ON COLUMN inv_other_in_item.amount             IS '金额（未税）';
COMMENT ON COLUMN inv_other_in_item.tax_rate           IS '税率';
COMMENT ON COLUMN inv_other_in_item.unit_cost_with_tax IS '单位成本（含税）';
COMMENT ON COLUMN inv_other_in_item.tax_amount         IS '税额';
COMMENT ON COLUMN inv_other_in_item.amount_with_tax    IS '金额（含税）';
COMMENT ON COLUMN inv_other_in_item.serial_pool_id     IS '序列号池ID';
COMMENT ON COLUMN inv_other_in_item.serial_count       IS '序列号数量';
COMMENT ON COLUMN inv_other_in_item.remark             IS '备注';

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

-- inv_other_out 字段备注
COMMENT ON COLUMN inv_other_out.id                    IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_other_out.bill_no               IS '单据编号';
COMMENT ON COLUMN inv_other_out.bill_date             IS '单据日期';
COMMENT ON COLUMN inv_other_out.warehouse_id          IS '仓库ID';
COMMENT ON COLUMN inv_other_out.reason_code           IS '其他出库原因编码';
COMMENT ON COLUMN inv_other_out.dept_id               IS '经办部门ID';
COMMENT ON COLUMN inv_other_out.handler_id            IS '经办人用户ID';
COMMENT ON COLUMN inv_other_out.doc_status            IS '单据状态：draft草稿 / pending审批中 / rejected已驳回 / approved已审核 / voided已作废';
COMMENT ON COLUMN inv_other_out.post_seq              IS '过账序号';
COMMENT ON COLUMN inv_other_out.total_qty             IS '总数量';
COMMENT ON COLUMN inv_other_out.total_amount          IS '总金额（未税）';
COMMENT ON COLUMN inv_other_out.tax_included          IS '是否含税';
COMMENT ON COLUMN inv_other_out.total_tax_amount      IS '总税额';
COMMENT ON COLUMN inv_other_out.total_amount_with_tax IS '总金额（含税）';
COMMENT ON COLUMN inv_other_out.source_channel        IS '来源渠道：manual手工 / push推送 / import导入 / mcp MCP / system系统';
COMMENT ON COLUMN inv_other_out.remark                IS '备注';
COMMENT ON COLUMN inv_other_out.version               IS '乐观锁版本号';
COMMENT ON COLUMN inv_other_out.approved_by           IS '审核人用户ID';
COMMENT ON COLUMN inv_other_out.approved_at           IS '审核时间';
COMMENT ON COLUMN inv_other_out.created_by            IS '创建人用户ID';
COMMENT ON COLUMN inv_other_out.updated_by            IS '更新人用户ID';
COMMENT ON COLUMN inv_other_out.created_at            IS '创建时间';
COMMENT ON COLUMN inv_other_out.updated_at            IS '更新时间';
COMMENT ON COLUMN inv_other_out.deleted_at            IS '软删除时间，为空表示未删除';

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
    serial_pool_id     uuid,
    serial_count       int            NOT NULL DEFAULT 0,
    src_type           varchar(40)    NOT NULL DEFAULT '',
    src_id             uuid,
    src_line_id        uuid,
    remark       varchar(255)   NOT NULL DEFAULT ''
);

-- inv_other_out_item 字段备注
COMMENT ON COLUMN inv_other_out_item.id                 IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_other_out_item.other_out_id       IS '其他出库单ID';
COMMENT ON COLUMN inv_other_out_item.line_no            IS '行号';
COMMENT ON COLUMN inv_other_out_item.item_id            IS '物料ID';
COMMENT ON COLUMN inv_other_out_item.location_id        IS '库位ID（全零 UUID 表示未启用库位）';
COMMENT ON COLUMN inv_other_out_item.batch_id           IS '批次ID（全零 UUID 表示未启用批次）';
COMMENT ON COLUMN inv_other_out_item.batch_no           IS '批次号';
COMMENT ON COLUMN inv_other_out_item.stock_status       IS '库存状态：normal正常 / inspect待检 / frozen冻结';
COMMENT ON COLUMN inv_other_out_item.qty                IS '数量';
COMMENT ON COLUMN inv_other_out_item.unit_cost          IS '单位成本（未税）';
COMMENT ON COLUMN inv_other_out_item.amount             IS '金额（未税）';
COMMENT ON COLUMN inv_other_out_item.tax_rate           IS '税率';
COMMENT ON COLUMN inv_other_out_item.unit_cost_with_tax IS '单位成本（含税）';
COMMENT ON COLUMN inv_other_out_item.tax_amount         IS '税额';
COMMENT ON COLUMN inv_other_out_item.amount_with_tax    IS '金额（含税）';
COMMENT ON COLUMN inv_other_out_item.serial_pool_id     IS '序列号池ID';
COMMENT ON COLUMN inv_other_out_item.serial_count       IS '序列号数量';
COMMENT ON COLUMN inv_other_out_item.remark             IS '备注';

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

-- inv_transfer 字段备注
COMMENT ON COLUMN inv_transfer.id                    IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_transfer.bill_no               IS '调拨单编号';
COMMENT ON COLUMN inv_transfer.bill_date             IS '单据日期';
COMMENT ON COLUMN inv_transfer.from_wh_id            IS '调出仓库ID';
COMMENT ON COLUMN inv_transfer.to_wh_id              IS '调入仓库ID';
COMMENT ON COLUMN inv_transfer.transfer_mode         IS '调拨方式：one_step一步调拨 / two_step两步调拨';
COMMENT ON COLUMN inv_transfer.in_status             IS '调入状态：none未调入 / in_transit在途 / received已接收';
COMMENT ON COLUMN inv_transfer.doc_status            IS '单据状态：draft草稿 / pending审批中 / rejected已驳回 / approved已审核 / voided已作废';
COMMENT ON COLUMN inv_transfer.post_seq              IS '调出过账序号';
COMMENT ON COLUMN inv_transfer.receive_post_seq      IS '调入过账序号';
COMMENT ON COLUMN inv_transfer.total_qty             IS '总数量';
COMMENT ON COLUMN inv_transfer.total_amount          IS '总金额（未税）';
COMMENT ON COLUMN inv_transfer.total_tax_amount      IS '总税额';
COMMENT ON COLUMN inv_transfer.total_amount_with_tax IS '总金额（含税）';
COMMENT ON COLUMN inv_transfer.source_channel        IS '来源渠道：manual手工 / push推送 / import导入 / mcp MCP / system系统';
COMMENT ON COLUMN inv_transfer.remark                IS '备注';
COMMENT ON COLUMN inv_transfer.version               IS '乐观锁版本号';
COMMENT ON COLUMN inv_transfer.approved_by           IS '审核人用户ID';
COMMENT ON COLUMN inv_transfer.approved_at           IS '审核时间';
COMMENT ON COLUMN inv_transfer.received_by           IS '调入确认人用户ID';
COMMENT ON COLUMN inv_transfer.received_at           IS '调入确认时间';
COMMENT ON COLUMN inv_transfer.created_by            IS '创建人用户ID';
COMMENT ON COLUMN inv_transfer.updated_by            IS '更新人用户ID';
COMMENT ON COLUMN inv_transfer.created_at            IS '创建时间';
COMMENT ON COLUMN inv_transfer.updated_at            IS '更新时间';
COMMENT ON COLUMN inv_transfer.deleted_at            IS '软删除时间，为空表示未删除';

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
    qty                numeric(20,6)  NOT NULL,
    unit_cost          numeric(20,6)  NOT NULL DEFAULT 0,
    amount             numeric(20,2)  NOT NULL DEFAULT 0,
    tax_rate           numeric(8,4)   NOT NULL DEFAULT 0,
    unit_cost_with_tax numeric(20,6)  NOT NULL DEFAULT 0,
    tax_amount         numeric(20,2)  NOT NULL DEFAULT 0,
    amount_with_tax    numeric(20,2)  NOT NULL DEFAULT 0,
    serial_pool_id     uuid,
    serial_count       int            NOT NULL DEFAULT 0,
    remark             varchar(255)   NOT NULL DEFAULT ''
);

-- inv_transfer_item 字段备注
COMMENT ON COLUMN inv_transfer_item.id                 IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_transfer_item.transfer_id        IS '调拨单ID';
COMMENT ON COLUMN inv_transfer_item.line_no            IS '行号';
COMMENT ON COLUMN inv_transfer_item.item_id            IS '物料ID';
COMMENT ON COLUMN inv_transfer_item.from_location_id   IS '调出库位ID';
COMMENT ON COLUMN inv_transfer_item.to_location_id     IS '调入库位ID';
COMMENT ON COLUMN inv_transfer_item.batch_id           IS '批次ID（全零 UUID 表示未启用批次）';
COMMENT ON COLUMN inv_transfer_item.batch_no           IS '批次号';
COMMENT ON COLUMN inv_transfer_item.stock_status       IS '库存状态';
COMMENT ON COLUMN inv_transfer_item.qty                IS '调拨数量';
COMMENT ON COLUMN inv_transfer_item.unit_cost          IS '单位成本（未税）';
COMMENT ON COLUMN inv_transfer_item.amount             IS '金额（未税）';
COMMENT ON COLUMN inv_transfer_item.tax_rate           IS '税率';
COMMENT ON COLUMN inv_transfer_item.unit_cost_with_tax IS '单位成本（含税）';
COMMENT ON COLUMN inv_transfer_item.tax_amount         IS '税额';
COMMENT ON COLUMN inv_transfer_item.amount_with_tax    IS '金额（含税）';
COMMENT ON COLUMN inv_transfer_item.serial_pool_id     IS '序列号池ID';
COMMENT ON COLUMN inv_transfer_item.serial_count       IS '序列号数量';
COMMENT ON COLUMN inv_transfer_item.remark             IS '备注';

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

-- inv_count_plan 字段备注
COMMENT ON COLUMN inv_count_plan.id                     IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_count_plan.plan_no                IS '盘点方案编号';
COMMENT ON COLUMN inv_count_plan.plan_name              IS '盘点方案名称';
COMMENT ON COLUMN inv_count_plan.warehouse_id           IS '仓库ID';
COMMENT ON COLUMN inv_count_plan.count_type             IS '盘点类型：full全盘 / cycle循环盘点 / spot抽盘 / moved异动盘点 / location按库位 / category按分类';
COMMENT ON COLUMN inv_count_plan.blind_mode             IS '是否盲盘';
COMMENT ON COLUMN inv_count_plan.freeze_stock           IS '是否冻结库存';
COMMENT ON COLUMN inv_count_plan.filter_config          IS '盘点范围过滤条件 JSON';
COMMENT ON COLUMN inv_count_plan.recount_rate_threshold IS '复盘差异率阈值';
COMMENT ON COLUMN inv_count_plan.recount_amt_threshold  IS '复盘差异金额阈值';
COMMENT ON COLUMN inv_count_plan.status                 IS '方案状态：draft草稿 / counting盘点中 / recounting复盘中 / diff_generated已生成盈亏单 / completed已完成 / cancelled已取消';
COMMENT ON COLUMN inv_count_plan.snapshot_at            IS '库存快照时间';
COMMENT ON COLUMN inv_count_plan.remark                 IS '备注';
COMMENT ON COLUMN inv_count_plan.version                IS '乐观锁版本号';
COMMENT ON COLUMN inv_count_plan.created_by             IS '创建人用户ID';
COMMENT ON COLUMN inv_count_plan.updated_by             IS '更新人用户ID';
COMMENT ON COLUMN inv_count_plan.created_at             IS '创建时间';
COMMENT ON COLUMN inv_count_plan.updated_at             IS '更新时间';
COMMENT ON COLUMN inv_count_plan.deleted_at             IS '软删除时间，为空表示未删除';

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

-- inv_count 字段备注
COMMENT ON COLUMN inv_count.id            IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_count.count_no      IS '盘点单号';
COMMENT ON COLUMN inv_count.plan_id       IS '盘点方案ID';
COMMENT ON COLUMN inv_count.warehouse_id  IS '仓库ID';
COMMENT ON COLUMN inv_count.count_type    IS '盘点类型';
COMMENT ON COLUMN inv_count.blind_mode    IS '是否盲盘';
COMMENT ON COLUMN inv_count.freeze_stock  IS '是否冻结库存';
COMMENT ON COLUMN inv_count.snapshot_at   IS '库存快照时间';
COMMENT ON COLUMN inv_count.status        IS '盘点单状态：counting盘点中 / recounting复盘中 / diff_generated已生成盈亏单 / completed已完成 / cancelled已取消';
COMMENT ON COLUMN inv_count.total_items   IS '盘点物料项数';
COMMENT ON COLUMN inv_count.diff_items    IS '存在差异的项数';
COMMENT ON COLUMN inv_count.recount_items IS '需复盘的项数';
COMMENT ON COLUMN inv_count.remark        IS '备注';
COMMENT ON COLUMN inv_count.version       IS '乐观锁版本号';
COMMENT ON COLUMN inv_count.created_by    IS '创建人用户ID';
COMMENT ON COLUMN inv_count.updated_by    IS '更新人用户ID';
COMMENT ON COLUMN inv_count.created_at    IS '创建时间';
COMMENT ON COLUMN inv_count.updated_at    IS '更新时间';
COMMENT ON COLUMN inv_count.deleted_at    IS '软删除时间，为空表示未删除';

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
    serial_pool_id     uuid,
    serial_count       int            NOT NULL DEFAULT 0,
    remark             varchar(255)   NOT NULL DEFAULT ''
);

-- inv_count_item 字段备注
COMMENT ON COLUMN inv_count_item.id                   IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_count_item.count_id             IS '盘点单ID';
COMMENT ON COLUMN inv_count_item.line_no              IS '行号';
COMMENT ON COLUMN inv_count_item.item_id              IS '物料ID';
COMMENT ON COLUMN inv_count_item.location_id          IS '库位ID';
COMMENT ON COLUMN inv_count_item.batch_id             IS '批次ID';
COMMENT ON COLUMN inv_count_item.stock_status         IS '库存状态';
COMMENT ON COLUMN inv_count_item.book_qty             IS '账面数量';
COMMENT ON COLUMN inv_count_item.first_qty            IS '初盘数量';
COMMENT ON COLUMN inv_count_item.recount_qty          IS '复盘数量';
COMMENT ON COLUMN inv_count_item.final_qty            IS '最终数量';
COMMENT ON COLUMN inv_count_item.diff_qty             IS '差异数量（最终数量 - 账面数量）';
COMMENT ON COLUMN inv_count_item.diff_rate            IS '差异率';
COMMENT ON COLUMN inv_count_item.unit_cost            IS '单位成本（未税）';
COMMENT ON COLUMN inv_count_item.diff_amount          IS '差异金额（未税）';
COMMENT ON COLUMN inv_count_item.tax_rate             IS '税率';
COMMENT ON COLUMN inv_count_item.unit_cost_with_tax   IS '单位成本（含税）';
COMMENT ON COLUMN inv_count_item.diff_tax_amount      IS '差异税额';
COMMENT ON COLUMN inv_count_item.diff_amount_with_tax IS '差异金额（含税）';
COMMENT ON COLUMN inv_count_item.need_recount         IS '是否需要复盘';
COMMENT ON COLUMN inv_count_item.serial_pool_id       IS '序列号池ID';
COMMENT ON COLUMN inv_count_item.serial_count         IS '序列号数量';
COMMENT ON COLUMN inv_count_item.remark               IS '备注';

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

-- inv_count_diff 字段备注
COMMENT ON COLUMN inv_count_diff.id                     IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_count_diff.bill_no                IS '盘盈盘亏单编号';
COMMENT ON COLUMN inv_count_diff.bill_date              IS '单据日期';
COMMENT ON COLUMN inv_count_diff.plan_id                IS '盘点方案ID';
COMMENT ON COLUMN inv_count_diff.count_id               IS '盘点单ID';
COMMENT ON COLUMN inv_count_diff.warehouse_id           IS '仓库ID';
COMMENT ON COLUMN inv_count_diff.doc_status             IS '单据状态';
COMMENT ON COLUMN inv_count_diff.post_seq               IS '过账序号';
COMMENT ON COLUMN inv_count_diff.profit_qty             IS '盘盈数量';
COMMENT ON COLUMN inv_count_diff.profit_amount          IS '盘盈金额（未税）';
COMMENT ON COLUMN inv_count_diff.profit_tax_amount      IS '盘盈税额';
COMMENT ON COLUMN inv_count_diff.profit_amount_with_tax IS '盘盈金额（含税）';
COMMENT ON COLUMN inv_count_diff.loss_qty               IS '盘亏数量';
COMMENT ON COLUMN inv_count_diff.loss_amount            IS '盘亏金额（未税）';
COMMENT ON COLUMN inv_count_diff.loss_tax_amount        IS '盘亏税额';
COMMENT ON COLUMN inv_count_diff.loss_amount_with_tax   IS '盘亏金额（含税）';
COMMENT ON COLUMN inv_count_diff.remark                 IS '备注';
COMMENT ON COLUMN inv_count_diff.version                IS '乐观锁版本号';
COMMENT ON COLUMN inv_count_diff.approved_by            IS '审核人用户ID';
COMMENT ON COLUMN inv_count_diff.approved_at            IS '审核时间';
COMMENT ON COLUMN inv_count_diff.created_by             IS '创建人用户ID';
COMMENT ON COLUMN inv_count_diff.updated_by             IS '更新人用户ID';
COMMENT ON COLUMN inv_count_diff.created_at             IS '创建时间';
COMMENT ON COLUMN inv_count_diff.updated_at             IS '更新时间';
COMMENT ON COLUMN inv_count_diff.deleted_at             IS '软删除时间，为空表示未删除';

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
    serial_pool_id     uuid,
    serial_count       int            NOT NULL DEFAULT 0,
    remark             varchar(255)   NOT NULL DEFAULT ''
);

-- inv_count_diff_item 字段备注
COMMENT ON COLUMN inv_count_diff_item.id                 IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_count_diff_item.diff_id            IS '盘盈盘亏单ID';
COMMENT ON COLUMN inv_count_diff_item.count_item_id      IS '盘点明细ID';
COMMENT ON COLUMN inv_count_diff_item.line_no            IS '行号';
COMMENT ON COLUMN inv_count_diff_item.item_id            IS '物料ID';
COMMENT ON COLUMN inv_count_diff_item.location_id        IS '库位ID';
COMMENT ON COLUMN inv_count_diff_item.batch_id           IS '批次ID';
COMMENT ON COLUMN inv_count_diff_item.stock_status       IS '库存状态';
COMMENT ON COLUMN inv_count_diff_item.direction          IS '调整方向：in盘盈入库 / out盘亏出库';
COMMENT ON COLUMN inv_count_diff_item.qty                IS '差异数量';
COMMENT ON COLUMN inv_count_diff_item.unit_cost          IS '单位成本（未税）';
COMMENT ON COLUMN inv_count_diff_item.amount             IS '差异金额（未税）';
COMMENT ON COLUMN inv_count_diff_item.tax_rate           IS '税率';
COMMENT ON COLUMN inv_count_diff_item.unit_cost_with_tax IS '单位成本（含税）';
COMMENT ON COLUMN inv_count_diff_item.tax_amount         IS '差异税额';
COMMENT ON COLUMN inv_count_diff_item.amount_with_tax    IS '差异金额（含税）';
COMMENT ON COLUMN inv_count_diff_item.serial_pool_id     IS '序列号池ID';
COMMENT ON COLUMN inv_count_diff_item.serial_count       IS '序列号数量';
COMMENT ON COLUMN inv_count_diff_item.remark             IS '备注';

CREATE INDEX IF NOT EXISTS idx_inv_count_diff_item_diff ON inv_count_diff_item (diff_id, line_no);

-- 14. 单据序列号池表（支持大批量序列号草稿暂存、分页检索与批量过账）
CREATE TABLE IF NOT EXISTS inv_bill_serial (
    id          uuid         PRIMARY KEY,
    pool_id     uuid         NOT NULL,
    seq_no      int          NOT NULL,
    serial_no   varchar(80)  NOT NULL,
    created_at  timestamptz  NOT NULL DEFAULT now()
);

-- inv_bill_serial 字段备注
COMMENT ON COLUMN inv_bill_serial.id         IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_bill_serial.pool_id    IS '序列号池ID（业务行ID）';
COMMENT ON COLUMN inv_bill_serial.seq_no     IS '序号';
COMMENT ON COLUMN inv_bill_serial.serial_no  IS '序列号';
COMMENT ON COLUMN inv_bill_serial.created_at IS '创建时间';

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_bill_serial_pool_sn
    ON inv_bill_serial (pool_id, serial_no);
CREATE INDEX IF NOT EXISTS idx_inv_bill_serial_pool_seq
    ON inv_bill_serial (pool_id, seq_no);

-- 存量库幂等清理：单据序列号统一收敛至 inv_bill_serial，移除明细表冗余 serial_nos 列
ALTER TABLE inv_init_item DROP COLUMN IF EXISTS serial_nos;
ALTER TABLE inv_other_in_item DROP COLUMN IF EXISTS serial_nos;
ALTER TABLE inv_other_out_item DROP COLUMN IF EXISTS serial_nos;
ALTER TABLE inv_transfer_item DROP COLUMN IF EXISTS serial_nos;
ALTER TABLE inv_count_item DROP COLUMN IF EXISTS serial_nos;
ALTER TABLE inv_count_diff_item DROP COLUMN IF EXISTS serial_nos;

-- 15. 库存预警规则配置表与预警记录表
CREATE TABLE IF NOT EXISTS inv_alert_rule (
    id                 uuid         PRIMARY KEY,
    rule_name          varchar(120) NOT NULL,
    alert_type         varchar(24)  NOT NULL,
    warehouse_id       uuid,
    category_id        uuid,
    item_id            uuid,
    include_in_transit boolean      NOT NULL DEFAULT false,
    near_expiry_days   int          NOT NULL DEFAULT 30,
    slow_moving_days   int          NOT NULL DEFAULT 90,
    cooldown_hours     int          NOT NULL DEFAULT 24,
    enabled            boolean      NOT NULL DEFAULT true,
    remark             varchar(255) NOT NULL DEFAULT '',
    version            int          NOT NULL DEFAULT 1,
    created_by         uuid,
    updated_by         uuid,
    created_at         timestamptz  NOT NULL DEFAULT now(),
    updated_at         timestamptz  NOT NULL DEFAULT now(),
    deleted_at         timestamptz
);

-- inv_alert_rule 字段备注
COMMENT ON COLUMN inv_alert_rule.id                 IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_alert_rule.rule_name          IS '预警规则名称';
COMMENT ON COLUMN inv_alert_rule.alert_type         IS '预警类型：below_safety低于安全库存 / below_min低于最低库存 / above_max高于最高库存 / near_expiry临期 / expired已过期 / slow_moving呆滞';
COMMENT ON COLUMN inv_alert_rule.warehouse_id       IS '限定仓库ID（为空表示全部启用仓库）';
COMMENT ON COLUMN inv_alert_rule.category_id        IS '限定物料分类ID（为空表示全部分类）';
COMMENT ON COLUMN inv_alert_rule.item_id            IS '限定物料ID（为空表示全部物料）';
COMMENT ON COLUMN inv_alert_rule.include_in_transit IS '可用量计算是否计入在途数量';
COMMENT ON COLUMN inv_alert_rule.near_expiry_days   IS '临期预警提前天数';
COMMENT ON COLUMN inv_alert_rule.slow_moving_days   IS '呆滞预警无出库天数';
COMMENT ON COLUMN inv_alert_rule.cooldown_hours     IS '重复推送冷却小时数';
COMMENT ON COLUMN inv_alert_rule.enabled            IS '是否启用';
COMMENT ON COLUMN inv_alert_rule.remark             IS '备注';
COMMENT ON COLUMN inv_alert_rule.version            IS '乐观锁版本号';
COMMENT ON COLUMN inv_alert_rule.created_by         IS '创建人用户ID';
COMMENT ON COLUMN inv_alert_rule.updated_by         IS '更新人用户ID';
COMMENT ON COLUMN inv_alert_rule.created_at         IS '创建时间';
COMMENT ON COLUMN inv_alert_rule.updated_at         IS '更新时间';
COMMENT ON COLUMN inv_alert_rule.deleted_at         IS '软删除时间，为空表示未删除';

CREATE INDEX IF NOT EXISTS idx_inv_alert_rule_type_enabled
    ON inv_alert_rule (alert_type, enabled) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS inv_alert_log (
    id              uuid           PRIMARY KEY,
    rule_id         uuid,
    warehouse_id    uuid           NOT NULL,
    item_id         uuid           NOT NULL,
    batch_id        uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    alert_type      varchar(24)    NOT NULL,
    level           varchar(16)    NOT NULL DEFAULT 'warn',
    status          varchar(16)    NOT NULL DEFAULT 'active',
    current_qty     numeric(20,6)  NOT NULL DEFAULT 0,
    threshold_qty   numeric(20,6)  NOT NULL DEFAULT 0,
    suggest_qty     numeric(20,6)  NOT NULL DEFAULT 0,
    message         varchar(500)   NOT NULL DEFAULT '',
    first_raised_at timestamptz    NOT NULL DEFAULT now(),
    last_checked_at timestamptz    NOT NULL DEFAULT now(),
    resolved_at     timestamptz,
    resolved_by     uuid,
    resolve_remark  varchar(255)   NOT NULL DEFAULT ''
);

-- inv_alert_log 字段备注
COMMENT ON COLUMN inv_alert_log.id              IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_alert_log.rule_id         IS '命中的预警规则ID';
COMMENT ON COLUMN inv_alert_log.warehouse_id    IS '仓库ID';
COMMENT ON COLUMN inv_alert_log.item_id         IS '物料ID';
COMMENT ON COLUMN inv_alert_log.batch_id        IS '批次ID（全零 UUID 表示非批次维度）';
COMMENT ON COLUMN inv_alert_log.alert_type      IS '预警类型：below_safety / below_min / above_max / near_expiry / expired / slow_moving';
COMMENT ON COLUMN inv_alert_log.level           IS '预警级别：warn警告 / urgent紧急';
COMMENT ON COLUMN inv_alert_log.status          IS '预警状态：active活跃中 / resolved已解除';
COMMENT ON COLUMN inv_alert_log.current_qty     IS '当前数量（可用量或在库量）';
COMMENT ON COLUMN inv_alert_log.threshold_qty   IS '阈值数量（安全库存/最低库存/最高库存或天数）';
COMMENT ON COLUMN inv_alert_log.suggest_qty     IS '建议补货或处理数量';
COMMENT ON COLUMN inv_alert_log.message         IS '预警描述信息';
COMMENT ON COLUMN inv_alert_log.first_raised_at IS '首次触发时间';
COMMENT ON COLUMN inv_alert_log.last_checked_at IS '最近一次巡检确认时间';
COMMENT ON COLUMN inv_alert_log.resolved_at     IS '解除时间';
COMMENT ON COLUMN inv_alert_log.resolved_by     IS '人工解除操作人ID（为空表示系统自动解除）';
COMMENT ON COLUMN inv_alert_log.resolve_remark  IS '解除说明';

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_alert_log_active
    ON inv_alert_log (warehouse_id, item_id, batch_id, alert_type) WHERE status = 'active';
CREATE INDEX IF NOT EXISTS idx_inv_alert_log_status_time
    ON inv_alert_log (status, first_raised_at DESC);

-- ============================================================================
-- 16. 领用申请单（inv_requisition / inv_requisition_item，非生产通用/个人领用）
-- ============================================================================
CREATE TABLE IF NOT EXISTS inv_requisition (
    id             uuid           PRIMARY KEY,
    bill_no        varchar(40)    NOT NULL,
    bill_date      date           NOT NULL,
    dept_id        uuid,
    applicant_id   uuid,
    warehouse_id   uuid,
    purpose_code   varchar(32)    NOT NULL DEFAULT 'dept_consume',
    required_date  date,
    doc_status     varchar(16)    NOT NULL DEFAULT 'draft',
    exec_status    varchar(16)    NOT NULL DEFAULT 'none',
    closed         boolean        NOT NULL DEFAULT false,
    closed_by      uuid,
    closed_at      timestamptz,
    close_reason   varchar(500)   NOT NULL DEFAULT '',
    source_channel varchar(16)    NOT NULL DEFAULT 'manual',
    total_qty      numeric(20,6)  NOT NULL DEFAULT 0,
    est_amount     numeric(20,2)  NOT NULL DEFAULT 0,
    remark         varchar(500)   NOT NULL DEFAULT '',
    version        int            NOT NULL DEFAULT 1,
    wf_instance_id uuid,
    approved_by    uuid,
    approved_at    timestamptz,
    created_by     uuid,
    updated_by     uuid,
    created_at     timestamptz    NOT NULL DEFAULT now(),
    updated_at     timestamptz    NOT NULL DEFAULT now(),
    deleted_at     timestamptz
);

COMMENT ON COLUMN inv_requisition.id             IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_requisition.bill_no        IS '领用申请单号（IRQ）';
COMMENT ON COLUMN inv_requisition.bill_date      IS '申请日期';
COMMENT ON COLUMN inv_requisition.dept_id        IS '领用部门ID';
COMMENT ON COLUMN inv_requisition.applicant_id   IS '申请人/领用人用户ID';
COMMENT ON COLUMN inv_requisition.warehouse_id   IS '期望出库仓库ID（可空，发料时指定）';
COMMENT ON COLUMN inv_requisition.purpose_code   IS '领用用途编码（字典 inv_requisition_purpose：personal个人领用 / dept_consume部门消耗 / rd_trial研发试制 / maint_spare设备维保 / sample样品领用 / other其他）';
COMMENT ON COLUMN inv_requisition.required_date  IS '期望领用日期';
COMMENT ON COLUMN inv_requisition.doc_status     IS '单据审批状态：draft草稿 / pending审批中 / rejected已驳回 / approved已审核 / voided已作废';
COMMENT ON COLUMN inv_requisition.exec_status    IS '执行状态（由 bill_link 反写）：none未领用 / partial部分领用 / done已领完';
COMMENT ON COLUMN inv_requisition.closed         IS '是否已手工关闭';
COMMENT ON COLUMN inv_requisition.closed_by      IS '关闭人用户ID';
COMMENT ON COLUMN inv_requisition.closed_at      IS '关闭时间';
COMMENT ON COLUMN inv_requisition.close_reason   IS '关闭原因';
COMMENT ON COLUMN inv_requisition.source_channel IS '来源渠道：manual手工 / push推送 / import导入 / mcp MCP / system系统';
COMMENT ON COLUMN inv_requisition.total_qty      IS '申请总数量';
COMMENT ON COLUMN inv_requisition.est_amount     IS '预估总金额（按当前库存均价估算，脱敏字段 erp:field:inv_cost）';
COMMENT ON COLUMN inv_requisition.remark         IS '备注';
COMMENT ON COLUMN inv_requisition.version        IS '乐观锁版本号';
COMMENT ON COLUMN inv_requisition.wf_instance_id IS '关联工作流审批实例ID';
COMMENT ON COLUMN inv_requisition.approved_by    IS '审核人用户ID';
COMMENT ON COLUMN inv_requisition.approved_at    IS '审核时间';
COMMENT ON COLUMN inv_requisition.created_by     IS '创建人用户ID';
COMMENT ON COLUMN inv_requisition.updated_by     IS '更新人用户ID';
COMMENT ON COLUMN inv_requisition.created_at     IS '创建时间';
COMMENT ON COLUMN inv_requisition.updated_at     IS '更新时间';
COMMENT ON COLUMN inv_requisition.deleted_at     IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS uk_inv_requisition_bill_no
    ON inv_requisition (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_inv_requisition_status
    ON inv_requisition (doc_status, exec_status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_inv_requisition_dept_app
    ON inv_requisition (dept_id, applicant_id) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS inv_requisition_item (
    id             uuid           PRIMARY KEY,
    requisition_id uuid           NOT NULL,
    line_no        int            NOT NULL,
    item_id        uuid           NOT NULL,
    unit_id        uuid           NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    qty            numeric(20,6)  NOT NULL,
    linked_qty     numeric(20,6)  NOT NULL DEFAULT 0,
    executed_qty   numeric(20,6)  NOT NULL DEFAULT 0,
    est_unit_cost  numeric(20,6)  NOT NULL DEFAULT 0,
    est_amount     numeric(20,2)  NOT NULL DEFAULT 0,
    required_date  date,
    closed         boolean        NOT NULL DEFAULT false,
    remark         varchar(255)   NOT NULL DEFAULT ''
);

COMMENT ON COLUMN inv_requisition_item.id             IS '主键ID（UUIDv7）';
COMMENT ON COLUMN inv_requisition_item.requisition_id IS '领用申请单主表ID';
COMMENT ON COLUMN inv_requisition_item.line_no        IS '行号';
COMMENT ON COLUMN inv_requisition_item.item_id        IS '物料ID';
COMMENT ON COLUMN inv_requisition_item.unit_id        IS '计量单位ID';
COMMENT ON COLUMN inv_requisition_item.qty            IS '申请数量';
COMMENT ON COLUMN inv_requisition_item.linked_qty     IS '已下推关联数量（由 bill_link 反写）';
COMMENT ON COLUMN inv_requisition_item.executed_qty   IS '已审核实发数量（由 bill_link 反写）';
COMMENT ON COLUMN inv_requisition_item.est_unit_cost  IS '预估单位成本（按当前库存均价估算）';
COMMENT ON COLUMN inv_requisition_item.est_amount     IS '预估行金额（脱敏字段 erp:field:inv_cost）';
COMMENT ON COLUMN inv_requisition_item.required_date  IS '行级期望领用日期';
COMMENT ON COLUMN inv_requisition_item.closed         IS '是否行级关闭';
COMMENT ON COLUMN inv_requisition_item.remark         IS '行备注';

CREATE INDEX IF NOT EXISTS idx_inv_requisition_item_req
    ON inv_requisition_item (requisition_id, line_no);

-- 存量库增量升级：inv_other_out_item 补充来源单据追溯字段（支持领用申请下推）
ALTER TABLE inv_other_out_item ADD COLUMN IF NOT EXISTS src_type    varchar(40) NOT NULL DEFAULT '';
ALTER TABLE inv_other_out_item ADD COLUMN IF NOT EXISTS src_id      uuid;
ALTER TABLE inv_other_out_item ADD COLUMN IF NOT EXISTS src_line_id uuid;
COMMENT ON COLUMN inv_other_out_item.src_type    IS '来源单据类型（如 inv_requisition）';
COMMENT ON COLUMN inv_other_out_item.src_id      IS '来源单据主表ID';
COMMENT ON COLUMN inv_other_out_item.src_line_id IS '来源单据明细行ID';
