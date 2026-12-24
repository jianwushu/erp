-- ============================================================================
-- sal 销售管理模块 DDL（PostgreSQL，租户无感：严禁包含 tenant_id 列）
-- 覆盖：商机、销售计划、销售价目表、销售报价、销售订单、销售出库、发运、销售退货
-- ============================================================================

-- 1. 销售价目表主表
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
    replaced_from_id UUID NULL,
    wf_instance_id UUID NULL,
    created_by     UUID NULL,
    updated_by     UUID NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at     TIMESTAMPTZ NULL
);

-- sal_price_list 字段备注
COMMENT ON COLUMN sal_price_list.id               IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sal_price_list.bill_no          IS '价目表编号';
COMMENT ON COLUMN sal_price_list.name             IS '价目表名称';
COMMENT ON COLUMN sal_price_list.customer_id      IS '客户ID（为空表示通用价目表）';
COMMENT ON COLUMN sal_price_list.price_level      IS '价格级别';
COMMENT ON COLUMN sal_price_list.currency_code    IS '币种编码';
COMMENT ON COLUMN sal_price_list.tax_included     IS '是否含税';
COMMENT ON COLUMN sal_price_list.effective_from   IS '生效日期';
COMMENT ON COLUMN sal_price_list.effective_to     IS '失效日期';
COMMENT ON COLUMN sal_price_list.doc_status       IS '单据状态：draft草稿 / pending审批中 / rejected已驳回 / approved已审核 / voided已作废';
COMMENT ON COLUMN sal_price_list.remark           IS '备注';
COMMENT ON COLUMN sal_price_list.version          IS '乐观锁版本号';
COMMENT ON COLUMN sal_price_list.approved_by      IS '审核人用户ID';
COMMENT ON COLUMN sal_price_list.approved_at      IS '审核时间';
COMMENT ON COLUMN sal_price_list.closed           IS '是否已关闭';
COMMENT ON COLUMN sal_price_list.closed_by        IS '关闭人用户ID';
COMMENT ON COLUMN sal_price_list.closed_at        IS '关闭时间';
COMMENT ON COLUMN sal_price_list.close_reason     IS '关闭原因';
COMMENT ON COLUMN sal_price_list.replaced_from_id IS '被替换的原价目表ID';
COMMENT ON COLUMN sal_price_list.wf_instance_id   IS '审批流程实例ID';
COMMENT ON COLUMN sal_price_list.created_by       IS '创建人用户ID';
COMMENT ON COLUMN sal_price_list.updated_by       IS '更新人用户ID';
COMMENT ON COLUMN sal_price_list.created_at       IS '创建时间';
COMMENT ON COLUMN sal_price_list.updated_at       IS '更新时间';
COMMENT ON COLUMN sal_price_list.deleted_at       IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_price_list_no ON sal_price_list (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_sal_price_list_cust ON sal_price_list (customer_id, price_level, doc_status) WHERE deleted_at IS NULL;

-- 2. 销售价目表明细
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
    closed               BOOLEAN NOT NULL DEFAULT FALSE,
    remark               TEXT NOT NULL DEFAULT '',
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- sal_price_list_item 字段备注
COMMENT ON COLUMN sal_price_list_item.id                   IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sal_price_list_item.price_list_id        IS '价目表ID';
COMMENT ON COLUMN sal_price_list_item.line_no              IS '行号';
COMMENT ON COLUMN sal_price_list_item.item_id              IS '物料ID';
COMMENT ON COLUMN sal_price_list_item.unit_id              IS '计量单位ID';
COMMENT ON COLUMN sal_price_list_item.min_qty              IS '最小起订量';
COMMENT ON COLUMN sal_price_list_item.price                IS '单价（未税）';
COMMENT ON COLUMN sal_price_list_item.tax_rate             IS '税率';
COMMENT ON COLUMN sal_price_list_item.price_with_tax       IS '含税单价';
COMMENT ON COLUMN sal_price_list_item.floor_price          IS '最低限价（未税）';
COMMENT ON COLUMN sal_price_list_item.floor_price_with_tax IS '最低限价（含税）';
COMMENT ON COLUMN sal_price_list_item.closed               IS '是否已停用';
COMMENT ON COLUMN sal_price_list_item.remark               IS '备注';
COMMENT ON COLUMN sal_price_list_item.created_at           IS '创建时间';
COMMENT ON COLUMN sal_price_list_item.updated_at           IS '更新时间';

CREATE INDEX IF NOT EXISTS ix_sal_price_list_item_hdr ON sal_price_list_item (price_list_id);
CREATE INDEX IF NOT EXISTS ix_sal_price_list_item_item ON sal_price_list_item (item_id);


-- 7. 销售报价单主表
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

-- sal_quotation 字段备注
COMMENT ON COLUMN sal_quotation.id                    IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sal_quotation.bill_no               IS '报价单号';
COMMENT ON COLUMN sal_quotation.bill_date             IS '单据日期';
COMMENT ON COLUMN sal_quotation.customer_id           IS '客户ID';
COMMENT ON COLUMN sal_quotation.owner_id              IS '业务员用户ID';
COMMENT ON COLUMN sal_quotation.dept_id               IS '销售部门ID';
COMMENT ON COLUMN sal_quotation.source_opp_id         IS '来源商机ID';
COMMENT ON COLUMN sal_quotation.quote_version         IS '报价版本号';
COMMENT ON COLUMN sal_quotation.valid_from            IS '有效期起';
COMMENT ON COLUMN sal_quotation.valid_to              IS '有效期止';
COMMENT ON COLUMN sal_quotation.currency_code         IS '币种编码';
COMMENT ON COLUMN sal_quotation.exchange_rate         IS '汇率';
COMMENT ON COLUMN sal_quotation.tax_included          IS '是否含税';
COMMENT ON COLUMN sal_quotation.payment_term_id       IS '结算条件ID';
COMMENT ON COLUMN sal_quotation.below_floor_price     IS '是否低于最低限价';
COMMENT ON COLUMN sal_quotation.low_margin            IS '是否低毛利';
COMMENT ON COLUMN sal_quotation.source_channel        IS '来源渠道';
COMMENT ON COLUMN sal_quotation.doc_status            IS '单据状态';
COMMENT ON COLUMN sal_quotation.exec_status           IS '执行状态';
COMMENT ON COLUMN sal_quotation.closed                IS '是否已关闭';
COMMENT ON COLUMN sal_quotation.closed_by             IS '关闭人用户ID';
COMMENT ON COLUMN sal_quotation.closed_at             IS '关闭时间';
COMMENT ON COLUMN sal_quotation.close_reason          IS '关闭原因';
COMMENT ON COLUMN sal_quotation.total_qty             IS '总数量';
COMMENT ON COLUMN sal_quotation.total_amount          IS '总金额（未税）';
COMMENT ON COLUMN sal_quotation.total_tax_amount      IS '总税额';
COMMENT ON COLUMN sal_quotation.total_amount_with_tax IS '总金额（含税）';
COMMENT ON COLUMN sal_quotation.base_amount           IS '本位币金额（未税）';
COMMENT ON COLUMN sal_quotation.base_amount_with_tax  IS '本位币金额（含税）';
COMMENT ON COLUMN sal_quotation.est_cost              IS '预计成本';
COMMENT ON COLUMN sal_quotation.est_profit            IS '预计毛利';
COMMENT ON COLUMN sal_quotation.est_margin_rate       IS '预计毛利率';
COMMENT ON COLUMN sal_quotation.remark                IS '备注';
COMMENT ON COLUMN sal_quotation.version               IS '乐观锁版本号';
COMMENT ON COLUMN sal_quotation.wf_instance_id        IS '审批流程实例ID';
COMMENT ON COLUMN sal_quotation.approved_by           IS '审核人用户ID';
COMMENT ON COLUMN sal_quotation.approved_at           IS '审核时间';
COMMENT ON COLUMN sal_quotation.created_by            IS '创建人用户ID';
COMMENT ON COLUMN sal_quotation.updated_by            IS '更新人用户ID';
COMMENT ON COLUMN sal_quotation.created_at            IS '创建时间';
COMMENT ON COLUMN sal_quotation.updated_at            IS '更新时间';
COMMENT ON COLUMN sal_quotation.deleted_at            IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_quotation_no ON sal_quotation (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_sal_quotation_cust ON sal_quotation (customer_id, doc_status) WHERE deleted_at IS NULL;

-- 8. 销售报价单明细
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

-- sal_quotation_item 字段备注
COMMENT ON COLUMN sal_quotation_item.id                   IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sal_quotation_item.quotation_id         IS '报价单ID';
COMMENT ON COLUMN sal_quotation_item.line_no              IS '行号';
COMMENT ON COLUMN sal_quotation_item.item_id              IS '物料ID';
COMMENT ON COLUMN sal_quotation_item.unit_id              IS '计量单位ID';
COMMENT ON COLUMN sal_quotation_item.qty                  IS '报价数量';
COMMENT ON COLUMN sal_quotation_item.base_qty             IS '基本单位数量';
COMMENT ON COLUMN sal_quotation_item.linked_qty           IS '已关联下游数量';
COMMENT ON COLUMN sal_quotation_item.executed_qty         IS '已执行数量';
COMMENT ON COLUMN sal_quotation_item.price                IS '单价（未税）';
COMMENT ON COLUMN sal_quotation_item.tax_rate             IS '税率';
COMMENT ON COLUMN sal_quotation_item.price_with_tax       IS '含税单价';
COMMENT ON COLUMN sal_quotation_item.discount_rate        IS '折扣率';
COMMENT ON COLUMN sal_quotation_item.amount               IS '金额（未税）';
COMMENT ON COLUMN sal_quotation_item.tax_amount           IS '税额';
COMMENT ON COLUMN sal_quotation_item.amount_with_tax      IS '金额（含税）';
COMMENT ON COLUMN sal_quotation_item.base_amount          IS '本位币金额（未税）';
COMMENT ON COLUMN sal_quotation_item.base_amount_with_tax IS '本位币金额（含税）';
COMMENT ON COLUMN sal_quotation_item.price_source         IS '价格来源';
COMMENT ON COLUMN sal_quotation_item.floor_price          IS '最低限价（未税）';
COMMENT ON COLUMN sal_quotation_item.below_floor          IS '是否低于最低限价';
COMMENT ON COLUMN sal_quotation_item.delivery_date        IS '交货日期';
COMMENT ON COLUMN sal_quotation_item.src_type             IS '来源单据类型';
COMMENT ON COLUMN sal_quotation_item.src_id               IS '来源单据ID';
COMMENT ON COLUMN sal_quotation_item.src_line_id          IS '来源单据行ID';
COMMENT ON COLUMN sal_quotation_item.closed               IS '是否已关闭';
COMMENT ON COLUMN sal_quotation_item.remark               IS '备注';
COMMENT ON COLUMN sal_quotation_item.created_at           IS '创建时间';
COMMENT ON COLUMN sal_quotation_item.updated_at           IS '更新时间';

CREATE INDEX IF NOT EXISTS ix_sal_quotation_item_hdr ON sal_quotation_item (quotation_id);
CREATE INDEX IF NOT EXISTS ix_sal_quotation_item_item ON sal_quotation_item (item_id);

-- 9. 销售订单主表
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

-- sal_order 字段备注
COMMENT ON COLUMN sal_order.id                             IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sal_order.bill_no                        IS '销售订单号';
COMMENT ON COLUMN sal_order.bill_date                      IS '单据日期';
COMMENT ON COLUMN sal_order.customer_id                    IS '客户ID';
COMMENT ON COLUMN sal_order.owner_id                       IS '业务员用户ID';
COMMENT ON COLUMN sal_order.dept_id                        IS '销售部门ID';
COMMENT ON COLUMN sal_order.warehouse_id                   IS '默认发货仓库ID';
COMMENT ON COLUMN sal_order.currency_code                  IS '币种编码';
COMMENT ON COLUMN sal_order.exchange_rate                  IS '汇率';
COMMENT ON COLUMN sal_order.tax_included                   IS '是否含税';
COMMENT ON COLUMN sal_order.payment_term_id                IS '结算条件ID';
COMMENT ON COLUMN sal_order.expected_date                  IS '预计交货日期';
COMMENT ON COLUMN sal_order.source_quote_id                IS '来源报价单ID';
COMMENT ON COLUMN sal_order.source_opp_id                  IS '来源商机ID';
COMMENT ON COLUMN sal_order.plan_track_no                  IS '计划跟踪号（MTO）';
COMMENT ON COLUMN sal_order.credit_exceeded                IS '是否超信用额度';
COMMENT ON COLUMN sal_order.credit_warning                 IS '信用预警说明';
COMMENT ON COLUMN sal_order.below_floor_price              IS '是否低于最低限价';
COMMENT ON COLUMN sal_order.low_margin                     IS '是否低毛利';
COMMENT ON COLUMN sal_order.reserved                       IS '是否已预留库存';
COMMENT ON COLUMN sal_order.source_channel                 IS '来源渠道';
COMMENT ON COLUMN sal_order.doc_status                     IS '单据状态';
COMMENT ON COLUMN sal_order.exec_status                    IS '执行状态';
COMMENT ON COLUMN sal_order.closed                         IS '是否已关闭';
COMMENT ON COLUMN sal_order.closed_by                      IS '关闭人用户ID';
COMMENT ON COLUMN sal_order.closed_at                      IS '关闭时间';
COMMENT ON COLUMN sal_order.close_reason                   IS '关闭原因';
COMMENT ON COLUMN sal_order.total_qty                      IS '总数量';
COMMENT ON COLUMN sal_order.total_amount                   IS '总金额（未税）';
COMMENT ON COLUMN sal_order.total_tax_amount               IS '总税额';
COMMENT ON COLUMN sal_order.total_amount_with_tax          IS '总金额（含税）';
COMMENT ON COLUMN sal_order.base_amount                    IS '本位币金额（未税）';
COMMENT ON COLUMN sal_order.base_amount_with_tax           IS '本位币金额（含税）';
COMMENT ON COLUMN sal_order.est_revenue                    IS '预计收入（未税）';
COMMENT ON COLUMN sal_order.est_cost                       IS '预计成本';
COMMENT ON COLUMN sal_order.est_profit                     IS '预计毛利';
COMMENT ON COLUMN sal_order.est_margin_rate                IS '预计毛利率';
COMMENT ON COLUMN sal_order.actual_out_revenue             IS '实际出库收入（未税）';
COMMENT ON COLUMN sal_order.actual_out_revenue_with_tax    IS '实际出库收入（含税）';
COMMENT ON COLUMN sal_order.actual_out_cost                IS '实际出库成本';
COMMENT ON COLUMN sal_order.actual_return_revenue          IS '实际退货冲减收入（未税）';
COMMENT ON COLUMN sal_order.actual_return_revenue_with_tax IS '实际退货冲减收入（含税）';
COMMENT ON COLUMN sal_order.actual_return_cost             IS '实际退货成本';
COMMENT ON COLUMN sal_order.remark                         IS '备注';
COMMENT ON COLUMN sal_order.version                        IS '乐观锁版本号';
COMMENT ON COLUMN sal_order.wf_instance_id                 IS '审批流程实例ID';
COMMENT ON COLUMN sal_order.approved_by                    IS '审核人用户ID';
COMMENT ON COLUMN sal_order.approved_at                    IS '审核时间';
COMMENT ON COLUMN sal_order.created_by                     IS '创建人用户ID';
COMMENT ON COLUMN sal_order.updated_by                     IS '更新人用户ID';
COMMENT ON COLUMN sal_order.created_at                     IS '创建时间';
COMMENT ON COLUMN sal_order.updated_at                     IS '更新时间';
COMMENT ON COLUMN sal_order.deleted_at                     IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_order_no ON sal_order (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_sal_order_cust ON sal_order (customer_id, doc_status, exec_status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_sal_order_date ON sal_order (bill_date DESC) WHERE deleted_at IS NULL;

-- 10. 销售订单明细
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

-- sal_order_item 字段备注
COMMENT ON COLUMN sal_order_item.id                   IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sal_order_item.order_id             IS '销售订单ID';
COMMENT ON COLUMN sal_order_item.line_no              IS '行号';
COMMENT ON COLUMN sal_order_item.item_id              IS '物料ID';
COMMENT ON COLUMN sal_order_item.unit_id              IS '计量单位ID';
COMMENT ON COLUMN sal_order_item.qty                  IS '订单数量';
COMMENT ON COLUMN sal_order_item.base_qty             IS '基本单位数量';
COMMENT ON COLUMN sal_order_item.planned_qty          IS '已计划数量';
COMMENT ON COLUMN sal_order_item.linked_qty           IS '已关联下游数量';
COMMENT ON COLUMN sal_order_item.executed_qty         IS '已执行数量';
COMMENT ON COLUMN sal_order_item.returned_qty         IS '已退货数量';
COMMENT ON COLUMN sal_order_item.reserved_qty         IS '已预留数量';
COMMENT ON COLUMN sal_order_item.price                IS '单价（未税）';
COMMENT ON COLUMN sal_order_item.tax_rate             IS '税率';
COMMENT ON COLUMN sal_order_item.price_with_tax       IS '含税单价';
COMMENT ON COLUMN sal_order_item.discount_rate        IS '折扣率';
COMMENT ON COLUMN sal_order_item.amount               IS '金额（未税）';
COMMENT ON COLUMN sal_order_item.tax_amount           IS '税额';
COMMENT ON COLUMN sal_order_item.amount_with_tax      IS '金额（含税）';
COMMENT ON COLUMN sal_order_item.base_amount          IS '本位币金额（未税）';
COMMENT ON COLUMN sal_order_item.base_amount_with_tax IS '本位币金额（含税）';
COMMENT ON COLUMN sal_order_item.price_source         IS '价格来源';
COMMENT ON COLUMN sal_order_item.floor_price          IS '最低限价（未税）';
COMMENT ON COLUMN sal_order_item.below_floor          IS '是否低于最低限价';
COMMENT ON COLUMN sal_order_item.expected_date        IS '预计交货日期';
COMMENT ON COLUMN sal_order_item.warehouse_id         IS '发货仓库ID';
COMMENT ON COLUMN sal_order_item.src_type             IS '来源单据类型';
COMMENT ON COLUMN sal_order_item.src_id               IS '来源单据ID';
COMMENT ON COLUMN sal_order_item.src_line_id          IS '来源单据行ID';
COMMENT ON COLUMN sal_order_item.closed               IS '是否已关闭';
COMMENT ON COLUMN sal_order_item.remark               IS '备注';
COMMENT ON COLUMN sal_order_item.created_at           IS '创建时间';
COMMENT ON COLUMN sal_order_item.updated_at           IS '更新时间';

CREATE INDEX IF NOT EXISTS ix_sal_order_item_hdr ON sal_order_item (order_id);
CREATE INDEX IF NOT EXISTS ix_sal_order_item_item ON sal_order_item (item_id);

-- 11. 销售出库单主表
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

-- sal_outbound 字段备注
COMMENT ON COLUMN sal_outbound.id                    IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sal_outbound.bill_no               IS '销售出库单号';
COMMENT ON COLUMN sal_outbound.bill_date             IS '单据日期';
COMMENT ON COLUMN sal_outbound.customer_id           IS '客户ID';
COMMENT ON COLUMN sal_outbound.warehouse_id          IS '出库仓库ID';
COMMENT ON COLUMN sal_outbound.order_id              IS '来源销售订单ID';
COMMENT ON COLUMN sal_outbound.currency_code         IS '币种编码';
COMMENT ON COLUMN sal_outbound.exchange_rate         IS '汇率';
COMMENT ON COLUMN sal_outbound.tax_included          IS '是否含税';
COMMENT ON COLUMN sal_outbound.source_channel        IS '来源渠道';
COMMENT ON COLUMN sal_outbound.doc_status            IS '单据状态';
COMMENT ON COLUMN sal_outbound.exec_status           IS '执行状态';
COMMENT ON COLUMN sal_outbound.post_seq              IS '过账序号';
COMMENT ON COLUMN sal_outbound.total_qty             IS '总数量';
COMMENT ON COLUMN sal_outbound.total_amount          IS '总金额（未税）';
COMMENT ON COLUMN sal_outbound.total_tax_amount      IS '总税额';
COMMENT ON COLUMN sal_outbound.total_amount_with_tax IS '总金额（含税）';
COMMENT ON COLUMN sal_outbound.base_amount           IS '本位币金额（未税）';
COMMENT ON COLUMN sal_outbound.base_amount_with_tax  IS '本位币金额（含税）';
COMMENT ON COLUMN sal_outbound.total_cost_amount     IS '出库总成本';
COMMENT ON COLUMN sal_outbound.actual_profit         IS '实际毛利';
COMMENT ON COLUMN sal_outbound.actual_margin_rate    IS '实际毛利率';
COMMENT ON COLUMN sal_outbound.on_time_delivery      IS '是否按时交付';
COMMENT ON COLUMN sal_outbound.remark                IS '备注';
COMMENT ON COLUMN sal_outbound.version               IS '乐观锁版本号';
COMMENT ON COLUMN sal_outbound.wf_instance_id        IS '审批流程实例ID';
COMMENT ON COLUMN sal_outbound.approved_by           IS '审核人用户ID';
COMMENT ON COLUMN sal_outbound.approved_at           IS '审核时间';
COMMENT ON COLUMN sal_outbound.created_by            IS '创建人用户ID';
COMMENT ON COLUMN sal_outbound.updated_by            IS '更新人用户ID';
COMMENT ON COLUMN sal_outbound.created_at            IS '创建时间';
COMMENT ON COLUMN sal_outbound.updated_at            IS '更新时间';
COMMENT ON COLUMN sal_outbound.deleted_at            IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_outbound_no ON sal_outbound (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_sal_outbound_cust ON sal_outbound (customer_id, doc_status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_sal_outbound_order ON sal_outbound (order_id) WHERE deleted_at IS NULL;

-- 12. 销售出库单明细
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
    serial_pool_id       UUID NULL,
    serial_count         INT NOT NULL DEFAULT 0,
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

-- sal_outbound_item 字段备注
COMMENT ON COLUMN sal_outbound_item.id                   IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sal_outbound_item.outbound_id          IS '销售出库单ID';
COMMENT ON COLUMN sal_outbound_item.line_no              IS '行号';
COMMENT ON COLUMN sal_outbound_item.so_id                IS '销售订单ID';
COMMENT ON COLUMN sal_outbound_item.so_item_id           IS '销售订单行ID';
COMMENT ON COLUMN sal_outbound_item.item_id              IS '物料ID';
COMMENT ON COLUMN sal_outbound_item.unit_id              IS '计量单位ID';
COMMENT ON COLUMN sal_outbound_item.qty                  IS '出库数量';
COMMENT ON COLUMN sal_outbound_item.base_qty             IS '基本单位数量';
COMMENT ON COLUMN sal_outbound_item.linked_qty           IS '已关联下游数量';
COMMENT ON COLUMN sal_outbound_item.returned_qty         IS '已退货数量';
COMMENT ON COLUMN sal_outbound_item.warehouse_id         IS '出库仓库ID';
COMMENT ON COLUMN sal_outbound_item.location_id          IS '库位ID';
COMMENT ON COLUMN sal_outbound_item.batch_no             IS '批次号';
COMMENT ON COLUMN sal_outbound_item.serial_nos           IS '序列号列表（逗号分隔）';
COMMENT ON COLUMN sal_outbound_item.serial_pool_id       IS '序列号池ID';
COMMENT ON COLUMN sal_outbound_item.serial_count         IS '序列号数量';
COMMENT ON COLUMN sal_outbound_item.price                IS '单价（未税）';
COMMENT ON COLUMN sal_outbound_item.tax_rate             IS '税率';
COMMENT ON COLUMN sal_outbound_item.price_with_tax       IS '含税单价';
COMMENT ON COLUMN sal_outbound_item.amount               IS '金额（未税）';
COMMENT ON COLUMN sal_outbound_item.tax_amount           IS '税额';
COMMENT ON COLUMN sal_outbound_item.amount_with_tax      IS '金额（含税）';
COMMENT ON COLUMN sal_outbound_item.base_amount          IS '本位币金额（未税）';
COMMENT ON COLUMN sal_outbound_item.base_amount_with_tax IS '本位币金额（含税）';
COMMENT ON COLUMN sal_outbound_item.cost_unit_price      IS '出库成本单价';
COMMENT ON COLUMN sal_outbound_item.cost_amount          IS '出库成本金额';
COMMENT ON COLUMN sal_outbound_item.line_profit          IS '行毛利';
COMMENT ON COLUMN sal_outbound_item.on_time              IS '是否按时交付';
COMMENT ON COLUMN sal_outbound_item.remark               IS '备注';
COMMENT ON COLUMN sal_outbound_item.created_at           IS '创建时间';
COMMENT ON COLUMN sal_outbound_item.updated_at           IS '更新时间';

CREATE INDEX IF NOT EXISTS ix_sal_outbound_item_hdr ON sal_outbound_item (outbound_id);
CREATE INDEX IF NOT EXISTS ix_sal_outbound_item_so ON sal_outbound_item (so_item_id);

-- 13. 发运记录（关联出库单）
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

-- sal_shipment 字段备注
COMMENT ON COLUMN sal_shipment.id               IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sal_shipment.shipment_no      IS '发运单号';
COMMENT ON COLUMN sal_shipment.customer_id      IS '客户ID';
COMMENT ON COLUMN sal_shipment.outbound_ids     IS '关联销售出库单ID列表 JSON';
COMMENT ON COLUMN sal_shipment.outbound_nos     IS '关联销售出库单编号列表（逗号分隔）';
COMMENT ON COLUMN sal_shipment.carrier          IS '承运商';
COMMENT ON COLUMN sal_shipment.tracking_no      IS '物流单号';
COMMENT ON COLUMN sal_shipment.ship_status      IS '发运状态：pending待发货 / shipped已发货 / delivered已签收 / cancelled已取消';
COMMENT ON COLUMN sal_shipment.shipped_at       IS '发货时间';
COMMENT ON COLUMN sal_shipment.delivered_at     IS '签收时间';
COMMENT ON COLUMN sal_shipment.receiver_name    IS '收货人姓名';
COMMENT ON COLUMN sal_shipment.receiver_phone   IS '收货人电话';
COMMENT ON COLUMN sal_shipment.shipping_address IS '收货地址';
COMMENT ON COLUMN sal_shipment.freight_amount   IS '运费金额';
COMMENT ON COLUMN sal_shipment.receipt_note     IS '签收回执说明';
COMMENT ON COLUMN sal_shipment.remark           IS '备注';
COMMENT ON COLUMN sal_shipment.version          IS '乐观锁版本号';
COMMENT ON COLUMN sal_shipment.created_by       IS '创建人用户ID';
COMMENT ON COLUMN sal_shipment.updated_by       IS '更新人用户ID';
COMMENT ON COLUMN sal_shipment.created_at       IS '创建时间';
COMMENT ON COLUMN sal_shipment.updated_at       IS '更新时间';
COMMENT ON COLUMN sal_shipment.deleted_at       IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_shipment_no ON sal_shipment (shipment_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_sal_shipment_cust ON sal_shipment (customer_id, ship_status) WHERE deleted_at IS NULL;

-- 14. 销售退货单主表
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

-- sal_return 字段备注
COMMENT ON COLUMN sal_return.id                    IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sal_return.bill_no               IS '销售退货单号';
COMMENT ON COLUMN sal_return.bill_date             IS '单据日期';
COMMENT ON COLUMN sal_return.customer_id           IS '客户ID';
COMMENT ON COLUMN sal_return.warehouse_id          IS '退货入库仓库ID';
COMMENT ON COLUMN sal_return.return_type           IS '退货类型：good良品退货 / defect不良品退货 等';
COMMENT ON COLUMN sal_return.outbound_id           IS '来源销售出库单ID';
COMMENT ON COLUMN sal_return.order_id              IS '来源销售订单ID';
COMMENT ON COLUMN sal_return.currency_code         IS '币种编码';
COMMENT ON COLUMN sal_return.exchange_rate         IS '汇率';
COMMENT ON COLUMN sal_return.tax_included          IS '是否含税';
COMMENT ON COLUMN sal_return.return_reason         IS '退货原因';
COMMENT ON COLUMN sal_return.is_quality_issue      IS '是否质量问题';
COMMENT ON COLUMN sal_return.source_channel        IS '来源渠道';
COMMENT ON COLUMN sal_return.doc_status            IS '单据状态';
COMMENT ON COLUMN sal_return.post_seq              IS '过账序号';
COMMENT ON COLUMN sal_return.total_qty             IS '总数量';
COMMENT ON COLUMN sal_return.total_amount          IS '总金额（未税）';
COMMENT ON COLUMN sal_return.total_tax_amount      IS '总税额';
COMMENT ON COLUMN sal_return.total_amount_with_tax IS '总金额（含税）';
COMMENT ON COLUMN sal_return.base_amount           IS '本位币金额（未税）';
COMMENT ON COLUMN sal_return.base_amount_with_tax  IS '本位币金额（含税）';
COMMENT ON COLUMN sal_return.total_cost_amount     IS '退货总成本';
COMMENT ON COLUMN sal_return.remark                IS '备注';
COMMENT ON COLUMN sal_return.version               IS '乐观锁版本号';
COMMENT ON COLUMN sal_return.wf_instance_id        IS '审批流程实例ID';
COMMENT ON COLUMN sal_return.approved_by           IS '审核人用户ID';
COMMENT ON COLUMN sal_return.approved_at           IS '审核时间';
COMMENT ON COLUMN sal_return.created_by            IS '创建人用户ID';
COMMENT ON COLUMN sal_return.updated_by            IS '更新人用户ID';
COMMENT ON COLUMN sal_return.created_at            IS '创建时间';
COMMENT ON COLUMN sal_return.updated_at            IS '更新时间';
COMMENT ON COLUMN sal_return.deleted_at            IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_return_no ON sal_return (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_sal_return_cust ON sal_return (customer_id, doc_status) WHERE deleted_at IS NULL;

-- 15. 销售退货单明细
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
    serial_pool_id       UUID NULL,
    serial_count         INT NOT NULL DEFAULT 0,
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

-- sal_return_item 字段备注
COMMENT ON COLUMN sal_return_item.id                   IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sal_return_item.return_id            IS '销售退货单ID';
COMMENT ON COLUMN sal_return_item.line_no              IS '行号';
COMMENT ON COLUMN sal_return_item.outbound_id          IS '来源销售出库单ID';
COMMENT ON COLUMN sal_return_item.outbound_item_id     IS '来源销售出库单行ID';
COMMENT ON COLUMN sal_return_item.so_id                IS '销售订单ID';
COMMENT ON COLUMN sal_return_item.so_item_id           IS '销售订单行ID';
COMMENT ON COLUMN sal_return_item.item_id              IS '物料ID';
COMMENT ON COLUMN sal_return_item.unit_id              IS '计量单位ID';
COMMENT ON COLUMN sal_return_item.qty                  IS '退货数量';
COMMENT ON COLUMN sal_return_item.base_qty             IS '基本单位数量';
COMMENT ON COLUMN sal_return_item.warehouse_id         IS '退货入库仓库ID';
COMMENT ON COLUMN sal_return_item.location_id          IS '库位ID';
COMMENT ON COLUMN sal_return_item.batch_no             IS '批次号';
COMMENT ON COLUMN sal_return_item.serial_nos           IS '序列号列表（逗号分隔）';
COMMENT ON COLUMN sal_return_item.serial_pool_id       IS '序列号池ID';
COMMENT ON COLUMN sal_return_item.serial_count         IS '序列号数量';
COMMENT ON COLUMN sal_return_item.price                IS '单价（未税）';
COMMENT ON COLUMN sal_return_item.tax_rate             IS '税率';
COMMENT ON COLUMN sal_return_item.price_with_tax       IS '含税单价';
COMMENT ON COLUMN sal_return_item.amount               IS '金额（未税）';
COMMENT ON COLUMN sal_return_item.tax_amount           IS '税额';
COMMENT ON COLUMN sal_return_item.amount_with_tax      IS '金额（含税）';
COMMENT ON COLUMN sal_return_item.base_amount          IS '本位币金额（未税）';
COMMENT ON COLUMN sal_return_item.base_amount_with_tax IS '本位币金额（含税）';
COMMENT ON COLUMN sal_return_item.cost_unit_price      IS '退货成本单价';
COMMENT ON COLUMN sal_return_item.cost_amount          IS '退货成本金额';
COMMENT ON COLUMN sal_return_item.remark               IS '备注';
COMMENT ON COLUMN sal_return_item.created_at           IS '创建时间';
COMMENT ON COLUMN sal_return_item.updated_at           IS '更新时间';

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

-- sal_order_change 字段备注
COMMENT ON COLUMN sal_order_change.id                  IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sal_order_change.bill_no             IS '销售变更单号';
COMMENT ON COLUMN sal_order_change.bill_date           IS '单据日期';
COMMENT ON COLUMN sal_order_change.order_id            IS '销售订单ID';
COMMENT ON COLUMN sal_order_change.order_bill_no       IS '销售订单编号';
COMMENT ON COLUMN sal_order_change.customer_id         IS '客户ID';
COMMENT ON COLUMN sal_order_change.change_seq          IS '变更序号';
COMMENT ON COLUMN sal_order_change.change_reason       IS '变更原因';
COMMENT ON COLUMN sal_order_change.doc_status          IS '单据状态';
COMMENT ON COLUMN sal_order_change.old_total_qty       IS '原总数量';
COMMENT ON COLUMN sal_order_change.new_total_qty       IS '新总数量';
COMMENT ON COLUMN sal_order_change.old_amount_with_tax IS '原含税总金额';
COMMENT ON COLUMN sal_order_change.new_amount_with_tax IS '新含税总金额';
COMMENT ON COLUMN sal_order_change.remark              IS '备注';
COMMENT ON COLUMN sal_order_change.version             IS '乐观锁版本号';
COMMENT ON COLUMN sal_order_change.wf_instance_id      IS '审批流程实例ID';
COMMENT ON COLUMN sal_order_change.approved_by         IS '审核人用户ID';
COMMENT ON COLUMN sal_order_change.approved_at         IS '审核时间';
COMMENT ON COLUMN sal_order_change.created_by          IS '创建人用户ID';
COMMENT ON COLUMN sal_order_change.updated_by          IS '更新人用户ID';
COMMENT ON COLUMN sal_order_change.created_at          IS '创建时间';
COMMENT ON COLUMN sal_order_change.updated_at          IS '更新时间';
COMMENT ON COLUMN sal_order_change.deleted_at          IS '软删除时间，为空表示未删除';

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

-- sal_order_change_item 字段备注
COMMENT ON COLUMN sal_order_change_item.id                 IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sal_order_change_item.change_id          IS '销售变更单ID';
COMMENT ON COLUMN sal_order_change_item.line_no            IS '行号';
COMMENT ON COLUMN sal_order_change_item.change_type        IS '变更类型：modify修改 / add新增 / cancel取消';
COMMENT ON COLUMN sal_order_change_item.order_item_id      IS '销售订单行ID';
COMMENT ON COLUMN sal_order_change_item.item_id            IS '物料ID';
COMMENT ON COLUMN sal_order_change_item.unit_id            IS '计量单位ID';
COMMENT ON COLUMN sal_order_change_item.old_qty            IS '原数量';
COMMENT ON COLUMN sal_order_change_item.new_qty            IS '新数量';
COMMENT ON COLUMN sal_order_change_item.executed_qty       IS '已执行数量';
COMMENT ON COLUMN sal_order_change_item.old_price          IS '原单价（未税）';
COMMENT ON COLUMN sal_order_change_item.new_price          IS '新单价（未税）';
COMMENT ON COLUMN sal_order_change_item.old_price_with_tax IS '原含税单价';
COMMENT ON COLUMN sal_order_change_item.new_price_with_tax IS '新含税单价';
COMMENT ON COLUMN sal_order_change_item.old_tax_rate       IS '原税率';
COMMENT ON COLUMN sal_order_change_item.new_tax_rate       IS '新税率';
COMMENT ON COLUMN sal_order_change_item.old_expected_date  IS '原预计到货日期';
COMMENT ON COLUMN sal_order_change_item.new_expected_date  IS '新预计到货日期';
COMMENT ON COLUMN sal_order_change_item.old_closed         IS '原关闭状态';
COMMENT ON COLUMN sal_order_change_item.new_closed         IS '新关闭状态';
COMMENT ON COLUMN sal_order_change_item.remark             IS '备注';

CREATE INDEX IF NOT EXISTS ix_sal_order_change_item_hdr ON sal_order_change_item (change_id, line_no);

-- 销售价目变更单
CREATE TABLE IF NOT EXISTS sal_price_change (
    id                 UUID PRIMARY KEY,
    bill_no            VARCHAR(40)  NOT NULL,
    bill_date          DATE         NOT NULL,
    price_list_id      UUID         NOT NULL,
    price_list_bill_no VARCHAR(40)  NOT NULL DEFAULT '',
    customer_id        UUID         NULL,
    price_level        VARCHAR(32)  NOT NULL DEFAULT '',
    currency_code      VARCHAR(16)  NOT NULL DEFAULT 'CNY',
    tax_included       BOOLEAN      NOT NULL DEFAULT TRUE,
    change_seq         INT          NOT NULL DEFAULT 1,
    change_reason      VARCHAR(500) NOT NULL DEFAULT '',
    doc_status         VARCHAR(20)  NOT NULL DEFAULT 'draft',
    remark             VARCHAR(500) NOT NULL DEFAULT '',
    version            INT          NOT NULL DEFAULT 1,
    wf_instance_id     UUID         NULL,
    approved_by        UUID         NULL,
    approved_at        TIMESTAMPTZ  NULL,
    created_by         UUID         NULL,
    updated_by         UUID         NULL,
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at         TIMESTAMPTZ  NULL
);

-- sal_price_change 字段备注
COMMENT ON COLUMN sal_price_change.id                 IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sal_price_change.bill_no            IS '销售调价单号';
COMMENT ON COLUMN sal_price_change.bill_date          IS '单据日期';
COMMENT ON COLUMN sal_price_change.price_list_id      IS '销售价目表ID';
COMMENT ON COLUMN sal_price_change.price_list_bill_no IS '价目表编号';
COMMENT ON COLUMN sal_price_change.customer_id        IS '客户ID';
COMMENT ON COLUMN sal_price_change.price_level        IS '价格级别';
COMMENT ON COLUMN sal_price_change.currency_code      IS '币种编码';
COMMENT ON COLUMN sal_price_change.tax_included       IS '是否含税';
COMMENT ON COLUMN sal_price_change.change_seq         IS '变更序号';
COMMENT ON COLUMN sal_price_change.change_reason      IS '调价原因';
COMMENT ON COLUMN sal_price_change.doc_status         IS '单据状态';
COMMENT ON COLUMN sal_price_change.remark             IS '备注';
COMMENT ON COLUMN sal_price_change.version            IS '乐观锁版本号';
COMMENT ON COLUMN sal_price_change.wf_instance_id     IS '审批流程实例ID';
COMMENT ON COLUMN sal_price_change.approved_by        IS '审核人用户ID';
COMMENT ON COLUMN sal_price_change.approved_at        IS '审核时间';
COMMENT ON COLUMN sal_price_change.created_by         IS '创建人用户ID';
COMMENT ON COLUMN sal_price_change.updated_by         IS '更新人用户ID';
COMMENT ON COLUMN sal_price_change.created_at         IS '创建时间';
COMMENT ON COLUMN sal_price_change.updated_at         IS '更新时间';
COMMENT ON COLUMN sal_price_change.deleted_at         IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_price_change_no ON sal_price_change (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_sal_price_change_pl ON sal_price_change (price_list_id, change_seq) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS sal_price_change_item (
    id                       UUID PRIMARY KEY,
    change_id                UUID          NOT NULL REFERENCES sal_price_change(id) ON DELETE CASCADE,
    line_no                  INT           NOT NULL,
    change_type              VARCHAR(16)   NOT NULL DEFAULT 'modify',
    price_list_item_id       UUID          NULL,
    item_id                  UUID          NOT NULL,
    unit_id                  UUID          NOT NULL,
    min_qty                  NUMERIC(20,6) NOT NULL DEFAULT 1,
    old_price                NUMERIC(20,6) NOT NULL DEFAULT 0,
    new_price                NUMERIC(20,6) NOT NULL DEFAULT 0,
    old_tax_rate             NUMERIC(7,4)  NOT NULL DEFAULT 0,
    new_tax_rate             NUMERIC(7,4)  NOT NULL DEFAULT 0,
    old_price_with_tax       NUMERIC(20,6) NOT NULL DEFAULT 0,
    new_price_with_tax       NUMERIC(20,6) NOT NULL DEFAULT 0,
    old_floor_price          NUMERIC(20,6) NOT NULL DEFAULT 0,
    new_floor_price          NUMERIC(20,6) NOT NULL DEFAULT 0,
    old_floor_price_with_tax NUMERIC(20,6) NOT NULL DEFAULT 0,
    new_floor_price_with_tax NUMERIC(20,6) NOT NULL DEFAULT 0,
    old_closed               BOOLEAN       NOT NULL DEFAULT FALSE,
    new_closed               BOOLEAN       NOT NULL DEFAULT FALSE,
    remark                   VARCHAR(255)  NOT NULL DEFAULT ''
);

-- sal_price_change_item 字段备注
COMMENT ON COLUMN sal_price_change_item.id                       IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sal_price_change_item.change_id                IS '销售调价单ID';
COMMENT ON COLUMN sal_price_change_item.line_no                  IS '行号';
COMMENT ON COLUMN sal_price_change_item.change_type              IS '变更类型：modify调价 / add新增 / cancel停用';
COMMENT ON COLUMN sal_price_change_item.price_list_item_id       IS '原价目表明细ID';
COMMENT ON COLUMN sal_price_change_item.item_id                  IS '物料ID';
COMMENT ON COLUMN sal_price_change_item.unit_id                  IS '计量单位ID';
COMMENT ON COLUMN sal_price_change_item.min_qty                  IS '最小起订量';
COMMENT ON COLUMN sal_price_change_item.old_price                IS '原单价（未税）';
COMMENT ON COLUMN sal_price_change_item.new_price                IS '新单价（未税）';
COMMENT ON COLUMN sal_price_change_item.old_tax_rate             IS '原税率';
COMMENT ON COLUMN sal_price_change_item.new_tax_rate             IS '新税率';
COMMENT ON COLUMN sal_price_change_item.old_price_with_tax       IS '原含税单价';
COMMENT ON COLUMN sal_price_change_item.new_price_with_tax       IS '新含税单价';
COMMENT ON COLUMN sal_price_change_item.old_floor_price          IS '原最低限价（未税）';
COMMENT ON COLUMN sal_price_change_item.new_floor_price          IS '新最低限价（未税）';
COMMENT ON COLUMN sal_price_change_item.old_floor_price_with_tax IS '原最低限价（含税）';
COMMENT ON COLUMN sal_price_change_item.new_floor_price_with_tax IS '新最低限价（含税）';
COMMENT ON COLUMN sal_price_change_item.old_closed               IS '原停用状态';
COMMENT ON COLUMN sal_price_change_item.new_closed               IS '新停用状态';
COMMENT ON COLUMN sal_price_change_item.remark                   IS '备注';

CREATE INDEX IF NOT EXISTS ix_sal_price_change_item_hdr ON sal_price_change_item (change_id, line_no);
CREATE INDEX IF NOT EXISTS ix_sal_price_change_item_src ON sal_price_change_item (price_list_item_id);

-- 存量库幂等增量升级段（同步采购设计：价目表替换/行停用 + 出库/退货序列号池）
ALTER TABLE sal_price_list ADD COLUMN IF NOT EXISTS replaced_from_id UUID;
ALTER TABLE sal_price_list_item ADD COLUMN IF NOT EXISTS closed BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE sal_outbound_item ADD COLUMN IF NOT EXISTS serial_pool_id UUID;
ALTER TABLE sal_outbound_item ADD COLUMN IF NOT EXISTS serial_count INT NOT NULL DEFAULT 0;
ALTER TABLE sal_return_item ADD COLUMN IF NOT EXISTS serial_pool_id UUID;
ALTER TABLE sal_return_item ADD COLUMN IF NOT EXISTS serial_count INT NOT NULL DEFAULT 0;

-- ============================================================================
-- WP-18 客户 360：月度信誉评分快照、评价单、异常事件记录
-- ============================================================================
