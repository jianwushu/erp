-- mfg 生产管理模块表结构（WP-16：生产订单、工单用料 BOM、缺料跟踪日志）
-- 注意：严禁出现 tenant_id 列；多租户改造见 sql/tenant.sql。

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

-- mfg_order 字段备注
COMMENT ON COLUMN mfg_order.id                   IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mfg_order.bill_no              IS '生产订单号';
COMMENT ON COLUMN mfg_order.bill_date            IS '单据日期';
COMMENT ON COLUMN mfg_order.item_id              IS '产出物料ID';
COMMENT ON COLUMN mfg_order.bom_id               IS 'BOM ID';
COMMENT ON COLUMN mfg_order.bom_version          IS 'BOM 版本号';
COMMENT ON COLUMN mfg_order.bom_cover_file_id    IS 'BOM 封面文件ID';
COMMENT ON COLUMN mfg_order.unit_id              IS '计量单位ID';
COMMENT ON COLUMN mfg_order.plan_qty             IS '计划生产数量';
COMMENT ON COLUMN mfg_order.completed_qty        IS '已完工数量';
COMMENT ON COLUMN mfg_order.scrap_qty            IS '报废数量';
COMMENT ON COLUMN mfg_order.plan_start_date      IS '计划开工日期';
COMMENT ON COLUMN mfg_order.plan_end_date        IS '计划完工日期';
COMMENT ON COLUMN mfg_order.plan_track_no        IS '计划跟踪号（MTO）';
COMMENT ON COLUMN mfg_order.target_wh_id         IS '完工入库默认仓库ID';
COMMENT ON COLUMN mfg_order.owner_id             IS '负责人用户ID';
COMMENT ON COLUMN mfg_order.dept_id              IS '生产部门ID';
COMMENT ON COLUMN mfg_order.priority             IS '优先级（数值越小越优先）';
COMMENT ON COLUMN mfg_order.doc_status           IS '单据状态：draft草稿 / pending审批中 / rejected已驳回 / approved已审核 / voided已作废';
COMMENT ON COLUMN mfg_order.mfg_status           IS '生产状态：planned已计划 / released已下达 / started生产中 / finished已完工 / closed已结案';
COMMENT ON COLUMN mfg_order.exec_status          IS '执行状态：none未执行 / partial部分执行 / done执行完毕';
COMMENT ON COLUMN mfg_order.closed               IS '是否已关闭结案';
COMMENT ON COLUMN mfg_order.closed_by            IS '结案人用户ID';
COMMENT ON COLUMN mfg_order.closed_at            IS '结案时间';
COMMENT ON COLUMN mfg_order.close_reason         IS '结案原因';
COMMENT ON COLUMN mfg_order.source_channel       IS '来源渠道：manual手工 / push推送 / import导入 / mcp MCP / system系统';
COMMENT ON COLUMN mfg_order.src_type             IS '来源单据类型';
COMMENT ON COLUMN mfg_order.src_id               IS '来源单据ID';
COMMENT ON COLUMN mfg_order.src_line_id          IS '来源单据行ID';
COMMENT ON COLUMN mfg_order.kitting_rate         IS '齐套率';
COMMENT ON COLUMN mfg_order.shortage_count       IS '缺料物料项数';
COMMENT ON COLUMN mfg_order.est_material_cost    IS '预计材料成本';
COMMENT ON COLUMN mfg_order.est_labor_cost       IS '预计人工成本';
COMMENT ON COLUMN mfg_order.est_overhead_cost    IS '预计制造费用';
COMMENT ON COLUMN mfg_order.est_total_cost       IS '预计总成本';
COMMENT ON COLUMN mfg_order.est_unit_cost        IS '预计单位成本';
COMMENT ON COLUMN mfg_order.actual_material_cost IS '实际材料成本';
COMMENT ON COLUMN mfg_order.actual_labor_cost    IS '实际人工成本';
COMMENT ON COLUMN mfg_order.actual_overhead_cost IS '实际制造费用';
COMMENT ON COLUMN mfg_order.actual_total_cost    IS '实际总成本';
COMMENT ON COLUMN mfg_order.actual_receipt_cost  IS '实际完工入库成本';
COMMENT ON COLUMN mfg_order.remark               IS '备注';
COMMENT ON COLUMN mfg_order.version              IS '乐观锁版本号';
COMMENT ON COLUMN mfg_order.wf_instance_id       IS '审批流程实例ID';
COMMENT ON COLUMN mfg_order.approved_by          IS '审核人用户ID';
COMMENT ON COLUMN mfg_order.approved_at          IS '审核时间';
COMMENT ON COLUMN mfg_order.released_by          IS '下达人用户ID';
COMMENT ON COLUMN mfg_order.released_at          IS '下达时间';
COMMENT ON COLUMN mfg_order.created_by           IS '创建人用户ID';
COMMENT ON COLUMN mfg_order.updated_by           IS '更新人用户ID';
COMMENT ON COLUMN mfg_order.created_at           IS '创建时间';
COMMENT ON COLUMN mfg_order.updated_at           IS '更新时间';
COMMENT ON COLUMN mfg_order.deleted_at           IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS uq_mfg_order_bill_no ON mfg_order (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mfg_order_item_status ON mfg_order (item_id, mfg_status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mfg_order_track ON mfg_order (plan_track_no) WHERE deleted_at IS NULL AND plan_track_no <> '';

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

-- mfg_order_bom 字段备注
COMMENT ON COLUMN mfg_order_bom.id             IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mfg_order_bom.order_id       IS '生产订单ID';
COMMENT ON COLUMN mfg_order_bom.line_no        IS '行号';
COMMENT ON COLUMN mfg_order_bom.bom_item_id    IS 'BOM 子件行ID';
COMMENT ON COLUMN mfg_order_bom.child_item_id  IS '子件物料ID';
COMMENT ON COLUMN mfg_order_bom.unit_id        IS '计量单位ID';
COMMENT ON COLUMN mfg_order_bom.qty_per        IS '单位用量';
COMMENT ON COLUMN mfg_order_bom.scrap_rate     IS '损耗率（小数）';
COMMENT ON COLUMN mfg_order_bom.required_qty   IS '需求量';
COMMENT ON COLUMN mfg_order_bom.reserved_qty   IS '已预留数量';
COMMENT ON COLUMN mfg_order_bom.issued_qty     IS '已领料数量';
COMMENT ON COLUMN mfg_order_bom.returned_qty   IS '已退料数量';
COMMENT ON COLUMN mfg_order_bom.shortage_qty   IS '缺料数量';
COMMENT ON COLUMN mfg_order_bom.pr_qty         IS '已转采购申请数量';
COMMENT ON COLUMN mfg_order_bom.issue_wh_id    IS '发料仓库ID';
COMMENT ON COLUMN mfg_order_bom.is_key         IS '是否关键件';
COMMENT ON COLUMN mfg_order_bom.is_substituted IS '是否已被替代料替换';
COMMENT ON COLUMN mfg_order_bom.orig_item_id   IS '原物料ID（替代前）';
COMMENT ON COLUMN mfg_order_bom.remark         IS '备注';
COMMENT ON COLUMN mfg_order_bom.created_at     IS '创建时间';
COMMENT ON COLUMN mfg_order_bom.updated_at     IS '更新时间';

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

-- mfg_shortage_log 字段备注
COMMENT ON COLUMN mfg_shortage_log.id                  IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mfg_shortage_log.order_id            IS '生产订单ID';
COMMENT ON COLUMN mfg_shortage_log.order_bom_id        IS '生产订单 BOM 行ID';
COMMENT ON COLUMN mfg_shortage_log.order_bill_no       IS '生产订单编号';
COMMENT ON COLUMN mfg_shortage_log.item_id             IS '缺料物料ID';
COMMENT ON COLUMN mfg_shortage_log.warehouse_id        IS '仓库ID';
COMMENT ON COLUMN mfg_shortage_log.plan_track_no       IS '计划跟踪号';
COMMENT ON COLUMN mfg_shortage_log.required_qty        IS '需求量';
COMMENT ON COLUMN mfg_shortage_log.available_qty       IS '可用库存量';
COMMENT ON COLUMN mfg_shortage_log.in_transit_qty      IS '在途量';
COMMENT ON COLUMN mfg_shortage_log.shortage_qty        IS '缺料数量';
COMMENT ON COLUMN mfg_shortage_log.pr_qty              IS '已转采购申请数量';
COMMENT ON COLUMN mfg_shortage_log.action_taken        IS '处理动作：notify通知 / trigger_pr转采购申请 / sub_mo自制补产 等';
COMMENT ON COLUMN mfg_shortage_log.pr_id               IS '采购申请ID';
COMMENT ON COLUMN mfg_shortage_log.pr_bill_no          IS '采购申请编号';
COMMENT ON COLUMN mfg_shortage_log.est_amount          IS '预计采购金额（未税）';
COMMENT ON COLUMN mfg_shortage_log.est_amount_with_tax IS '预计采购金额（含税）';
COMMENT ON COLUMN mfg_shortage_log.notified            IS '是否已通知';
COMMENT ON COLUMN mfg_shortage_log.resolved            IS '是否已解决';
COMMENT ON COLUMN mfg_shortage_log.resolved_at         IS '解决时间';
COMMENT ON COLUMN mfg_shortage_log.remark              IS '备注';
COMMENT ON COLUMN mfg_shortage_log.created_at          IS '创建时间';
COMMENT ON COLUMN mfg_shortage_log.updated_at          IS '更新时间';

CREATE INDEX IF NOT EXISTS idx_mfg_shortage_order ON mfg_shortage_log (order_id, resolved);
CREATE INDEX IF NOT EXISTS idx_mfg_shortage_item ON mfg_shortage_log (item_id, resolved);

-- ============================================================================
-- WP-17：生产领料、生产退料、生产入库、工单结案成本差异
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
    total_qty                  NUMERIC(20,6) NOT NULL DEFAULT 0,
    total_cost_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_tax_amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_cost_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
    remark                     TEXT NOT NULL DEFAULT '',
    version           INT NOT NULL DEFAULT 1,
    approved_by       UUID,
    approved_at       TIMESTAMPTZ,
    created_by        UUID,
    updated_by        UUID,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);

-- mfg_pick 字段备注
COMMENT ON COLUMN mfg_pick.id                IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mfg_pick.bill_no           IS '生产领料单号';
COMMENT ON COLUMN mfg_pick.bill_date         IS '单据日期';
COMMENT ON COLUMN mfg_pick.order_id          IS '生产订单ID';
COMMENT ON COLUMN mfg_pick.order_bill_no     IS '生产订单编号';
COMMENT ON COLUMN mfg_pick.warehouse_id      IS '发料仓库ID';
COMMENT ON COLUMN mfg_pick.pick_type         IS '领料类型：kit齐套领料 / additional补料 等';
COMMENT ON COLUMN mfg_pick.kit_qty           IS '齐套领料对应产出数量';
COMMENT ON COLUMN mfg_pick.is_over_pick      IS '是否超领';
COMMENT ON COLUMN mfg_pick.over_reason       IS '超领原因';
COMMENT ON COLUMN mfg_pick.plan_track_no     IS '计划跟踪号';
COMMENT ON COLUMN mfg_pick.source_channel    IS '来源渠道：manual手工 / push推送 / import导入 / mcp MCP / system系统';
COMMENT ON COLUMN mfg_pick.doc_status        IS '单据状态';
COMMENT ON COLUMN mfg_pick.post_seq          IS '过账序号';
COMMENT ON COLUMN mfg_pick.total_qty                  IS '总数量';
COMMENT ON COLUMN mfg_pick.total_cost_amount          IS '总成本金额（未税）';
COMMENT ON COLUMN mfg_pick.total_tax_amount           IS '总税额';
COMMENT ON COLUMN mfg_pick.total_cost_amount_with_tax IS '总成本金额（含税）';
COMMENT ON COLUMN mfg_pick.remark                     IS '备注';
COMMENT ON COLUMN mfg_pick.version           IS '乐观锁版本号';
COMMENT ON COLUMN mfg_pick.approved_by       IS '审核人用户ID';
COMMENT ON COLUMN mfg_pick.approved_at       IS '审核时间';
COMMENT ON COLUMN mfg_pick.created_by        IS '创建人用户ID';
COMMENT ON COLUMN mfg_pick.updated_by        IS '更新人用户ID';
COMMENT ON COLUMN mfg_pick.created_at        IS '创建时间';
COMMENT ON COLUMN mfg_pick.updated_at        IS '更新时间';
COMMENT ON COLUMN mfg_pick.deleted_at        IS '软删除时间，为空表示未删除';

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
    batch_no                 VARCHAR(64) NOT NULL DEFAULT '',
    serial_pool_id           UUID,
    serial_count             INT NOT NULL DEFAULT 0,
    cost_unit_price          NUMERIC(20,6) NOT NULL DEFAULT 0,
    cost_amount              NUMERIC(20,2) NOT NULL DEFAULT 0,
    tax_rate                 NUMERIC(8,4) NOT NULL DEFAULT 0,
    cost_unit_price_with_tax NUMERIC(20,6) NOT NULL DEFAULT 0,
    tax_amount               NUMERIC(20,2) NOT NULL DEFAULT 0,
    cost_amount_with_tax     NUMERIC(20,2) NOT NULL DEFAULT 0,
    remark                   TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- mfg_pick_item 字段备注
COMMENT ON COLUMN mfg_pick_item.id              IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mfg_pick_item.pick_id         IS '领料单ID';
COMMENT ON COLUMN mfg_pick_item.line_no         IS '行号';
COMMENT ON COLUMN mfg_pick_item.order_id        IS '生产订单ID';
COMMENT ON COLUMN mfg_pick_item.order_bom_id    IS '生产订单 BOM 行ID';
COMMENT ON COLUMN mfg_pick_item.item_id         IS '物料ID';
COMMENT ON COLUMN mfg_pick_item.unit_id         IS '计量单位ID';
COMMENT ON COLUMN mfg_pick_item.qty             IS '数量';
COMMENT ON COLUMN mfg_pick_item.base_qty        IS '基本单位数量';
COMMENT ON COLUMN mfg_pick_item.over_qty        IS '超领数量';
COMMENT ON COLUMN mfg_pick_item.warehouse_id    IS '仓库ID';
COMMENT ON COLUMN mfg_pick_item.location_id     IS '库位ID';
COMMENT ON COLUMN mfg_pick_item.batch_no        IS '批次号';
COMMENT ON COLUMN mfg_pick_item.serial_pool_id           IS '序列号池ID';
COMMENT ON COLUMN mfg_pick_item.serial_count             IS '序列号数量';
COMMENT ON COLUMN mfg_pick_item.cost_unit_price          IS '成本单价（未税）';
COMMENT ON COLUMN mfg_pick_item.cost_amount              IS '成本金额（未税）';
COMMENT ON COLUMN mfg_pick_item.tax_rate                 IS '税率';
COMMENT ON COLUMN mfg_pick_item.cost_unit_price_with_tax IS '成本单价（含税）';
COMMENT ON COLUMN mfg_pick_item.tax_amount               IS '税额';
COMMENT ON COLUMN mfg_pick_item.cost_amount_with_tax     IS '成本金额（含税）';
COMMENT ON COLUMN mfg_pick_item.remark                   IS '备注';
COMMENT ON COLUMN mfg_pick_item.created_at      IS '创建时间';
COMMENT ON COLUMN mfg_pick_item.updated_at      IS '更新时间';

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
    total_qty                  NUMERIC(20,6) NOT NULL DEFAULT 0,
    total_cost_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_tax_amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_cost_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
    remark                     TEXT NOT NULL DEFAULT '',
    version           INT NOT NULL DEFAULT 1,
    approved_by       UUID,
    approved_at       TIMESTAMPTZ,
    created_by        UUID,
    updated_by        UUID,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);

-- mfg_return 字段备注
COMMENT ON COLUMN mfg_return.id                IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mfg_return.bill_no           IS '生产退料单号';
COMMENT ON COLUMN mfg_return.bill_date         IS '单据日期';
COMMENT ON COLUMN mfg_return.order_id          IS '生产订单ID';
COMMENT ON COLUMN mfg_return.order_bill_no     IS '生产订单编号';
COMMENT ON COLUMN mfg_return.warehouse_id      IS '退料仓库ID';
COMMENT ON COLUMN mfg_return.return_type       IS '退料类型：surplus余料退回 / scrap不良退回 等';
COMMENT ON COLUMN mfg_return.return_reason     IS '退料原因';
COMMENT ON COLUMN mfg_return.plan_track_no     IS '计划跟踪号';
COMMENT ON COLUMN mfg_return.source_channel    IS '来源渠道：manual手工 / push推送 / import导入 / mcp MCP / system系统';
COMMENT ON COLUMN mfg_return.doc_status        IS '单据状态';
COMMENT ON COLUMN mfg_return.post_seq          IS '过账序号';
COMMENT ON COLUMN mfg_return.total_qty                  IS '总数量';
COMMENT ON COLUMN mfg_return.total_cost_amount          IS '总成本金额（未税）';
COMMENT ON COLUMN mfg_return.total_tax_amount           IS '总税额';
COMMENT ON COLUMN mfg_return.total_cost_amount_with_tax IS '总成本金额（含税）';
COMMENT ON COLUMN mfg_return.remark                     IS '备注';
COMMENT ON COLUMN mfg_return.version           IS '乐观锁版本号';
COMMENT ON COLUMN mfg_return.approved_by       IS '审核人用户ID';
COMMENT ON COLUMN mfg_return.approved_at       IS '审核时间';
COMMENT ON COLUMN mfg_return.created_by        IS '创建人用户ID';
COMMENT ON COLUMN mfg_return.updated_by        IS '更新人用户ID';
COMMENT ON COLUMN mfg_return.created_at        IS '创建时间';
COMMENT ON COLUMN mfg_return.updated_at        IS '更新时间';
COMMENT ON COLUMN mfg_return.deleted_at        IS '软删除时间，为空表示未删除';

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
    batch_no                 VARCHAR(64) NOT NULL DEFAULT '',
    serial_pool_id           UUID,
    serial_count             INT NOT NULL DEFAULT 0,
    cost_unit_price          NUMERIC(20,6) NOT NULL DEFAULT 0,
    cost_amount              NUMERIC(20,2) NOT NULL DEFAULT 0,
    tax_rate                 NUMERIC(8,4) NOT NULL DEFAULT 0,
    cost_unit_price_with_tax NUMERIC(20,6) NOT NULL DEFAULT 0,
    tax_amount               NUMERIC(20,2) NOT NULL DEFAULT 0,
    cost_amount_with_tax     NUMERIC(20,2) NOT NULL DEFAULT 0,
    remark                   TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- mfg_return_item 字段备注
COMMENT ON COLUMN mfg_return_item.id              IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mfg_return_item.return_id       IS '退料单ID';
COMMENT ON COLUMN mfg_return_item.line_no         IS '行号';
COMMENT ON COLUMN mfg_return_item.order_id        IS '生产订单ID';
COMMENT ON COLUMN mfg_return_item.order_bom_id    IS '生产订单 BOM 行ID';
COMMENT ON COLUMN mfg_return_item.item_id         IS '物料ID';
COMMENT ON COLUMN mfg_return_item.unit_id         IS '计量单位ID';
COMMENT ON COLUMN mfg_return_item.qty             IS '数量';
COMMENT ON COLUMN mfg_return_item.base_qty        IS '基本单位数量';
COMMENT ON COLUMN mfg_return_item.warehouse_id    IS '仓库ID';
COMMENT ON COLUMN mfg_return_item.location_id     IS '库位ID';
COMMENT ON COLUMN mfg_return_item.batch_no        IS '批次号';
COMMENT ON COLUMN mfg_return_item.serial_pool_id           IS '序列号池ID';
COMMENT ON COLUMN mfg_return_item.serial_count             IS '序列号数量';
COMMENT ON COLUMN mfg_return_item.cost_unit_price          IS '成本单价（未税）';
COMMENT ON COLUMN mfg_return_item.cost_amount              IS '成本金额（未税）';
COMMENT ON COLUMN mfg_return_item.tax_rate                 IS '税率';
COMMENT ON COLUMN mfg_return_item.cost_unit_price_with_tax IS '成本单价（含税）';
COMMENT ON COLUMN mfg_return_item.tax_amount               IS '税额';
COMMENT ON COLUMN mfg_return_item.cost_amount_with_tax     IS '成本金额（含税）';
COMMENT ON COLUMN mfg_return_item.remark                   IS '备注';
COMMENT ON COLUMN mfg_return_item.created_at               IS '创建时间';
COMMENT ON COLUMN mfg_return_item.updated_at               IS '更新时间';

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
    total_good_qty             NUMERIC(20,6) NOT NULL DEFAULT 0,
    total_scrap_qty            NUMERIC(20,6) NOT NULL DEFAULT 0,
    total_cost_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_tax_amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_cost_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
    remark                     TEXT NOT NULL DEFAULT '',
    version           INT NOT NULL DEFAULT 1,
    approved_by       UUID,
    approved_at       TIMESTAMPTZ,
    created_by        UUID,
    updated_by        UUID,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);

-- mfg_receipt 字段备注
COMMENT ON COLUMN mfg_receipt.id                IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mfg_receipt.bill_no           IS '完工入库单号';
COMMENT ON COLUMN mfg_receipt.bill_date         IS '单据日期';
COMMENT ON COLUMN mfg_receipt.order_id          IS '生产订单ID';
COMMENT ON COLUMN mfg_receipt.order_bill_no     IS '生产订单编号';
COMMENT ON COLUMN mfg_receipt.warehouse_id      IS '入库仓库ID';
COMMENT ON COLUMN mfg_receipt.plan_track_no     IS '计划跟踪号';
COMMENT ON COLUMN mfg_receipt.source_channel    IS '来源渠道：manual手工 / push推送 / import导入 / mcp MCP / system系统';
COMMENT ON COLUMN mfg_receipt.doc_status        IS '单据状态';
COMMENT ON COLUMN mfg_receipt.post_seq          IS '过账序号';
COMMENT ON COLUMN mfg_receipt.total_good_qty             IS '合格品入库总数量';
COMMENT ON COLUMN mfg_receipt.total_scrap_qty            IS '报废总数量';
COMMENT ON COLUMN mfg_receipt.total_cost_amount          IS '总成本金额（未税）';
COMMENT ON COLUMN mfg_receipt.total_tax_amount           IS '总税额';
COMMENT ON COLUMN mfg_receipt.total_cost_amount_with_tax IS '总成本金额（含税）';
COMMENT ON COLUMN mfg_receipt.remark                     IS '备注';
COMMENT ON COLUMN mfg_receipt.version           IS '乐观锁版本号';
COMMENT ON COLUMN mfg_receipt.approved_by       IS '审核人用户ID';
COMMENT ON COLUMN mfg_receipt.approved_at       IS '审核时间';
COMMENT ON COLUMN mfg_receipt.created_by        IS '创建人用户ID';
COMMENT ON COLUMN mfg_receipt.updated_by        IS '更新人用户ID';
COMMENT ON COLUMN mfg_receipt.created_at        IS '创建时间';
COMMENT ON COLUMN mfg_receipt.updated_at        IS '更新时间';
COMMENT ON COLUMN mfg_receipt.deleted_at        IS '软删除时间，为空表示未删除';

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
    batch_no                 VARCHAR(64) NOT NULL DEFAULT '',
    serial_pool_id           UUID,
    serial_count             INT NOT NULL DEFAULT 0,
    cost_unit_price          NUMERIC(20,6) NOT NULL DEFAULT 0,
    cost_amount              NUMERIC(20,2) NOT NULL DEFAULT 0,
    tax_rate                 NUMERIC(8,4) NOT NULL DEFAULT 0,
    cost_unit_price_with_tax NUMERIC(20,6) NOT NULL DEFAULT 0,
    tax_amount               NUMERIC(20,2) NOT NULL DEFAULT 0,
    cost_amount_with_tax     NUMERIC(20,2) NOT NULL DEFAULT 0,
    remark                   TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- mfg_receipt_item 字段备注
COMMENT ON COLUMN mfg_receipt_item.id              IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mfg_receipt_item.receipt_id      IS '完工入库单ID';
COMMENT ON COLUMN mfg_receipt_item.line_no         IS '行号';
COMMENT ON COLUMN mfg_receipt_item.order_id        IS '生产订单ID';
COMMENT ON COLUMN mfg_receipt_item.item_id         IS '物料ID';
COMMENT ON COLUMN mfg_receipt_item.unit_id         IS '计量单位ID';
COMMENT ON COLUMN mfg_receipt_item.good_qty        IS '合格品数量';
COMMENT ON COLUMN mfg_receipt_item.scrap_qty       IS '报废数量';
COMMENT ON COLUMN mfg_receipt_item.warehouse_id    IS '仓库ID';
COMMENT ON COLUMN mfg_receipt_item.location_id     IS '库位ID';
COMMENT ON COLUMN mfg_receipt_item.batch_no        IS '批次号';
COMMENT ON COLUMN mfg_receipt_item.serial_pool_id           IS '序列号池ID';
COMMENT ON COLUMN mfg_receipt_item.serial_count             IS '序列号数量';
COMMENT ON COLUMN mfg_receipt_item.cost_unit_price          IS '成本单价（未税）';
COMMENT ON COLUMN mfg_receipt_item.cost_amount              IS '成本金额（未税）';
COMMENT ON COLUMN mfg_receipt_item.tax_rate                 IS '税率';
COMMENT ON COLUMN mfg_receipt_item.cost_unit_price_with_tax IS '成本单价（含税）';
COMMENT ON COLUMN mfg_receipt_item.tax_amount               IS '税额';
COMMENT ON COLUMN mfg_receipt_item.cost_amount_with_tax     IS '成本金额（含税）';
COMMENT ON COLUMN mfg_receipt_item.remark                   IS '备注';
COMMENT ON COLUMN mfg_receipt_item.created_at      IS '创建时间';
COMMENT ON COLUMN mfg_receipt_item.updated_at      IS '更新时间';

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

-- mfg_order_change 字段备注
COMMENT ON COLUMN mfg_order_change.id                  IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mfg_order_change.bill_no             IS '生产变更单号';
COMMENT ON COLUMN mfg_order_change.bill_date           IS '单据日期';
COMMENT ON COLUMN mfg_order_change.order_id            IS '生产订单ID';
COMMENT ON COLUMN mfg_order_change.order_bill_no       IS '生产订单编号';
COMMENT ON COLUMN mfg_order_change.item_id             IS '产出物料ID';
COMMENT ON COLUMN mfg_order_change.change_seq          IS '变更序号';
COMMENT ON COLUMN mfg_order_change.change_reason       IS '变更原因';
COMMENT ON COLUMN mfg_order_change.doc_status          IS '单据状态';
COMMENT ON COLUMN mfg_order_change.old_plan_qty        IS '原计划数量';
COMMENT ON COLUMN mfg_order_change.new_plan_qty        IS '新计划数量';
COMMENT ON COLUMN mfg_order_change.completed_qty       IS '已完工数量';
COMMENT ON COLUMN mfg_order_change.old_plan_start_date IS '原计划开工日期';
COMMENT ON COLUMN mfg_order_change.new_plan_start_date IS '新计划开工日期';
COMMENT ON COLUMN mfg_order_change.old_plan_end_date   IS '原计划完工日期';
COMMENT ON COLUMN mfg_order_change.new_plan_end_date   IS '新计划完工日期';
COMMENT ON COLUMN mfg_order_change.remark              IS '备注';
COMMENT ON COLUMN mfg_order_change.version             IS '乐观锁版本号';
COMMENT ON COLUMN mfg_order_change.approved_by         IS '审核人用户ID';
COMMENT ON COLUMN mfg_order_change.approved_at         IS '审核时间';
COMMENT ON COLUMN mfg_order_change.created_by          IS '创建人用户ID';
COMMENT ON COLUMN mfg_order_change.updated_by          IS '更新人用户ID';
COMMENT ON COLUMN mfg_order_change.created_at          IS '创建时间';
COMMENT ON COLUMN mfg_order_change.updated_at          IS '更新时间';
COMMENT ON COLUMN mfg_order_change.deleted_at          IS '软删除时间，为空表示未删除';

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

-- mfg_order_change_item 字段备注
COMMENT ON COLUMN mfg_order_change_item.id               IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mfg_order_change_item.change_id        IS '生产变更单ID';
COMMENT ON COLUMN mfg_order_change_item.line_no          IS '行号';
COMMENT ON COLUMN mfg_order_change_item.change_type      IS '变更类型：modify修改 / add新增 / cancel取消';
COMMENT ON COLUMN mfg_order_change_item.order_bom_id     IS '生产订单 BOM 行ID';
COMMENT ON COLUMN mfg_order_change_item.child_item_id    IS '子件物料ID';
COMMENT ON COLUMN mfg_order_change_item.unit_id          IS '计量单位ID';
COMMENT ON COLUMN mfg_order_change_item.old_required_qty IS '原需求量';
COMMENT ON COLUMN mfg_order_change_item.new_required_qty IS '新需求量';
COMMENT ON COLUMN mfg_order_change_item.issued_qty       IS '已领料数量';
COMMENT ON COLUMN mfg_order_change_item.old_issue_wh_id  IS '原发料仓库ID';
COMMENT ON COLUMN mfg_order_change_item.new_issue_wh_id  IS '新发料仓库ID';
COMMENT ON COLUMN mfg_order_change_item.remark           IS '备注';

CREATE INDEX IF NOT EXISTS idx_mfg_order_change_item_head ON mfg_order_change_item (change_id, line_no);

-- 存量库幂等清理：单据序列号统一收敛至 inv_bill_serial，移除明细表冗余 serial_nos 列
ALTER TABLE mfg_pick_item DROP COLUMN IF EXISTS serial_nos;
ALTER TABLE mfg_return_item DROP COLUMN IF EXISTS serial_nos;
ALTER TABLE mfg_receipt_item DROP COLUMN IF EXISTS serial_nos;

-- ============================================================================
-- MES 工单下推接口配置与调用日志
-- ============================================================================

CREATE TABLE IF NOT EXISTS mfg_mes_config (
    id              UUID PRIMARY KEY,
    name            VARCHAR(128) NOT NULL DEFAULT '默认MES接口',
    endpoint_url    VARCHAR(512) NOT NULL DEFAULT '',
    http_method     VARCHAR(16)  NOT NULL DEFAULT 'POST',
    auth_type       VARCHAR(24)  NOT NULL DEFAULT 'none',
    auth_header     VARCHAR(128) NOT NULL DEFAULT 'Authorization',
    auth_token      TEXT         NOT NULL DEFAULT '',
    auth_username   VARCHAR(128) NOT NULL DEFAULT '',
    custom_headers  JSONB        NOT NULL DEFAULT '{}'::jsonb,
    timeout_seconds INT          NOT NULL DEFAULT 15,
    enabled         BOOLEAN      NOT NULL DEFAULT TRUE,
    remark          TEXT         NOT NULL DEFAULT '',
    created_by      UUID,
    updated_by      UUID,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);

-- mfg_mes_config 字段备注
COMMENT ON COLUMN mfg_mes_config.id              IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mfg_mes_config.name            IS 'MES接口名称';
COMMENT ON COLUMN mfg_mes_config.endpoint_url    IS 'MES工单推送接口URL（http/https）';
COMMENT ON COLUMN mfg_mes_config.http_method     IS 'HTTP请求方法：POST / PUT';
COMMENT ON COLUMN mfg_mes_config.auth_type       IS '认证方式：none无认证 / bearer Bearer令牌 / basic Basic认证 / api_key API密钥';
COMMENT ON COLUMN mfg_mes_config.auth_header     IS 'API Key认证请求头名称（默认Authorization）';
COMMENT ON COLUMN mfg_mes_config.auth_token      IS '认证令牌/密码/API密钥';
COMMENT ON COLUMN mfg_mes_config.auth_username   IS 'Basic认证用户名';
COMMENT ON COLUMN mfg_mes_config.custom_headers  IS '自定义HTTP请求头（JSON键值对象）';
COMMENT ON COLUMN mfg_mes_config.timeout_seconds IS 'HTTP请求超时时间（秒，范围1~120）';
COMMENT ON COLUMN mfg_mes_config.enabled         IS '是否启用该MES接口配置';
COMMENT ON COLUMN mfg_mes_config.remark          IS '备注说明';
COMMENT ON COLUMN mfg_mes_config.created_by      IS '创建人用户ID';
COMMENT ON COLUMN mfg_mes_config.updated_by      IS '更新人用户ID';
COMMENT ON COLUMN mfg_mes_config.created_at      IS '创建时间';
COMMENT ON COLUMN mfg_mes_config.updated_at      IS '更新时间';
COMMENT ON COLUMN mfg_mes_config.deleted_at      IS '软删除时间，为空表示未删除';

CREATE TABLE IF NOT EXISTS mfg_mes_push_log (
    id              UUID PRIMARY KEY,
    order_id        UUID          NOT NULL,
    order_bill_no   VARCHAR(64)   NOT NULL DEFAULT '',
    item_id         UUID          NOT NULL,
    item_code       VARCHAR(64)   NOT NULL DEFAULT '',
    item_name       VARCHAR(255)  NOT NULL DEFAULT '',
    plan_qty        NUMERIC(20,6) NOT NULL DEFAULT 0,
    endpoint_url    VARCHAR(512)  NOT NULL DEFAULT '',
    http_method     VARCHAR(16)   NOT NULL DEFAULT 'POST',
    request_payload TEXT          NOT NULL DEFAULT '',
    response_status INT           NOT NULL DEFAULT 0,
    response_body   TEXT          NOT NULL DEFAULT '',
    status          VARCHAR(16)   NOT NULL DEFAULT 'failed',
    error_message   TEXT          NOT NULL DEFAULT '',
    duration_ms     BIGINT        NOT NULL DEFAULT 0,
    pushed_by       UUID,
    pushed_at       TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    created_at      TIMESTAMPTZ   NOT NULL DEFAULT NOW()
);

-- mfg_mes_push_log 字段备注
COMMENT ON COLUMN mfg_mes_push_log.id              IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mfg_mes_push_log.order_id        IS '生产订单ID';
COMMENT ON COLUMN mfg_mes_push_log.order_bill_no   IS '生产订单号快照';
COMMENT ON COLUMN mfg_mes_push_log.item_id         IS '产成品物料ID';
COMMENT ON COLUMN mfg_mes_push_log.item_code       IS '产成品编码快照';
COMMENT ON COLUMN mfg_mes_push_log.item_name       IS '产成品名称快照';
COMMENT ON COLUMN mfg_mes_push_log.plan_qty        IS '计划生产数量快照';
COMMENT ON COLUMN mfg_mes_push_log.endpoint_url    IS '实际调用的MES接口URL';
COMMENT ON COLUMN mfg_mes_push_log.http_method     IS '实际HTTP请求方法：POST / PUT';
COMMENT ON COLUMN mfg_mes_push_log.request_payload IS '推送至MES的JSON请求报文';
COMMENT ON COLUMN mfg_mes_push_log.response_status IS 'MES返回的HTTP状态码（0表示网络或超时异常）';
COMMENT ON COLUMN mfg_mes_push_log.response_body   IS 'MES响应报文内容（超长截断保护）';
COMMENT ON COLUMN mfg_mes_push_log.status          IS '推送结果状态：success成功 / failed失败';
COMMENT ON COLUMN mfg_mes_push_log.error_message   IS '失败原因或网络错误信息';
COMMENT ON COLUMN mfg_mes_push_log.duration_ms     IS '接口调用耗时（毫秒）';
COMMENT ON COLUMN mfg_mes_push_log.pushed_by       IS '推送操作人用户ID';
COMMENT ON COLUMN mfg_mes_push_log.pushed_at       IS '推送执行时间';
COMMENT ON COLUMN mfg_mes_push_log.created_at      IS '记录创建时间';

CREATE INDEX IF NOT EXISTS idx_mfg_mes_push_log_order ON mfg_mes_push_log (order_id, pushed_at DESC);
CREATE INDEX IF NOT EXISTS idx_mfg_mes_push_log_status ON mfg_mes_push_log (status, pushed_at DESC);

