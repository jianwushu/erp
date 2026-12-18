-- message 模块建表脚本（消息中心：站内信 + 外部推送渠道）
-- 人工执行，不含 tenant_id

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
