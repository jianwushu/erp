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

-- wf_definition 字段备注
COMMENT ON COLUMN wf_definition.id          IS '主键ID（UUIDv7）';
COMMENT ON COLUMN wf_definition.code        IS '流程定义编码（唯一）';
COMMENT ON COLUMN wf_definition.name        IS '流程名称';
COMMENT ON COLUMN wf_definition.biz_type    IS '绑定业务对象标识（为空表示通用流程）';
COMMENT ON COLUMN wf_definition.category    IS '流程分类';
COMMENT ON COLUMN wf_definition.description IS '流程说明';
COMMENT ON COLUMN wf_definition.nodes       IS '节点定义 JSON 数组';
COMMENT ON COLUMN wf_definition.graph       IS '流程图 JSON（nodes/edges）';
COMMENT ON COLUMN wf_definition.settings    IS '高级设置 JSON';
COMMENT ON COLUMN wf_definition.form_schema IS '表单字段配置 JSON 数组';
COMMENT ON COLUMN wf_definition.status      IS '启停状态：1启用 / 0停用';
COMMENT ON COLUMN wf_definition.version     IS '乐观锁版本号';
COMMENT ON COLUMN wf_definition.created_by  IS '创建人用户ID';
COMMENT ON COLUMN wf_definition.created_at  IS '创建时间';
COMMENT ON COLUMN wf_definition.updated_by  IS '更新人用户ID';
COMMENT ON COLUMN wf_definition.updated_at  IS '更新时间';
COMMENT ON COLUMN wf_definition.deleted_at  IS '软删除时间，为空表示未删除';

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

-- wf_instance 字段备注
COMMENT ON COLUMN wf_instance.id                   IS '主键ID（UUIDv7）';
COMMENT ON COLUMN wf_instance.definition_id        IS '流程定义ID';
COMMENT ON COLUMN wf_instance.definition_code      IS '流程定义编码快照';
COMMENT ON COLUMN wf_instance.definition_name      IS '流程定义名称快照';
COMMENT ON COLUMN wf_instance.definition_version   IS '发起时锁定的定义版本号';
COMMENT ON COLUMN wf_instance.nodes_snapshot       IS '发起时节点定义快照 JSON';
COMMENT ON COLUMN wf_instance.graph_snapshot       IS '发起时流程图快照 JSON';
COMMENT ON COLUMN wf_instance.form_schema_snapshot IS '发起时表单配置快照 JSON';
COMMENT ON COLUMN wf_instance.active_nodes         IS '当前激活节点 JSON 数组';
COMMENT ON COLUMN wf_instance.biz_type             IS '业务对象标识';
COMMENT ON COLUMN wf_instance.biz_id               IS '业务单据ID';
COMMENT ON COLUMN wf_instance.title                IS '申请标题';
COMMENT ON COLUMN wf_instance.summary              IS '申请摘要';
COMMENT ON COLUMN wf_instance.form_data            IS '表单数据 JSON';
COMMENT ON COLUMN wf_instance.initiator_id         IS '发起人用户ID';
COMMENT ON COLUMN wf_instance.initiator_name       IS '发起人姓名快照';
COMMENT ON COLUMN wf_instance.initiator_dept_id    IS '发起人部门ID';
COMMENT ON COLUMN wf_instance.current_node_index   IS '当前节点索引';
COMMENT ON COLUMN wf_instance.current_node_name    IS '当前待处理节点名称';
COMMENT ON COLUMN wf_instance.status               IS '实例状态：pending审批中 / approved已通过 / rejected已驳回 / withdrawn已撤回';
COMMENT ON COLUMN wf_instance.finished_at          IS '结束时间';
COMMENT ON COLUMN wf_instance.version              IS '乐观锁版本号';
COMMENT ON COLUMN wf_instance.created_by           IS '创建人用户ID';
COMMENT ON COLUMN wf_instance.created_at           IS '创建时间';
COMMENT ON COLUMN wf_instance.updated_by           IS '更新人用户ID';
COMMENT ON COLUMN wf_instance.updated_at           IS '更新时间';
COMMENT ON COLUMN wf_instance.deleted_at           IS '软删除时间，为空表示未删除';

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

-- wf_task 字段备注
COMMENT ON COLUMN wf_task.id                     IS '主键ID（UUIDv7）';
COMMENT ON COLUMN wf_task.instance_id            IS '流程实例ID';
COMMENT ON COLUMN wf_task.node_index             IS '节点索引';
COMMENT ON COLUMN wf_task.node_key               IS '节点键';
COMMENT ON COLUMN wf_task.node_id                IS '节点ID';
COMMENT ON COLUMN wf_task.node_name              IS '节点名称';
COMMENT ON COLUMN wf_task.approve_mode           IS '审批模式：any或签 / all会签 / percent比例会签 / sequential依次审批';
COMMENT ON COLUMN wf_task.approve_percent        IS '比例会签通过百分比';
COMMENT ON COLUMN wf_task.seq_order              IS '依次审批顺序号';
COMMENT ON COLUMN wf_task.parent_task_id         IS '父任务ID（加签来源）';
COMMENT ON COLUMN wf_task.add_sign_type          IS '加签类型：空无加签 / before前加签 / after后加签';
COMMENT ON COLUMN wf_task.assignee_id            IS '审批人用户ID';
COMMENT ON COLUMN wf_task.assignee_name          IS '审批人姓名';
COMMENT ON COLUMN wf_task.original_assignee_id   IS '原审批人用户ID（转办/代理前）';
COMMENT ON COLUMN wf_task.original_assignee_name IS '原审批人姓名';
COMMENT ON COLUMN wf_task.status                 IS '任务状态：pending待处理 / approved已通过 / rejected已驳回 / cancelled已取消 / transferred已转办 / returned已退回 / waiting等待中';
COMMENT ON COLUMN wf_task.comment                IS '审批意见';
COMMENT ON COLUMN wf_task.due_at                 IS '处理截止时间';
COMMENT ON COLUMN wf_task.handled_at             IS '处理时间';
COMMENT ON COLUMN wf_task.created_by             IS '创建人用户ID';
COMMENT ON COLUMN wf_task.created_at             IS '创建时间';
COMMENT ON COLUMN wf_task.updated_by             IS '更新人用户ID';
COMMENT ON COLUMN wf_task.updated_at             IS '更新时间';
COMMENT ON COLUMN wf_task.deleted_at             IS '软删除时间，为空表示未删除';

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

-- wf_history 字段备注
COMMENT ON COLUMN wf_history.id            IS '主键ID（UUIDv7）';
COMMENT ON COLUMN wf_history.instance_id   IS '流程实例ID';
COMMENT ON COLUMN wf_history.task_id       IS '关联任务ID';
COMMENT ON COLUMN wf_history.node_key      IS '节点键';
COMMENT ON COLUMN wf_history.node_name     IS '节点名称';
COMMENT ON COLUMN wf_history.action        IS '动作：submit提交 / approve通过 / reject驳回 / withdraw撤回 / transfer转办 / auto_pass自动通过 / return_to退回 / add_sign加签 / cc抄送 / delegate代理 / timeout超时';
COMMENT ON COLUMN wf_history.operator_id   IS '操作人用户ID';
COMMENT ON COLUMN wf_history.operator_name IS '操作人姓名';
COMMENT ON COLUMN wf_history.comment       IS '操作意见';
COMMENT ON COLUMN wf_history.created_at    IS '创建时间';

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

-- wf_cc 字段备注
COMMENT ON COLUMN wf_cc.id          IS '主键ID（UUIDv7）';
COMMENT ON COLUMN wf_cc.instance_id IS '流程实例ID';
COMMENT ON COLUMN wf_cc.node_id     IS '抄送节点ID';
COMMENT ON COLUMN wf_cc.node_name   IS '抄送节点名称';
COMMENT ON COLUMN wf_cc.user_id     IS '抄送接收人用户ID';
COMMENT ON COLUMN wf_cc.user_name   IS '抄送接收人姓名';
COMMENT ON COLUMN wf_cc.is_read     IS '是否已读';
COMMENT ON COLUMN wf_cc.read_at     IS '阅读时间';
COMMENT ON COLUMN wf_cc.created_at  IS '创建时间';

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

-- wf_delegate 字段备注
COMMENT ON COLUMN wf_delegate.id             IS '主键ID（UUIDv7）';
COMMENT ON COLUMN wf_delegate.delegator_id   IS '委托人用户ID';
COMMENT ON COLUMN wf_delegate.delegator_name IS '委托人姓名';
COMMENT ON COLUMN wf_delegate.delegatee_id   IS '被委托人用户ID';
COMMENT ON COLUMN wf_delegate.delegatee_name IS '被委托人姓名';
COMMENT ON COLUMN wf_delegate.biz_type       IS '适用业务类型（空字符串表示全部流程）';
COMMENT ON COLUMN wf_delegate.start_at       IS '代理开始时间';
COMMENT ON COLUMN wf_delegate.end_at         IS '代理结束时间';
COMMENT ON COLUMN wf_delegate.status         IS '启停状态：1启用 / 0停用';
COMMENT ON COLUMN wf_delegate.remark         IS '备注';
COMMENT ON COLUMN wf_delegate.created_by     IS '创建人用户ID';
COMMENT ON COLUMN wf_delegate.created_at     IS '创建时间';
COMMENT ON COLUMN wf_delegate.updated_by     IS '更新人用户ID';
COMMENT ON COLUMN wf_delegate.updated_at     IS '更新时间';
COMMENT ON COLUMN wf_delegate.deleted_at     IS '软删除时间，为空表示未删除';

CREATE INDEX IF NOT EXISTS idx_wf_delegate_active ON wf_delegate (delegator_id, status, start_at, end_at) WHERE deleted_at IS NULL;
