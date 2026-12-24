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

-- qms_iqc_inspection_template 字段备注
COMMENT ON COLUMN qms_iqc_inspection_template.id         IS '主键ID（UUIDv7）';
COMMENT ON COLUMN qms_iqc_inspection_template.item_code  IS '物料编码（IPN）';
COMMENT ON COLUMN qms_iqc_inspection_template.items      IS '检验项模板 JSON 数组';
COMMENT ON COLUMN qms_iqc_inspection_template.update_emp IS '更新人姓名（外部同步）';
COMMENT ON COLUMN qms_iqc_inspection_template.created_by IS '创建人用户ID';
COMMENT ON COLUMN qms_iqc_inspection_template.created_at IS '创建时间';
COMMENT ON COLUMN qms_iqc_inspection_template.updated_by IS '更新人用户ID';
COMMENT ON COLUMN qms_iqc_inspection_template.updated_at IS '更新时间';
COMMENT ON COLUMN qms_iqc_inspection_template.deleted_at IS '软删除时间，为空表示未删除';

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

-- qms_iqc_rule 字段备注
COMMENT ON COLUMN qms_iqc_rule.id                     IS '主键ID（UUIDv7）';
COMMENT ON COLUMN qms_iqc_rule.supplier_id            IS '供应商ID（为空表示所有供应商通用）';
COMMENT ON COLUMN qms_iqc_rule.item_id                IS '物料ID';
COMMENT ON COLUMN qms_iqc_rule.inspection_level       IS '检验水平（如 GII）';
COMMENT ON COLUMN qms_iqc_rule.aql_value              IS 'AQL 值（如 1.0）';
COMMENT ON COLUMN qms_iqc_rule.current_stage          IS '当前检验严格度阶段：NORMAL正常 / TIGHTENED加严 / REDUCED放宽';
COMMENT ON COLUMN qms_iqc_rule.consecutive_pass       IS '连续合格批次数';
COMMENT ON COLUMN qms_iqc_rule.consecutive_fail       IS '连续不合格批次数';
COMMENT ON COLUMN qms_iqc_rule.recent_results         IS '近期检验结果 JSON 数组';
COMMENT ON COLUMN qms_iqc_rule.exempt_enabled         IS '是否启用免检：Y启用 / N不启用';
COMMENT ON COLUMN qms_iqc_rule.exempt_threshold       IS '免检所需连续合格批次数';
COMMENT ON COLUMN qms_iqc_rule.tightened_reject_limit IS '转加严所需连续不合格批次数';
COMMENT ON COLUMN qms_iqc_rule.remark                 IS '备注';
COMMENT ON COLUMN qms_iqc_rule.create_emp             IS '创建人姓名（外部同步）';
COMMENT ON COLUMN qms_iqc_rule.update_emp             IS '更新人姓名（外部同步）';
COMMENT ON COLUMN qms_iqc_rule.created_by             IS '创建人用户ID';
COMMENT ON COLUMN qms_iqc_rule.created_at             IS '创建时间';
COMMENT ON COLUMN qms_iqc_rule.updated_by             IS '更新人用户ID';
COMMENT ON COLUMN qms_iqc_rule.updated_at             IS '更新时间';
COMMENT ON COLUMN qms_iqc_rule.deleted_at             IS '软删除时间，为空表示未删除';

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

-- qms_iqc_order 字段备注
COMMENT ON COLUMN qms_iqc_order.id                 IS '主键ID（UUIDv7）';
COMMENT ON COLUMN qms_iqc_order.order_no           IS '检验单号';
COMMENT ON COLUMN qms_iqc_order.receipt_id         IS '关联采购入库单ID';
COMMENT ON COLUMN qms_iqc_order.receipt_no         IS '关联采购入库单号';
COMMENT ON COLUMN qms_iqc_order.supplier_id        IS '供应商ID';
COMMENT ON COLUMN qms_iqc_order.item_id            IS '物料ID';
COMMENT ON COLUMN qms_iqc_order.lot_no             IS '批次号';
COMMENT ON COLUMN qms_iqc_order.lot_qty            IS '来料批量';
COMMENT ON COLUMN qms_iqc_order.inspection_level   IS '检验水平（如 GII）';
COMMENT ON COLUMN qms_iqc_order.aql_value          IS 'AQL 值';
COMMENT ON COLUMN qms_iqc_order.strictness         IS '检验严格度：NORMAL正常 / TIGHTENED加严 / REDUCED放宽';
COMMENT ON COLUMN qms_iqc_order.sample_code_letter IS '样本代码字母';
COMMENT ON COLUMN qms_iqc_order.sample_size        IS '抽样数量';
COMMENT ON COLUMN qms_iqc_order.ac_qty             IS '接收数 Ac';
COMMENT ON COLUMN qms_iqc_order.re_qty             IS '拒收数 Re';
COMMENT ON COLUMN qms_iqc_order.inspected_qty      IS '已检验数量';
COMMENT ON COLUMN qms_iqc_order.defect_qty         IS '不良数量';
COMMENT ON COLUMN qms_iqc_order.status             IS '检验单状态';
COMMENT ON COLUMN qms_iqc_order.result             IS '检验结果：PENDING待判定 / PASS合格 / FAIL不合格 / CONCESSION让步接收 / EXEMPT_PASS免检放行';
COMMENT ON COLUMN qms_iqc_order.defect_details     IS '不良明细 JSON 数组';
COMMENT ON COLUMN qms_iqc_order.sample_serial_nos  IS '抽样序列号列表 JSON';
COMMENT ON COLUMN qms_iqc_order.switching_log      IS '抽样方案转移记录';
COMMENT ON COLUMN qms_iqc_order.inspector          IS '检验员';
COMMENT ON COLUMN qms_iqc_order.inspect_time       IS '检验时间';
COMMENT ON COLUMN qms_iqc_order.remark             IS '备注';
COMMENT ON COLUMN qms_iqc_order.create_emp         IS '创建人姓名（外部同步）';
COMMENT ON COLUMN qms_iqc_order.update_emp         IS '更新人姓名（外部同步）';
COMMENT ON COLUMN qms_iqc_order.created_by         IS '创建人用户ID';
COMMENT ON COLUMN qms_iqc_order.created_at         IS '创建时间';
COMMENT ON COLUMN qms_iqc_order.updated_by         IS '更新人用户ID';
COMMENT ON COLUMN qms_iqc_order.updated_at         IS '更新时间';
COMMENT ON COLUMN qms_iqc_order.deleted_at         IS '软删除时间，为空表示未删除';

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
