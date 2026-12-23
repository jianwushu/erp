-- qms 质量管理模块（IQC 来料检验）表结构（PostgreSQL 16+，人工执行，严禁 AutoMigrate）
-- 在 erp 模式下执行（search_path=erp）；不含 tenant_id，多租户隔离由 sql/tenant.sql 注入。

-- 1. 按物料编码（IPN / item_code）维护 IQC 检验项模板
CREATE TABLE IF NOT EXISTS qms_iqc_inspection_template (
    id          uuid         PRIMARY KEY,
    item_code   varchar(128) NOT NULL,
    items       jsonb        NOT NULL DEFAULT '[]'::jsonb,
    update_emp  varchar(64)  NOT NULL DEFAULT '',
    created_by  uuid,
    created_at  timestamptz  NOT NULL DEFAULT now(),
    updated_by  uuid,
    updated_at  timestamptz  NOT NULL DEFAULT now(),
    deleted_at  timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_qms_iqc_template_item_code
    ON qms_iqc_inspection_template (item_code) WHERE deleted_at IS NULL;

-- 2. IQC 抽样与免检/加严转移策略
CREATE TABLE IF NOT EXISTS qms_iqc_rule (
    id                     uuid        PRIMARY KEY,
    supplier_id            uuid,
    item_id                uuid        NOT NULL,
    inspection_level       varchar(16) NOT NULL DEFAULT 'GII',
    aql_value              varchar(16) NOT NULL DEFAULT '1.0',
    current_stage          varchar(16) NOT NULL DEFAULT 'NORMAL',
    consecutive_pass       int         NOT NULL DEFAULT 0,
    consecutive_fail       int         NOT NULL DEFAULT 0,
    recent_results         jsonb       NOT NULL DEFAULT '[]'::jsonb,
    exempt_enabled         char(1)     NOT NULL DEFAULT 'N',
    exempt_threshold       int         NOT NULL DEFAULT 10,
    tightened_reject_limit int         NOT NULL DEFAULT 5,
    remark                 text        NOT NULL DEFAULT '',
    create_emp             varchar(64) NOT NULL DEFAULT '',
    update_emp             varchar(64) NOT NULL DEFAULT '',
    created_by             uuid,
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_by             uuid,
    updated_at             timestamptz NOT NULL DEFAULT now(),
    deleted_at             timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_qms_iqc_rule_sup_item
    ON qms_iqc_rule (COALESCE(supplier_id, '00000000-0000-0000-0000-000000000000'::uuid), item_id)
    WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_qms_iqc_rule_item
    ON qms_iqc_rule (item_id) WHERE deleted_at IS NULL;

-- 3. IQC 来料抽样检验单
CREATE TABLE IF NOT EXISTS qms_iqc_order (
    id                 uuid          PRIMARY KEY,
    order_no           varchar(64)   NOT NULL,
    receipt_id         uuid,
    receipt_no         varchar(64)   NOT NULL DEFAULT '',
    supplier_id        uuid,
    item_id            uuid          NOT NULL,
    lot_no             varchar(128)  NOT NULL DEFAULT '',
    lot_qty            numeric(20,6) NOT NULL DEFAULT 0,
    inspection_level   varchar(16)   NOT NULL DEFAULT 'GII',
    aql_value          varchar(16)   NOT NULL DEFAULT '1.0',
    strictness         varchar(16)   NOT NULL DEFAULT 'NORMAL',
    sample_code_letter varchar(16)   NOT NULL DEFAULT '',
    sample_size        int           NOT NULL DEFAULT 0,
    ac_qty             int           NOT NULL DEFAULT 0,
    re_qty             int           NOT NULL DEFAULT 1,
    inspected_qty      int           NOT NULL DEFAULT 0,
    defect_qty         int           NOT NULL DEFAULT 0,
    status             varchar(16)   NOT NULL DEFAULT 'PENDING',
    result             varchar(24)   NOT NULL DEFAULT 'PENDING',
    defect_details     jsonb         NOT NULL DEFAULT '[]'::jsonb,
    sample_serial_nos  jsonb         NOT NULL DEFAULT '[]'::jsonb,
    switching_log      text          NOT NULL DEFAULT '',
    inspector          varchar(64)   NOT NULL DEFAULT '',
    inspect_time       timestamptz,
    remark             text          NOT NULL DEFAULT '',
    create_emp         varchar(64)   NOT NULL DEFAULT '',
    update_emp         varchar(64)   NOT NULL DEFAULT '',
    created_by         uuid,
    created_at         timestamptz   NOT NULL DEFAULT now(),
    updated_by         uuid,
    updated_at         timestamptz   NOT NULL DEFAULT now(),
    deleted_at         timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_qms_iqc_order_no
    ON qms_iqc_order (order_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_qms_iqc_order_lot
    ON qms_iqc_order (lot_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_qms_iqc_order_sup_item
    ON qms_iqc_order (supplier_id, item_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_qms_iqc_order_receipt_item
    ON qms_iqc_order (receipt_id, item_id) WHERE deleted_at IS NULL AND receipt_id IS NOT NULL;

-- 增量字段兼容（已建表环境可安全重复执行）
ALTER TABLE qms_iqc_order
    ADD COLUMN IF NOT EXISTS sample_serial_nos jsonb NOT NULL DEFAULT '[]'::jsonb;
