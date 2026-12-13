-- =============================================================================
-- mcp 模块租户隔离补丁（仅注册了 tenant 模块时人工执行）
-- =============================================================================

SELECT tenant_enable('mcp_token');

DROP INDEX IF EXISTS uk_mcp_token_hash;
CREATE UNIQUE INDEX uk_mcp_token_hash
    ON mcp_token (tenant_id, token_hash) WHERE deleted_at IS NULL;
