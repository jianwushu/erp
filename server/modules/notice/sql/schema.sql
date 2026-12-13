-- notice 模块建表脚本（二开样板模块）
-- 人工执行，不含 tenant_id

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
