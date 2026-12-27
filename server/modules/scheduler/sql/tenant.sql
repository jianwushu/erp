-- scheduler 模块租户隔离补丁（仅在注册了 tenant 模块时人工执行）
-- 任务定义、最近执行状态与执行日志均按租户隔离
SELECT tenant_enable('job_definition');
SELECT tenant_enable('job_run_log');

-- 唯一约束改为租户内唯一（job_key 在同一租户内唯一）
DROP INDEX IF EXISTS uk_job_definition_tenant_key;
DROP INDEX IF EXISTS uk_job_definition_key;
CREATE UNIQUE INDEX IF NOT EXISTS uk_job_definition_key
    ON job_definition (tenant_id, job_key) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_job_run_log_tenant_key
    ON job_run_log (tenant_id, job_key, started_at DESC);
