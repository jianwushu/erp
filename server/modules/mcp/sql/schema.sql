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

-- 旧库幂等升级：令牌敏感级别上限（S0 | S1 | S2）
ALTER TABLE mcp_token ADD COLUMN IF NOT EXISTS max_sensitivity varchar(4) NOT NULL DEFAULT 'S1';
-- mcp_token 字段备注
COMMENT ON COLUMN mcp_token.id              IS '主键ID（UUIDv7）';
COMMENT ON COLUMN mcp_token.user_id         IS '令牌归属用户ID';
COMMENT ON COLUMN mcp_token.name            IS '令牌名称';
COMMENT ON COLUMN mcp_token.token_prefix    IS '令牌前缀（用于展示与识别）';
COMMENT ON COLUMN mcp_token.token_hash      IS '令牌 SHA-256 哈希';
COMMENT ON COLUMN mcp_token.allow_write     IS '是否允许写操作';
COMMENT ON COLUMN mcp_token.max_sensitivity IS '允许的最高数据敏感级别：S0/S1/S2（禁止 S3）';
COMMENT ON COLUMN mcp_token.allowed_tools   IS '允许调用的工具列表（JSON 数组）';
COMMENT ON COLUMN mcp_token.allowed_perms   IS '允许的权限码列表（JSON 数组）';
COMMENT ON COLUMN mcp_token.expires_at      IS '过期时间，为空表示长期有效';
COMMENT ON COLUMN mcp_token.last_used_at    IS '最近使用时间';
COMMENT ON COLUMN mcp_token.status          IS '状态：1启用 0停用';
COMMENT ON COLUMN mcp_token.remark          IS '备注';
COMMENT ON COLUMN mcp_token.created_by      IS '创建人用户ID';
COMMENT ON COLUMN mcp_token.created_at      IS '创建时间';
COMMENT ON COLUMN mcp_token.updated_by      IS '更新人用户ID';
COMMENT ON COLUMN mcp_token.updated_at      IS '更新时间';
COMMENT ON COLUMN mcp_token.deleted_at      IS '软删除时间，为空表示未删除';

CREATE UNIQUE INDEX IF NOT EXISTS uk_mcp_token_hash
    ON mcp_token (token_hash) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_mcp_token_user
    ON mcp_token (user_id) WHERE deleted_at IS NULL;
