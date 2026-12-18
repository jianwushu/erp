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

CREATE INDEX IF NOT EXISTS idx_impexp_job_creator
    ON impexp_job (created_by, created_at DESC)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_impexp_job_provider
    ON impexp_job (provider_key, job_type)
    WHERE deleted_at IS NULL;
