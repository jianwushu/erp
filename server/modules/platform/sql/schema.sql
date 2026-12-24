-- platform 模块建表脚本（通用附件存储 file / 消息通知 message / 导入导出 impexp）
-- 人工执行，不含 tenant_id

-- ==================== file：通用附件与图片存储 ====================

CREATE TABLE IF NOT EXISTS file_object (
    id          uuid         PRIMARY KEY,
    biz_type    varchar(64)  NOT NULL DEFAULT '',
    biz_id      uuid,
    tag         varchar(64)  NOT NULL DEFAULT '',
    orig_name   varchar(255) NOT NULL,
    storage_key varchar(500) NOT NULL,
    mime_type   varchar(128) NOT NULL DEFAULT 'application/octet-stream',
    size_bytes  bigint       NOT NULL DEFAULT 0,
    sha256      varchar(64)  NOT NULL DEFAULT '',
    width       int          NOT NULL DEFAULT 0,
    height      int          NOT NULL DEFAULT 0,
    thumb_key   varchar(500) NOT NULL DEFAULT '',
    is_temp     boolean      NOT NULL DEFAULT true,
    expires_at  timestamptz,
    created_by  uuid,
    created_at  timestamptz  NOT NULL DEFAULT now(),
    updated_by  uuid,
    updated_at  timestamptz  NOT NULL DEFAULT now(),
    deleted_at  timestamptz
);

-- file_object 字段备注
COMMENT ON COLUMN file_object.id          IS '主键ID（UUIDv7）';
COMMENT ON COLUMN file_object.biz_type    IS '业务类型（用于绑定业务对象）';
COMMENT ON COLUMN file_object.biz_id      IS '业务对象ID';
COMMENT ON COLUMN file_object.tag         IS '业务标签';
COMMENT ON COLUMN file_object.orig_name   IS '原始文件名';
COMMENT ON COLUMN file_object.storage_key IS '存储对象 Key';
COMMENT ON COLUMN file_object.mime_type   IS 'MIME 类型';
COMMENT ON COLUMN file_object.size_bytes  IS '文件大小（字节）';
COMMENT ON COLUMN file_object.sha256      IS '文件内容 SHA-256 摘要';
COMMENT ON COLUMN file_object.width       IS '图片宽度（像素，非图片为 0）';
COMMENT ON COLUMN file_object.height      IS '图片高度（像素，非图片为 0）';
COMMENT ON COLUMN file_object.thumb_key   IS '缩略图存储 Key，为空表示无缩略图';
COMMENT ON COLUMN file_object.is_temp     IS '是否临时文件（未绑定业务对象）';
COMMENT ON COLUMN file_object.expires_at  IS '过期时间，为空表示不过期';
COMMENT ON COLUMN file_object.created_by  IS '创建人用户ID';
COMMENT ON COLUMN file_object.created_at  IS '创建时间';
COMMENT ON COLUMN file_object.updated_by  IS '更新人用户ID';
COMMENT ON COLUMN file_object.updated_at  IS '更新时间';
COMMENT ON COLUMN file_object.deleted_at  IS '软删除时间，为空表示未删除';

CREATE INDEX IF NOT EXISTS idx_file_object_biz
    ON file_object (biz_type, biz_id) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_file_object_cleanup
    ON file_object (is_temp, expires_at, created_at) WHERE deleted_at IS NULL;

-- ==================== message：消息中心（站内信 + 外部推送渠道） ====================

CREATE TABLE IF NOT EXISTS msg_inbox (
    id         uuid         PRIMARY KEY,
    user_id    uuid         NOT NULL,
    category   varchar(32)  NOT NULL DEFAULT 'system',
    level      varchar(16)  NOT NULL DEFAULT 'info',
    title      varchar(200) NOT NULL,
    content    text         NOT NULL DEFAULT '',
    biz_type   varchar(64)  NOT NULL DEFAULT '',
    biz_id     uuid,
    action_url varchar(300) NOT NULL DEFAULT '',
    is_read    boolean      NOT NULL DEFAULT false,
    read_at    timestamptz,
    dedup_key  varchar(160) NOT NULL DEFAULT '',
    created_at timestamptz  NOT NULL DEFAULT now()
);

-- msg_inbox 字段备注
COMMENT ON COLUMN msg_inbox.id         IS '主键ID（UUIDv7）';
COMMENT ON COLUMN msg_inbox.user_id    IS '接收用户ID';
COMMENT ON COLUMN msg_inbox.category   IS '消息分类（字典 msg_category）';
COMMENT ON COLUMN msg_inbox.level      IS '消息级别（字典 msg_level：info/warn/error 等）';
COMMENT ON COLUMN msg_inbox.title      IS '消息标题';
COMMENT ON COLUMN msg_inbox.content    IS '消息内容';
COMMENT ON COLUMN msg_inbox.biz_type   IS '关联业务类型';
COMMENT ON COLUMN msg_inbox.biz_id     IS '关联业务ID';
COMMENT ON COLUMN msg_inbox.action_url IS '点击跳转地址';
COMMENT ON COLUMN msg_inbox.is_read    IS '是否已读';
COMMENT ON COLUMN msg_inbox.read_at    IS '阅读时间';
COMMENT ON COLUMN msg_inbox.dedup_key  IS '去重键（相同用户+去重键在窗口期内不重复发送）';
COMMENT ON COLUMN msg_inbox.created_at IS '创建时间';

CREATE INDEX IF NOT EXISTS idx_msg_inbox_user_read ON msg_inbox (user_id, is_read, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_msg_inbox_dedup     ON msg_inbox (user_id, dedup_key, created_at DESC) WHERE dedup_key <> '';

CREATE TABLE IF NOT EXISTS msg_channel_config (
    id           uuid         PRIMARY KEY,
    name         varchar(128) NOT NULL,
    channel_type varchar(32)  NOT NULL,
    webhook_url  varchar(500) NOT NULL DEFAULT '',
    secret       varchar(256) NOT NULL DEFAULT '',
    corp_id         varchar(64)  NOT NULL DEFAULT '',
    agent_id        int          NOT NULL DEFAULT 0,
    app_id          varchar(64)  NOT NULL DEFAULT '',
    portal_base_url varchar(255) NOT NULL DEFAULT '',
    smtp_host    varchar(128) NOT NULL DEFAULT '',
    smtp_port    int          NOT NULL DEFAULT 587,
    smtp_user    varchar(128) NOT NULL DEFAULT '',
    smtp_pass    varchar(256) NOT NULL DEFAULT '',
    smtp_from    varchar(128) NOT NULL DEFAULT '',
    min_level    varchar(16)  NOT NULL DEFAULT 'warn',
    categories   jsonb        NOT NULL DEFAULT '[]'::jsonb,
    status       smallint     NOT NULL DEFAULT 1,
    remark       varchar(500) NOT NULL DEFAULT '',
    created_by   uuid,
    created_at   timestamptz  NOT NULL DEFAULT now(),
    updated_by   uuid,
    updated_at   timestamptz  NOT NULL DEFAULT now(),
    deleted_at   timestamptz
);

-- msg_channel_config 字段备注
COMMENT ON COLUMN msg_channel_config.id              IS '主键ID（UUIDv7）';
COMMENT ON COLUMN msg_channel_config.name            IS '渠道名称';
COMMENT ON COLUMN msg_channel_config.channel_type    IS '渠道类型（字典 msg_channel_type：wecom/dingtalk/feishu/wecom_app/feishu_app/smtp）';
COMMENT ON COLUMN msg_channel_config.webhook_url     IS '群机器人 Webhook 地址';
COMMENT ON COLUMN msg_channel_config.secret          IS '签名密钥';
COMMENT ON COLUMN msg_channel_config.corp_id         IS '企业微信 CorpID';
COMMENT ON COLUMN msg_channel_config.agent_id        IS '企业微信应用 AgentID';
COMMENT ON COLUMN msg_channel_config.app_id          IS '飞书应用 AppID';
COMMENT ON COLUMN msg_channel_config.portal_base_url IS '消息中跳转的门户地址';
COMMENT ON COLUMN msg_channel_config.smtp_host       IS 'SMTP 服务器地址';
COMMENT ON COLUMN msg_channel_config.smtp_port       IS 'SMTP 端口';
COMMENT ON COLUMN msg_channel_config.smtp_user       IS 'SMTP 用户名';
COMMENT ON COLUMN msg_channel_config.smtp_pass       IS 'SMTP 密码';
COMMENT ON COLUMN msg_channel_config.smtp_from       IS '发件人地址';
COMMENT ON COLUMN msg_channel_config.min_level       IS '最低推送级别';
COMMENT ON COLUMN msg_channel_config.categories      IS '接收的消息分类列表（JSON 数组，空表示全部）';
COMMENT ON COLUMN msg_channel_config.status          IS '状态：1启用 0停用';
COMMENT ON COLUMN msg_channel_config.remark          IS '备注';
COMMENT ON COLUMN msg_channel_config.created_by      IS '创建人用户ID';
COMMENT ON COLUMN msg_channel_config.created_at      IS '创建时间';
COMMENT ON COLUMN msg_channel_config.updated_by      IS '更新人用户ID';
COMMENT ON COLUMN msg_channel_config.updated_at      IS '更新时间';
COMMENT ON COLUMN msg_channel_config.deleted_at      IS '软删除时间，为空表示未删除';

CREATE INDEX IF NOT EXISTS idx_msg_channel_config_status ON msg_channel_config (status) WHERE deleted_at IS NULL;
-- 旧库幂等升级：自建应用专人推送所需字段
ALTER TABLE msg_channel_config ADD COLUMN IF NOT EXISTS corp_id         varchar(64)  NOT NULL DEFAULT '';
ALTER TABLE msg_channel_config ADD COLUMN IF NOT EXISTS agent_id        int          NOT NULL DEFAULT 0;
ALTER TABLE msg_channel_config ADD COLUMN IF NOT EXISTS app_id          varchar(64)  NOT NULL DEFAULT '';
ALTER TABLE msg_channel_config ADD COLUMN IF NOT EXISTS portal_base_url varchar(255) NOT NULL DEFAULT '';

-- ==================== impexp：通用导入导出引擎 ====================

CREATE TABLE IF NOT EXISTS impexp_job (
    id            uuid         PRIMARY KEY,
    job_type      varchar(16)  NOT NULL,                    -- import | export
    provider_key  varchar(64)  NOT NULL,
    provider_name varchar(128) NOT NULL DEFAULT '',
    status        varchar(32)  NOT NULL DEFAULT 'queued',   -- queued | running | success | partial_failed | failed
    file_id       uuid,
    error_file_id uuid,
    total_rows    int          NOT NULL DEFAULT 0,
    success_rows  int          NOT NULL DEFAULT 0,
    failed_rows   int          NOT NULL DEFAULT 0,
    summary       jsonb        NOT NULL DEFAULT '{}'::jsonb,
    created_by    uuid,
    created_at    timestamptz  NOT NULL DEFAULT now(),
    updated_by    uuid,
    updated_at    timestamptz  NOT NULL DEFAULT now(),
    finished_at   timestamptz,
    deleted_at    timestamptz
);

-- impexp_job 字段备注
COMMENT ON COLUMN impexp_job.id            IS '主键ID（UUIDv7）';
COMMENT ON COLUMN impexp_job.job_type      IS '任务类型：import导入 export导出';
COMMENT ON COLUMN impexp_job.provider_key  IS '导入导出提供者标识';
COMMENT ON COLUMN impexp_job.provider_name IS '提供者名称';
COMMENT ON COLUMN impexp_job.status        IS '任务状态：queued/running/success/partial_failed/failed';
COMMENT ON COLUMN impexp_job.file_id       IS '源文件ID';
COMMENT ON COLUMN impexp_job.error_file_id IS '错误明细文件ID';
COMMENT ON COLUMN impexp_job.total_rows    IS '总行数';
COMMENT ON COLUMN impexp_job.success_rows  IS '成功行数';
COMMENT ON COLUMN impexp_job.failed_rows   IS '失败行数';
COMMENT ON COLUMN impexp_job.summary       IS '执行结果摘要 JSON';
COMMENT ON COLUMN impexp_job.created_by    IS '创建人用户ID';
COMMENT ON COLUMN impexp_job.created_at    IS '创建时间';
COMMENT ON COLUMN impexp_job.updated_by    IS '更新人用户ID';
COMMENT ON COLUMN impexp_job.updated_at    IS '更新时间';
COMMENT ON COLUMN impexp_job.finished_at   IS '完成时间';
COMMENT ON COLUMN impexp_job.deleted_at    IS '软删除时间，为空表示未删除';

CREATE INDEX IF NOT EXISTS idx_impexp_job_creator
    ON impexp_job (created_by, created_at DESC)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_impexp_job_provider
    ON impexp_job (provider_key, job_type)
    WHERE deleted_at IS NULL;
