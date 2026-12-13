-- =============================================================================
-- mcp 模块建表 DDL（人工执行，严禁自动迁移）
-- =============================================================================

CREATE TABLE IF NOT EXISTS mcp_token (
    id            uuid PRIMARY KEY,
    user_id       uuid NOT NULL,
    name          varchar(64) NOT NULL,
    token_prefix  varchar(24) NOT NULL,
    token_hash    char(64) NOT NULL,
    allow_write     boolean NOT NULL DEFAULT false,
    max_sensitivity varchar(4) NOT NULL DEFAULT 'S1',
    allowed_tools   jsonb NOT NULL DEFAULT '[]'::jsonb,
    allowed_perms jsonb NOT NULL DEFAULT '[]'::jsonb,
    expires_at    timestamptz,
    last_used_at  timestamptz,
    status        smallint NOT NULL DEFAULT 1,
    remark        varchar(255) NOT NULL DEFAULT '',
    created_by    uuid,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_by    uuid,
    updated_at    timestamptz NOT NULL DEFAULT now(),
    deleted_at    timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_mcp_token_hash
    ON mcp_token (token_hash) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mcp_token_user
    ON mcp_token (user_id) WHERE deleted_at IS NULL;
