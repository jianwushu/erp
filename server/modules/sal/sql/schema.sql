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
    created_by     UUID NULL,
    updated_by     UUID NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at     TIMESTAMPTZ NULL
);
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
    remark               TEXT NOT NULL DEFAULT '',
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS ix_sal_price_list_item_hdr ON sal_price_list_item (price_list_id);
CREATE INDEX IF NOT EXISTS ix_sal_price_list_item_item ON sal_price_list_item (item_id);

-- 3. 商机主表
CREATE TABLE IF NOT EXISTS sal_opportunity (
    id                       UUID PRIMARY KEY,
    bill_no                  VARCHAR(64) NOT NULL,
    bill_date                DATE NOT NULL,
    title                    VARCHAR(200) NOT NULL,
    customer_id              UUID NOT NULL,
    owner_id                 UUID NULL,
    dept_id                  UUID NULL,
    stage                    VARCHAR(24) NOT NULL DEFAULT 'lead',
    win_prob                 NUMERIC(7,4) NOT NULL DEFAULT 10,
    expected_close_date      DATE NULL,
    currency_code            VARCHAR(16) NOT NULL DEFAULT 'CNY',
    exchange_rate            NUMERIC(18,8) NOT NULL DEFAULT 1,
    tax_included             BOOLEAN NOT NULL DEFAULT TRUE,
    plan_track_no            VARCHAR(64) NOT NULL DEFAULT '',
    loss_reason              TEXT NOT NULL DEFAULT '',
    total_qty                NUMERIC(20,6) NOT NULL DEFAULT 0,
    total_amount             NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_tax_amount         NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_amount_with_tax    NUMERIC(20,2) NOT NULL DEFAULT 0,
    weighted_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
    weighted_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
    est_cost                 NUMERIC(20,2) NOT NULL DEFAULT 0,
    est_profit               NUMERIC(20,2) NOT NULL DEFAULT 0,
    est_margin_rate          NUMERIC(7,4) NOT NULL DEFAULT 0,
    exec_status              VARCHAR(20) NOT NULL DEFAULT 'none',
    closed                   BOOLEAN NOT NULL DEFAULT FALSE,
    closed_by                UUID NULL,
    closed_at                TIMESTAMPTZ NULL,
    close_reason             TEXT NOT NULL DEFAULT '',
    remark                   TEXT NOT NULL DEFAULT '',
    version                  INT NOT NULL DEFAULT 1,
    created_by               UUID NULL,
    updated_by               UUID NULL,
    created_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at               TIMESTAMPTZ NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_opportunity_no ON sal_opportunity (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_sal_opportunity_cust ON sal_opportunity (customer_id, stage) WHERE deleted_at IS NULL;

-- 4. 商机明细
CREATE TABLE IF NOT EXISTS sal_opportunity_item (
    id                 UUID PRIMARY KEY,
    opportunity_id     UUID NOT NULL,
    line_no            INT NOT NULL DEFAULT 1,
    item_id            UUID NOT NULL,
    unit_id            UUID NOT NULL,
    qty                NUMERIC(20,6) NOT NULL DEFAULT 0,
    base_qty           NUMERIC(20,6) NOT NULL DEFAULT 0,
    planned_qty        NUMERIC(20,6) NOT NULL DEFAULT 0,
    linked_qty         NUMERIC(20,6) NOT NULL DEFAULT 0,
    executed_qty       NUMERIC(20,6) NOT NULL DEFAULT 0,
    est_price          NUMERIC(20,6) NOT NULL DEFAULT 0,
    tax_rate           NUMERIC(7,4) NOT NULL DEFAULT 13,
    est_price_with_tax NUMERIC(20,6) NOT NULL DEFAULT 0,
    est_amount         NUMERIC(20,2) NOT NULL DEFAULT 0,
    est_tax_amount     NUMERIC(20,2) NOT NULL DEFAULT 0,
    est_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
    expected_date      DATE NULL,
    closed             BOOLEAN NOT NULL DEFAULT FALSE,
    remark             TEXT NOT NULL DEFAULT '',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS ix_sal_opportunity_item_hdr ON sal_opportunity_item (opportunity_id);
CREATE INDEX IF NOT EXISTS ix_sal_opportunity_item_item ON sal_opportunity_item (item_id);

-- 5. 销售计划主表
CREATE TABLE IF NOT EXISTS sal_forecast (
    id                    UUID PRIMARY KEY,
    bill_no               VARCHAR(64) NOT NULL,
    bill_date             DATE NOT NULL,
    title                 VARCHAR(200) NOT NULL DEFAULT '',
    period_type           VARCHAR(20) NOT NULL DEFAULT 'month',
    period_start          DATE NOT NULL,
    period_end            DATE NOT NULL,
    customer_id           UUID NULL,
    owner_id              UUID NULL,
    dept_id               UUID NULL,
    currency_code         VARCHAR(16) NOT NULL DEFAULT 'CNY',
    exchange_rate         NUMERIC(18,8) NOT NULL DEFAULT 1,
    tax_included          BOOLEAN NOT NULL DEFAULT TRUE,
    doc_status            VARCHAR(20) NOT NULL DEFAULT 'draft',
    exec_status           VARCHAR(20) NOT NULL DEFAULT 'none',
    closed                BOOLEAN NOT NULL DEFAULT FALSE,
    closed_by             UUID NULL,
    closed_at             TIMESTAMPTZ NULL,
    close_reason          TEXT NOT NULL DEFAULT '',
    source_channel        VARCHAR(20) NOT NULL DEFAULT 'manual',
    total_qty             NUMERIC(20,6) NOT NULL DEFAULT 0,
    total_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_tax_amount      NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
    remark                TEXT NOT NULL DEFAULT '',
    version               INT NOT NULL DEFAULT 1,
    approved_by           UUID NULL,
    approved_at           TIMESTAMPTZ NULL,
    created_by            UUID NULL,
    updated_by            UUID NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at            TIMESTAMPTZ NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_forecast_no ON sal_forecast (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_sal_forecast_period ON sal_forecast (period_start, period_end, doc_status) WHERE deleted_at IS NULL;

-- 6. 销售计划明细
CREATE TABLE IF NOT EXISTS sal_forecast_item (
    id                    UUID PRIMARY KEY,
    forecast_id           UUID NOT NULL,
    line_no               INT NOT NULL DEFAULT 1,
    customer_id           UUID NULL,
    item_id               UUID NOT NULL,
    unit_id               UUID NOT NULL,
    qty                   NUMERIC(20,6) NOT NULL DEFAULT 0,
    base_qty              NUMERIC(20,6) NOT NULL DEFAULT 0,
    consumed_qty          NUMERIC(20,6) NOT NULL DEFAULT 0,
    planned_qty           NUMERIC(20,6) NOT NULL DEFAULT 0,
    linked_qty            NUMERIC(20,6) NOT NULL DEFAULT 0,
    executed_qty          NUMERIC(20,6) NOT NULL DEFAULT 0,
    target_price          NUMERIC(20,6) NOT NULL DEFAULT 0,
    tax_rate              NUMERIC(7,4) NOT NULL DEFAULT 13,
    target_price_with_tax NUMERIC(20,6) NOT NULL DEFAULT 0,
    est_amount            NUMERIC(20,2) NOT NULL DEFAULT 0,
    est_tax_amount        NUMERIC(20,2) NOT NULL DEFAULT 0,
    est_amount_with_tax   NUMERIC(20,2) NOT NULL DEFAULT 0,
    expected_date         DATE NULL,
    closed                BOOLEAN NOT NULL DEFAULT FALSE,
    remark                TEXT NOT NULL DEFAULT '',
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS ix_sal_forecast_item_hdr ON sal_forecast_item (forecast_id);
CREATE INDEX IF NOT EXISTS ix_sal_forecast_item_item ON sal_forecast_item (item_id);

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

-- ============================================================================
-- WP-18 客户 360：月度信誉评分快照、评价单、异常事件记录
-- ============================================================================

-- 16. 客户月度信誉度评分快照
CREATE TABLE IF NOT EXISTS sal_customer_score (
    id                     UUID          PRIMARY KEY,
    customer_id            UUID          NOT NULL,
    period_month           VARCHAR(7)    NOT NULL,
    payment_on_time_rate   NUMERIC(7,2)  NOT NULL DEFAULT 100,
    payment_score          NUMERIC(7,2)  NOT NULL DEFAULT 35,
    return_rate            NUMERIC(7,2)  NOT NULL DEFAULT 100,
    return_score           NUMERIC(7,2)  NOT NULL DEFAULT 20,
    fulfill_rate           NUMERIC(7,2)  NOT NULL DEFAULT 80,
    fulfill_score          NUMERIC(7,2)  NOT NULL DEFAULT 12,
    eval_raw_avg           NUMERIC(7,2)  NOT NULL DEFAULT 80,
    eval_score             NUMERIC(7,2)  NOT NULL DEFAULT 24,
    incident_deduct        NUMERIC(7,2)  NOT NULL DEFAULT 0,
    total_score            NUMERIC(6,2)  NOT NULL DEFAULT 80,
    grade                  VARCHAR(8)    NOT NULL DEFAULT 'B',
    outbound_qty           NUMERIC(20,6) NOT NULL DEFAULT 0,
    non_quality_return_qty NUMERIC(20,6) NOT NULL DEFAULT 0,
    order_count            INT           NOT NULL DEFAULT 0,
    cancelled_count        INT           NOT NULL DEFAULT 0,
    eval_count             INT           NOT NULL DEFAULT 0,
    incident_count         INT           NOT NULL DEFAULT 0,
    has_fin_data           BOOLEAN       NOT NULL DEFAULT FALSE,
    calculated_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    created_at             TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ   NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_customer_score_period ON sal_customer_score (customer_id, period_month);
CREATE INDEX IF NOT EXISTS ix_sal_customer_score_month ON sal_customer_score (period_month);

-- 17. 客户评价单
CREATE TABLE IF NOT EXISTS sal_customer_eval (
    id                        UUID          PRIMARY KEY,
    bill_no                   VARCHAR(64)   NOT NULL,
    bill_date                 DATE          NOT NULL,
    customer_id               UUID          NOT NULL,
    eval_mode                 VARCHAR(16)   NOT NULL DEFAULT 'order',
    eval_period               VARCHAR(32)   NOT NULL DEFAULT '',
    source_bill_type          VARCHAR(32)   NOT NULL DEFAULT '',
    source_bill_id            UUID          NULL,
    source_bill_no            VARCHAR(64)   NOT NULL DEFAULT '',
    star_rating               INT           NOT NULL DEFAULT 5,
    communication_score       NUMERIC(6,2)  NOT NULL DEFAULT 80,
    payment_willingness_score NUMERIC(6,2)  NOT NULL DEFAULT 80,
    potential_score           NUMERIC(6,2)  NOT NULL DEFAULT 80,
    cooperation_score         NUMERIC(6,2)  NOT NULL DEFAULT 80,
    total_score               NUMERIC(6,2)  NOT NULL DEFAULT 80,
    tags                      VARCHAR(255)  NOT NULL DEFAULT '',
    comment                   VARCHAR(1000) NOT NULL DEFAULT '',
    doc_status                VARCHAR(16)   NOT NULL DEFAULT 'draft',
    evaluator_id              UUID          NULL,
    approved_by               UUID          NULL,
    approved_at               TIMESTAMPTZ   NULL,
    version                   INT           NOT NULL DEFAULT 1,
    created_by                UUID          NULL,
    updated_by                UUID          NULL,
    created_at                TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at                TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    deleted_at                TIMESTAMPTZ   NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS ux_sal_customer_eval_no ON sal_customer_eval (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_sal_customer_eval_cust ON sal_customer_eval (customer_id, bill_date DESC);

-- 18. 客户异常事件记录
CREATE TABLE IF NOT EXISTS sal_customer_incident (
    id               UUID          PRIMARY KEY,
    customer_id      UUID          NOT NULL,
    incident_date    DATE          NOT NULL,
    incident_type    VARCHAR(32)   NOT NULL DEFAULT 'overdue',
    severity         VARCHAR(16)   NOT NULL DEFAULT 'medium',
    title            VARCHAR(200)  NOT NULL,
    description      VARCHAR(2000) NOT NULL DEFAULT '',
    deduct_score     NUMERIC(6,2)  NOT NULL DEFAULT 5,
    source_bill_type VARCHAR(32)   NOT NULL DEFAULT '',
    source_bill_id   UUID          NULL,
    source_bill_no   VARCHAR(64)   NOT NULL DEFAULT '',
    attachment_ids   JSONB         NOT NULL DEFAULT '[]'::jsonb,
    status           VARCHAR(16)   NOT NULL DEFAULT 'open',
    recorded_by      UUID          NULL,
    resolved_at      TIMESTAMPTZ   NULL,
    resolution_note  VARCHAR(500)  NOT NULL DEFAULT '',
    created_by       UUID          NULL,
    updated_by       UUID          NULL,
    created_at       TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    deleted_at       TIMESTAMPTZ   NULL
);
CREATE INDEX IF NOT EXISTS ix_sal_customer_incident_cust ON sal_customer_incident (customer_id, incident_date DESC);
