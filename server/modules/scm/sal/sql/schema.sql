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
    replaced_from_id UUID NULL,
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
    closed               BOOLEAN NOT NULL DEFAULT FALSE,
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
-- WP-18 瀹㈡埛 360锛氭湀搴︿俊瑾夎瘎鍒嗗揩鐓с€佽瘎浠峰崟銆佸紓甯镐簨浠惰褰?
-- ============================================================================
