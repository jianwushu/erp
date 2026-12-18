-- impexp 模块建表脚本（通用导入导出引擎）
-- 人工执行，不含 tenant_id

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
