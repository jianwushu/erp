-- pur 采购管理模块表结构（PostgreSQL，租户隔离由 sql/tenant.sql 统一启用）
-- 覆盖 WP-11：采购价目表、采购申请、询价单、供应商报价单、比价定标单（共 11 张表）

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

-- pur_price_list 字段备注
COMMENT ON COLUMN pur_price_list.id               IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_price_list.bill_no          IS '价目表编号';
COMMENT ON COLUMN pur_price_list.name             IS '价目表名称';
COMMENT ON COLUMN pur_price_list.scope            IS '适用范围：supplier按供应商 / general通用';
COMMENT ON COLUMN pur_price_list.supplier_id      IS '供应商ID';
COMMENT ON COLUMN pur_price_list.price_type       IS '价格类型：purchase采购 / outsource委外 / vmi寄售';
COMMENT ON COLUMN pur_price_list.is_default       IS '是否默认价目表';
COMMENT ON COLUMN pur_price_list.currency_code    IS '币种编码';
COMMENT ON COLUMN pur_price_list.tax_included     IS '是否含税';
COMMENT ON COLUMN pur_price_list.effective_from   IS '生效日期';
COMMENT ON COLUMN pur_price_list.effective_to     IS '失效日期';
COMMENT ON COLUMN pur_price_list.doc_status       IS '单据状态：draft草稿 / pending审批中 / rejected已驳回 / approved已审核 / voided已作废';
COMMENT ON COLUMN pur_price_list.closed           IS '是否已关闭';
COMMENT ON COLUMN pur_price_list.closed_by        IS '关闭人用户ID';
COMMENT ON COLUMN pur_price_list.closed_at        IS '关闭时间';
COMMENT ON COLUMN pur_price_list.close_reason     IS '关闭原因';
COMMENT ON COLUMN pur_price_list.replaced_from_id IS '被替换的原价目表ID';
COMMENT ON COLUMN pur_price_list.remark           IS '备注';
COMMENT ON COLUMN pur_price_list.version          IS '乐观锁版本号';
COMMENT ON COLUMN pur_price_list.wf_instance_id   IS '审批流程实例ID';
COMMENT ON COLUMN pur_price_list.approved_by      IS '审核人用户ID';
COMMENT ON COLUMN pur_price_list.approved_at      IS '审核时间';
COMMENT ON COLUMN pur_price_list.created_by       IS '创建人用户ID';
COMMENT ON COLUMN pur_price_list.updated_by       IS '更新人用户ID';
COMMENT ON COLUMN pur_price_list.created_at       IS '创建时间';
COMMENT ON COLUMN pur_price_list.updated_at       IS '更新时间';
COMMENT ON COLUMN pur_price_list.deleted_at       IS '软删除时间，为空表示未删除';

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

-- pur_price_list_item 字段备注
COMMENT ON COLUMN pur_price_list_item.id             IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_price_list_item.price_list_id  IS '价目表ID';
COMMENT ON COLUMN pur_price_list_item.line_no        IS '行号';
COMMENT ON COLUMN pur_price_list_item.item_id        IS '物料ID';
COMMENT ON COLUMN pur_price_list_item.unit_id        IS '计量单位ID';
COMMENT ON COLUMN pur_price_list_item.min_qty        IS '最小起订量';
COMMENT ON COLUMN pur_price_list_item.price          IS '单价（未税）';
COMMENT ON COLUMN pur_price_list_item.tax_rate       IS '税率';
COMMENT ON COLUMN pur_price_list_item.price_with_tax IS '含税单价';
COMMENT ON COLUMN pur_price_list_item.lead_time_days IS '交货提前期（天）';
COMMENT ON COLUMN pur_price_list_item.closed         IS '是否已停用';
COMMENT ON COLUMN pur_price_list_item.remark         IS '备注';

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
  wf_instance_id      UUID,
  approved_by         UUID,
  approved_at         TIMESTAMPTZ,
  created_by          UUID,
  updated_by          UUID,
  created_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  updated_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  deleted_at          TIMESTAMPTZ
);

-- pur_requisition 字段备注
COMMENT ON COLUMN pur_requisition.id                  IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_requisition.bill_no             IS '采购申请单号';
COMMENT ON COLUMN pur_requisition.bill_date           IS '申请日期';
COMMENT ON COLUMN pur_requisition.dept_id             IS '申请部门ID';
COMMENT ON COLUMN pur_requisition.applicant_id        IS '申请人用户ID';
COMMENT ON COLUMN pur_requisition.required_date       IS '需求日期';
COMMENT ON COLUMN pur_requisition.doc_status          IS '单据状态';
COMMENT ON COLUMN pur_requisition.exec_status         IS '执行状态：none未执行 / partial部分执行 / done执行完毕';
COMMENT ON COLUMN pur_requisition.closed              IS '是否已关闭';
COMMENT ON COLUMN pur_requisition.closed_by           IS '关闭人用户ID';
COMMENT ON COLUMN pur_requisition.closed_at           IS '关闭时间';
COMMENT ON COLUMN pur_requisition.close_reason        IS '关闭原因';
COMMENT ON COLUMN pur_requisition.source_channel      IS '来源渠道：manual手工 / push推送 / import导入 / mcp MCP / system系统';
COMMENT ON COLUMN pur_requisition.total_qty           IS '总数量';
COMMENT ON COLUMN pur_requisition.est_amount          IS '预计金额（未税）';
COMMENT ON COLUMN pur_requisition.est_amount_with_tax IS '预计金额（含税）';
COMMENT ON COLUMN pur_requisition.remark              IS '备注';
COMMENT ON COLUMN pur_requisition.version             IS '乐观锁版本号';
COMMENT ON COLUMN pur_requisition.wf_instance_id      IS '审批流程实例ID';
COMMENT ON COLUMN pur_requisition.approved_by         IS '审核人用户ID';
COMMENT ON COLUMN pur_requisition.approved_at         IS '审核时间';
COMMENT ON COLUMN pur_requisition.created_by          IS '创建人用户ID';
COMMENT ON COLUMN pur_requisition.updated_by          IS '更新人用户ID';
COMMENT ON COLUMN pur_requisition.created_at          IS '创建时间';
COMMENT ON COLUMN pur_requisition.updated_at          IS '更新时间';
COMMENT ON COLUMN pur_requisition.deleted_at          IS '软删除时间，为空表示未删除';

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

-- pur_requisition_item 字段备注
COMMENT ON COLUMN pur_requisition_item.id                    IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_requisition_item.requisition_id        IS '采购申请单ID';
COMMENT ON COLUMN pur_requisition_item.line_no               IS '行号';
COMMENT ON COLUMN pur_requisition_item.item_id               IS '物料ID';
COMMENT ON COLUMN pur_requisition_item.unit_id               IS '计量单位ID';
COMMENT ON COLUMN pur_requisition_item.qty                   IS '申请数量';
COMMENT ON COLUMN pur_requisition_item.linked_qty            IS '已关联下游数量';
COMMENT ON COLUMN pur_requisition_item.executed_qty          IS '已执行数量';
COMMENT ON COLUMN pur_requisition_item.suggested_supplier_id IS '建议供应商ID';
COMMENT ON COLUMN pur_requisition_item.est_price             IS '预计单价（未税）';
COMMENT ON COLUMN pur_requisition_item.tax_rate              IS '税率';
COMMENT ON COLUMN pur_requisition_item.est_price_with_tax    IS '预计含税单价';
COMMENT ON COLUMN pur_requisition_item.est_amount            IS '预计金额（未税）';
COMMENT ON COLUMN pur_requisition_item.est_amount_with_tax   IS '预计金额（含税）';
COMMENT ON COLUMN pur_requisition_item.required_date         IS '需求日期';
COMMENT ON COLUMN pur_requisition_item.closed                IS '是否已关闭';
COMMENT ON COLUMN pur_requisition_item.remark                IS '备注';

CREATE INDEX IF NOT EXISTS ix_pur_requisition_item_head ON pur_requisition_item (requisition_id, line_no);
CREATE INDEX IF NOT EXISTS ix_pur_requisition_item_item ON pur_requisition_item (item_id);


-- ============================================================================
-- WP-12：采购执行（采购订单、采购入库单、采购退料单，新增 6 张表）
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

-- pur_order 字段备注
COMMENT ON COLUMN pur_order.id                             IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_order.bill_no                        IS '采购订单号';
COMMENT ON COLUMN pur_order.bill_date                      IS '单据日期';
COMMENT ON COLUMN pur_order.supplier_id                    IS '供应商ID';
COMMENT ON COLUMN pur_order.buyer_id                       IS '采购员用户ID';
COMMENT ON COLUMN pur_order.dept_id                        IS '采购部门ID';
COMMENT ON COLUMN pur_order.requester_id                   IS '需求人用户ID';
COMMENT ON COLUMN pur_order.requester_dept_id              IS '需求部门ID';
COMMENT ON COLUMN pur_order.warehouse_id                   IS '收货仓库ID';
COMMENT ON COLUMN pur_order.currency_code                  IS '币种编码';
COMMENT ON COLUMN pur_order.exchange_rate                  IS '汇率';
COMMENT ON COLUMN pur_order.tax_included                   IS '是否含税';
COMMENT ON COLUMN pur_order.expected_date                  IS '预计到货日期';
COMMENT ON COLUMN pur_order.source_pr_id                   IS '来源采购申请ID';
COMMENT ON COLUMN pur_order.source_channel                 IS '来源渠道：manual手工 / push推送 / import导入 / mcp MCP / system系统';
COMMENT ON COLUMN pur_order.doc_status                     IS '单据状态';
COMMENT ON COLUMN pur_order.exec_status                    IS '执行状态：none未执行 / partial部分执行 / done执行完毕';
COMMENT ON COLUMN pur_order.closed                         IS '是否已关闭';
COMMENT ON COLUMN pur_order.closed_by                      IS '关闭人用户ID';
COMMENT ON COLUMN pur_order.closed_at                      IS '关闭时间';
COMMENT ON COLUMN pur_order.close_reason                   IS '关闭原因';
COMMENT ON COLUMN pur_order.total_qty                      IS '总数量';
COMMENT ON COLUMN pur_order.total_amount                   IS '总金额（未税）';
COMMENT ON COLUMN pur_order.total_tax_amount               IS '总税额';
COMMENT ON COLUMN pur_order.total_amount_with_tax          IS '总金额（含税）';
COMMENT ON COLUMN pur_order.base_amount                    IS '本位币金额（未税）';
COMMENT ON COLUMN pur_order.base_amount_with_tax           IS '本位币金额（含税）';
COMMENT ON COLUMN pur_order.extra_fee                      IS '附加费用';
COMMENT ON COLUMN pur_order.est_amount_with_tax            IS '预计金额（含税）';
COMMENT ON COLUMN pur_order.actual_receipt_amount          IS '实际入库金额（未税）';
COMMENT ON COLUMN pur_order.actual_receipt_amount_with_tax IS '实际入库金额（含税）';
COMMENT ON COLUMN pur_order.actual_return_amount           IS '实际退料金额（未税）';
COMMENT ON COLUMN pur_order.actual_return_amount_with_tax  IS '实际退料金额（含税）';
COMMENT ON COLUMN pur_order.remark                         IS '备注';
COMMENT ON COLUMN pur_order.version                        IS '乐观锁版本号';
COMMENT ON COLUMN pur_order.wf_instance_id                 IS '审批流程实例ID';
COMMENT ON COLUMN pur_order.approved_by                    IS '审核人用户ID';
COMMENT ON COLUMN pur_order.approved_at                    IS '审核时间';
COMMENT ON COLUMN pur_order.created_by                     IS '创建人用户ID';
COMMENT ON COLUMN pur_order.updated_by                     IS '更新人用户ID';
COMMENT ON COLUMN pur_order.created_at                     IS '创建时间';
COMMENT ON COLUMN pur_order.updated_at                     IS '更新时间';
COMMENT ON COLUMN pur_order.deleted_at                     IS '软删除时间，为空表示未删除';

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

-- pur_order_item 字段备注
COMMENT ON COLUMN pur_order_item.id                   IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_order_item.order_id             IS '采购订单ID';
COMMENT ON COLUMN pur_order_item.line_no              IS '行号';
COMMENT ON COLUMN pur_order_item.item_id              IS '物料ID';
COMMENT ON COLUMN pur_order_item.unit_id              IS '计量单位ID';
COMMENT ON COLUMN pur_order_item.qty                  IS '采购数量';
COMMENT ON COLUMN pur_order_item.base_qty             IS '基本单位数量';
COMMENT ON COLUMN pur_order_item.linked_qty           IS '已关联下游数量';
COMMENT ON COLUMN pur_order_item.executed_qty         IS '已执行数量';
COMMENT ON COLUMN pur_order_item.returned_qty         IS '已退货数量';
COMMENT ON COLUMN pur_order_item.price                IS '单价（未税）';
COMMENT ON COLUMN pur_order_item.tax_rate             IS '税率';
COMMENT ON COLUMN pur_order_item.price_with_tax       IS '含税单价';
COMMENT ON COLUMN pur_order_item.discount_rate        IS '折扣率';
COMMENT ON COLUMN pur_order_item.amount               IS '金额（未税）';
COMMENT ON COLUMN pur_order_item.tax_amount           IS '税额';
COMMENT ON COLUMN pur_order_item.amount_with_tax      IS '金额（含税）';
COMMENT ON COLUMN pur_order_item.base_amount          IS '本位币金额（未税）';
COMMENT ON COLUMN pur_order_item.base_amount_with_tax IS '本位币金额（含税）';
COMMENT ON COLUMN pur_order_item.price_source         IS '价格来源';
COMMENT ON COLUMN pur_order_item.expected_date        IS '预计到货日期';
COMMENT ON COLUMN pur_order_item.warehouse_id         IS '收货仓库ID';
COMMENT ON COLUMN pur_order_item.src_type             IS '来源单据类型';
COMMENT ON COLUMN pur_order_item.src_id               IS '来源单据ID';
COMMENT ON COLUMN pur_order_item.src_line_id          IS '来源单据行ID';
COMMENT ON COLUMN pur_order_item.closed               IS '是否已关闭';
COMMENT ON COLUMN pur_order_item.remark               IS '备注';

CREATE INDEX IF NOT EXISTS ix_pur_order_item_head ON pur_order_item (order_id, line_no);
CREATE INDEX IF NOT EXISTS ix_pur_order_item_item ON pur_order_item (item_id);

-- 7. 采购入库单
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

-- pur_receipt 字段备注
COMMENT ON COLUMN pur_receipt.id                    IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_receipt.bill_no               IS '采购入库单号';
COMMENT ON COLUMN pur_receipt.bill_date             IS '单据日期';
COMMENT ON COLUMN pur_receipt.supplier_id           IS '供应商ID';
COMMENT ON COLUMN pur_receipt.warehouse_id          IS '入库仓库ID';
COMMENT ON COLUMN pur_receipt.order_id              IS '来源采购订单ID';
COMMENT ON COLUMN pur_receipt.purchase_mode         IS '采购模式：formal正式采购 / sporadic零散采购';
COMMENT ON COLUMN pur_receipt.platform_type         IS '电商平台类型';
COMMENT ON COLUMN pur_receipt.shop_name             IS '店铺名称';
COMMENT ON COLUMN pur_receipt.ext_order_no          IS '外部平台订单号';
COMMENT ON COLUMN pur_receipt.tracking_no           IS '物流单号';
COMMENT ON COLUMN pur_receipt.buyer_id              IS '采购人用户ID';
COMMENT ON COLUMN pur_receipt.currency_code         IS '币种编码';
COMMENT ON COLUMN pur_receipt.exchange_rate         IS '汇率';
COMMENT ON COLUMN pur_receipt.tax_included          IS '是否含税';
COMMENT ON COLUMN pur_receipt.source_channel        IS '来源渠道';
COMMENT ON COLUMN pur_receipt.doc_status            IS '单据状态';
COMMENT ON COLUMN pur_receipt.exec_status           IS '执行状态';
COMMENT ON COLUMN pur_receipt.post_seq              IS '过账序号';
COMMENT ON COLUMN pur_receipt.total_qty             IS '总数量';
COMMENT ON COLUMN pur_receipt.total_amount          IS '总金额（未税）';
COMMENT ON COLUMN pur_receipt.total_tax_amount      IS '总税额';
COMMENT ON COLUMN pur_receipt.total_amount_with_tax IS '总金额（含税）';
COMMENT ON COLUMN pur_receipt.base_amount           IS '本位币金额（未税）';
COMMENT ON COLUMN pur_receipt.base_amount_with_tax  IS '本位币金额（含税）';
COMMENT ON COLUMN pur_receipt.on_time_delivery      IS '是否按时到货';
COMMENT ON COLUMN pur_receipt.remark                IS '备注';
COMMENT ON COLUMN pur_receipt.version               IS '乐观锁版本号';
COMMENT ON COLUMN pur_receipt.wf_instance_id        IS '审批流程实例ID';
COMMENT ON COLUMN pur_receipt.approved_by           IS '审核人用户ID';
COMMENT ON COLUMN pur_receipt.approved_at           IS '审核时间';
COMMENT ON COLUMN pur_receipt.created_by            IS '创建人用户ID';
COMMENT ON COLUMN pur_receipt.updated_by            IS '更新人用户ID';
COMMENT ON COLUMN pur_receipt.created_at            IS '创建时间';
COMMENT ON COLUMN pur_receipt.updated_at            IS '更新时间';
COMMENT ON COLUMN pur_receipt.deleted_at            IS '软删除时间，为空表示未删除';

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

-- pur_receipt_item 字段备注
COMMENT ON COLUMN pur_receipt_item.id                   IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_receipt_item.receipt_id           IS '采购入库单ID';
COMMENT ON COLUMN pur_receipt_item.line_no              IS '行号';
COMMENT ON COLUMN pur_receipt_item.po_id                IS '采购订单ID';
COMMENT ON COLUMN pur_receipt_item.po_item_id           IS '采购订单行ID';
COMMENT ON COLUMN pur_receipt_item.item_id              IS '物料ID';
COMMENT ON COLUMN pur_receipt_item.unit_id              IS '计量单位ID';
COMMENT ON COLUMN pur_receipt_item.qty                  IS '入库数量';
COMMENT ON COLUMN pur_receipt_item.base_qty             IS '基本单位数量';
COMMENT ON COLUMN pur_receipt_item.linked_qty           IS '已关联下游数量';
COMMENT ON COLUMN pur_receipt_item.returned_qty         IS '已退货数量';
COMMENT ON COLUMN pur_receipt_item.warehouse_id         IS '入库仓库ID';
COMMENT ON COLUMN pur_receipt_item.location_id          IS '库位ID';
COMMENT ON COLUMN pur_receipt_item.batch_no             IS '批次号';
COMMENT ON COLUMN pur_receipt_item.prod_date            IS '生产日期';
COMMENT ON COLUMN pur_receipt_item.expiry_date          IS '有效期至';
COMMENT ON COLUMN pur_receipt_item.serial_nos           IS '序列号列表 JSON';
COMMENT ON COLUMN pur_receipt_item.serial_pool_id       IS '序列号池ID';
COMMENT ON COLUMN pur_receipt_item.serial_count         IS '序列号数量';
COMMENT ON COLUMN pur_receipt_item.price                IS '单价（未税）';
COMMENT ON COLUMN pur_receipt_item.tax_rate             IS '税率';
COMMENT ON COLUMN pur_receipt_item.price_with_tax       IS '含税单价';
COMMENT ON COLUMN pur_receipt_item.amount               IS '金额（未税）';
COMMENT ON COLUMN pur_receipt_item.tax_amount           IS '税额';
COMMENT ON COLUMN pur_receipt_item.amount_with_tax      IS '金额（含税）';
COMMENT ON COLUMN pur_receipt_item.base_amount          IS '本位币金额（未税）';
COMMENT ON COLUMN pur_receipt_item.base_amount_with_tax IS '本位币金额（含税）';
COMMENT ON COLUMN pur_receipt_item.inv_unit_cost        IS '库存单位成本';
COMMENT ON COLUMN pur_receipt_item.inv_amount           IS '库存入库金额';
COMMENT ON COLUMN pur_receipt_item.on_time              IS '是否按时到货';
COMMENT ON COLUMN pur_receipt_item.product_url          IS '商品链接';
COMMENT ON COLUMN pur_receipt_item.remark               IS '备注';

CREATE INDEX IF NOT EXISTS ix_pur_receipt_item_head ON pur_receipt_item (receipt_id, line_no);
CREATE INDEX IF NOT EXISTS ix_pur_receipt_item_po ON pur_receipt_item (po_id, po_item_id);

-- 8. 采购退料单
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

-- pur_return 字段备注
COMMENT ON COLUMN pur_return.id                    IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_return.bill_no               IS '采购退料单号';
COMMENT ON COLUMN pur_return.bill_date             IS '单据日期';
COMMENT ON COLUMN pur_return.supplier_id           IS '供应商ID';
COMMENT ON COLUMN pur_return.warehouse_id          IS '退料出库仓库ID';
COMMENT ON COLUMN pur_return.receipt_id            IS '来源采购入库单ID';
COMMENT ON COLUMN pur_return.order_id              IS '来源采购订单ID';
COMMENT ON COLUMN pur_return.currency_code         IS '币种编码';
COMMENT ON COLUMN pur_return.exchange_rate         IS '汇率';
COMMENT ON COLUMN pur_return.tax_included          IS '是否含税';
COMMENT ON COLUMN pur_return.return_reason         IS '退料原因';
COMMENT ON COLUMN pur_return.is_quality_issue      IS '是否质量问题';
COMMENT ON COLUMN pur_return.source_channel        IS '来源渠道';
COMMENT ON COLUMN pur_return.doc_status            IS '单据状态';
COMMENT ON COLUMN pur_return.post_seq              IS '过账序号';
COMMENT ON COLUMN pur_return.total_qty             IS '总数量';
COMMENT ON COLUMN pur_return.total_amount          IS '总金额（未税）';
COMMENT ON COLUMN pur_return.total_tax_amount      IS '总税额';
COMMENT ON COLUMN pur_return.total_amount_with_tax IS '总金额（含税）';
COMMENT ON COLUMN pur_return.base_amount           IS '本位币金额（未税）';
COMMENT ON COLUMN pur_return.base_amount_with_tax  IS '本位币金额（含税）';
COMMENT ON COLUMN pur_return.remark                IS '备注';
COMMENT ON COLUMN pur_return.version               IS '乐观锁版本号';
COMMENT ON COLUMN pur_return.wf_instance_id        IS '审批流程实例ID';
COMMENT ON COLUMN pur_return.approved_by           IS '审核人用户ID';
COMMENT ON COLUMN pur_return.approved_at           IS '审核时间';
COMMENT ON COLUMN pur_return.created_by            IS '创建人用户ID';
COMMENT ON COLUMN pur_return.updated_by            IS '更新人用户ID';
COMMENT ON COLUMN pur_return.created_at            IS '创建时间';
COMMENT ON COLUMN pur_return.updated_at            IS '更新时间';
COMMENT ON COLUMN pur_return.deleted_at            IS '软删除时间，为空表示未删除';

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

-- pur_return_item 字段备注
COMMENT ON COLUMN pur_return_item.id                   IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_return_item.return_id            IS '采购退料单ID';
COMMENT ON COLUMN pur_return_item.line_no              IS '行号';
COMMENT ON COLUMN pur_return_item.receipt_id           IS '来源采购入库单ID';
COMMENT ON COLUMN pur_return_item.receipt_item_id      IS '来源采购入库单行ID';
COMMENT ON COLUMN pur_return_item.po_id                IS '采购订单ID';
COMMENT ON COLUMN pur_return_item.po_item_id           IS '采购订单行ID';
COMMENT ON COLUMN pur_return_item.item_id              IS '物料ID';
COMMENT ON COLUMN pur_return_item.unit_id              IS '计量单位ID';
COMMENT ON COLUMN pur_return_item.qty                  IS '退料数量';
COMMENT ON COLUMN pur_return_item.base_qty             IS '基本单位数量';
COMMENT ON COLUMN pur_return_item.warehouse_id         IS '退料出库仓库ID';
COMMENT ON COLUMN pur_return_item.location_id          IS '库位ID';
COMMENT ON COLUMN pur_return_item.batch_no             IS '批次号';
COMMENT ON COLUMN pur_return_item.serial_nos           IS '序列号列表 JSON';
COMMENT ON COLUMN pur_return_item.serial_pool_id       IS '序列号池ID';
COMMENT ON COLUMN pur_return_item.serial_count         IS '序列号数量';
COMMENT ON COLUMN pur_return_item.price                IS '单价（未税）';
COMMENT ON COLUMN pur_return_item.tax_rate             IS '税率';
COMMENT ON COLUMN pur_return_item.price_with_tax       IS '含税单价';
COMMENT ON COLUMN pur_return_item.amount               IS '金额（未税）';
COMMENT ON COLUMN pur_return_item.tax_amount           IS '税额';
COMMENT ON COLUMN pur_return_item.amount_with_tax      IS '金额（含税）';
COMMENT ON COLUMN pur_return_item.base_amount          IS '本位币金额（未税）';
COMMENT ON COLUMN pur_return_item.base_amount_with_tax IS '本位币金额（含税）';
COMMENT ON COLUMN pur_return_item.inv_unit_cost        IS '库存单位成本';
COMMENT ON COLUMN pur_return_item.inv_amount           IS '库存出库金额';
COMMENT ON COLUMN pur_return_item.remark               IS '备注';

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

-- pur_order_change 字段备注
COMMENT ON COLUMN pur_order_change.id                  IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_order_change.bill_no             IS '采购变更单号';
COMMENT ON COLUMN pur_order_change.bill_date           IS '单据日期';
COMMENT ON COLUMN pur_order_change.order_id            IS '采购订单ID';
COMMENT ON COLUMN pur_order_change.order_bill_no       IS '采购订单编号';
COMMENT ON COLUMN pur_order_change.supplier_id         IS '供应商ID';
COMMENT ON COLUMN pur_order_change.change_seq          IS '变更序号';
COMMENT ON COLUMN pur_order_change.change_reason       IS '变更原因';
COMMENT ON COLUMN pur_order_change.doc_status          IS '单据状态';
COMMENT ON COLUMN pur_order_change.old_total_qty       IS '原总数量';
COMMENT ON COLUMN pur_order_change.new_total_qty       IS '新总数量';
COMMENT ON COLUMN pur_order_change.old_amount_with_tax IS '原含税总金额';
COMMENT ON COLUMN pur_order_change.new_amount_with_tax IS '新含税总金额';
COMMENT ON COLUMN pur_order_change.remark              IS '备注';
COMMENT ON COLUMN pur_order_change.version             IS '乐观锁版本号';
COMMENT ON COLUMN pur_order_change.wf_instance_id      IS '审批流程实例ID';
COMMENT ON COLUMN pur_order_change.approved_by         IS '审核人用户ID';
COMMENT ON COLUMN pur_order_change.approved_at         IS '审核时间';
COMMENT ON COLUMN pur_order_change.created_by          IS '创建人用户ID';
COMMENT ON COLUMN pur_order_change.updated_by          IS '更新人用户ID';
COMMENT ON COLUMN pur_order_change.created_at          IS '创建时间';
COMMENT ON COLUMN pur_order_change.updated_at          IS '更新时间';
COMMENT ON COLUMN pur_order_change.deleted_at          IS '软删除时间，为空表示未删除';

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

-- pur_order_change_item 字段备注
COMMENT ON COLUMN pur_order_change_item.id                 IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_order_change_item.change_id          IS '采购变更单ID';
COMMENT ON COLUMN pur_order_change_item.line_no            IS '行号';
COMMENT ON COLUMN pur_order_change_item.change_type        IS '变更类型：modify修改 / add新增 / cancel取消';
COMMENT ON COLUMN pur_order_change_item.order_item_id      IS '采购订单行ID';
COMMENT ON COLUMN pur_order_change_item.item_id            IS '物料ID';
COMMENT ON COLUMN pur_order_change_item.unit_id            IS '计量单位ID';
COMMENT ON COLUMN pur_order_change_item.old_qty            IS '原数量';
COMMENT ON COLUMN pur_order_change_item.new_qty            IS '新数量';
COMMENT ON COLUMN pur_order_change_item.executed_qty       IS '已执行数量';
COMMENT ON COLUMN pur_order_change_item.old_price          IS '原单价（未税）';
COMMENT ON COLUMN pur_order_change_item.new_price          IS '新单价（未税）';
COMMENT ON COLUMN pur_order_change_item.old_price_with_tax IS '原含税单价';
COMMENT ON COLUMN pur_order_change_item.new_price_with_tax IS '新含税单价';
COMMENT ON COLUMN pur_order_change_item.old_tax_rate       IS '原税率';
COMMENT ON COLUMN pur_order_change_item.new_tax_rate       IS '新税率';
COMMENT ON COLUMN pur_order_change_item.old_expected_date  IS '原预计到货日期';
COMMENT ON COLUMN pur_order_change_item.new_expected_date  IS '新预计到货日期';
COMMENT ON COLUMN pur_order_change_item.old_closed         IS '原关闭状态';
COMMENT ON COLUMN pur_order_change_item.new_closed         IS '新关闭状态';
COMMENT ON COLUMN pur_order_change_item.remark             IS '备注';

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

-- pur_price_change 字段备注
COMMENT ON COLUMN pur_price_change.id                 IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_price_change.bill_no            IS '采购调价单号';
COMMENT ON COLUMN pur_price_change.bill_date          IS '单据日期';
COMMENT ON COLUMN pur_price_change.price_list_id      IS '采购价目表ID';
COMMENT ON COLUMN pur_price_change.price_list_bill_no IS '价目表编号';
COMMENT ON COLUMN pur_price_change.scope              IS '适用范围：supplier按供应商 / general通用';
COMMENT ON COLUMN pur_price_change.supplier_id        IS '供应商ID';
COMMENT ON COLUMN pur_price_change.price_type         IS '价格类型：purchase采购 / outsource委外 / vmi寄售';
COMMENT ON COLUMN pur_price_change.currency_code      IS '币种编码';
COMMENT ON COLUMN pur_price_change.tax_included       IS '是否含税';
COMMENT ON COLUMN pur_price_change.change_seq         IS '变更序号';
COMMENT ON COLUMN pur_price_change.change_reason      IS '调价原因';
COMMENT ON COLUMN pur_price_change.doc_status         IS '单据状态';
COMMENT ON COLUMN pur_price_change.remark             IS '备注';
COMMENT ON COLUMN pur_price_change.version            IS '乐观锁版本号';
COMMENT ON COLUMN pur_price_change.wf_instance_id     IS '审批流程实例ID';
COMMENT ON COLUMN pur_price_change.approved_by        IS '审核人用户ID';
COMMENT ON COLUMN pur_price_change.approved_at        IS '审核时间';
COMMENT ON COLUMN pur_price_change.created_by         IS '创建人用户ID';
COMMENT ON COLUMN pur_price_change.updated_by         IS '更新人用户ID';
COMMENT ON COLUMN pur_price_change.created_at         IS '创建时间';
COMMENT ON COLUMN pur_price_change.updated_at         IS '更新时间';
COMMENT ON COLUMN pur_price_change.deleted_at         IS '软删除时间，为空表示未删除';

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

-- pur_price_change_item 字段备注
COMMENT ON COLUMN pur_price_change_item.id                 IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_price_change_item.change_id          IS '采购调价单ID';
COMMENT ON COLUMN pur_price_change_item.line_no            IS '行号';
COMMENT ON COLUMN pur_price_change_item.change_type        IS '变更类型：modify调价 / add新增 / cancel停用';
COMMENT ON COLUMN pur_price_change_item.price_list_item_id IS '原价目表明细ID';
COMMENT ON COLUMN pur_price_change_item.item_id            IS '物料ID';
COMMENT ON COLUMN pur_price_change_item.unit_id            IS '计量单位ID';
COMMENT ON COLUMN pur_price_change_item.min_qty            IS '最小起订量';
COMMENT ON COLUMN pur_price_change_item.old_price          IS '原单价（未税）';
COMMENT ON COLUMN pur_price_change_item.new_price          IS '新单价（未税）';
COMMENT ON COLUMN pur_price_change_item.old_tax_rate       IS '原税率';
COMMENT ON COLUMN pur_price_change_item.new_tax_rate       IS '新税率';
COMMENT ON COLUMN pur_price_change_item.old_price_with_tax IS '原含税单价';
COMMENT ON COLUMN pur_price_change_item.new_price_with_tax IS '新含税单价';
COMMENT ON COLUMN pur_price_change_item.old_lead_time_days IS '原交货提前期（天）';
COMMENT ON COLUMN pur_price_change_item.new_lead_time_days IS '新交货提前期（天）';
COMMENT ON COLUMN pur_price_change_item.old_closed         IS '原停用状态';
COMMENT ON COLUMN pur_price_change_item.new_closed         IS '新停用状态';
COMMENT ON COLUMN pur_price_change_item.remark             IS '备注';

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

-- pur_rfq 字段备注
COMMENT ON COLUMN pur_rfq.id                   IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_rfq.bill_no              IS '询价单号';
COMMENT ON COLUMN pur_rfq.title                IS '询价标题';
COMMENT ON COLUMN pur_rfq.bill_date            IS '单据日期';
COMMENT ON COLUMN pur_rfq.deadline_at          IS '报价截止时间';
COMMENT ON COLUMN pur_rfq.buyer_id             IS '采购员用户ID';
COMMENT ON COLUMN pur_rfq.dept_id              IS '采购部门ID';
COMMENT ON COLUMN pur_rfq.currency_code        IS '币种编码';
COMMENT ON COLUMN pur_rfq.tax_included         IS '是否含税';
COMMENT ON COLUMN pur_rfq.source_pr_id         IS '来源采购申请ID';
COMMENT ON COLUMN pur_rfq.doc_status           IS '单据状态';
COMMENT ON COLUMN pur_rfq.rfq_status           IS '询价状态：draft草稿 / inquiring询价中 / evaluating比价中 / awarded已定标 / closed已关闭';
COMMENT ON COLUMN pur_rfq.award_status         IS '定标审批状态：空未发起 / draft草稿 / pending审批中 / rejected已驳回 / approved已通过';
COMMENT ON COLUMN pur_rfq.award_wf_instance_id IS '定标审批流程实例ID';
COMMENT ON COLUMN pur_rfq.awarded_at           IS '定标时间';
COMMENT ON COLUMN pur_rfq.award_reason         IS '定标理由';
COMMENT ON COLUMN pur_rfq.closed               IS '是否已关闭';
COMMENT ON COLUMN pur_rfq.closed_by            IS '关闭人用户ID';
COMMENT ON COLUMN pur_rfq.closed_at            IS '关闭时间';
COMMENT ON COLUMN pur_rfq.close_reason         IS '关闭原因';
COMMENT ON COLUMN pur_rfq.remark               IS '备注';
COMMENT ON COLUMN pur_rfq.version              IS '乐观锁版本号';
COMMENT ON COLUMN pur_rfq.wf_instance_id       IS '审批流程实例ID';
COMMENT ON COLUMN pur_rfq.approved_by          IS '审核人用户ID';
COMMENT ON COLUMN pur_rfq.approved_at          IS '审核时间';
COMMENT ON COLUMN pur_rfq.created_by           IS '创建人用户ID';
COMMENT ON COLUMN pur_rfq.updated_by           IS '更新人用户ID';
COMMENT ON COLUMN pur_rfq.created_at           IS '创建时间';
COMMENT ON COLUMN pur_rfq.updated_at           IS '更新时间';
COMMENT ON COLUMN pur_rfq.deleted_at           IS '软删除时间，为空表示未删除';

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

-- pur_rfq_item 字段备注
COMMENT ON COLUMN pur_rfq_item.id                    IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_rfq_item.rfq_id                IS '询价单ID';
COMMENT ON COLUMN pur_rfq_item.line_no               IS '行号';
COMMENT ON COLUMN pur_rfq_item.item_id               IS '物料ID';
COMMENT ON COLUMN pur_rfq_item.unit_id               IS '计量单位ID';
COMMENT ON COLUMN pur_rfq_item.qty                   IS '询价数量';
COMMENT ON COLUMN pur_rfq_item.required_date         IS '需求日期';
COMMENT ON COLUMN pur_rfq_item.target_price          IS '目标单价';
COMMENT ON COLUMN pur_rfq_item.src_type              IS '来源单据类型';
COMMENT ON COLUMN pur_rfq_item.src_id                IS '来源单据ID';
COMMENT ON COLUMN pur_rfq_item.src_line_id           IS '来源单据行ID';
COMMENT ON COLUMN pur_rfq_item.awarded_quote_item_id IS '中标报价行ID';
COMMENT ON COLUMN pur_rfq_item.awarded_supplier_id   IS '中标供应商ID';
COMMENT ON COLUMN pur_rfq_item.awarded_price         IS '中标单价';
COMMENT ON COLUMN pur_rfq_item.remark                IS '备注';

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

-- pur_rfq_supplier 字段备注
COMMENT ON COLUMN pur_rfq_supplier.id            IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_rfq_supplier.rfq_id        IS '询价单ID';
COMMENT ON COLUMN pur_rfq_supplier.supplier_id   IS '受邀供应商ID';
COMMENT ON COLUMN pur_rfq_supplier.invite_status IS '邀请状态：invited已邀请 / quoted已报价 / declined已拒绝';
COMMENT ON COLUMN pur_rfq_supplier.quote_id      IS '对应报价单ID';
COMMENT ON COLUMN pur_rfq_supplier.quoted_at     IS '报价时间';
COMMENT ON COLUMN pur_rfq_supplier.contact_name  IS '联系人姓名';
COMMENT ON COLUMN pur_rfq_supplier.contact_phone IS '联系电话';
COMMENT ON COLUMN pur_rfq_supplier.remark        IS '备注';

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

-- pur_quote 字段备注
COMMENT ON COLUMN pur_quote.id                    IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_quote.bill_no               IS '报价单号';
COMMENT ON COLUMN pur_quote.rfq_id                IS '关联询价单ID';
COMMENT ON COLUMN pur_quote.rfq_bill_no           IS '询价单编号';
COMMENT ON COLUMN pur_quote.supplier_id           IS '供应商ID';
COMMENT ON COLUMN pur_quote.quote_date            IS '报价日期';
COMMENT ON COLUMN pur_quote.valid_from            IS '有效期起';
COMMENT ON COLUMN pur_quote.valid_to              IS '有效期止';
COMMENT ON COLUMN pur_quote.currency_code         IS '币种编码';
COMMENT ON COLUMN pur_quote.exchange_rate         IS '汇率';
COMMENT ON COLUMN pur_quote.tax_included          IS '是否含税';
COMMENT ON COLUMN pur_quote.doc_status            IS '单据状态';
COMMENT ON COLUMN pur_quote.quote_status          IS '报价状态：draft草稿 / confirmed已确认 / awarded已中标 / rejected未中标 / expired已过期';
COMMENT ON COLUMN pur_quote.total_amount          IS '总金额（未税）';
COMMENT ON COLUMN pur_quote.total_tax_amount      IS '总税额';
COMMENT ON COLUMN pur_quote.total_amount_with_tax IS '总金额（含税）';
COMMENT ON COLUMN pur_quote.base_amount           IS '本位币金额（未税）';
COMMENT ON COLUMN pur_quote.base_amount_with_tax  IS '本位币金额（含税）';
COMMENT ON COLUMN pur_quote.remark                IS '备注';
COMMENT ON COLUMN pur_quote.version               IS '乐观锁版本号';
COMMENT ON COLUMN pur_quote.wf_instance_id        IS '审批流程实例ID';
COMMENT ON COLUMN pur_quote.approved_by           IS '审核人用户ID';
COMMENT ON COLUMN pur_quote.approved_at           IS '审核时间';
COMMENT ON COLUMN pur_quote.created_by            IS '创建人用户ID';
COMMENT ON COLUMN pur_quote.updated_by            IS '更新人用户ID';
COMMENT ON COLUMN pur_quote.created_at            IS '创建时间';
COMMENT ON COLUMN pur_quote.updated_at            IS '更新时间';
COMMENT ON COLUMN pur_quote.deleted_at            IS '软删除时间，为空表示未删除';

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

-- pur_quote_item 字段备注
COMMENT ON COLUMN pur_quote_item.id              IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_quote_item.quote_id        IS '报价单ID';
COMMENT ON COLUMN pur_quote_item.rfq_item_id     IS '询价行ID';
COMMENT ON COLUMN pur_quote_item.line_no         IS '行号';
COMMENT ON COLUMN pur_quote_item.item_id         IS '物料ID';
COMMENT ON COLUMN pur_quote_item.unit_id         IS '计量单位ID';
COMMENT ON COLUMN pur_quote_item.qty             IS '报价数量';
COMMENT ON COLUMN pur_quote_item.min_qty         IS '最小起订量';
COMMENT ON COLUMN pur_quote_item.price           IS '单价（未税）';
COMMENT ON COLUMN pur_quote_item.tax_rate        IS '税率';
COMMENT ON COLUMN pur_quote_item.price_with_tax  IS '含税单价';
COMMENT ON COLUMN pur_quote_item.amount          IS '金额（未税）';
COMMENT ON COLUMN pur_quote_item.tax_amount      IS '税额';
COMMENT ON COLUMN pur_quote_item.amount_with_tax IS '金额（含税）';
COMMENT ON COLUMN pur_quote_item.lead_time_days  IS '交货提前期（天）';
COMMENT ON COLUMN pur_quote_item.is_winner       IS '是否中标';
COMMENT ON COLUMN pur_quote_item.win_qty         IS '中标数量';
COMMENT ON COLUMN pur_quote_item.remark          IS '备注';

CREATE INDEX IF NOT EXISTS ix_pur_quote_item_head ON pur_quote_item (quote_id, line_no);
CREATE INDEX IF NOT EXISTS ix_pur_quote_item_item ON pur_quote_item (item_id);

-- ============================================================================
-- 增量升级（可重复执行）：采购申请单补齐计价口径与税额字段
-- ============================================================================
ALTER TABLE pur_requisition ADD COLUMN IF NOT EXISTS tax_included BOOLEAN NOT NULL DEFAULT TRUE;
COMMENT ON COLUMN pur_requisition.tax_included IS '是否含税';

ALTER TABLE pur_requisition ADD COLUMN IF NOT EXISTS est_tax_amount NUMERIC(20,2) NOT NULL DEFAULT 0;
COMMENT ON COLUMN pur_requisition.est_tax_amount IS '预计税额';

ALTER TABLE pur_requisition_item ADD COLUMN IF NOT EXISTS est_tax_amount NUMERIC(20,2) NOT NULL DEFAULT 0;
COMMENT ON COLUMN pur_requisition_item.est_tax_amount IS '预计税额';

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

-- pur_shipment 字段备注
COMMENT ON COLUMN pur_shipment.id                  IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_shipment.shipment_no         IS '发运单号';
COMMENT ON COLUMN pur_shipment.supplier_id         IS '供应商ID';
COMMENT ON COLUMN pur_shipment.warehouse_id        IS '收货仓库ID';
COMMENT ON COLUMN pur_shipment.order_ids           IS '关联采购订单ID列表 JSON';
COMMENT ON COLUMN pur_shipment.order_nos           IS '关联采购订单编号列表（逗号分隔）';
COMMENT ON COLUMN pur_shipment.receipt_ids         IS '关联采购入库单ID列表 JSON';
COMMENT ON COLUMN pur_shipment.receipt_nos         IS '关联采购入库单编号列表（逗号分隔）';
COMMENT ON COLUMN pur_shipment.carrier             IS '承运商';
COMMENT ON COLUMN pur_shipment.tracking_no         IS '物流单号';
COMMENT ON COLUMN pur_shipment.ship_status         IS '发运状态：pending待发货 / shipped已发货 / delivered已签收 / cancelled已取消';
COMMENT ON COLUMN pur_shipment.shipped_at          IS '发货时间';
COMMENT ON COLUMN pur_shipment.expected_arrival_at IS '预计到货日期';
COMMENT ON COLUMN pur_shipment.delivered_at        IS '签收时间';
COMMENT ON COLUMN pur_shipment.sender_name         IS '发货人姓名';
COMMENT ON COLUMN pur_shipment.sender_phone        IS '发货人电话';
COMMENT ON COLUMN pur_shipment.shipping_address    IS '收货地址';
COMMENT ON COLUMN pur_shipment.freight_amount      IS '运费金额';
COMMENT ON COLUMN pur_shipment.freight_payer       IS '运费承担方：supplier供应商 / buyer采购方';
COMMENT ON COLUMN pur_shipment.receipt_note        IS '签收回执说明';
COMMENT ON COLUMN pur_shipment.remark              IS '备注';
COMMENT ON COLUMN pur_shipment.version             IS '乐观锁版本号';
COMMENT ON COLUMN pur_shipment.created_by          IS '创建人用户ID';
COMMENT ON COLUMN pur_shipment.updated_by          IS '更新人用户ID';
COMMENT ON COLUMN pur_shipment.created_at          IS '创建时间';
COMMENT ON COLUMN pur_shipment.updated_at          IS '更新时间';
COMMENT ON COLUMN pur_shipment.deleted_at          IS '软删除时间，为空表示未删除';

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

-- pur_receive 字段备注
COMMENT ON COLUMN pur_receive.id                    IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_receive.bill_no               IS '收料单号';
COMMENT ON COLUMN pur_receive.bill_date             IS '单据日期';
COMMENT ON COLUMN pur_receive.supplier_id           IS '供应商ID';
COMMENT ON COLUMN pur_receive.order_id              IS '来源采购订单ID';
COMMENT ON COLUMN pur_receive.warehouse_id          IS '默认入库仓库ID';
COMMENT ON COLUMN pur_receive.receive_dept_id       IS '收料部门ID';
COMMENT ON COLUMN pur_receive.receiver_id           IS '收料人用户ID';
COMMENT ON COLUMN pur_receive.purchase_mode         IS '采购模式：formal正式采购 / sporadic零散采购';
COMMENT ON COLUMN pur_receive.platform_type         IS '电商平台类型';
COMMENT ON COLUMN pur_receive.shop_name             IS '店铺名称';
COMMENT ON COLUMN pur_receive.ext_order_no          IS '外部平台订单号';
COMMENT ON COLUMN pur_receive.tracking_no           IS '物流单号';
COMMENT ON COLUMN pur_receive.buyer_id              IS '采购人用户ID';
COMMENT ON COLUMN pur_receive.currency_code         IS '币种编码';
COMMENT ON COLUMN pur_receive.exchange_rate         IS '汇率';
COMMENT ON COLUMN pur_receive.tax_included          IS '是否含税';
COMMENT ON COLUMN pur_receive.source_channel        IS '来源渠道';
COMMENT ON COLUMN pur_receive.doc_status            IS '单据状态';
COMMENT ON COLUMN pur_receive.exec_status           IS '执行状态';
COMMENT ON COLUMN pur_receive.total_qty             IS '收料总数量';
COMMENT ON COLUMN pur_receive.stock_qty             IS '入库物料数量';
COMMENT ON COLUMN pur_receive.non_stock_qty         IS '非入库物料数量';
COMMENT ON COLUMN pur_receive.total_amount          IS '总金额（未税）';
COMMENT ON COLUMN pur_receive.total_tax_amount      IS '总税额';
COMMENT ON COLUMN pur_receive.total_amount_with_tax IS '总金额（含税）';
COMMENT ON COLUMN pur_receive.base_amount           IS '本位币金额（未税）';
COMMENT ON COLUMN pur_receive.base_amount_with_tax  IS '本位币金额（含税）';
COMMENT ON COLUMN pur_receive.on_time_delivery      IS '是否按时到货';
COMMENT ON COLUMN pur_receive.remark                IS '备注';
COMMENT ON COLUMN pur_receive.version               IS '乐观锁版本号';
COMMENT ON COLUMN pur_receive.wf_instance_id        IS '审批流程实例ID';
COMMENT ON COLUMN pur_receive.approved_by           IS '审核人用户ID';
COMMENT ON COLUMN pur_receive.approved_at           IS '审核时间';
COMMENT ON COLUMN pur_receive.created_by            IS '创建人用户ID';
COMMENT ON COLUMN pur_receive.updated_by            IS '更新人用户ID';
COMMENT ON COLUMN pur_receive.created_at            IS '创建时间';
COMMENT ON COLUMN pur_receive.updated_at            IS '更新时间';
COMMENT ON COLUMN pur_receive.deleted_at            IS '软删除时间，为空表示未删除';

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

-- pur_receive_item 字段备注
COMMENT ON COLUMN pur_receive_item.id                   IS '主键ID（UUIDv7）';
COMMENT ON COLUMN pur_receive_item.receive_id           IS '收料单ID';
COMMENT ON COLUMN pur_receive_item.line_no              IS '行号';
COMMENT ON COLUMN pur_receive_item.po_id                IS '采购订单ID';
COMMENT ON COLUMN pur_receive_item.po_item_id           IS '采购订单行ID';
COMMENT ON COLUMN pur_receive_item.item_id              IS '物料ID';
COMMENT ON COLUMN pur_receive_item.unit_id              IS '计量单位ID';
COMMENT ON COLUMN pur_receive_item.need_stock           IS '是否需入库';
COMMENT ON COLUMN pur_receive_item.qty                  IS '收料数量';
COMMENT ON COLUMN pur_receive_item.base_qty             IS '基本单位数量';
COMMENT ON COLUMN pur_receive_item.linked_qty           IS '已关联下游数量';
COMMENT ON COLUMN pur_receive_item.stocked_qty          IS '已入库数量';
COMMENT ON COLUMN pur_receive_item.warehouse_id         IS '入库仓库ID';
COMMENT ON COLUMN pur_receive_item.receive_dept_id      IS '收料部门ID';
COMMENT ON COLUMN pur_receive_item.receiver_id          IS '收料人用户ID';
COMMENT ON COLUMN pur_receive_item.price                IS '单价（未税）';
COMMENT ON COLUMN pur_receive_item.tax_rate             IS '税率';
COMMENT ON COLUMN pur_receive_item.price_with_tax       IS '含税单价';
COMMENT ON COLUMN pur_receive_item.amount               IS '金额（未税）';
COMMENT ON COLUMN pur_receive_item.tax_amount           IS '税额';
COMMENT ON COLUMN pur_receive_item.amount_with_tax      IS '金额（含税）';
COMMENT ON COLUMN pur_receive_item.base_amount          IS '本位币金额（未税）';
COMMENT ON COLUMN pur_receive_item.base_amount_with_tax IS '本位币金额（含税）';
COMMENT ON COLUMN pur_receive_item.on_time              IS '是否按时到货';
COMMENT ON COLUMN pur_receive_item.product_url          IS '商品链接';
COMMENT ON COLUMN pur_receive_item.remark               IS '备注';

CREATE INDEX IF NOT EXISTS ix_pur_receive_item_head ON pur_receive_item (receive_id, line_no);
CREATE INDEX IF NOT EXISTS ix_pur_receive_item_po ON pur_receive_item (po_id, po_item_id);
CREATE INDEX IF NOT EXISTS ix_pur_receive_item_item ON pur_receive_item (item_id);

-- 增量升级（可重复执行）：采购入库单关联来源收料单
ALTER TABLE pur_receipt ADD COLUMN IF NOT EXISTS receive_id UUID;
COMMENT ON COLUMN pur_receipt.receive_id IS '来源收料单ID';

ALTER TABLE pur_receipt_item ADD COLUMN IF NOT EXISTS receive_id UUID;
COMMENT ON COLUMN pur_receipt_item.receive_id IS '来源收料单ID';

ALTER TABLE pur_receipt_item ADD COLUMN IF NOT EXISTS receive_item_id UUID;
COMMENT ON COLUMN pur_receipt_item.receive_item_id IS '来源收料单行ID';

CREATE INDEX IF NOT EXISTS ix_pur_receipt_receive ON pur_receipt (receive_id) WHERE deleted_at IS NULL AND receive_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS ix_pur_receipt_item_receive ON pur_receipt_item (receive_id, receive_item_id) WHERE receive_id IS NOT NULL;

-- ============================================================================
-- 增量升级（可重复执行）：采购询价单定标审批流状态字段
-- ============================================================================
ALTER TABLE pur_rfq ADD COLUMN IF NOT EXISTS award_status VARCHAR(16) NOT NULL DEFAULT '';
ALTER TABLE pur_rfq ADD COLUMN IF NOT EXISTS award_wf_instance_id UUID;
UPDATE pur_rfq SET award_status = 'approved' WHERE rfq_status = 'awarded' AND award_status = '';

-- ============================================================================
-- 增量升级（可重复执行）：移除零散采购财务/报销字段（当前无财务模块）
-- ============================================================================
ALTER TABLE pur_receipt DROP COLUMN IF EXISTS payer_id;
ALTER TABLE pur_receipt DROP COLUMN IF EXISTS pay_method;
ALTER TABLE pur_receipt DROP COLUMN IF EXISTS reimburse_no;
ALTER TABLE pur_receive DROP COLUMN IF EXISTS payer_id;
ALTER TABLE pur_receive DROP COLUMN IF EXISTS pay_method;
ALTER TABLE pur_receive DROP COLUMN IF EXISTS reimburse_no;


