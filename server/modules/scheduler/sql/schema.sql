-- scheduler 模块建表脚本（定时任务调度与执行日志）
-- 人工执行；job_definition 与 job_run_log 为全局系统表，不含 tenant_id

CREATE TABLE IF NOT EXISTS job_definition (
    id               uuid         PRIMARY KEY,
    job_key          varchar(128) NOT NULL,
    name             varchar(128) NOT NULL,
    cron_expr        varchar(64)  NOT NULL,
    status           smallint     NOT NULL DEFAULT 1, -- 1启用 0停用
    last_run_at      timestamptz,
    last_status      varchar(32)  NOT NULL DEFAULT '',
    last_duration_ms bigint       NOT NULL DEFAULT 0,
    last_error       text         NOT NULL DEFAULT '',
    remark           varchar(500) NOT NULL DEFAULT '',
    version          int          NOT NULL DEFAULT 1,
    created_by       uuid,
    created_at       timestamptz  NOT NULL DEFAULT now(),
    updated_by       uuid,
    updated_at       timestamptz  NOT NULL DEFAULT now(),
    deleted_at       timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_job_definition_key ON job_definition (job_key) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS job_run_log (
    id           uuid         PRIMARY KEY,
    job_key      varchar(128) NOT NULL,
    job_name     varchar(128) NOT NULL,
    trigger_type varchar(16)  NOT NULL DEFAULT 'cron', -- cron / manual
    status       varchar(32)  NOT NULL,                -- running / success / failed / skipped
    started_at   timestamptz  NOT NULL,
    finished_at  timestamptz,
    duration_ms  bigint       NOT NULL DEFAULT 0,
    error_msg    text         NOT NULL DEFAULT '',
    created_at   timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_job_run_log_key ON job_run_log (job_key, started_at DESC);
