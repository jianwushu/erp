-- ============================================================================
-- 001_platform_init.sql
-- 平台控制面表结构（PostgreSQL 18）
-- 归属：Platform DB（小规模部署可与共享业务库同库，通过 plat_ 前缀区分）
-- ============================================================================

CREATE SCHEMA IF NOT EXISTS erp;
SET search_path TO erp, public;

-- 1. 租户独立数据源配置表
CREATE TABLE IF NOT EXISTS plat_datasource (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    ds_code         VARCHAR(64)  NOT NULL,
    ds_name         VARCHAR(128) NOT NULL,
    host            VARCHAR(128) NOT NULL,
    port            INT          NOT NULL DEFAULT 5432,
    db_name         VARCHAR(128) NOT NULL,
    username        VARCHAR(128) NOT NULL,
    password_enc    TEXT         NOT NULL,                      -- AES-256-GCM 加密密文
    ssl_mode        VARCHAR(16)  NOT NULL DEFAULT 'disable',
    max_open_conns  INT          NOT NULL DEFAULT 10,
    max_idle_conns  INT          NOT NULL DEFAULT 2,
    status          VARCHAR(16)  NOT NULL DEFAULT 'active',     -- active / disabled
    last_health_at  TIMESTAMPTZ,
    remark          VARCHAR(500) NOT NULL DEFAULT '',
    created_by      VARCHAR(64)  NOT NULL DEFAULT '',
    updated_by      VARCHAR(64)  NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_plat_datasource_code
    ON plat_datasource (ds_code) WHERE deleted_at IS NULL;

-- 2. SaaS 功能套餐表
CREATE TABLE IF NOT EXISTS plat_package (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    package_code    VARCHAR(64)  NOT NULL,
    package_name    VARCHAR(128) NOT NULL,
    description     VARCHAR(500) NOT NULL DEFAULT '',
    status          VARCHAR(16)  NOT NULL DEFAULT 'active',
    created_by      VARCHAR(64)  NOT NULL DEFAULT '',
    updated_by      VARCHAR(64)  NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_plat_package_code
    ON plat_package (package_code) WHERE deleted_at IS NULL;

-- 3. 套餐菜单边界映射表
CREATE TABLE IF NOT EXISTS plat_package_menu (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    package_id      UUID         NOT NULL,
    menu_code       VARCHAR(64)  NOT NULL,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_plat_package_menu
    ON plat_package_menu (package_id, menu_code);

-- 4. 租户主表
CREATE TABLE IF NOT EXISTS plat_tenant (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_code     VARCHAR(64)  NOT NULL,                      -- 登录/子域名唯一标识
    tenant_name     VARCHAR(128) NOT NULL,
    logo_url        VARCHAR(500) NOT NULL DEFAULT '',
    isolation_mode  VARCHAR(16)  NOT NULL DEFAULT 'shared',     -- shared / dedicated
    datasource_id   UUID,                                       -- dedicated 时必填
    package_id      UUID         NOT NULL,
    status          VARCHAR(16)  NOT NULL DEFAULT 'active',     -- active / suspended / migrating / expired
    max_users       INT          NOT NULL DEFAULT 0,            -- 0 表示不限制
    expire_at       TIMESTAMPTZ,                                -- NULL 表示永久有效
    contact_name    VARCHAR(64)  NOT NULL DEFAULT '',
    contact_phone   VARCHAR(32)  NOT NULL DEFAULT '',
    ext_config      JSONB        NOT NULL DEFAULT '{}'::jsonb,  -- 租户级业务开关（如启用生产、超收容差、审批开关）
    remark          VARCHAR(500) NOT NULL DEFAULT '',
    created_by      VARCHAR(64)  NOT NULL DEFAULT '',
    updated_by      VARCHAR(64)  NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_plat_tenant_code
    ON plat_tenant (tenant_code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_plat_tenant_status ON plat_tenant (status);

-- 5. 平台运营管理员表（与租户业务账号物理隔离）
CREATE TABLE IF NOT EXISTS plat_admin (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    username        VARCHAR(64)  NOT NULL,
    password_hash   VARCHAR(255) NOT NULL,
    nickname        VARCHAR(64)  NOT NULL DEFAULT '',
    status          SMALLINT     NOT NULL DEFAULT 1,            -- 1 启用 / 0 停用
    pwd_changed_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_plat_admin_username
    ON plat_admin (username) WHERE deleted_at IS NULL;

-- ============================================================================
-- 平台默认种子数据（幂等写入）
-- ============================================================================

-- 默认标准供应链套餐（固定 UUID 便于与租户种子关联）
INSERT INTO plat_package (id, package_code, package_name, description, status, created_by, updated_by)
VALUES (
    '01900000-0000-7000-8000-000000000001'::uuid,
    'scm_enterprise',
    '企业供应链全功能版',
    '包含基础资料、采购管理、销售与发货、库存核心、轻量生产及报表预警',
    'active', 'system', 'system'
) ON CONFLICT DO NOTHING;

-- 默认演示租户（tenant_code = 'demo'，共享库模式）
INSERT INTO plat_tenant (
    id, tenant_code, tenant_name, isolation_mode, package_id, status,
    contact_name, ext_config, created_by, updated_by
)
VALUES (
    '01900000-0000-7000-8000-000000000100'::uuid,
    'demo',
    '示范企业有限公司',
    'shared',
    '01900000-0000-7000-8000-000000000001'::uuid,
    'active',
    '系统管理员',
    '{"enableProduction": true, "purOverReceiptPct": 0, "salAutoLockStock": true, "approvalMode": "direct"}'::jsonb,
    'system', 'system'
) ON CONFLICT DO NOTHING;

-- 默认平台超管（platform_admin / admin123，bcrypt cost=10）
INSERT INTO plat_admin (id, username, password_hash, nickname, status)
VALUES (
    '01900000-0000-7000-8000-000000000010'::uuid,
    'platform_admin',
    '$2a$10$7JB720yubVSZvUI0rEqK/.VqGOZTH.ulu33dHOiBE8ByOhJIrdAu2',
    '平台超级管理员',
    1
) ON CONFLICT DO NOTHING;
