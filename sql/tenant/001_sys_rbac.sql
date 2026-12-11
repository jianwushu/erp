-- ============================================================================
-- 001_sys_rbac.sql
-- 租户业务库：系统管理与 RBAC 权限核心表（PostgreSQL 18）
-- ============================================================================

CREATE SCHEMA IF NOT EXISTS erp;
SET search_path TO erp, public;

-- 0. 租户库 Schema 版本记录表（用于独立库自动迁移追踪）
CREATE TABLE IF NOT EXISTS sys_schema_version (
    version         VARCHAR(32)  PRIMARY KEY,
    description     VARCHAR(255) NOT NULL,
    applied_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

-- 1. 组织部门表（树形 + tree_path 路径物化）
CREATE TABLE IF NOT EXISTS sys_dept (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id       UUID         NOT NULL,
    parent_id       UUID,
    dept_code       VARCHAR(64)  NOT NULL,
    dept_name       VARCHAR(128) NOT NULL,
    tree_path       VARCHAR(512) NOT NULL DEFAULT '/',          -- 如 /root_uuid/sub_uuid/
    leader_id       UUID,
    phone           VARCHAR(32)  NOT NULL DEFAULT '',
    sort            INT          NOT NULL DEFAULT 0,
    status          SMALLINT     NOT NULL DEFAULT 1,            -- 1 启用 / 0 停用
    created_by      VARCHAR(64)  NOT NULL DEFAULT '',
    updated_by      VARCHAR(64)  NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_dept_code
    ON sys_dept (tenant_id, dept_code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_sys_dept_tree ON sys_dept (tenant_id, tree_path);

-- 2. 用户表
CREATE TABLE IF NOT EXISTS sys_user (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id       UUID         NOT NULL,
    dept_id         UUID,
    username        VARCHAR(64)  NOT NULL,
    password_hash   VARCHAR(255) NOT NULL,
    nickname        VARCHAR(64)  NOT NULL DEFAULT '',
    phone           VARCHAR(32)  NOT NULL DEFAULT '',
    email           VARCHAR(128) NOT NULL DEFAULT '',
    avatar          VARCHAR(500) NOT NULL DEFAULT '',
    is_tenant_admin BOOLEAN      NOT NULL DEFAULT FALSE,
    status          SMALLINT     NOT NULL DEFAULT 1,            -- 1 启用 / 0 停用
    pwd_changed_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),        -- 改密/踢下线版本戳
    last_login_at   TIMESTAMPTZ,
    created_by      VARCHAR(64)  NOT NULL DEFAULT '',
    updated_by      VARCHAR(64)  NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_user_username
    ON sys_user (tenant_id, username) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_sys_user_dept ON sys_user (tenant_id, dept_id);

-- 3. 角色表
CREATE TABLE IF NOT EXISTS sys_role (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id       UUID         NOT NULL,
    role_code       VARCHAR(64)  NOT NULL,
    role_name       VARCHAR(128) NOT NULL,
    data_scope      SMALLINT     NOT NULL DEFAULT 1,            -- 1全部 2本部门 3本部门及下级 4仅本人 5自定义
    ext_scopes      JSONB        NOT NULL DEFAULT '{"warehouseScope":"all"}'::jsonb, -- ERP 仓库权限策略等
    sort            INT          NOT NULL DEFAULT 0,
    status          SMALLINT     NOT NULL DEFAULT 1,
    remark          VARCHAR(500) NOT NULL DEFAULT '',
    created_by      VARCHAR(64)  NOT NULL DEFAULT '',
    updated_by      VARCHAR(64)  NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_role_code
    ON sys_role (tenant_id, role_code) WHERE deleted_at IS NULL;

-- 4. 菜单与按钮权限表
CREATE TABLE IF NOT EXISTS sys_menu (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id       UUID         NOT NULL,
    parent_id       UUID,
    menu_code       VARCHAR(64)  NOT NULL,
    menu_type       SMALLINT     NOT NULL DEFAULT 1,            -- 0目录 1菜单 2按钮/字段权限
    title           VARCHAR(128) NOT NULL,
    path            VARCHAR(255) NOT NULL DEFAULT '',
    component       VARCHAR(255) NOT NULL DEFAULT '',
    icon            VARCHAR(64)  NOT NULL DEFAULT '',
    perms           VARCHAR(128) NOT NULL DEFAULT '',           -- 如 scm:po:approve / scm:inv_cost:view
    visible         BOOLEAN      NOT NULL DEFAULT TRUE,
    sort            INT          NOT NULL DEFAULT 0,
    status          SMALLINT     NOT NULL DEFAULT 1,
    created_by      VARCHAR(64)  NOT NULL DEFAULT '',
    updated_by      VARCHAR(64)  NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_menu_code
    ON sys_menu (tenant_id, menu_code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_sys_menu_parent ON sys_menu (tenant_id, parent_id, sort);

-- 5. RBAC 关联表（用户-角色、角色-菜单、角色-自定义部门、角色-授权仓库）
CREATE TABLE IF NOT EXISTS sys_user_role (
    tenant_id       UUID NOT NULL,
    user_id         UUID NOT NULL,
    role_id         UUID NOT NULL,
    PRIMARY KEY (tenant_id, user_id, role_id)
);

CREATE TABLE IF NOT EXISTS sys_role_menu (
    tenant_id       UUID NOT NULL,
    role_id         UUID NOT NULL,
    menu_id         UUID NOT NULL,
    PRIMARY KEY (tenant_id, role_id, menu_id)
);

CREATE TABLE IF NOT EXISTS sys_role_dept (
    tenant_id       UUID NOT NULL,
    role_id         UUID NOT NULL,
    dept_id         UUID NOT NULL,
    PRIMARY KEY (tenant_id, role_id, dept_id)
);

CREATE TABLE IF NOT EXISTS sys_role_warehouse (
    tenant_id       UUID NOT NULL,
    role_id         UUID NOT NULL,
    warehouse_id    UUID NOT NULL,
    PRIMARY KEY (tenant_id, role_id, warehouse_id)
);

-- 6. 数据字典
CREATE TABLE IF NOT EXISTS sys_dict_type (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id       UUID         NOT NULL,
    dict_code       VARCHAR(64)  NOT NULL,
    dict_name       VARCHAR(128) NOT NULL,
    status          SMALLINT     NOT NULL DEFAULT 1,
    remark          VARCHAR(255) NOT NULL DEFAULT '',
    created_by      VARCHAR(64)  NOT NULL DEFAULT '',
    updated_by      VARCHAR(64)  NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_dict_type
    ON sys_dict_type (tenant_id, dict_code) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS sys_dict_data (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id       UUID         NOT NULL,
    dict_code       VARCHAR(64)  NOT NULL,
    label           VARCHAR(128) NOT NULL,
    value           VARCHAR(64)  NOT NULL,
    tag_type        VARCHAR(32)  NOT NULL DEFAULT '',
    sort            INT          NOT NULL DEFAULT 0,
    status          SMALLINT     NOT NULL DEFAULT 1,
    created_by      VARCHAR(64)  NOT NULL DEFAULT '',
    updated_by      VARCHAR(64)  NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_sys_dict_data_code ON sys_dict_data (tenant_id, dict_code, sort);

-- 7. 统一单据编码规则表（如 PO-{YYYYMMDD}-{SEQ4}）
CREATE TABLE IF NOT EXISTS sys_code_rule (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id       UUID         NOT NULL,
    rule_code       VARCHAR(32)  NOT NULL,                      -- PR/PO/GRN/PRET/SO/DN/SRET/TR/ST/IO/MO/MI/MR/MFGR
    rule_name       VARCHAR(128) NOT NULL,
    prefix          VARCHAR(16)  NOT NULL,
    date_format     VARCHAR(16)  NOT NULL DEFAULT 'YYYYMMDD',   -- YYYYMMDD / YYYYMM / NONE
    seq_length      SMALLINT     NOT NULL DEFAULT 4,
    separator       VARCHAR(4)   NOT NULL DEFAULT '-',
    current_bucket  VARCHAR(16)  NOT NULL DEFAULT '',           -- DB 兜底当前日期桶
    current_seq     BIGINT       NOT NULL DEFAULT 0,            -- DB 兜底当前序号
    created_by      VARCHAR(64)  NOT NULL DEFAULT '',
    updated_by      VARCHAR(64)  NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_code_rule
    ON sys_code_rule (tenant_id, rule_code) WHERE deleted_at IS NULL;

-- 8. 操作审计日志与登录日志（仅追加）
CREATE TABLE IF NOT EXISTS sys_operation_log (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id       UUID         NOT NULL,
    trace_id        VARCHAR(64)  NOT NULL DEFAULT '',
    user_id         UUID,
    username        VARCHAR(64)  NOT NULL DEFAULT '',
    module          VARCHAR(64)  NOT NULL DEFAULT '',
    action          VARCHAR(64)  NOT NULL DEFAULT '',
    method          VARCHAR(16)  NOT NULL DEFAULT '',
    path            VARCHAR(255) NOT NULL DEFAULT '',
    client_ip       VARCHAR(64)  NOT NULL DEFAULT '',
    status_code     INT          NOT NULL DEFAULT 200,
    latency_ms      INT          NOT NULL DEFAULT 0,
    req_summary     JSONB,
    error_msg       TEXT         NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_sys_op_log_tenant_time ON sys_operation_log (tenant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS sys_login_log (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    tenant_id       UUID         NOT NULL,
    username        VARCHAR(64)  NOT NULL,
    client_ip       VARCHAR(64)  NOT NULL DEFAULT '',
    user_agent      VARCHAR(255) NOT NULL DEFAULT '',
    success         BOOLEAN      NOT NULL DEFAULT TRUE,
    message         VARCHAR(255) NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_sys_login_log_tenant_time ON sys_login_log (tenant_id, created_at DESC);

INSERT INTO sys_schema_version (version, description)
VALUES ('001', 'sys_rbac base tables') ON CONFLICT DO NOTHING;
