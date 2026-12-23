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
  supplier_id           UUID,
  warehouse_id          UUID          NOT NULL,
  order_id              UUID,
  purchase_mode         VARCHAR(16)   NOT NULL DEFAULT 'formal',
  platform_type         VARCHAR(32)   NOT NULL DEFAULT '',
  shop_name             VARCHAR(128)  NOT NULL DEFAULT '',
  ext_order_no          VARCHAR(100)  NOT NULL DEFAULT '',
  tracking_no           VARCHAR(100)  NOT NULL DEFAULT '',
  buyer_id              UUID,
  payer_id              UUID,
  pay_method            VARCHAR(24)   NOT NULL DEFAULT '',
  reimburse_no          VARCHAR(64)   NOT NULL DEFAULT '',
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
  serial_pool_id       UUID,
  serial_count         INT           NOT NULL DEFAULT 0,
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
  product_url          VARCHAR(500)  NOT NULL DEFAULT '',
  remark               VARCHAR(500)  NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS ix_pur_receipt_item_head ON pur_receipt_item (receipt_id, line_no);
CREATE INDEX IF NOT EXISTS ix_pur_receipt_item_po ON pur_receipt_item (po_id, po_item_id);

-- 8. 閲囪喘閫€鏂欏崟
CREATE TABLE IF NOT EXISTS pur_return (
  id                    UUID PRIMARY KEY,
  bill_no               VARCHAR(40)   NOT NULL,
  bill_date             DATE          NOT NULL,
  supplier_id           UUID,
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
  serial_pool_id       UUID,
  serial_count         INT           NOT NULL DEFAULT 0,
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

-- ============================================================================
-- 采购询价 / 报价管理（5 张表）
-- ============================================================================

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
  doc_status           VARCHAR(16)  NOT NULL DEFAULT 'draft',
  rfq_status           VARCHAR(16)  NOT NULL DEFAULT 'draft', -- draft | inquiring | evaluating | awarded | closed
  award_status         VARCHAR(16)  NOT NULL DEFAULT '',      -- '' | draft | pending | rejected | approved（定标审批状态）
  award_wf_instance_id UUID,
  awarded_at           TIMESTAMPTZ,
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
  invite_status VARCHAR(16)  NOT NULL DEFAULT 'invited', -- invited | quoted | declined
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
  quote_status          VARCHAR(16)   NOT NULL DEFAULT 'draft', -- draft | confirmed | awarded | rejected | expired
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

-- ============================================================================
-- 增量升级（可重复执行）：采购申请单补齐计价口径与税额字段
-- ============================================================================
ALTER TABLE pur_requisition ADD COLUMN IF NOT EXISTS tax_included BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE pur_requisition ADD COLUMN IF NOT EXISTS est_tax_amount NUMERIC(20,2) NOT NULL DEFAULT 0;
ALTER TABLE pur_requisition_item ADD COLUMN IF NOT EXISTS est_tax_amount NUMERIC(20,2) NOT NULL DEFAULT 0;

-- 增量升级（可重复执行）：采购入库单/采购退料单接入序列号池（支持 10w+ 批量序列号）
ALTER TABLE pur_receipt_item ADD COLUMN IF NOT EXISTS serial_pool_id UUID;
ALTER TABLE pur_receipt_item ADD COLUMN IF NOT EXISTS serial_count INT NOT NULL DEFAULT 0;
ALTER TABLE pur_return_item ADD COLUMN IF NOT EXISTS serial_pool_id UUID;
ALTER TABLE pur_return_item ADD COLUMN IF NOT EXISTS serial_count INT NOT NULL DEFAULT 0;

-- ============================================================================
-- 采购发运管理（支持单 PO 多物流单号与多 PO 合发、在途跟踪与到货签收回执）
-- ============================================================================
CREATE TABLE IF NOT EXISTS pur_shipment (
  id                  UUID          PRIMARY KEY,
  shipment_no         VARCHAR(64)   NOT NULL,
  supplier_id         UUID          NOT NULL,
  warehouse_id        UUID,
  order_ids           TEXT          NOT NULL DEFAULT '[]',
  order_nos           TEXT          NOT NULL DEFAULT '',
  receipt_ids         TEXT          NOT NULL DEFAULT '[]',
  receipt_nos         TEXT          NOT NULL DEFAULT '',
  carrier             VARCHAR(100)  NOT NULL DEFAULT '',
  tracking_no         VARCHAR(100)  NOT NULL DEFAULT '',
  ship_status         VARCHAR(20)   NOT NULL DEFAULT 'pending', -- pending | shipped | delivered | cancelled
  shipped_at          TIMESTAMPTZ,
  expected_arrival_at DATE,
  delivered_at        TIMESTAMPTZ,
  sender_name         VARCHAR(64)   NOT NULL DEFAULT '',
  sender_phone        VARCHAR(32)   NOT NULL DEFAULT '',
  shipping_address    TEXT          NOT NULL DEFAULT '',
  freight_amount      NUMERIC(20,2) NOT NULL DEFAULT 0,
  freight_payer       VARCHAR(16)   NOT NULL DEFAULT 'supplier', -- supplier | buyer
  receipt_note        TEXT          NOT NULL DEFAULT '',
  remark              TEXT          NOT NULL DEFAULT '',
  version             INT           NOT NULL DEFAULT 1,
  created_by          UUID,
  updated_by          UUID,
  created_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  updated_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  deleted_at          TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_shipment_no ON pur_shipment (shipment_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_shipment_supplier ON pur_shipment (supplier_id, ship_status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_shipment_tracking ON pur_shipment (tracking_no) WHERE deleted_at IS NULL AND tracking_no <> '';

-- ============================================================================
-- 增量升级（可重复执行）：零散采购入库扩展字段与空供应商兼容
-- ============================================================================
ALTER TABLE pur_receipt ALTER COLUMN supplier_id DROP NOT NULL;
ALTER TABLE pur_return ALTER COLUMN supplier_id DROP NOT NULL;
ALTER TABLE pur_receipt ADD COLUMN IF NOT EXISTS purchase_mode VARCHAR(16) NOT NULL DEFAULT 'formal';
ALTER TABLE pur_receipt ADD COLUMN IF NOT EXISTS platform_type VARCHAR(32) NOT NULL DEFAULT '';
ALTER TABLE pur_receipt ADD COLUMN IF NOT EXISTS shop_name VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE pur_receipt ADD COLUMN IF NOT EXISTS ext_order_no VARCHAR(100) NOT NULL DEFAULT '';
ALTER TABLE pur_receipt ADD COLUMN IF NOT EXISTS tracking_no VARCHAR(100) NOT NULL DEFAULT '';
ALTER TABLE pur_receipt ADD COLUMN IF NOT EXISTS buyer_id UUID;
ALTER TABLE pur_receipt ADD COLUMN IF NOT EXISTS payer_id UUID;
ALTER TABLE pur_receipt ADD COLUMN IF NOT EXISTS pay_method VARCHAR(24) NOT NULL DEFAULT '';
ALTER TABLE pur_receipt ADD COLUMN IF NOT EXISTS reimburse_no VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE pur_receipt_item ADD COLUMN IF NOT EXISTS product_url VARCHAR(500) NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS ix_pur_receipt_mode ON pur_receipt (purchase_mode, doc_status, bill_date) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_receipt_ext_order ON pur_receipt (ext_order_no) WHERE deleted_at IS NULL AND ext_order_no <> '';

-- ============================================================================
-- 采购收料单（可选环节，区分入库/非入库物料 + 零散采购统一入口）
-- ============================================================================
CREATE TABLE IF NOT EXISTS pur_receive (
  id                    UUID          PRIMARY KEY,
  bill_no               VARCHAR(40)   NOT NULL,
  bill_date             DATE          NOT NULL,
  supplier_id           UUID,
  order_id              UUID,
  warehouse_id          UUID,
  receive_dept_id       UUID,
  receiver_id           UUID,
  purchase_mode         VARCHAR(16)   NOT NULL DEFAULT 'formal', -- formal | sporadic
  platform_type         VARCHAR(32)   NOT NULL DEFAULT '',
  shop_name             VARCHAR(128)  NOT NULL DEFAULT '',
  ext_order_no          VARCHAR(100)  NOT NULL DEFAULT '',
  tracking_no           VARCHAR(100)  NOT NULL DEFAULT '',
  buyer_id              UUID,
  payer_id              UUID,
  pay_method            VARCHAR(24)   NOT NULL DEFAULT '',
  reimburse_no          VARCHAR(64)   NOT NULL DEFAULT '',
  currency_code         VARCHAR(10)   NOT NULL DEFAULT 'CNY',
  exchange_rate         NUMERIC(18,8) NOT NULL DEFAULT 1,
  tax_included          BOOLEAN       NOT NULL DEFAULT TRUE,
  source_channel        VARCHAR(16)   NOT NULL DEFAULT 'manual',
  doc_status            VARCHAR(16)   NOT NULL DEFAULT 'draft',
  exec_status           VARCHAR(16)   NOT NULL DEFAULT 'none',
  total_qty             NUMERIC(20,6) NOT NULL DEFAULT 0,
  stock_qty             NUMERIC(20,6) NOT NULL DEFAULT 0,
  non_stock_qty         NUMERIC(20,6) NOT NULL DEFAULT 0,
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

CREATE UNIQUE INDEX IF NOT EXISTS ux_pur_receive_bill_no ON pur_receive (bill_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_receive_order ON pur_receive (order_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_receive_mode ON pur_receive (purchase_mode, doc_status, bill_date) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_receive_ext_order ON pur_receive (ext_order_no) WHERE deleted_at IS NULL AND ext_order_no <> '';

CREATE TABLE IF NOT EXISTS pur_receive_item (
  id                    UUID          PRIMARY KEY,
  receive_id            UUID          NOT NULL REFERENCES pur_receive(id) ON DELETE CASCADE,
  line_no               INT           NOT NULL,
  po_id                 UUID,
  po_item_id            UUID,
  item_id               UUID          NOT NULL,
  unit_id               UUID          NOT NULL,
  need_stock            BOOLEAN       NOT NULL DEFAULT TRUE,
  qty                   NUMERIC(20,6) NOT NULL DEFAULT 0,
  base_qty              NUMERIC(20,6) NOT NULL DEFAULT 0,
  linked_qty            NUMERIC(20,6) NOT NULL DEFAULT 0,
  stocked_qty           NUMERIC(20,6) NOT NULL DEFAULT 0,
  warehouse_id          UUID,
  receive_dept_id       UUID,
  receiver_id           UUID,
  price                 NUMERIC(20,6) NOT NULL DEFAULT 0,
  tax_rate              NUMERIC(10,4) NOT NULL DEFAULT 0,
  price_with_tax        NUMERIC(20,6) NOT NULL DEFAULT 0,
  amount                NUMERIC(20,2) NOT NULL DEFAULT 0,
  tax_amount            NUMERIC(20,2) NOT NULL DEFAULT 0,
  amount_with_tax       NUMERIC(20,2) NOT NULL DEFAULT 0,
  base_amount           NUMERIC(20,2) NOT NULL DEFAULT 0,
  base_amount_with_tax  NUMERIC(20,2) NOT NULL DEFAULT 0,
  on_time               BOOLEAN,
  product_url           VARCHAR(500)  NOT NULL DEFAULT '',
  remark                VARCHAR(500)  NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS ix_pur_receive_item_head ON pur_receive_item (receive_id, line_no);
CREATE INDEX IF NOT EXISTS ix_pur_receive_item_po ON pur_receive_item (po_id, po_item_id);
CREATE INDEX IF NOT EXISTS ix_pur_receive_item_item ON pur_receive_item (item_id);

-- 增量升级（可重复执行）：采购入库单关联来源收料单
ALTER TABLE pur_receipt ADD COLUMN IF NOT EXISTS receive_id UUID;
ALTER TABLE pur_receipt_item ADD COLUMN IF NOT EXISTS receive_id UUID;
ALTER TABLE pur_receipt_item ADD COLUMN IF NOT EXISTS receive_item_id UUID;
CREATE INDEX IF NOT EXISTS ix_pur_receipt_receive ON pur_receipt (receive_id) WHERE deleted_at IS NULL AND receive_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS ix_pur_receipt_item_receive ON pur_receipt_item (receive_id, receive_item_id) WHERE receive_id IS NOT NULL;

-- ============================================================================
-- 增量升级（可重复执行）：采购询价单定标审批流状态字段
-- ============================================================================
ALTER TABLE pur_rfq ADD COLUMN IF NOT EXISTS award_status VARCHAR(16) NOT NULL DEFAULT '';
ALTER TABLE pur_rfq ADD COLUMN IF NOT EXISTS award_wf_instance_id UUID;
UPDATE pur_rfq SET award_status = 'approved' WHERE rfq_status = 'awarded' AND award_status = '';


