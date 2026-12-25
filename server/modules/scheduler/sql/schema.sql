-- scheduler 模块建表脚本（定时任务调度与执行日志）
-- 人工执行；注册 tenant 模块时需额外执行 sql/tenant.sql 开启租户隔离（自动补 tenant_id 列）

CREATE TABLE IF NOT EXISTS job_definition (
    id               uuid         PRIMARY KEY,
    job_key          varchar(128) NOT NULL,
    name             varchar(128) NOT NULL,
    cron_expr        varchar(64)  NOT NULL,
    status           smallint     NOT NULL DEFAULT 1, -- 1启用 0停用
    timeout_sec      int          NOT NULL DEFAULT 300,
    params           jsonb        NOT NULL DEFAULT '{}'::jsonb,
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
    status       varchar(32)  NOT NULL,                -- running / success / failed / skipped / timeout
    params       jsonb        NOT NULL DEFAULT '{}'::jsonb,
    timeout_sec  int          NOT NULL DEFAULT 0,
    triggered_by uuid,
    started_at   timestamptz  NOT NULL,
    finished_at  timestamptz,
    duration_ms  bigint       NOT NULL DEFAULT 0,
    error_msg    text         NOT NULL DEFAULT '',
    created_at   timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_job_run_log_key ON job_run_log (job_key, started_at DESC);

-- 旧库增量升级：补齐新增字段（可重复执行，必须在 COMMENT 之前）
ALTER TABLE job_definition ADD COLUMN IF NOT EXISTS timeout_sec int NOT NULL DEFAULT 300;
ALTER TABLE job_definition ADD COLUMN IF NOT EXISTS params jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE job_run_log ADD COLUMN IF NOT EXISTS params jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE job_run_log ADD COLUMN IF NOT EXISTS timeout_sec int NOT NULL DEFAULT 0;
ALTER TABLE job_run_log ADD COLUMN IF NOT EXISTS triggered_by uuid;

-- job_definition 字段备注
COMMENT ON COLUMN job_definition.id IS '主键ID（UUIDv7）';
COMMENT ON COLUMN job_definition.job_key IS '任务唯一标识（对应代码注册的任务 Key）';
COMMENT ON COLUMN job_definition.name IS '任务名称';
COMMENT ON COLUMN job_definition.cron_expr IS 'Cron 表达式（标准 5 段，支持 @hourly 等描述符）';
COMMENT ON COLUMN job_definition.status IS '状态：1启用 0停用';
COMMENT ON COLUMN job_definition.timeout_sec IS '单次执行超时时间（秒），取值范围 1~86400';
COMMENT ON COLUMN job_definition.params IS '任务默认参数（JSON 对象，定时执行时使用）';
COMMENT ON COLUMN job_definition.last_run_at IS '最近执行时间';
COMMENT ON COLUMN job_definition.last_status IS '最近执行状态：running/success/failed/skipped/timeout';
COMMENT ON COLUMN job_definition.last_duration_ms IS '最近执行耗时（毫秒）';
COMMENT ON COLUMN job_definition.last_error IS '最近执行错误信息';
COMMENT ON COLUMN job_definition.remark IS '备注';
COMMENT ON COLUMN job_definition.version IS '乐观锁版本号';
COMMENT ON COLUMN job_definition.created_by IS '创建人用户ID';
COMMENT ON COLUMN job_definition.created_at IS '创建时间';
COMMENT ON COLUMN job_definition.updated_by IS '更新人用户ID';
COMMENT ON COLUMN job_definition.updated_at IS '更新时间';
COMMENT ON COLUMN job_definition.deleted_at IS '软删除时间，为空表示未删除';

-- job_run_log 字段备注
COMMENT ON COLUMN job_run_log.id IS '主键ID（UUIDv7）';
COMMENT ON COLUMN job_run_log.job_key IS '任务唯一标识';
COMMENT ON COLUMN job_run_log.job_name IS '任务名称';
COMMENT ON COLUMN job_run_log.trigger_type IS '触发方式：cron定时 manual手动';
COMMENT ON COLUMN job_run_log.status IS '执行状态：running/success/failed/skipped/timeout';
COMMENT ON COLUMN job_run_log.params IS '本次执行实际参数（JSON 对象）';
COMMENT ON COLUMN job_run_log.timeout_sec IS '本次执行生效的超时时间（秒）';
COMMENT ON COLUMN job_run_log.triggered_by IS '手动触发人用户ID，定时触发为空';
COMMENT ON COLUMN job_run_log.started_at IS '开始时间';
COMMENT ON COLUMN job_run_log.finished_at IS '结束时间';
COMMENT ON COLUMN job_run_log.duration_ms IS '执行耗时（毫秒）';
COMMENT ON COLUMN job_run_log.error_msg IS '错误信息';
COMMENT ON COLUMN job_run_log.created_at IS '创建时间';
