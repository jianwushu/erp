-- file 模块建表脚本（通用附件与图片存储）
-- 人工执行，不含 tenant_id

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
