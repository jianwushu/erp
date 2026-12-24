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

-- sys_dept 字段备注
COMMENT ON COLUMN sys_dept.id         IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sys_dept.parent_id  IS '上级部门ID，顶级部门为空';
COMMENT ON COLUMN sys_dept.ancestors  IS '祖先部门ID数组（从根到父级），用于子树查询';
COMMENT ON COLUMN sys_dept.name       IS '部门名称';
COMMENT ON COLUMN sys_dept.sort       IS '排序值，升序';
COMMENT ON COLUMN sys_dept.leader     IS '部门负责人';
COMMENT ON COLUMN sys_dept.phone      IS '联系电话';
COMMENT ON COLUMN sys_dept.email      IS '联系邮箱';
COMMENT ON COLUMN sys_dept.status     IS '状态：1启用 0停用';
COMMENT ON COLUMN sys_dept.created_by IS '创建人用户ID';
COMMENT ON COLUMN sys_dept.created_at IS '创建时间';
COMMENT ON COLUMN sys_dept.updated_by IS '更新人用户ID';
COMMENT ON COLUMN sys_dept.updated_at IS '更新时间';
COMMENT ON COLUMN sys_dept.deleted_at IS '软删除时间，为空表示未删除';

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

-- sys_user 字段备注
COMMENT ON COLUMN sys_user.id            IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sys_user.dept_id       IS '所属部门ID';
COMMENT ON COLUMN sys_user.username      IS '登录用户名（唯一）';
COMMENT ON COLUMN sys_user.password_hash IS '密码哈希（bcrypt）';
COMMENT ON COLUMN sys_user.nickname      IS '昵称/显示名';
COMMENT ON COLUMN sys_user.email         IS '邮箱';
COMMENT ON COLUMN sys_user.phone         IS '手机号';
COMMENT ON COLUMN sys_user.gender        IS '性别（字典 sys_user_gender：male/female/unknown）';
COMMENT ON COLUMN sys_user.avatar        IS '头像地址';
COMMENT ON COLUMN sys_user.status        IS '状态：1启用 0停用';
COMMENT ON COLUMN sys_user.token_version IS '令牌版本号，变更时作废旧令牌';
COMMENT ON COLUMN sys_user.remark        IS '备注';
COMMENT ON COLUMN sys_user.ext           IS '扩展字段 JSON（如 wecomUserId / feishuOpenId）';
COMMENT ON COLUMN sys_user.created_by    IS '创建人用户ID';
COMMENT ON COLUMN sys_user.created_at    IS '创建时间';
COMMENT ON COLUMN sys_user.updated_by    IS '更新人用户ID';
COMMENT ON COLUMN sys_user.updated_at    IS '更新时间';
COMMENT ON COLUMN sys_user.deleted_at    IS '软删除时间，为空表示未删除';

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

-- sys_role 字段备注
COMMENT ON COLUMN sys_role.id         IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sys_role.name       IS '角色名称';
COMMENT ON COLUMN sys_role.code       IS '角色编码（唯一）';
COMMENT ON COLUMN sys_role.sort       IS '排序值，升序';
COMMENT ON COLUMN sys_role.data_scope IS '数据范围：1全部 2自定义部门 3本部门 4本部门及以下 5仅本人';
COMMENT ON COLUMN sys_role.status     IS '状态：1启用 0停用';
COMMENT ON COLUMN sys_role.is_builtin IS '是否内置角色（内置角色不可删除、不可改编码）';
COMMENT ON COLUMN sys_role.remark     IS '备注';
COMMENT ON COLUMN sys_role.created_by IS '创建人用户ID';
COMMENT ON COLUMN sys_role.created_at IS '创建时间';
COMMENT ON COLUMN sys_role.updated_by IS '更新人用户ID';
COMMENT ON COLUMN sys_role.updated_at IS '更新时间';
COMMENT ON COLUMN sys_role.deleted_at IS '软删除时间，为空表示未删除';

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

-- sys_menu 字段备注
COMMENT ON COLUMN sys_menu.id         IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sys_menu.parent_id  IS '上级菜单ID，顶级菜单为空';
COMMENT ON COLUMN sys_menu.module     IS '所属模块名（对应已注册后端模块）';
COMMENT ON COLUMN sys_menu.menu_type  IS '菜单类型：D目录 M菜单 B按钮';
COMMENT ON COLUMN sys_menu.name       IS '菜单名称';
COMMENT ON COLUMN sys_menu.i18n_key   IS '国际化 Key';
COMMENT ON COLUMN sys_menu.path       IS '路由路径';
COMMENT ON COLUMN sys_menu.component  IS '前端视图组件标识（如 system/user）';
COMMENT ON COLUMN sys_menu.perms      IS '权限码（如 system:user:list）';
COMMENT ON COLUMN sys_menu.icon       IS '图标名称（Element Plus 图标名）';
COMMENT ON COLUMN sys_menu.sort       IS '排序值，升序';
COMMENT ON COLUMN sys_menu.visible    IS '是否在侧边栏显示';
COMMENT ON COLUMN sys_menu.status     IS '状态：1启用 0停用';
COMMENT ON COLUMN sys_menu.created_by IS '创建人用户ID';
COMMENT ON COLUMN sys_menu.created_at IS '创建时间';
COMMENT ON COLUMN sys_menu.updated_by IS '更新人用户ID';
COMMENT ON COLUMN sys_menu.updated_at IS '更新时间';
COMMENT ON COLUMN sys_menu.deleted_at IS '软删除时间，为空表示未删除';

CREATE INDEX IF NOT EXISTS idx_sys_menu_parent ON sys_menu (parent_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_sys_menu_module ON sys_menu (module) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_menu_perms ON sys_menu (perms) WHERE deleted_at IS NULL AND perms <> '';

CREATE TABLE IF NOT EXISTS sys_user_role (
    user_id uuid NOT NULL,
    role_id uuid NOT NULL,
    PRIMARY KEY (user_id, role_id)
);

-- sys_user_role 字段备注
COMMENT ON COLUMN sys_user_role.user_id IS '用户ID';
COMMENT ON COLUMN sys_user_role.role_id IS '角色ID';

CREATE TABLE IF NOT EXISTS sys_role_menu (
    role_id uuid NOT NULL,
    menu_id uuid NOT NULL,
    PRIMARY KEY (role_id, menu_id)
);

-- sys_role_menu 字段备注
COMMENT ON COLUMN sys_role_menu.role_id IS '角色ID';
COMMENT ON COLUMN sys_role_menu.menu_id IS '菜单ID';

CREATE TABLE IF NOT EXISTS sys_role_dept (
    role_id uuid NOT NULL,
    dept_id uuid NOT NULL,
    PRIMARY KEY (role_id, dept_id)
);

-- sys_role_dept 字段备注
COMMENT ON COLUMN sys_role_dept.role_id IS '角色ID';
COMMENT ON COLUMN sys_role_dept.dept_id IS '部门ID';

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

-- sys_dict_type 字段备注
COMMENT ON COLUMN sys_dict_type.id         IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sys_dict_type.name       IS '字典类型名称';
COMMENT ON COLUMN sys_dict_type.code       IS '字典类型编码（唯一）';
COMMENT ON COLUMN sys_dict_type.status     IS '状态：1启用 0停用';
COMMENT ON COLUMN sys_dict_type.remark     IS '备注';
COMMENT ON COLUMN sys_dict_type.created_by IS '创建人用户ID';
COMMENT ON COLUMN sys_dict_type.created_at IS '创建时间';
COMMENT ON COLUMN sys_dict_type.updated_by IS '更新人用户ID';
COMMENT ON COLUMN sys_dict_type.updated_at IS '更新时间';
COMMENT ON COLUMN sys_dict_type.deleted_at IS '软删除时间，为空表示未删除';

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

-- sys_dict_data 字段备注
COMMENT ON COLUMN sys_dict_data.id         IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sys_dict_data.dict_code  IS '所属字典类型编码';
COMMENT ON COLUMN sys_dict_data.label      IS '显示标签';
COMMENT ON COLUMN sys_dict_data.label_i18n IS '多语言标签 JSON（如 {"en-US":"Enabled"}）';
COMMENT ON COLUMN sys_dict_data.value      IS '字典键值';
COMMENT ON COLUMN sys_dict_data.tag_type   IS '标签样式：primary/success/info/warning/danger';
COMMENT ON COLUMN sys_dict_data.sort       IS '排序值，升序';
COMMENT ON COLUMN sys_dict_data.status     IS '状态：1启用 0停用';
COMMENT ON COLUMN sys_dict_data.remark     IS '备注';
COMMENT ON COLUMN sys_dict_data.created_by IS '创建人用户ID';
COMMENT ON COLUMN sys_dict_data.created_at IS '创建时间';
COMMENT ON COLUMN sys_dict_data.updated_by IS '更新人用户ID';
COMMENT ON COLUMN sys_dict_data.updated_at IS '更新时间';
COMMENT ON COLUMN sys_dict_data.deleted_at IS '软删除时间，为空表示未删除';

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

-- sys_config 字段备注
COMMENT ON COLUMN sys_config.id         IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sys_config.name       IS '参数名称';
COMMENT ON COLUMN sys_config.key        IS '参数键（唯一）';
COMMENT ON COLUMN sys_config.value      IS '参数值';
COMMENT ON COLUMN sys_config.is_builtin IS '是否内置参数（内置参数不可删除）';
COMMENT ON COLUMN sys_config.remark     IS '备注';
COMMENT ON COLUMN sys_config.created_by IS '创建人用户ID';
COMMENT ON COLUMN sys_config.created_at IS '创建时间';
COMMENT ON COLUMN sys_config.updated_by IS '更新人用户ID';
COMMENT ON COLUMN sys_config.updated_at IS '更新时间';
COMMENT ON COLUMN sys_config.deleted_at IS '软删除时间，为空表示未删除';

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

-- sys_login_log 字段备注
COMMENT ON COLUMN sys_login_log.id         IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sys_login_log.username   IS '登录用户名';
COMMENT ON COLUMN sys_login_log.ip         IS '客户端IP';
COMMENT ON COLUMN sys_login_log.user_agent IS '浏览器 User-Agent';
COMMENT ON COLUMN sys_login_log.status     IS '登录状态：1成功 0失败';
COMMENT ON COLUMN sys_login_log.msg        IS '登录结果消息';
COMMENT ON COLUMN sys_login_log.login_at   IS '登录时间';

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

-- sys_oper_log 字段备注
COMMENT ON COLUMN sys_oper_log.id         IS '主键ID（UUIDv7）';
COMMENT ON COLUMN sys_oper_log.title      IS '操作标题';
COMMENT ON COLUMN sys_oper_log.op_type    IS '操作类型（create/update/delete/other 等）';
COMMENT ON COLUMN sys_oper_log.method     IS 'HTTP 请求方法';
COMMENT ON COLUMN sys_oper_log.path       IS '请求路径';
COMMENT ON COLUMN sys_oper_log.ip         IS '客户端IP';
COMMENT ON COLUMN sys_oper_log.user_id    IS '操作人用户ID';
COMMENT ON COLUMN sys_oper_log.username   IS '操作人用户名';
COMMENT ON COLUMN sys_oper_log.req_body   IS '请求体（已脱敏）';
COMMENT ON COLUMN sys_oper_log.status     IS '操作状态：1成功 0失败';
COMMENT ON COLUMN sys_oper_log.err_msg    IS '错误信息';
COMMENT ON COLUMN sys_oper_log.cost_ms    IS '耗时（毫秒）';
COMMENT ON COLUMN sys_oper_log.created_at IS '操作时间';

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

-- notice_item 字段备注
COMMENT ON COLUMN notice_item.id         IS '主键ID（UUIDv7）';
COMMENT ON COLUMN notice_item.title      IS '公告标题';
COMMENT ON COLUMN notice_item.type       IS '公告类型：notice通知 announcement公告';
COMMENT ON COLUMN notice_item.content    IS '公告正文';
COMMENT ON COLUMN notice_item.status     IS '状态：1发布 0草稿';
COMMENT ON COLUMN notice_item.version    IS '乐观锁版本号';
COMMENT ON COLUMN notice_item.created_by IS '创建人用户ID';
COMMENT ON COLUMN notice_item.created_at IS '创建时间';
COMMENT ON COLUMN notice_item.updated_by IS '更新人用户ID';
COMMENT ON COLUMN notice_item.updated_at IS '更新时间';
COMMENT ON COLUMN notice_item.deleted_at IS '软删除时间，为空表示未删除';

CREATE INDEX IF NOT EXISTS idx_notice_item_status ON notice_item (status, created_at DESC) WHERE deleted_at IS NULL;
