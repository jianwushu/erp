-- core 模块建表脚本（PostgreSQL 16+）
-- 由人工执行，禁止程序自动迁移。单体系统不含任何 tenant_id 字段。

CREATE TABLE IF NOT EXISTS sys_dept (
    id          uuid        PRIMARY KEY,
    parent_id   uuid,
    ancestors   uuid[]      NOT NULL DEFAULT '{}',
    name        varchar(64) NOT NULL,
    sort        int         NOT NULL DEFAULT 0,
    leader      varchar(64) NOT NULL DEFAULT '',
    phone       varchar(32) NOT NULL DEFAULT '',
    email       varchar(128) NOT NULL DEFAULT '',
    status      smallint    NOT NULL DEFAULT 1, -- 1启用 0停用
    created_by  uuid,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_by  uuid,
    updated_at  timestamptz NOT NULL DEFAULT now(),
    deleted_at  timestamptz
);
CREATE INDEX IF NOT EXISTS idx_sys_dept_parent    ON sys_dept (parent_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_sys_dept_ancestors ON sys_dept USING GIN (ancestors);

CREATE TABLE IF NOT EXISTS sys_user (
    id            uuid         PRIMARY KEY,
    dept_id       uuid,
    username      varchar(64)  NOT NULL,
    password_hash varchar(128) NOT NULL,
    nickname      varchar(64)  NOT NULL DEFAULT '',
    email         varchar(128) NOT NULL DEFAULT '',
    phone         varchar(32)  NOT NULL DEFAULT '',
    gender        varchar(16)  NOT NULL DEFAULT 'unknown',
    avatar        varchar(255) NOT NULL DEFAULT '',
    status        smallint     NOT NULL DEFAULT 1, -- 1启用 0停用
    token_version int          NOT NULL DEFAULT 1,
    remark        varchar(500) NOT NULL DEFAULT '',
    ext           jsonb        NOT NULL DEFAULT '{}'::jsonb,
    created_by    uuid,
    created_at    timestamptz  NOT NULL DEFAULT now(),
    updated_by    uuid,
    updated_at    timestamptz  NOT NULL DEFAULT now(),
    deleted_at    timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_user_username ON sys_user (username) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_sys_user_dept           ON sys_user (dept_id) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS sys_role (
    id         uuid         PRIMARY KEY,
    name       varchar(64)  NOT NULL,
    code       varchar(64)  NOT NULL,
    sort       int          NOT NULL DEFAULT 0,
    data_scope smallint     NOT NULL DEFAULT 5, -- 1全部 2自定义 3本部门 4本部门及以下 5仅本人
    status     smallint     NOT NULL DEFAULT 1,
    is_builtin boolean      NOT NULL DEFAULT false,
    remark     varchar(500) NOT NULL DEFAULT '',
    created_by uuid,
    created_at timestamptz  NOT NULL DEFAULT now(),
    updated_by uuid,
    updated_at timestamptz  NOT NULL DEFAULT now(),
    deleted_at timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_role_code ON sys_role (code) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS sys_menu (
    id         uuid         PRIMARY KEY,
    parent_id  uuid,
    module     varchar(64)  NOT NULL DEFAULT 'core',
    menu_type  char(1)      NOT NULL, -- D目录 M菜单 B按钮
    name       varchar(64)  NOT NULL,
    i18n_key   varchar(128) NOT NULL DEFAULT '',
    path       varchar(200) NOT NULL DEFAULT '',
    component  varchar(200) NOT NULL DEFAULT '',
    perms      varchar(128) NOT NULL DEFAULT '',
    icon       varchar(64)  NOT NULL DEFAULT '',
    sort       int          NOT NULL DEFAULT 0,
    visible    boolean      NOT NULL DEFAULT true,
    status     smallint     NOT NULL DEFAULT 1,
    created_by uuid,
    created_at timestamptz  NOT NULL DEFAULT now(),
    updated_by uuid,
    updated_at timestamptz  NOT NULL DEFAULT now(),
    deleted_at timestamptz
);
CREATE INDEX IF NOT EXISTS idx_sys_menu_parent ON sys_menu (parent_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_sys_menu_module ON sys_menu (module) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_menu_perms ON sys_menu (perms) WHERE deleted_at IS NULL AND perms <> '';

CREATE TABLE IF NOT EXISTS sys_user_role (
    user_id uuid NOT NULL,
    role_id uuid NOT NULL,
    PRIMARY KEY (user_id, role_id)
);

CREATE TABLE IF NOT EXISTS sys_role_menu (
    role_id uuid NOT NULL,
    menu_id uuid NOT NULL,
    PRIMARY KEY (role_id, menu_id)
);

CREATE TABLE IF NOT EXISTS sys_role_dept (
    role_id uuid NOT NULL,
    dept_id uuid NOT NULL,
    PRIMARY KEY (role_id, dept_id)
);

CREATE TABLE IF NOT EXISTS sys_dict_type (
    id         uuid         PRIMARY KEY,
    name       varchar(64)  NOT NULL,
    code       varchar(64)  NOT NULL,
    status     smallint     NOT NULL DEFAULT 1,
    remark     varchar(500) NOT NULL DEFAULT '',
    created_by uuid,
    created_at timestamptz  NOT NULL DEFAULT now(),
    updated_by uuid,
    updated_at timestamptz  NOT NULL DEFAULT now(),
    deleted_at timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_dict_type_code ON sys_dict_type (code) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS sys_dict_data (
    id         uuid         PRIMARY KEY,
    dict_code  varchar(64)  NOT NULL,
    label      varchar(64)  NOT NULL,
    label_i18n jsonb        NOT NULL DEFAULT '{}'::jsonb,
    value      varchar(64)  NOT NULL,
    tag_type   varchar(32)  NOT NULL DEFAULT '', -- primary | success | info | warning | danger
    sort       int          NOT NULL DEFAULT 0,
    status     smallint     NOT NULL DEFAULT 1,
    remark     varchar(500) NOT NULL DEFAULT '',
    created_by uuid,
    created_at timestamptz  NOT NULL DEFAULT now(),
    updated_by uuid,
    updated_at timestamptz  NOT NULL DEFAULT now(),
    deleted_at timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_dict_data_code_val ON sys_dict_data (dict_code, value) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS sys_config (
    id         uuid         PRIMARY KEY,
    name       varchar(64)  NOT NULL,
    key        varchar(100) NOT NULL,
    value      text         NOT NULL DEFAULT '',
    is_builtin boolean      NOT NULL DEFAULT false,
    remark     varchar(500) NOT NULL DEFAULT '',
    created_by uuid,
    created_at timestamptz  NOT NULL DEFAULT now(),
    updated_by uuid,
    updated_at timestamptz  NOT NULL DEFAULT now(),
    deleted_at timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_config_key ON sys_config (key) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS sys_login_log (
    id         uuid         PRIMARY KEY,
    username   varchar(64)  NOT NULL,
    ip         varchar(64)  NOT NULL DEFAULT '',
    user_agent varchar(500) NOT NULL DEFAULT '',
    status     smallint     NOT NULL DEFAULT 1, -- 1成功 0失败
    msg        varchar(255) NOT NULL DEFAULT '',
    login_at   timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_sys_login_log_time ON sys_login_log (login_at DESC);

CREATE TABLE IF NOT EXISTS sys_oper_log (
    id         uuid         PRIMARY KEY,
    title      varchar(64)  NOT NULL,
    op_type    varchar(32)  NOT NULL DEFAULT 'other',
    method     varchar(16)  NOT NULL,
    path       varchar(255) NOT NULL,
    ip         varchar(64)  NOT NULL DEFAULT '',
    user_id    uuid,
    username   varchar(64)  NOT NULL DEFAULT '',
    req_body   text         NOT NULL DEFAULT '',
    status     smallint     NOT NULL DEFAULT 1,
    err_msg    varchar(500) NOT NULL DEFAULT '',
    cost_ms    bigint       NOT NULL DEFAULT 0,
    created_at timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_sys_oper_log_time ON sys_oper_log (created_at DESC);

-- ==================== 通知公告（原 notice 模块并入 core） ====================

CREATE TABLE IF NOT EXISTS notice_item (
    id         uuid         PRIMARY KEY,
    title      varchar(128) NOT NULL,
    type       varchar(32)  NOT NULL DEFAULT 'notice', -- notice通知 announcement公告
    content    text         NOT NULL DEFAULT '',
    status     smallint     NOT NULL DEFAULT 1,        -- 1发布 0草稿
    version    int          NOT NULL DEFAULT 1,        -- 乐观锁
    created_by uuid,
    created_at timestamptz  NOT NULL DEFAULT now(),
    updated_by uuid,
    updated_at timestamptz  NOT NULL DEFAULT now(),
    deleted_at timestamptz
);
CREATE INDEX IF NOT EXISTS idx_notice_item_status ON notice_item (status, created_at DESC) WHERE deleted_at IS NULL;
