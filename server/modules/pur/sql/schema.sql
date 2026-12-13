-- pur 采购管理模块表结构（PostgreSQL，租户隔离由 sql/tenant.sql 统一启用）
-- 覆盖 WP-11：采购价目表、采购申请、询价单、供应商报价单、比价定标单（共 11 张表）

-- 1. 采购价目表
CREATE TABLE IF NOT EXISTS pur_price_list (
  id             UUID PRIMARY KEY,
  bill_no        VARCHAR(40)  NOT NULL,
  supplier_id    UUID         NOT NULL,
  currency_code  VARCHAR(10)  NOT NULL DEFAULT 'CNY',
  tax_included   BOOLEAN      NOT NULL DEFAULT TRUE,
  effective_from DATE         NOT NULL,
  effective_to   DATE,
  doc_status     VARCHAR(16)  NOT NULL DEFAULT 'draft',
  remark         VARCHAR(500) NOT NULL DEFAULT '',
  version        INT          NOT NULL DEFAULT 1,
  approved_by    UUID,
  approved_at    TIMESTAMPTZ,
  created_by     UUID,
  updated_by     UUID,
  created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
  updated_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
  deleted_at     TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_price_list_bill_no ON pur_price_list (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_price_list_supplier ON pur_price_list (supplier_id, doc_status, effective_from) WHERE deleted_at IS NULL;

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
  remark         VARCHAR(500)   NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS ix_pur_price_list_item_head ON pur_price_list_item (price_list_id, line_no);
CREATE INDEX IF NOT EXISTS ix_pur_price_list_item_item ON pur_price_list_item (item_id);

-- 2. 采购申请单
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

-- 3. 询价单
CREATE TABLE IF NOT EXISTS pur_rfq (
  id           UUID PRIMARY KEY,
  bill_no      VARCHAR(40)  NOT NULL,
  bill_date    DATE         NOT NULL,
  title        VARCHAR(200) NOT NULL DEFAULT '',
  deadline     TIMESTAMPTZ,
  rfq_status   VARCHAR(16)  NOT NULL DEFAULT 'draft',
  source_pr_id UUID,
  remark       VARCHAR(500) NOT NULL DEFAULT '',
  version      INT          NOT NULL DEFAULT 1,
  created_by   UUID,
  updated_by   UUID,
  created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
  updated_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
  deleted_at   TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_rfq_bill_no ON pur_rfq (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_rfq_status ON pur_rfq (rfq_status) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS pur_rfq_item (
  id             UUID PRIMARY KEY,
  rfq_id         UUID          NOT NULL REFERENCES pur_rfq(id) ON DELETE CASCADE,
  line_no        INT           NOT NULL,
  item_id        UUID          NOT NULL,
  unit_id        UUID          NOT NULL,
  qty            NUMERIC(20,6) NOT NULL DEFAULT 0,
  required_date  DATE,
  src_pr_line_id UUID,
  remark         VARCHAR(500)  NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS ix_pur_rfq_item_head ON pur_rfq_item (rfq_id, line_no);
CREATE INDEX IF NOT EXISTS ix_pur_rfq_item_item ON pur_rfq_item (item_id);
-- 供“申请行是否已有进行中询价单”守卫反查
CREATE INDEX IF NOT EXISTS ix_pur_rfq_item_src_pr_line ON pur_rfq_item (src_pr_line_id) WHERE src_pr_line_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS pur_rfq_supplier (
  id          UUID PRIMARY KEY,
  rfq_id      UUID         NOT NULL REFERENCES pur_rfq(id) ON DELETE CASCADE,
  supplier_id UUID         NOT NULL,
  invited_at  TIMESTAMPTZ,
  quoted      BOOLEAN      NOT NULL DEFAULT FALSE,
  quote_id    UUID,
  remark      VARCHAR(500) NOT NULL DEFAULT ''
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_rfq_supplier ON pur_rfq_supplier (rfq_id, supplier_id);

-- 4. 供应商报价单
CREATE TABLE IF NOT EXISTS pur_quote (
  id                    UUID PRIMARY KEY,
  bill_no               VARCHAR(40)   NOT NULL,
  bill_date             DATE          NOT NULL,
  rfq_id                UUID,
  supplier_id           UUID          NOT NULL,
  currency_code         VARCHAR(10)   NOT NULL DEFAULT 'CNY',
  tax_included          BOOLEAN       NOT NULL DEFAULT TRUE,
  valid_from            DATE,
  valid_to              DATE,
  payment_term_id       UUID,
  quote_status          VARCHAR(16)   NOT NULL DEFAULT 'draft',
  total_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
  total_tax_amount      NUMERIC(20,2) NOT NULL DEFAULT 0,
  total_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
  remark                VARCHAR(500)  NOT NULL DEFAULT '',
  version               INT           NOT NULL DEFAULT 1,
  created_by            UUID,
  updated_by            UUID,
  created_at            TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  updated_at            TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  deleted_at            TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_quote_bill_no ON pur_quote (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_quote_rfq_sup ON pur_quote (rfq_id, supplier_id, quote_status) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS pur_quote_item (
  id              UUID PRIMARY KEY,
  quote_id        UUID          NOT NULL REFERENCES pur_quote(id) ON DELETE CASCADE,
  line_no         INT           NOT NULL,
  rfq_item_id     UUID,
  item_id         UUID          NOT NULL,
  unit_id         UUID          NOT NULL,
  qty             NUMERIC(20,6) NOT NULL DEFAULT 0,
  price           NUMERIC(20,6) NOT NULL DEFAULT 0,
  tax_rate        NUMERIC(10,4) NOT NULL DEFAULT 0,
  price_with_tax  NUMERIC(20,6) NOT NULL DEFAULT 0,
  amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
  tax_amount      NUMERIC(20,2) NOT NULL DEFAULT 0,
  amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
  lead_time_days  INT           NOT NULL DEFAULT 0,
  remark          VARCHAR(500)  NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS ix_pur_quote_item_head ON pur_quote_item (quote_id, line_no);
CREATE INDEX IF NOT EXISTS ix_pur_quote_item_item ON pur_quote_item (item_id);

-- 5. 比价定标单
CREATE TABLE IF NOT EXISTS pur_compare (
  id                    UUID PRIMARY KEY,
  bill_no               VARCHAR(40)   NOT NULL,
  bill_date             DATE          NOT NULL,
  rfq_id                UUID          NOT NULL,
  doc_status            VARCHAR(16)   NOT NULL DEFAULT 'draft',
  sync_to_price_list    BOOLEAN       NOT NULL DEFAULT FALSE,
  has_non_lowest        BOOLEAN       NOT NULL DEFAULT FALSE,
  override_reason       VARCHAR(500)  NOT NULL DEFAULT '',
  total_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
  total_tax_amount      NUMERIC(20,2) NOT NULL DEFAULT 0,
  total_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
  remark                VARCHAR(500)  NOT NULL DEFAULT '',
  version               INT           NOT NULL DEFAULT 1,
  approved_by           UUID,
  approved_at           TIMESTAMPTZ,
  created_by            UUID,
  updated_by            UUID,
  created_at            TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  updated_at            TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  deleted_at            TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_compare_bill_no ON pur_compare (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_compare_rfq ON pur_compare (rfq_id, doc_status) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS pur_compare_item (
  id                UUID PRIMARY KEY,
  compare_id        UUID          NOT NULL REFERENCES pur_compare(id) ON DELETE CASCADE,
  line_no           INT           NOT NULL,
  rfq_item_id       UUID          NOT NULL,
  item_id           UUID          NOT NULL,
  unit_id           UUID          NOT NULL,
  demand_qty        NUMERIC(20,6) NOT NULL DEFAULT 0,
  award_supplier_id UUID          NOT NULL,
  quote_id          UUID          NOT NULL,
  quote_item_id     UUID          NOT NULL,
  award_qty         NUMERIC(20,6) NOT NULL DEFAULT 0,
  price             NUMERIC(20,6) NOT NULL DEFAULT 0,
  tax_rate          NUMERIC(10,4) NOT NULL DEFAULT 0,
  price_with_tax    NUMERIC(20,6) NOT NULL DEFAULT 0,
  amount            NUMERIC(20,2) NOT NULL DEFAULT 0,
  tax_amount        NUMERIC(20,2) NOT NULL DEFAULT 0,
  amount_with_tax   NUMERIC(20,2) NOT NULL DEFAULT 0,
  lead_time_days    INT           NOT NULL DEFAULT 0,
  is_lowest         BOOLEAN       NOT NULL DEFAULT TRUE,
  non_lowest_reason VARCHAR(500)  NOT NULL DEFAULT '',
  remark            VARCHAR(500)  NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS ix_pur_compare_item_head ON pur_compare_item (compare_id, line_no);
CREATE INDEX IF NOT EXISTS ix_pur_compare_item_sup ON pur_compare_item (award_supplier_id, item_id);

-- ============================================================================
-- WP-12：采购执行（采购订单、采购入库单、采购退料单，新增 6 张表）
-- ============================================================================

-- 6. 采购订单
CREATE TABLE IF NOT EXISTS pur_order (
  id                             UUID PRIMARY KEY,
  bill_no                        VARCHAR(40)   NOT NULL,
  bill_date                      DATE          NOT NULL,
  supplier_id                    UUID          NOT NULL,
  buyer_id                       UUID,
  dept_id                        UUID,
  warehouse_id                   UUID,
  currency_code                  VARCHAR(10)   NOT NULL DEFAULT 'CNY',
  exchange_rate                  NUMERIC(18,8) NOT NULL DEFAULT 1,
  tax_included                   BOOLEAN       NOT NULL DEFAULT TRUE,
  payment_term_id                UUID,
  expected_date                  DATE,
  source_compare_id              UUID,
  source_pr_id                   UUID,
  has_compare                    BOOLEAN       NOT NULL DEFAULT FALSE,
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
  est_saving                     NUMERIC(20,2) NOT NULL DEFAULT 0,
  actual_receipt_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
  actual_receipt_amount_with_tax NUMERIC(20,2) NOT NULL DEFAULT 0,
  actual_return_amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
  actual_return_amount_with_tax  NUMERIC(20,2) NOT NULL DEFAULT 0,
  remark                         VARCHAR(500)  NOT NULL DEFAULT '',
  version                        INT           NOT NULL DEFAULT 1,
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
-- 供比价定标单“已下推订单”标识与重复下推守卫反查
CREATE INDEX IF NOT EXISTS ix_pur_order_source_compare ON pur_order (source_compare_id) WHERE deleted_at IS NULL AND source_compare_id IS NOT NULL;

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

-- 7. 采购入库单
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

-- 8. 采购退料单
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

-- ============================================================================
-- WP-18 供应商 360：月度信誉评分快照、考评单、异常事件记录
-- ============================================================================

CREATE TABLE IF NOT EXISTS pur_supplier_score (
  id                 UUID          PRIMARY KEY,
  supplier_id        UUID          NOT NULL,
  period_month       VARCHAR(7)    NOT NULL,
  on_time_rate       NUMERIC(7,2)  NOT NULL DEFAULT 100,
  on_time_score      NUMERIC(7,2)  NOT NULL DEFAULT 30,
  quality_rate       NUMERIC(7,2)  NOT NULL DEFAULT 100,
  quality_score      NUMERIC(7,2)  NOT NULL DEFAULT 25,
  price_win_rate     NUMERIC(7,2)  NOT NULL DEFAULT 80,
  price_score        NUMERIC(7,2)  NOT NULL DEFAULT 12,
  eval_score         NUMERIC(7,2)  NOT NULL DEFAULT 24,
  eval_raw_avg       NUMERIC(7,2)  NOT NULL DEFAULT 80,
  incident_deduct    NUMERIC(7,2)  NOT NULL DEFAULT 0,
  total_score        NUMERIC(6,2)  NOT NULL DEFAULT 80,
  grade              VARCHAR(8)    NOT NULL DEFAULT 'B',
  receipt_lines      INT           NOT NULL DEFAULT 0,
  on_time_lines      INT           NOT NULL DEFAULT 0,
  receipt_qty        NUMERIC(20,6) NOT NULL DEFAULT 0,
  quality_return_qty NUMERIC(20,6) NOT NULL DEFAULT 0,
  quote_count        INT           NOT NULL DEFAULT 0,
  win_count          INT           NOT NULL DEFAULT 0,
  eval_count         INT           NOT NULL DEFAULT 0,
  incident_count     INT           NOT NULL DEFAULT 0,
  calculated_at      TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  created_at         TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  updated_at         TIMESTAMPTZ   NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_supplier_score_period
  ON pur_supplier_score (supplier_id, period_month);
CREATE INDEX IF NOT EXISTS ix_pur_supplier_score_month ON pur_supplier_score (period_month);

CREATE TABLE IF NOT EXISTS pur_supplier_eval (
  id                 UUID          PRIMARY KEY,
  bill_no            VARCHAR(64)   NOT NULL,
  bill_date          DATE          NOT NULL,
  supplier_id        UUID          NOT NULL,
  eval_mode          VARCHAR(16)   NOT NULL DEFAULT 'order',
  eval_period        VARCHAR(32)   NOT NULL DEFAULT '',
  source_bill_type   VARCHAR(32)   NOT NULL DEFAULT '',
  source_bill_id     UUID,
  source_bill_no     VARCHAR(64)   NOT NULL DEFAULT '',
  star_rating        INT           NOT NULL DEFAULT 5,
  response_score     NUMERIC(6,2)  NOT NULL DEFAULT 80,
  cooperation_score  NUMERIC(6,2)  NOT NULL DEFAULT 80,
  service_score      NUMERIC(6,2)  NOT NULL DEFAULT 80,
  payment_term_score NUMERIC(6,2)  NOT NULL DEFAULT 80,
  total_score        NUMERIC(6,2)  NOT NULL DEFAULT 80,
  tags               VARCHAR(255)  NOT NULL DEFAULT '',
  comment            VARCHAR(1000) NOT NULL DEFAULT '',
  doc_status         VARCHAR(16)   NOT NULL DEFAULT 'draft',
  evaluator_id       UUID,
  approved_by        UUID,
  approved_at        TIMESTAMPTZ,
  version            INT           NOT NULL DEFAULT 1,
  created_by         UUID,
  updated_by         UUID,
  created_at         TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  updated_at         TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  deleted_at         TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_supplier_eval_bill_no
  ON pur_supplier_eval (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_supplier_eval_sup ON pur_supplier_eval (supplier_id, bill_date DESC);

CREATE TABLE IF NOT EXISTS pur_supplier_incident (
  id               UUID          PRIMARY KEY,
  supplier_id      UUID          NOT NULL,
  incident_date    DATE          NOT NULL,
  incident_type    VARCHAR(32)   NOT NULL DEFAULT 'quality',
  severity         VARCHAR(16)   NOT NULL DEFAULT 'medium',
  title            VARCHAR(200)  NOT NULL,
  description      VARCHAR(2000) NOT NULL DEFAULT '',
  deduct_score     NUMERIC(6,2)  NOT NULL DEFAULT 5,
  source_bill_type VARCHAR(32)   NOT NULL DEFAULT '',
  source_bill_id   UUID,
  source_bill_no   VARCHAR(64)   NOT NULL DEFAULT '',
  attachment_ids   JSONB         NOT NULL DEFAULT '[]'::jsonb,
  status           VARCHAR(16)   NOT NULL DEFAULT 'open',
  recorded_by      UUID,
  resolved_at      TIMESTAMPTZ,
  resolution_note  VARCHAR(500)  NOT NULL DEFAULT '',
  created_by       UUID,
  updated_by       UUID,
  created_at       TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  updated_at       TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  deleted_at       TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS ix_pur_supplier_incident_sup ON pur_supplier_incident (supplier_id, incident_date DESC);
