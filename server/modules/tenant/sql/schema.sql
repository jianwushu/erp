-- =============================================================================
-- tenant 模块建表脚本与租户列辅助函数（PostgreSQL 16+，人工执行，严禁自动迁移）
-- =============================================================================

-- 1. 对租户表/业务表一键开启租户隔离：加 tenant_id 列、回填默认平台租户值、设非空与默认值、建索引
CREATE OR REPLACE FUNCTION tenant_enable(
    p_table text,
    p_default_tenant uuid DEFAULT '00000000-0000-7000-8000-000000000001'::uuid
) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
  EXECUTE format('ALTER TABLE %I ADD COLUMN IF NOT EXISTS tenant_id uuid', p_table);
  EXECUTE format('UPDATE %I SET tenant_id = %L WHERE tenant_id IS NULL', p_table, p_default_tenant);
  EXECUTE format(
    'ALTER TABLE %I ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT %L',
    p_table, p_default_tenant
  );
  EXECUTE format('CREATE INDEX IF NOT EXISTS %I ON %I (tenant_id)', 'idx_' || p_table || '_tenant', p_table);
  EXECUTE format('COMMENT ON COLUMN %I.tenant_id IS %L', p_table, '租户ID（由 tenant 模块全局回调自动注入与过滤）');
END $$;

-- 2. 租户套餐表（平台表，不含 tenant_id）
CREATE TABLE IF NOT EXISTS sys_tenant_package (
    id         uuid         PRIMARY KEY,
    name       varchar(64)  NOT NULL,
    menu_ids   uuid[]       NOT NULL DEFAULT '{}',
    status     smallint     NOT NULL DEFAULT 1, -- 1启用 0停用
    remark     varchar(500) NOT NULL DEFAULT '',
    created_by uuid,
    created_at timestamptz  NOT NULL DEFAULT now(),
    updated_by uuid,
    updated_at timestamptz  NOT NULL DEFAULT now(),
    deleted_at timestamptz
);

-- sys_tenant_package 字段备注
COMMENT ON COLUMN sys_tenant_package.id         IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sys_tenant_package.name       IS '套餐名称（唯一）';
COMMENT ON COLUMN sys_tenant_package.menu_ids   IS '套餐包含的菜单ID数组';
COMMENT ON COLUMN sys_tenant_package.status     IS '状态：1启用 0停用';
COMMENT ON COLUMN sys_tenant_package.remark     IS '备注';
COMMENT ON COLUMN sys_tenant_package.created_by IS '创建人用户ID';
COMMENT ON COLUMN sys_tenant_package.created_at IS '创建时间';
COMMENT ON COLUMN sys_tenant_package.updated_by IS '更新人用户ID';
COMMENT ON COLUMN sys_tenant_package.updated_at IS '更新时间';
COMMENT ON COLUMN sys_tenant_package.deleted_at IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_tenant_package_name
    ON sys_tenant_package (name) WHERE deleted_at IS NULL;

-- 3. 租户表（平台表，不含 tenant_id）
CREATE TABLE IF NOT EXISTS sys_tenant (
    id            uuid         PRIMARY KEY,
    code          varchar(64)  NOT NULL,
    name          varchar(128) NOT NULL,
    domain        varchar(200) NOT NULL DEFAULT '',
    package_id    uuid,
    contact_name  varchar(64)  NOT NULL DEFAULT '',
    contact_phone varchar(32)  NOT NULL DEFAULT '',
    expire_at     timestamptz,
    status        smallint     NOT NULL DEFAULT 1, -- 1启用 0停用
    remark        varchar(500) NOT NULL DEFAULT '',
    created_by    uuid,
    created_at    timestamptz  NOT NULL DEFAULT now(),
    updated_by    uuid,
    updated_at    timestamptz  NOT NULL DEFAULT now(),
    deleted_at    timestamptz
);

-- sys_tenant 字段备注
COMMENT ON COLUMN sys_tenant.id            IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sys_tenant.code          IS '租户编码（唯一，登录标识）';
COMMENT ON COLUMN sys_tenant.name          IS '租户名称';
COMMENT ON COLUMN sys_tenant.domain        IS '绑定域名（登录模式为 domain 时使用）';
COMMENT ON COLUMN sys_tenant.package_id    IS '套餐ID';
COMMENT ON COLUMN sys_tenant.contact_name  IS '联系人';
COMMENT ON COLUMN sys_tenant.contact_phone IS '联系电话';
COMMENT ON COLUMN sys_tenant.expire_at     IS '到期时间，为空表示永不过期';
COMMENT ON COLUMN sys_tenant.status        IS '状态：1启用 0停用';
COMMENT ON COLUMN sys_tenant.remark        IS '备注';
COMMENT ON COLUMN sys_tenant.created_by    IS '创建人用户ID';
COMMENT ON COLUMN sys_tenant.created_at    IS '创建时间';
COMMENT ON COLUMN sys_tenant.updated_by    IS '更新人用户ID';
COMMENT ON COLUMN sys_tenant.updated_at    IS '更新时间';
COMMENT ON COLUMN sys_tenant.deleted_at    IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_tenant_code
    ON sys_tenant (code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_tenant_domain
    ON sys_tenant (domain) WHERE deleted_at IS NULL AND domain <> '';
