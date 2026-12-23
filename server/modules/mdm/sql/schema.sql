-- mdm 基础资料模块表结构（PostgreSQL 16+，人工执行，严禁 AutoMigrate）
-- 不含 tenant_id，多租户隔离由 sql/tenant.sql 注入。

-- 1. 物料分类
CREATE TABLE IF NOT EXISTS mdm_category (
    id         uuid         PRIMARY KEY,
    cat_code   varchar(40)  NOT NULL,
    cat_name   varchar(80)  NOT NULL,
    parent_id  uuid,
    ancestors  uuid[]       NOT NULL DEFAULT '{}',
    sort       int          NOT NULL DEFAULT 0,
    status     varchar(16)  NOT NULL DEFAULT 'active',
    remark     varchar(255) NOT NULL DEFAULT '',
    created_by uuid,
    created_at timestamptz  NOT NULL DEFAULT now(),
    updated_by uuid,
    updated_at timestamptz  NOT NULL DEFAULT now(),
    deleted_at timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_category_code
    ON mdm_category (cat_code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mdm_category_parent
    ON mdm_category (parent_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mdm_category_ancestors
    ON mdm_category USING gin (ancestors);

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

CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_item_code
    ON mdm_item (item_code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mdm_item_category
    ON mdm_item (category_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mdm_item_barcode
    ON mdm_item (barcode) WHERE deleted_at IS NULL AND barcode <> '';
ALTER TABLE mdm_item ADD COLUMN IF NOT EXISTS need_inspect boolean NOT NULL DEFAULT false;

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

CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_role_ext_role
    ON mdm_role_ext (role_id);

-- 16. 角色授权仓库明细
CREATE TABLE IF NOT EXISTS mdm_role_warehouse (
    id           uuid        PRIMARY KEY,
    role_id      uuid        NOT NULL,
    warehouse_id uuid        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_mdm_role_warehouse_pair
    ON mdm_role_warehouse (role_id, warehouse_id);
CREATE INDEX IF NOT EXISTS idx_mdm_role_warehouse_role
    ON mdm_role_warehouse (role_id);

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

ALTER TABLE mdm_bom ADD COLUMN IF NOT EXISTS source_bom_id uuid;
ALTER TABLE mdm_bom ADD COLUMN IF NOT EXISTS custom_attrs jsonb NOT NULL DEFAULT '{}'::jsonb;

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

ALTER TABLE mdm_bom_item ADD COLUMN IF NOT EXISTS item_role varchar(16) NOT NULL DEFAULT 'required';
ALTER TABLE mdm_bom_item ADD COLUMN IF NOT EXISTS option_group varchar(64) NOT NULL DEFAULT '';
ALTER TABLE mdm_bom_item ADD COLUMN IF NOT EXISTS sort int NOT NULL DEFAULT 0;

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

ALTER TABLE mdm_bom_substitute ADD COLUMN IF NOT EXISTS sub_type varchar(16) NOT NULL DEFAULT 'replace';
ALTER TABLE mdm_bom_substitute ADD COLUMN IF NOT EXISTS group_no varchar(32) NOT NULL DEFAULT '';
ALTER TABLE mdm_bom_substitute ADD COLUMN IF NOT EXISTS status varchar(16) NOT NULL DEFAULT 'active';

CREATE INDEX IF NOT EXISTS idx_mdm_bom_substitute_bom
    ON mdm_bom_substitute (bom_id);
CREATE INDEX IF NOT EXISTS idx_mdm_bom_substitute_item
    ON mdm_bom_substitute (bom_item_id);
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

CREATE INDEX IF NOT EXISTS idx_mdm_bom_image_bom
    ON mdm_bom_image (bom_id);

-- 增量升级：物料是否需入库开关
ALTER TABLE mdm_item ADD COLUMN IF NOT EXISTS need_stock boolean NOT NULL DEFAULT true;
UPDATE mdm_item SET need_stock = false WHERE item_type = 'service' AND need_stock = true;
