-- workflow 模块建表脚本（PostgreSQL 16+，V2 DAG 引擎）
-- 由人工执行，禁止程序自动迁移。单体系统不含任何 tenant_id 字段。

-- 1. 流程定义表
CREATE TABLE IF NOT EXISTS wf_definition (
    id          uuid         PRIMARY KEY,
    code        varchar(64)  NOT NULL,
    name        varchar(128) NOT NULL,
    biz_type    varchar(64)  NOT NULL DEFAULT '',
    category    varchar(64)  NOT NULL DEFAULT 'general',
    description varchar(500) NOT NULL DEFAULT '',
    nodes       jsonb        NOT NULL DEFAULT '[]'::jsonb,
    graph       jsonb        NOT NULL DEFAULT '{}'::jsonb,
    settings    jsonb        NOT NULL DEFAULT '{}'::jsonb,
    form_schema jsonb        NOT NULL DEFAULT '[]'::jsonb,
    status      smallint     NOT NULL DEFAULT 1, -- 1启用 0停用
    version     int          NOT NULL DEFAULT 1,
    created_by  uuid,
    created_at  timestamptz  NOT NULL DEFAULT now(),
    updated_by  uuid,
    updated_at  timestamptz  NOT NULL DEFAULT now(),
    deleted_at  timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_wf_definition_code ON wf_definition (code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_wf_definition_category ON wf_definition (category) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_wf_definition_biz ON wf_definition (biz_type) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_wf_definition_biz_active
  ON wf_definition (biz_type)
  WHERE deleted_at IS NULL AND status = 1 AND biz_type <> '';

-- 2. 审批流程实例表
CREATE TABLE IF NOT EXISTS wf_instance (
    id                   uuid         PRIMARY KEY,
    definition_id        uuid         NOT NULL,
    definition_code      varchar(64)  NOT NULL,
    definition_name      varchar(128) NOT NULL,
    definition_version   int          NOT NULL DEFAULT 1,
    nodes_snapshot       jsonb        NOT NULL DEFAULT '[]'::jsonb,
    graph_snapshot       jsonb        NOT NULL DEFAULT '{}'::jsonb,
    form_schema_snapshot jsonb        NOT NULL DEFAULT '[]'::jsonb,
    active_nodes         jsonb        NOT NULL DEFAULT '[]'::jsonb,
    biz_type             varchar(64)  NOT NULL DEFAULT '',
    biz_id               uuid,
    title                varchar(200) NOT NULL,
    summary              varchar(500) NOT NULL DEFAULT '',
    form_data            jsonb        NOT NULL DEFAULT '{}'::jsonb,
    initiator_id         uuid         NOT NULL,
    initiator_name       varchar(64)  NOT NULL DEFAULT '',
    initiator_dept_id    uuid,
    current_node_index   int          NOT NULL DEFAULT 0,
    current_node_name    varchar(128) NOT NULL DEFAULT '',
    status               varchar(32)  NOT NULL DEFAULT 'pending', -- pending | approved | rejected | withdrawn
    finished_at          timestamptz,
    version              int          NOT NULL DEFAULT 1,
    created_by           uuid,
    created_at           timestamptz  NOT NULL DEFAULT now(),
    updated_by           uuid,
    updated_at           timestamptz  NOT NULL DEFAULT now(),
    deleted_at           timestamptz
);
CREATE INDEX IF NOT EXISTS idx_wf_instance_initiator ON wf_instance (initiator_id, status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_wf_instance_biz       ON wf_instance (biz_type, biz_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_wf_instance_status    ON wf_instance (status, created_at DESC) WHERE deleted_at IS NULL;

-- 3. 审批任务表（待办 / 已办）
CREATE TABLE IF NOT EXISTS wf_task (
    id                     uuid         PRIMARY KEY,
    instance_id            uuid         NOT NULL,
    node_index             int          NOT NULL,
    node_key               varchar(64)  NOT NULL,
    node_id                varchar(64)  NOT NULL DEFAULT '',
    node_name              varchar(128) NOT NULL,
    approve_mode           varchar(16)  NOT NULL DEFAULT 'any', -- any(或签) | all(会签) | percent(比例会签) | sequential(依次审批)
    approve_percent        int          NOT NULL DEFAULT 0,
    seq_order              int          NOT NULL DEFAULT 0,
    parent_task_id         uuid,
    add_sign_type          varchar(16)  NOT NULL DEFAULT '', -- '' | before | after
    assignee_id            uuid         NOT NULL,
    assignee_name          varchar(64)  NOT NULL DEFAULT '',
    original_assignee_id   uuid,
    original_assignee_name varchar(64)  NOT NULL DEFAULT '',
    status                 varchar(32)  NOT NULL DEFAULT 'pending', -- pending | approved | rejected | cancelled | transferred | returned | waiting
    comment                varchar(500) NOT NULL DEFAULT '',
    due_at                 timestamptz,
    handled_at             timestamptz,
    created_by             uuid,
    created_at             timestamptz  NOT NULL DEFAULT now(),
    updated_by             uuid,
    updated_at             timestamptz  NOT NULL DEFAULT now(),
    deleted_at             timestamptz
);
ALTER TABLE wf_task ADD COLUMN IF NOT EXISTS node_id                varchar(64) NOT NULL DEFAULT '';
ALTER TABLE wf_task ADD COLUMN IF NOT EXISTS approve_percent        int         NOT NULL DEFAULT 0;
ALTER TABLE wf_task ADD COLUMN IF NOT EXISTS seq_order              int         NOT NULL DEFAULT 0;
ALTER TABLE wf_task ADD COLUMN IF NOT EXISTS parent_task_id         uuid;
ALTER TABLE wf_task ADD COLUMN IF NOT EXISTS add_sign_type          varchar(16) NOT NULL DEFAULT '';
ALTER TABLE wf_task ADD COLUMN IF NOT EXISTS original_assignee_id   uuid;
ALTER TABLE wf_task ADD COLUMN IF NOT EXISTS original_assignee_name varchar(64) NOT NULL DEFAULT '';
ALTER TABLE wf_task ADD COLUMN IF NOT EXISTS due_at                 timestamptz;
CREATE INDEX IF NOT EXISTS idx_wf_task_assignee ON wf_task (assignee_id, status, created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_wf_task_instance ON wf_task (instance_id, node_index) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_wf_task_node     ON wf_task (instance_id, node_id) WHERE deleted_at IS NULL;

-- 4. 审批流转记录表
CREATE TABLE IF NOT EXISTS wf_history (
    id            uuid         PRIMARY KEY,
    instance_id   uuid         NOT NULL,
    task_id       uuid,
    node_key      varchar(64)  NOT NULL DEFAULT '',
    node_name     varchar(128) NOT NULL DEFAULT '',
    action        varchar(32)  NOT NULL, -- submit | approve | reject | withdraw | transfer | auto_pass | return_to | add_sign | cc | delegate | timeout
    operator_id   uuid,
    operator_name varchar(64)  NOT NULL DEFAULT '',
    comment       varchar(500) NOT NULL DEFAULT '',
    created_at    timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_wf_history_instance ON wf_history (instance_id, created_at ASC);

-- 5. 审批抄送表
CREATE TABLE IF NOT EXISTS wf_cc (
    id          uuid         PRIMARY KEY,
    instance_id uuid         NOT NULL,
    node_id     varchar(64)  NOT NULL DEFAULT '',
    node_name   varchar(128) NOT NULL DEFAULT '',
    user_id     uuid         NOT NULL,
    user_name   varchar(64)  NOT NULL DEFAULT '',
    is_read     boolean      NOT NULL DEFAULT false,
    read_at     timestamptz,
    created_at  timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_wf_cc_user     ON wf_cc (user_id, is_read, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_wf_cc_instance ON wf_cc (instance_id);

-- 6. 审批代理表
CREATE TABLE IF NOT EXISTS wf_delegate (
    id             uuid         PRIMARY KEY,
    delegator_id   uuid         NOT NULL,
    delegator_name varchar(64)  NOT NULL DEFAULT '',
    delegatee_id   uuid         NOT NULL,
    delegatee_name varchar(64)  NOT NULL DEFAULT '',
    biz_type       varchar(64)  NOT NULL DEFAULT '', -- 空字符串表示全部流程
    start_at       timestamptz  NOT NULL,
    end_at         timestamptz  NOT NULL,
    status         smallint     NOT NULL DEFAULT 1, -- 1启用 0停用
    remark         varchar(500) NOT NULL DEFAULT '',
    created_by     uuid,
    created_at     timestamptz  NOT NULL DEFAULT now(),
    updated_by     uuid,
    updated_at     timestamptz  NOT NULL DEFAULT now(),
    deleted_at     timestamptz
);
CREATE INDEX IF NOT EXISTS idx_wf_delegate_active ON wf_delegate (delegator_id, status, start_at, end_at) WHERE deleted_at IS NULL;
