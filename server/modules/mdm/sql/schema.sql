-- mdm 基础资料模块表结构（PostgreSQL 16+，人工执行，严禁 AutoMigrate）
-- 不含 tenant_id，多租户隔离由 sql/tenant.sql 注入。

-- 1. 物料分类
CREATE TABLE IF NOT EXISTS mdm_category (
    id           uuid         PRIMARY KEY,
    cat_code     varchar(40)  NOT NULL,
    cat_name     varchar(80)  NOT NULL,
    parent_id    uuid,
    ancestors    uuid[]       NOT NULL DEFAULT '{}',
    date_fmt       varchar(16)  NOT NULL DEFAULT '',
    seq_len        smallint     NOT NULL DEFAULT 4,
    reset_policy   varchar(16)  NOT NULL DEFAULT 'never', -- day | month | year | never
    allow_gap      boolean      NOT NULL DEFAULT false,
    use_global_seq boolean      NOT NULL DEFAULT false,
    sort           int          NOT NULL DEFAULT 0,
    status       varchar(16)  NOT NULL DEFAULT 'active',
    remark       varchar(255) NOT NULL DEFAULT '',
    created_by   uuid,
    created_at   timestamptz  NOT NULL DEFAULT now(),
    updated_by   uuid,
    updated_at   timestamptz  NOT NULL DEFAULT now(),
    deleted_at   timestamptz
);

-- 存量库幂等补列（物料分类编码规则字段）
ALTER TABLE mdm_category ADD COLUMN IF NOT EXISTS date_fmt     varchar(16) NOT NULL DEFAULT '';
ALTER TABLE mdm_category ADD COLUMN IF NOT EXISTS seq_len      smallint    NOT NULL DEFAULT 4;
ALTER TABLE mdm_category ADD COLUMN IF NOT EXISTS reset_policy varchar(16) NOT NULL DEFAULT 'never';
ALTER TABLE mdm_category ADD COLUMN IF NOT EXISTS allow_gap      boolean     NOT NULL DEFAULT false;
ALTER TABLE mdm_category ADD COLUMN IF NOT EXISTS use_global_seq boolean     NOT NULL DEFAULT false;

-- mdm_category 字段备注
COMMENT ON COLUMN mdm_category.id           IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mdm_category.cat_code     IS '分类编码（同时作为该分类物料自动编码前缀）';
COMMENT ON COLUMN mdm_category.cat_name     IS '分类名称';
COMMENT ON COLUMN mdm_category.parent_id    IS '上级分类ID，顶级为空';
COMMENT ON COLUMN mdm_category.ancestors    IS '祖先分类ID数组（从根到父级），用于子树查询';
COMMENT ON COLUMN mdm_category.date_fmt     IS '日期段格式：yyyyMMdd / yyyyMM / yyyy / 空字符串表示无日期段';
COMMENT ON COLUMN mdm_category.seq_len      IS '流水号位数（2~10）';
COMMENT ON COLUMN mdm_category.reset_policy IS '流水号重置策略：day按日 / month按月 / year按年 / never永不重置';
COMMENT ON COLUMN mdm_category.allow_gap      IS '是否允许流水号跳号';
COMMENT ON COLUMN mdm_category.use_global_seq IS '是否使用全局流水号（开启后共享 ALL 分类的流水号序列与流水位数）';
COMMENT ON COLUMN mdm_category.sort         IS '排序值，升序';
COMMENT ON COLUMN mdm_category.status       IS '状态：active启用 / disabled停用';
COMMENT ON COLUMN mdm_category.remark       IS '备注';
COMMENT ON COLUMN mdm_category.created_by   IS '创建人用户ID';
COMMENT ON COLUMN mdm_category.created_at   IS '创建时间';
COMMENT ON COLUMN mdm_category.updated_by   IS '更新人用户ID';
COMMENT ON COLUMN mdm_category.updated_at   IS '更新时间';
COMMENT ON COLUMN mdm_category.deleted_at   IS '软删除时间，为空表示未删除';

DROP INDEX IF EXISTS uk_mdm_category_code;
CREATE UNIQUE INDEX uk_mdm_category_code
    ON mdm_category (COALESCE(parent_id, '00000000-0000-0000-0000-000000000000'::uuid), cat_code)
    WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mdm_category_parent
    ON mdm_category (parent_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mdm_category_ancestors
    ON mdm_category USING gin (ancestors);

-- 1b. 物料分类编码序列
CREATE TABLE IF NOT EXISTS mdm_category_code_seq (
    id          uuid        PRIMARY KEY,
    category_id uuid        NOT NULL,
    scope_key   varchar(64) NOT NULL,
    seq         bigint      NOT NULL DEFAULT 0,
    updated_at  timestamptz NOT NULL DEFAULT now()
);

-- mdm_category_code_seq 字段备注
COMMENT ON COLUMN mdm_category_code_seq.id          IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mdm_category_code_seq.category_id IS '物料分类ID（关联 mdm_category.id）';
COMMENT ON COLUMN mdm_category_code_seq.scope_key   IS '序列作用域键（按重置策略生成，如 20261228 / 202612 / 2026 / ALL）';
COMMENT ON COLUMN mdm_category_code_seq.seq         IS '当前已分配的最大流水号';
COMMENT ON COLUMN mdm_category_code_seq.updated_at  IS '更新时间';

CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_category_code_seq_cat_scope
    ON mdm_category_code_seq (category_id, scope_key);

-- 2. 计量单位
CREATE TABLE IF NOT EXISTS mdm_unit (
    id         uuid         PRIMARY KEY,
    unit_code  varchar(32)  NOT NULL,
    unit_name  varchar(64)  NOT NULL,
    precision  smallint     NOT NULL DEFAULT 2,
    status     varchar(16)  NOT NULL DEFAULT 'active',
    remark     varchar(255) NOT NULL DEFAULT '',
    created_by uuid,
    created_at timestamptz  NOT NULL DEFAULT now(),
    updated_by uuid,
    updated_at timestamptz  NOT NULL DEFAULT now(),
    deleted_at timestamptz
);

-- mdm_unit 字段备注
COMMENT ON COLUMN mdm_unit.id         IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mdm_unit.unit_code  IS '计量单位编码';
COMMENT ON COLUMN mdm_unit.unit_name  IS '计量单位名称';
COMMENT ON COLUMN mdm_unit.precision  IS '数量精度（小数位数）';
COMMENT ON COLUMN mdm_unit.status     IS '状态：active启用 / disabled停用';
COMMENT ON COLUMN mdm_unit.remark     IS '备注';
COMMENT ON COLUMN mdm_unit.created_by IS '创建人用户ID';
COMMENT ON COLUMN mdm_unit.created_at IS '创建时间';
COMMENT ON COLUMN mdm_unit.updated_by IS '更新人用户ID';
COMMENT ON COLUMN mdm_unit.updated_at IS '更新时间';
COMMENT ON COLUMN mdm_unit.deleted_at IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_unit_code
    ON mdm_unit (unit_code) WHERE deleted_at IS NULL;

-- 3. 税率档案
CREATE TABLE IF NOT EXISTS mdm_tax_rate (
    id         uuid          PRIMARY KEY,
    tax_code   varchar(32)   NOT NULL,
    tax_name   varchar(64)   NOT NULL,
    rate       numeric(7,4)  NOT NULL DEFAULT 0,
    is_default boolean       NOT NULL DEFAULT false,
    status     varchar(16)   NOT NULL DEFAULT 'active',
    remark     varchar(255)  NOT NULL DEFAULT '',
    created_by uuid,
    created_at timestamptz   NOT NULL DEFAULT now(),
    updated_by uuid,
    updated_at timestamptz   NOT NULL DEFAULT now(),
    deleted_at timestamptz
);

-- mdm_tax_rate 字段备注
COMMENT ON COLUMN mdm_tax_rate.id         IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mdm_tax_rate.tax_code   IS '税率编码';
COMMENT ON COLUMN mdm_tax_rate.tax_name   IS '税率名称';
COMMENT ON COLUMN mdm_tax_rate.rate       IS '税率（小数，如 0.13 表示 13%）';
COMMENT ON COLUMN mdm_tax_rate.is_default IS '是否默认税率';
COMMENT ON COLUMN mdm_tax_rate.status     IS '状态：active启用 / disabled停用';
COMMENT ON COLUMN mdm_tax_rate.remark     IS '备注';
COMMENT ON COLUMN mdm_tax_rate.created_by IS '创建人用户ID';
COMMENT ON COLUMN mdm_tax_rate.created_at IS '创建时间';
COMMENT ON COLUMN mdm_tax_rate.updated_by IS '更新人用户ID';
COMMENT ON COLUMN mdm_tax_rate.updated_at IS '更新时间';
COMMENT ON COLUMN mdm_tax_rate.deleted_at IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_tax_rate_code
    ON mdm_tax_rate (tax_code) WHERE deleted_at IS NULL;

-- 4. 币种档案
CREATE TABLE IF NOT EXISTS mdm_currency (
    id            uuid           PRIMARY KEY,
    currency_code varchar(16)    NOT NULL,
    currency_name varchar(64)    NOT NULL,
    symbol        varchar(16)    NOT NULL DEFAULT '',
    exchange_rate numeric(18,6)  NOT NULL DEFAULT 1,
    is_base       boolean        NOT NULL DEFAULT false,
    status        varchar(16)    NOT NULL DEFAULT 'active',
    remark        varchar(255)   NOT NULL DEFAULT '',
    created_by    uuid,
    created_at    timestamptz    NOT NULL DEFAULT now(),
    updated_by    uuid,
    updated_at    timestamptz    NOT NULL DEFAULT now(),
    deleted_at    timestamptz
);

-- mdm_currency 字段备注
COMMENT ON COLUMN mdm_currency.id            IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mdm_currency.currency_code IS '币种编码';
COMMENT ON COLUMN mdm_currency.currency_name IS '币种名称';
COMMENT ON COLUMN mdm_currency.symbol        IS '货币符号';
COMMENT ON COLUMN mdm_currency.exchange_rate IS '对本位币汇率';
COMMENT ON COLUMN mdm_currency.is_base       IS '是否本位币';
COMMENT ON COLUMN mdm_currency.status        IS '状态：active启用 / disabled停用';
COMMENT ON COLUMN mdm_currency.remark        IS '备注';
COMMENT ON COLUMN mdm_currency.created_by    IS '创建人用户ID';
COMMENT ON COLUMN mdm_currency.created_at    IS '创建时间';
COMMENT ON COLUMN mdm_currency.updated_by    IS '更新人用户ID';
COMMENT ON COLUMN mdm_currency.updated_at    IS '更新时间';
COMMENT ON COLUMN mdm_currency.deleted_at    IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_currency_code
    ON mdm_currency (currency_code) WHERE deleted_at IS NULL;

-- 5. 结算条件
CREATE TABLE IF NOT EXISTS mdm_payment_term (
    id          uuid         PRIMARY KEY,
    term_code   varchar(32)  NOT NULL,
    term_name   varchar(64)  NOT NULL,
    credit_days int          NOT NULL DEFAULT 0,
    stages      jsonb        NOT NULL DEFAULT '[]'::jsonb,
    status      varchar(16)  NOT NULL DEFAULT 'active',
    remark      varchar(255) NOT NULL DEFAULT '',
    created_by  uuid,
    created_at  timestamptz  NOT NULL DEFAULT now(),
    updated_by  uuid,
    updated_at  timestamptz  NOT NULL DEFAULT now(),
    deleted_at  timestamptz
);

-- mdm_payment_term 字段备注
COMMENT ON COLUMN mdm_payment_term.id          IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mdm_payment_term.term_code   IS '结算条件编码';
COMMENT ON COLUMN mdm_payment_term.term_name   IS '结算条件名称';
COMMENT ON COLUMN mdm_payment_term.credit_days IS '信用天数';
COMMENT ON COLUMN mdm_payment_term.stages      IS '分期付款阶段 JSON';
COMMENT ON COLUMN mdm_payment_term.status      IS '状态：active启用 / disabled停用';
COMMENT ON COLUMN mdm_payment_term.remark      IS '备注';
COMMENT ON COLUMN mdm_payment_term.created_by  IS '创建人用户ID';
COMMENT ON COLUMN mdm_payment_term.created_at  IS '创建时间';
COMMENT ON COLUMN mdm_payment_term.updated_by  IS '更新人用户ID';
COMMENT ON COLUMN mdm_payment_term.updated_at  IS '更新时间';
COMMENT ON COLUMN mdm_payment_term.deleted_at  IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_payment_term_code
    ON mdm_payment_term (term_code) WHERE deleted_at IS NULL;

-- 6. 物料主档
CREATE TABLE IF NOT EXISTS mdm_item (
    id                  uuid           PRIMARY KEY,
    item_code           varchar(64)    NOT NULL,
    item_name           varchar(128)   NOT NULL,
    spec                varchar(200)   NOT NULL DEFAULT '',
    model               varchar(100)   NOT NULL DEFAULT '',
    barcode             varchar(64)    NOT NULL DEFAULT '',
    category_id         uuid,
    item_type           varchar(20)    NOT NULL DEFAULT 'goods', -- raw | semi | finished | goods | service
    need_stock          boolean        NOT NULL DEFAULT true,    -- 是否需入库（服务/耗材等非入库物料为 false）
    supply_type         varchar(20)    NOT NULL DEFAULT 'buy',   -- buy | make | outsource
    base_unit_id        uuid           NOT NULL,
    track_mode          varchar(16)    NOT NULL DEFAULT 'none',  -- none | batch | serial
    enable_expiry       boolean        NOT NULL DEFAULT false,
    shelf_life_days     int            NOT NULL DEFAULT 0,
    need_inspect        boolean        NOT NULL DEFAULT false,   -- 物料检验标志：true=待检，false=免检
    safety_stock        numeric(20,6)  NOT NULL DEFAULT 0,
    min_stock           numeric(20,6)  NOT NULL DEFAULT 0,
    max_stock           numeric(20,6)  NOT NULL DEFAULT 0,
    lead_time_days      int            NOT NULL DEFAULT 0,
    ref_pur_price       numeric(20,6)  NOT NULL DEFAULT 0,
    ref_sal_price       numeric(20,6)  NOT NULL DEFAULT 0,
    std_cost            numeric(20,6)  NOT NULL DEFAULT 0,
    std_labor_cost      numeric(20,6)  NOT NULL DEFAULT 0,
    std_overhead_cost   numeric(20,6)  NOT NULL DEFAULT 0,
    default_tax_rate_id uuid,
    default_wh_id       uuid,
    cover_file_id       uuid,
    ext_attrs           jsonb          NOT NULL DEFAULT '{}'::jsonb,
    status              varchar(16)    NOT NULL DEFAULT 'active',
    remark              varchar(500)   NOT NULL DEFAULT '',
    created_by          uuid,
    created_at          timestamptz    NOT NULL DEFAULT now(),
    updated_by          uuid,
    updated_at          timestamptz    NOT NULL DEFAULT now(),
    deleted_at          timestamptz
);

-- mdm_item 字段备注
COMMENT ON COLUMN mdm_item.id                  IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mdm_item.item_code           IS '物料编码';
COMMENT ON COLUMN mdm_item.item_name           IS '物料名称';
COMMENT ON COLUMN mdm_item.spec                IS '规格';
COMMENT ON COLUMN mdm_item.model               IS '型号';
COMMENT ON COLUMN mdm_item.barcode             IS '条码';
COMMENT ON COLUMN mdm_item.category_id         IS '物料分类ID';
COMMENT ON COLUMN mdm_item.item_type           IS '物料类型：raw原材料 / semi半成品 / finished成品 / goods商品 / service服务';
COMMENT ON COLUMN mdm_item.need_stock          IS '是否需入库（服务/耗材等非入库物料为 false）';
COMMENT ON COLUMN mdm_item.supply_type         IS '供应类型：buy外购 / make自制 / outsource委外';
COMMENT ON COLUMN mdm_item.base_unit_id        IS '基本计量单位ID';
COMMENT ON COLUMN mdm_item.track_mode          IS '批次序列号管理方式：none不管控 / batch批次 / serial序列号';
COMMENT ON COLUMN mdm_item.enable_expiry       IS '是否启用有效期管理';
COMMENT ON COLUMN mdm_item.shelf_life_days     IS '保质期（天）';
COMMENT ON COLUMN mdm_item.need_inspect        IS '物料检验标志：true待检 / false免检';
COMMENT ON COLUMN mdm_item.safety_stock        IS '安全库存';
COMMENT ON COLUMN mdm_item.min_stock           IS '最低库存';
COMMENT ON COLUMN mdm_item.max_stock           IS '最高库存';
COMMENT ON COLUMN mdm_item.lead_time_days      IS '采购提前期（天）';
COMMENT ON COLUMN mdm_item.ref_pur_price       IS '参考采购价';
COMMENT ON COLUMN mdm_item.ref_sal_price       IS '参考销售价';
COMMENT ON COLUMN mdm_item.std_cost            IS '标准材料成本';
COMMENT ON COLUMN mdm_item.std_labor_cost      IS '标准人工成本';
COMMENT ON COLUMN mdm_item.std_overhead_cost   IS '标准制造费用';
COMMENT ON COLUMN mdm_item.default_tax_rate_id IS '默认税率ID';
COMMENT ON COLUMN mdm_item.default_wh_id       IS '默认仓库ID';
COMMENT ON COLUMN mdm_item.cover_file_id       IS '封面文件ID';
COMMENT ON COLUMN mdm_item.ext_attrs           IS '扩展属性 JSON';
COMMENT ON COLUMN mdm_item.status              IS '状态：active启用 / disabled停用';
COMMENT ON COLUMN mdm_item.remark              IS '备注';
COMMENT ON COLUMN mdm_item.created_by          IS '创建人用户ID';
COMMENT ON COLUMN mdm_item.created_at          IS '创建时间';
COMMENT ON COLUMN mdm_item.updated_by          IS '更新人用户ID';
COMMENT ON COLUMN mdm_item.updated_at          IS '更新时间';
COMMENT ON COLUMN mdm_item.deleted_at          IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_item_code
    ON mdm_item (item_code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mdm_item_category
    ON mdm_item (category_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mdm_item_barcode
    ON mdm_item (barcode) WHERE deleted_at IS NULL AND barcode <> '';

-- 7. 物料辅助单位换算
CREATE TABLE IF NOT EXISTS mdm_item_uom (
    id              uuid           PRIMARY KEY,
    item_id         uuid           NOT NULL,
    unit_id         uuid           NOT NULL,
    conversion_rate numeric(20,6)  NOT NULL DEFAULT 1,
    barcode         varchar(64)    NOT NULL DEFAULT '',
    is_pur_default  boolean        NOT NULL DEFAULT false,
    is_sal_default  boolean        NOT NULL DEFAULT false,
    created_at      timestamptz    NOT NULL DEFAULT now(),
    updated_at      timestamptz    NOT NULL DEFAULT now()
);

-- mdm_item_uom 字段备注
COMMENT ON COLUMN mdm_item_uom.id              IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mdm_item_uom.item_id         IS '物料ID';
COMMENT ON COLUMN mdm_item_uom.unit_id         IS '辅助计量单位ID';
COMMENT ON COLUMN mdm_item_uom.conversion_rate IS '换算率（1 辅助单位 = conversion_rate 基本单位）';
COMMENT ON COLUMN mdm_item_uom.barcode         IS '辅助单位条码';
COMMENT ON COLUMN mdm_item_uom.is_pur_default  IS '是否采购默认单位';
COMMENT ON COLUMN mdm_item_uom.is_sal_default  IS '是否销售默认单位';
COMMENT ON COLUMN mdm_item_uom.created_at      IS '创建时间';
COMMENT ON COLUMN mdm_item_uom.updated_at      IS '更新时间';

CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_item_uom_item_unit
    ON mdm_item_uom (item_id, unit_id);

-- 8. 物料图片集
CREATE TABLE IF NOT EXISTS mdm_item_image (
    id         uuid        PRIMARY KEY,
    item_id    uuid        NOT NULL,
    file_id    uuid        NOT NULL,
    is_cover   boolean     NOT NULL DEFAULT false,
    sort       int         NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- mdm_item_image 字段备注
COMMENT ON COLUMN mdm_item_image.id         IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mdm_item_image.item_id    IS '物料ID';
COMMENT ON COLUMN mdm_item_image.file_id    IS '文件ID';
COMMENT ON COLUMN mdm_item_image.is_cover   IS '是否封面';
COMMENT ON COLUMN mdm_item_image.sort       IS '排序值，升序';
COMMENT ON COLUMN mdm_item_image.created_at IS '创建时间';

CREATE INDEX IF NOT EXISTS idx_mdm_item_image_item
    ON mdm_item_image (item_id);

-- 9. 供应商主档
CREATE TABLE IF NOT EXISTS mdm_supplier (
    id                  uuid          PRIMARY KEY,
    supplier_code       varchar(64)   NOT NULL,
    supplier_name       varchar(128)  NOT NULL,
    short_name          varchar(64)   NOT NULL DEFAULT '',
    category            varchar(64)   NOT NULL DEFAULT '',
    grade               varchar(8)    NOT NULL DEFAULT 'B',
    credit_score        numeric(6,2)  NOT NULL DEFAULT 80,
    status              varchar(16)   NOT NULL DEFAULT 'active', -- potential | active | frozen | blacklist
    tax_no              varchar(64)   NOT NULL DEFAULT '',
    bank_name           varchar(128)  NOT NULL DEFAULT '',
    bank_account        varchar(64)   NOT NULL DEFAULT '',
    default_tax_rate_id uuid,
    currency_code       varchar(16)   NOT NULL DEFAULT 'CNY',
    payment_term_id     uuid,
    owner_id            uuid,
    dept_id             uuid,
    remark              varchar(500)  NOT NULL DEFAULT '',
    created_by          uuid,
    created_at          timestamptz   NOT NULL DEFAULT now(),
    updated_by          uuid,
    updated_at          timestamptz   NOT NULL DEFAULT now(),
    deleted_at          timestamptz
);

-- mdm_supplier 字段备注
COMMENT ON COLUMN mdm_supplier.id                  IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mdm_supplier.supplier_code       IS '供应商编码';
COMMENT ON COLUMN mdm_supplier.supplier_name       IS '供应商名称';
COMMENT ON COLUMN mdm_supplier.short_name          IS '简称';
COMMENT ON COLUMN mdm_supplier.category            IS '供应商分类';
COMMENT ON COLUMN mdm_supplier.grade               IS '供应商等级（A/B/C）';
COMMENT ON COLUMN mdm_supplier.credit_score        IS '信用评分';
COMMENT ON COLUMN mdm_supplier.status              IS '状态：potential潜在 / active合作中 / frozen冻结 / blacklist黑名单';
COMMENT ON COLUMN mdm_supplier.tax_no              IS '纳税人识别号';
COMMENT ON COLUMN mdm_supplier.bank_name           IS '开户银行';
COMMENT ON COLUMN mdm_supplier.bank_account        IS '银行账号';
COMMENT ON COLUMN mdm_supplier.default_tax_rate_id IS '默认税率ID';
COMMENT ON COLUMN mdm_supplier.currency_code       IS '默认币种';
COMMENT ON COLUMN mdm_supplier.payment_term_id     IS '结算条件ID';
COMMENT ON COLUMN mdm_supplier.owner_id            IS '负责人用户ID';
COMMENT ON COLUMN mdm_supplier.dept_id             IS '所属部门ID';
COMMENT ON COLUMN mdm_supplier.remark              IS '备注';
COMMENT ON COLUMN mdm_supplier.created_by          IS '创建人用户ID';
COMMENT ON COLUMN mdm_supplier.created_at          IS '创建时间';
COMMENT ON COLUMN mdm_supplier.updated_by          IS '更新人用户ID';
COMMENT ON COLUMN mdm_supplier.updated_at          IS '更新时间';
COMMENT ON COLUMN mdm_supplier.deleted_at          IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_supplier_code
    ON mdm_supplier (supplier_code) WHERE deleted_at IS NULL;

-- 10. 客户主档
CREATE TABLE IF NOT EXISTS mdm_customer (
    id                  uuid          PRIMARY KEY,
    customer_code       varchar(64)   NOT NULL,
    customer_name       varchar(128)  NOT NULL,
    short_name          varchar(64)   NOT NULL DEFAULT '',
    category            varchar(64)   NOT NULL DEFAULT '',
    grade               varchar(8)    NOT NULL DEFAULT 'B',
    credit_score        numeric(6,2)  NOT NULL DEFAULT 80,
    status              varchar(16)   NOT NULL DEFAULT 'active', -- potential | active | frozen | blacklist
    credit_limit        numeric(20,2) NOT NULL DEFAULT 0,
    credit_days         int           NOT NULL DEFAULT 0,
    price_level         varchar(32)   NOT NULL DEFAULT '',
    tax_no              varchar(64)   NOT NULL DEFAULT '',
    bank_name           varchar(128)  NOT NULL DEFAULT '',
    bank_account        varchar(64)   NOT NULL DEFAULT '',
    default_tax_rate_id uuid,
    currency_code       varchar(16)   NOT NULL DEFAULT 'CNY',
    payment_term_id     uuid,
    salesman_id         uuid,
    dept_id             uuid,
    remark              varchar(500)  NOT NULL DEFAULT '',
    created_by          uuid,
    created_at          timestamptz   NOT NULL DEFAULT now(),
    updated_by          uuid,
    updated_at          timestamptz   NOT NULL DEFAULT now(),
    deleted_at          timestamptz
);

-- mdm_customer 字段备注
COMMENT ON COLUMN mdm_customer.id                  IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mdm_customer.customer_code       IS '客户编码';
COMMENT ON COLUMN mdm_customer.customer_name       IS '客户名称';
COMMENT ON COLUMN mdm_customer.short_name          IS '简称';
COMMENT ON COLUMN mdm_customer.category            IS '客户分类';
COMMENT ON COLUMN mdm_customer.grade               IS '客户等级（A/B/C）';
COMMENT ON COLUMN mdm_customer.credit_score        IS '信用评分';
COMMENT ON COLUMN mdm_customer.status              IS '状态：potential潜在 / active合作中 / frozen冻结 / blacklist黑名单';
COMMENT ON COLUMN mdm_customer.credit_limit        IS '信用额度';
COMMENT ON COLUMN mdm_customer.credit_days         IS '信用账期（天）';
COMMENT ON COLUMN mdm_customer.price_level         IS '价格级别';
COMMENT ON COLUMN mdm_customer.tax_no              IS '纳税人识别号';
COMMENT ON COLUMN mdm_customer.bank_name           IS '开户银行';
COMMENT ON COLUMN mdm_customer.bank_account        IS '银行账号';
COMMENT ON COLUMN mdm_customer.default_tax_rate_id IS '默认税率ID';
COMMENT ON COLUMN mdm_customer.currency_code       IS '默认币种';
COMMENT ON COLUMN mdm_customer.payment_term_id     IS '结算条件ID';
COMMENT ON COLUMN mdm_customer.salesman_id         IS '业务员用户ID';
COMMENT ON COLUMN mdm_customer.dept_id             IS '所属部门ID';
COMMENT ON COLUMN mdm_customer.remark              IS '备注';
COMMENT ON COLUMN mdm_customer.created_by          IS '创建人用户ID';
COMMENT ON COLUMN mdm_customer.created_at          IS '创建时间';
COMMENT ON COLUMN mdm_customer.updated_by          IS '更新人用户ID';
COMMENT ON COLUMN mdm_customer.updated_at          IS '更新时间';
COMMENT ON COLUMN mdm_customer.deleted_at          IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_customer_code
    ON mdm_customer (customer_code) WHERE deleted_at IS NULL;

-- 11. 往来伙伴联系人
CREATE TABLE IF NOT EXISTS mdm_partner_contact (
    id           uuid         PRIMARY KEY,
    partner_type varchar(16)  NOT NULL, -- supplier | customer
    partner_id   uuid         NOT NULL,
    name         varchar(64)  NOT NULL,
    title        varchar(64)  NOT NULL DEFAULT '',
    phone        varchar(32)  NOT NULL DEFAULT '',
    email        varchar(128) NOT NULL DEFAULT '',
    is_default   boolean      NOT NULL DEFAULT false,
    remark       varchar(255) NOT NULL DEFAULT '',
    created_at   timestamptz  NOT NULL DEFAULT now(),
    updated_at   timestamptz  NOT NULL DEFAULT now()
);

-- mdm_partner_contact 字段备注
COMMENT ON COLUMN mdm_partner_contact.id           IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mdm_partner_contact.partner_type IS '伙伴类型：supplier供应商 / customer客户';
COMMENT ON COLUMN mdm_partner_contact.partner_id   IS '伙伴ID';
COMMENT ON COLUMN mdm_partner_contact.name         IS '联系人姓名';
COMMENT ON COLUMN mdm_partner_contact.title        IS '职务';
COMMENT ON COLUMN mdm_partner_contact.phone        IS '联系电话';
COMMENT ON COLUMN mdm_partner_contact.email        IS '邮箱';
COMMENT ON COLUMN mdm_partner_contact.is_default   IS '是否默认联系人';
COMMENT ON COLUMN mdm_partner_contact.remark       IS '备注';
COMMENT ON COLUMN mdm_partner_contact.created_at   IS '创建时间';
COMMENT ON COLUMN mdm_partner_contact.updated_at   IS '更新时间';

CREATE INDEX IF NOT EXISTS idx_mdm_partner_contact_partner
    ON mdm_partner_contact (partner_type, partner_id);

-- 12. 往来伙伴收发货地址
CREATE TABLE IF NOT EXISTS mdm_partner_address (
    id           uuid         PRIMARY KEY,
    partner_type varchar(16)  NOT NULL, -- supplier | customer
    partner_id   uuid         NOT NULL,
    label        varchar(64)  NOT NULL DEFAULT '',
    address      varchar(300) NOT NULL,
    receiver     varchar(64)  NOT NULL DEFAULT '',
    phone        varchar(32)  NOT NULL DEFAULT '',
    is_default   boolean      NOT NULL DEFAULT false,
    created_at   timestamptz  NOT NULL DEFAULT now(),
    updated_at   timestamptz  NOT NULL DEFAULT now()
);

-- mdm_partner_address 字段备注
COMMENT ON COLUMN mdm_partner_address.id           IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mdm_partner_address.partner_type IS '伙伴类型：supplier供应商 / customer客户';
COMMENT ON COLUMN mdm_partner_address.partner_id   IS '伙伴ID';
COMMENT ON COLUMN mdm_partner_address.label        IS '地址标签（如收货地址/开票地址）';
COMMENT ON COLUMN mdm_partner_address.address      IS '详细地址';
COMMENT ON COLUMN mdm_partner_address.receiver     IS '收件人';
COMMENT ON COLUMN mdm_partner_address.phone        IS '联系电话';
COMMENT ON COLUMN mdm_partner_address.is_default   IS '是否默认地址';
COMMENT ON COLUMN mdm_partner_address.created_at   IS '创建时间';
COMMENT ON COLUMN mdm_partner_address.updated_at   IS '更新时间';

CREATE INDEX IF NOT EXISTS idx_mdm_partner_address_partner
    ON mdm_partner_address (partner_type, partner_id);

-- 13. 仓库档案
CREATE TABLE IF NOT EXISTS mdm_warehouse (
    id              uuid         PRIMARY KEY,
    wh_code         varchar(32)  NOT NULL,
    wh_name         varchar(80)  NOT NULL,
    wh_type         varchar(16)  NOT NULL DEFAULT 'normal', -- normal | defect | transit | virtual
    manager_id      uuid,
    address         varchar(255) NOT NULL DEFAULT '',
    allow_negative  boolean      NOT NULL DEFAULT false,
    enable_location boolean      NOT NULL DEFAULT false,
    status          varchar(16)  NOT NULL DEFAULT 'active',
    remark          varchar(255) NOT NULL DEFAULT '',
    created_by      uuid,
    created_at      timestamptz  NOT NULL DEFAULT now(),
    updated_by      uuid,
    updated_at      timestamptz  NOT NULL DEFAULT now(),
    deleted_at      timestamptz
);

-- mdm_warehouse 字段备注
COMMENT ON COLUMN mdm_warehouse.id              IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mdm_warehouse.wh_code         IS '仓库编码';
COMMENT ON COLUMN mdm_warehouse.wh_name         IS '仓库名称';
COMMENT ON COLUMN mdm_warehouse.wh_type         IS '仓库类型：normal普通仓 / defect不良品仓 / transit在途仓 / virtual虚拟仓';
COMMENT ON COLUMN mdm_warehouse.manager_id      IS '仓库负责人用户ID';
COMMENT ON COLUMN mdm_warehouse.address         IS '仓库地址';
COMMENT ON COLUMN mdm_warehouse.allow_negative  IS '是否允许负库存';
COMMENT ON COLUMN mdm_warehouse.enable_location IS '是否启用库位管理';
COMMENT ON COLUMN mdm_warehouse.status          IS '状态：active启用 / disabled停用';
COMMENT ON COLUMN mdm_warehouse.remark          IS '备注';
COMMENT ON COLUMN mdm_warehouse.created_by      IS '创建人用户ID';
COMMENT ON COLUMN mdm_warehouse.created_at      IS '创建时间';
COMMENT ON COLUMN mdm_warehouse.updated_by      IS '更新人用户ID';
COMMENT ON COLUMN mdm_warehouse.updated_at      IS '更新时间';
COMMENT ON COLUMN mdm_warehouse.deleted_at      IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_warehouse_code
    ON mdm_warehouse (wh_code) WHERE deleted_at IS NULL;

-- 14. 库位档案
CREATE TABLE IF NOT EXISTS mdm_location (
    id           uuid         PRIMARY KEY,
    warehouse_id uuid         NOT NULL,
    loc_code     varchar(32)  NOT NULL,
    loc_name     varchar(80)  NOT NULL,
    zone         varchar(32)  NOT NULL DEFAULT '',
    status       varchar(16)  NOT NULL DEFAULT 'active',
    remark       varchar(255) NOT NULL DEFAULT '',
    created_by   uuid,
    created_at   timestamptz  NOT NULL DEFAULT now(),
    updated_by   uuid,
    updated_at   timestamptz  NOT NULL DEFAULT now(),
    deleted_at   timestamptz
);

-- mdm_location 字段备注
COMMENT ON COLUMN mdm_location.id           IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mdm_location.warehouse_id IS '所属仓库ID';
COMMENT ON COLUMN mdm_location.loc_code     IS '库位编码';
COMMENT ON COLUMN mdm_location.loc_name     IS '库位名称';
COMMENT ON COLUMN mdm_location.zone         IS '库区';
COMMENT ON COLUMN mdm_location.status       IS '状态：active启用 / disabled停用';
COMMENT ON COLUMN mdm_location.remark       IS '备注';
COMMENT ON COLUMN mdm_location.created_by   IS '创建人用户ID';
COMMENT ON COLUMN mdm_location.created_at   IS '创建时间';
COMMENT ON COLUMN mdm_location.updated_by   IS '更新人用户ID';
COMMENT ON COLUMN mdm_location.updated_at   IS '更新时间';
COMMENT ON COLUMN mdm_location.deleted_at   IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_location_wh_code
    ON mdm_location (warehouse_id, loc_code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mdm_location_warehouse
    ON mdm_location (warehouse_id) WHERE deleted_at IS NULL;

-- 15. 角色仓库权限扩展（1:1 扩展 sys_role，不改 core 表）
CREATE TABLE IF NOT EXISTS mdm_role_ext (
    id            uuid        PRIMARY KEY,
    role_id       uuid        NOT NULL,
    all_warehouse boolean     NOT NULL DEFAULT false,
    updated_at    timestamptz NOT NULL DEFAULT now()
);

-- mdm_role_ext 字段备注
COMMENT ON COLUMN mdm_role_ext.id            IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mdm_role_ext.role_id       IS '角色ID';
COMMENT ON COLUMN mdm_role_ext.all_warehouse IS '是否授权全部仓库';
COMMENT ON COLUMN mdm_role_ext.updated_at    IS '更新时间';

CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_role_ext_role
    ON mdm_role_ext (role_id);

-- 16. 角色授权仓库明细
CREATE TABLE IF NOT EXISTS mdm_role_warehouse (
    id           uuid        PRIMARY KEY,
    role_id      uuid        NOT NULL,
    warehouse_id uuid        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);

-- mdm_role_warehouse 字段备注
COMMENT ON COLUMN mdm_role_warehouse.id           IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mdm_role_warehouse.role_id      IS '角色ID';
COMMENT ON COLUMN mdm_role_warehouse.warehouse_id IS '仓库ID';
COMMENT ON COLUMN mdm_role_warehouse.created_at   IS '创建时间';

CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_role_warehouse_pair
    ON mdm_role_warehouse (role_id, warehouse_id);

-- 17. BOM 主表（多版本 / 多类型 / 图片展示 / 定制派生追溯）
CREATE TABLE IF NOT EXISTS mdm_bom (
    id             uuid           PRIMARY KEY,
    bom_code       varchar(64)    NOT NULL,
    parent_item_id uuid           NOT NULL,
    bom_name       varchar(128)   NOT NULL,
    bom_type       varchar(20)    NOT NULL DEFAULT 'standard', -- standard | engineering | customer | trial
    version        varchar(32)    NOT NULL DEFAULT 'V1.0',
    is_default     boolean        NOT NULL DEFAULT false,
    base_qty       numeric(20,6)  NOT NULL DEFAULT 1,
    effective_from timestamptz,
    effective_to   timestamptz,
    doc_status     varchar(16)    NOT NULL DEFAULT 'draft',    -- draft | pending | approved | rejected | voided
    cover_file_id  uuid,
    source_bom_id  uuid,
    custom_attrs   jsonb          NOT NULL DEFAULT '{}'::jsonb,
    remark         varchar(500)   NOT NULL DEFAULT '',
    created_by     uuid,
    created_at     timestamptz    NOT NULL DEFAULT now(),
    updated_by     uuid,
    updated_at     timestamptz    NOT NULL DEFAULT now(),
    deleted_at     timestamptz
);

-- mdm_bom 字段备注
COMMENT ON COLUMN mdm_bom.id             IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mdm_bom.bom_code       IS 'BOM 编码';
COMMENT ON COLUMN mdm_bom.parent_item_id IS '父项物料ID';
COMMENT ON COLUMN mdm_bom.bom_name       IS 'BOM 名称';
COMMENT ON COLUMN mdm_bom.bom_type       IS 'BOM 类型：standard标准 / engineering工程 / customer客户定制 / trial试产';
COMMENT ON COLUMN mdm_bom.version        IS '版本号';
COMMENT ON COLUMN mdm_bom.is_default     IS '是否默认 BOM';
COMMENT ON COLUMN mdm_bom.base_qty       IS '基准产出数量';
COMMENT ON COLUMN mdm_bom.effective_from IS '生效时间';
COMMENT ON COLUMN mdm_bom.effective_to   IS '失效时间';
COMMENT ON COLUMN mdm_bom.doc_status     IS '单据状态：draft草稿 / pending待审核 / approved已审核 / rejected已驳回 / voided已作废';
COMMENT ON COLUMN mdm_bom.cover_file_id  IS '封面文件ID';
COMMENT ON COLUMN mdm_bom.source_bom_id  IS '来源 BOM ID（定制派生追溯）';
COMMENT ON COLUMN mdm_bom.custom_attrs   IS '定制属性 JSON';
COMMENT ON COLUMN mdm_bom.remark         IS '备注';
COMMENT ON COLUMN mdm_bom.created_by     IS '创建人用户ID';
COMMENT ON COLUMN mdm_bom.created_at     IS '创建时间';
COMMENT ON COLUMN mdm_bom.updated_by     IS '更新人用户ID';
COMMENT ON COLUMN mdm_bom.updated_at     IS '更新时间';
COMMENT ON COLUMN mdm_bom.deleted_at     IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_bom_code
    ON mdm_bom (bom_code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_bom_default_parent
    ON mdm_bom (parent_item_id)
    WHERE is_default AND doc_status = 'approved' AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mdm_bom_parent
    ON mdm_bom (parent_item_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mdm_bom_source
    ON mdm_bom (source_bom_id) WHERE deleted_at IS NULL AND source_bom_id IS NOT NULL;

-- 18. BOM 子件明细
CREATE TABLE IF NOT EXISTS mdm_bom_item (
    id            uuid           PRIMARY KEY,
    bom_id        uuid           NOT NULL,
    line_no       int            NOT NULL DEFAULT 1,
    child_item_id uuid           NOT NULL,
    unit_id       uuid           NOT NULL,
    qty           numeric(20,6)  NOT NULL,
    scrap_rate    numeric(7,4)   NOT NULL DEFAULT 0,
    position_no   varchar(64)    NOT NULL DEFAULT '',
    is_key        boolean        NOT NULL DEFAULT false,
    item_role     varchar(16)    NOT NULL DEFAULT 'required', -- required | optional | phantom
    option_group  varchar(64)    NOT NULL DEFAULT '',
    sort          int            NOT NULL DEFAULT 0,
    issue_wh_id   uuid,
    child_bom_id  uuid,
    remark        varchar(255)   NOT NULL DEFAULT '',
    created_at    timestamptz    NOT NULL DEFAULT now(),
    updated_at    timestamptz    NOT NULL DEFAULT now()
);

-- mdm_bom_item 字段备注
COMMENT ON COLUMN mdm_bom_item.id            IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mdm_bom_item.bom_id        IS '所属 BOM ID';
COMMENT ON COLUMN mdm_bom_item.line_no       IS '行号';
COMMENT ON COLUMN mdm_bom_item.child_item_id IS '子件物料ID';
COMMENT ON COLUMN mdm_bom_item.unit_id       IS '计量单位ID';
COMMENT ON COLUMN mdm_bom_item.qty           IS '单位用量';
COMMENT ON COLUMN mdm_bom_item.scrap_rate    IS '损耗率（小数）';
COMMENT ON COLUMN mdm_bom_item.position_no   IS '位号';
COMMENT ON COLUMN mdm_bom_item.is_key        IS '是否关键件';
COMMENT ON COLUMN mdm_bom_item.item_role     IS '物料角色：required必需 / optional可选 / phantom虚拟件';
COMMENT ON COLUMN mdm_bom_item.option_group  IS '可选组（同组内择一）';
COMMENT ON COLUMN mdm_bom_item.sort          IS '排序值，升序';
COMMENT ON COLUMN mdm_bom_item.issue_wh_id   IS '默认发料仓库ID';
COMMENT ON COLUMN mdm_bom_item.child_bom_id  IS '下级 BOM ID';
COMMENT ON COLUMN mdm_bom_item.remark        IS '备注';
COMMENT ON COLUMN mdm_bom_item.created_at    IS '创建时间';
COMMENT ON COLUMN mdm_bom_item.updated_at    IS '更新时间';

CREATE INDEX IF NOT EXISTS idx_mdm_bom_item_bom
    ON mdm_bom_item (bom_id);
CREATE INDEX IF NOT EXISTS idx_mdm_bom_item_child
    ON mdm_bom_item (child_item_id);

-- 19. BOM 替代料
CREATE TABLE IF NOT EXISTS mdm_bom_substitute (
    id              uuid           PRIMARY KEY,
    bom_id          uuid           NOT NULL,
    bom_item_id     uuid           NOT NULL,
    sub_item_id     uuid           NOT NULL,
    conversion_rate numeric(20,6)  NOT NULL DEFAULT 1,
    priority        int            NOT NULL DEFAULT 1,
    sub_type        varchar(16)    NOT NULL DEFAULT 'replace', -- replace | partial
    group_no        varchar(32)    NOT NULL DEFAULT '',
    status          varchar(16)    NOT NULL DEFAULT 'active',  -- active | disabled
    remark          varchar(255)   NOT NULL DEFAULT '',
    created_at      timestamptz    NOT NULL DEFAULT now(),
    updated_at      timestamptz    NOT NULL DEFAULT now()
);

-- mdm_bom_substitute 字段备注
COMMENT ON COLUMN mdm_bom_substitute.id              IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mdm_bom_substitute.bom_id          IS '所属 BOM ID';
COMMENT ON COLUMN mdm_bom_substitute.bom_item_id     IS 'BOM 子件行ID';
COMMENT ON COLUMN mdm_bom_substitute.sub_item_id     IS '替代物料ID';
COMMENT ON COLUMN mdm_bom_substitute.conversion_rate IS '替代换算率';
COMMENT ON COLUMN mdm_bom_substitute.priority        IS '优先级（越小越优先）';
COMMENT ON COLUMN mdm_bom_substitute.sub_type        IS '替代类型：replace完全替代 / partial部分替代';
COMMENT ON COLUMN mdm_bom_substitute.group_no        IS '替代组号';
COMMENT ON COLUMN mdm_bom_substitute.status          IS '状态：active启用 / disabled停用';
COMMENT ON COLUMN mdm_bom_substitute.remark          IS '备注';
COMMENT ON COLUMN mdm_bom_substitute.created_at      IS '创建时间';
COMMENT ON COLUMN mdm_bom_substitute.updated_at      IS '更新时间';

CREATE INDEX IF NOT EXISTS idx_mdm_bom_substitute_bom
    ON mdm_bom_substitute (bom_id);
CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_bom_substitute_item_sub
    ON mdm_bom_substitute (bom_item_id, sub_item_id);

-- 20. BOM 图纸与图片
CREATE TABLE IF NOT EXISTS mdm_bom_image (
    id         uuid         PRIMARY KEY,
    bom_id     uuid         NOT NULL,
    file_id    uuid         NOT NULL,
    tag        varchar(24)  NOT NULL DEFAULT 'assembly', -- assembly | exploded | blueprint | label
    caption    varchar(255) NOT NULL DEFAULT '',
    version    varchar(32)  NOT NULL DEFAULT '',
    is_cover   boolean      NOT NULL DEFAULT false,
    sort       int          NOT NULL DEFAULT 0,
    created_at timestamptz  NOT NULL DEFAULT now()
);

-- mdm_bom_image 字段备注
COMMENT ON COLUMN mdm_bom_image.id         IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mdm_bom_image.bom_id     IS '所属 BOM ID';
COMMENT ON COLUMN mdm_bom_image.file_id    IS '文件ID';
COMMENT ON COLUMN mdm_bom_image.tag        IS '图片标签：assembly装配图 / exploded爆炸图 / blueprint图纸 / label标签';
COMMENT ON COLUMN mdm_bom_image.caption    IS '图片说明';
COMMENT ON COLUMN mdm_bom_image.version    IS '图版本号';
COMMENT ON COLUMN mdm_bom_image.is_cover   IS '是否封面';
COMMENT ON COLUMN mdm_bom_image.sort       IS '排序值，升序';
COMMENT ON COLUMN mdm_bom_image.created_at IS '创建时间';

CREATE INDEX IF NOT EXISTS idx_mdm_bom_image_bom
    ON mdm_bom_image (bom_id);

-- 增量清理：移除被唯一索引最左前缀完全覆盖的冗余索引
DROP INDEX IF EXISTS idx_mdm_role_warehouse_role;
DROP INDEX IF EXISTS idx_mdm_bom_substitute_item;
