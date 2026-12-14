-- pur 采购价目表优化升级补丁（既有库人工执行一次，可重复执行）
-- 说明：全新安装已包含在 schema.sql / tenant.sql / seed.sql 中，无需执行本文件；
--       既有库请先执行本补丁，再按需执行 seed.sql 与 tenant.sql（多租户场景）。

-- 1. 扩展 pur_price_list（通用价目表 / 价格类型 / 默认标记 / 手动截止 / 到期替换追踪）
ALTER TABLE pur_price_list ADD COLUMN IF NOT EXISTS name             VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE pur_price_list ADD COLUMN IF NOT EXISTS scope            VARCHAR(16)  NOT NULL DEFAULT 'supplier';
ALTER TABLE pur_price_list ALTER COLUMN supplier_id DROP NOT NULL;
ALTER TABLE pur_price_list ADD COLUMN IF NOT EXISTS price_type       VARCHAR(16)  NOT NULL DEFAULT 'purchase';
ALTER TABLE pur_price_list ADD COLUMN IF NOT EXISTS is_default       BOOLEAN      NOT NULL DEFAULT FALSE;
ALTER TABLE pur_price_list ADD COLUMN IF NOT EXISTS closed           BOOLEAN      NOT NULL DEFAULT FALSE;
ALTER TABLE pur_price_list ADD COLUMN IF NOT EXISTS closed_by        UUID;
ALTER TABLE pur_price_list ADD COLUMN IF NOT EXISTS closed_at        TIMESTAMPTZ;
ALTER TABLE pur_price_list ADD COLUMN IF NOT EXISTS close_reason     VARCHAR(500) NOT NULL DEFAULT '';
ALTER TABLE pur_price_list ADD COLUMN IF NOT EXISTS replaced_from_id UUID;

DROP INDEX IF EXISTS ix_pur_price_list_supplier;
CREATE INDEX IF NOT EXISTS ix_pur_price_list_supplier
  ON pur_price_list (scope, supplier_id, price_type, doc_status, closed, effective_from)
  WHERE deleted_at IS NULL;

-- 2. 扩展 pur_price_list_item（行级停用标记）
ALTER TABLE pur_price_list_item ADD COLUMN IF NOT EXISTS closed BOOLEAN NOT NULL DEFAULT FALSE;

-- 3. 新增采购价目变更单（pur_price_change / pur_price_change_item）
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
CREATE INDEX IF NOT EXISTS ix_pur_price_change_wf ON pur_price_change (wf_instance_id) WHERE wf_instance_id IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_pur_price_change_pending ON pur_price_change (doc_status) WHERE doc_status = 'pending' AND deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS pur_price_change_item (
  id                 UUID PRIMARY KEY,
  change_id          UUID          NOT NULL REFERENCES pur_price_change(id) ON DELETE CASCADE,
  line_no            INT           NOT NULL,
  change_type        VARCHAR(16)   NOT NULL DEFAULT 'modify',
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

-- 4. 清理已移除的采购价目表反审核按钮权限（pur:price_list:unaudit）
DELETE FROM sys_role_menu WHERE menu_id = '00000000-0000-7000-8000-000000004015';
DELETE FROM sys_menu WHERE id = '00000000-0000-7000-8000-000000004015';
