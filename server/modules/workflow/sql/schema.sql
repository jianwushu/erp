-- workflow 模块建表脚本（PostgreSQL 16+，V3 轻量化飞书式结构化审批树 + 单版本发布快照）
-- 由人工执行，禁止程序自动迁移。单体系统不含任何 tenant_id 字段（租户系统另执行 tenant.sql）。

-- 1. 流程定义表（单版本：同时保存草稿态与生效发布态）
CREATE TABLE IF NOT EXISTS wf_definition (
    id                uuid         PRIMARY KEY,
    code              varchar(64)  NOT NULL,
    name              varchar(128) NOT NULL,
    biz_type          varchar(64)  NOT NULL DEFAULT '',
    category          varchar(64)  NOT NULL DEFAULT 'general',
    description       varchar(500) NOT NULL DEFAULT '',
    icon              varchar(64)  NOT NULL DEFAULT '',
    sort              int          NOT NULL DEFAULT 0,
    status            smallint     NOT NULL DEFAULT 0,
    start_scope       jsonb        NOT NULL DEFAULT '{"mode":"all"}'::jsonb,
    settings          jsonb        NOT NULL DEFAULT '{}'::jsonb,
    draft_flow        jsonb        NOT NULL DEFAULT '{}'::jsonb,
    draft_form        jsonb        NOT NULL DEFAULT '[]'::jsonb,
    published_flow    jsonb        NOT NULL DEFAULT '{}'::jsonb,
    published_form    jsonb        NOT NULL DEFAULT '[]'::jsonb,
    published_version int          NOT NULL DEFAULT 0,
    published_at      timestamptz,
    version           int          NOT NULL DEFAULT 1,
    created_by        uuid,
    created_at        timestamptz  NOT NULL DEFAULT now(),
    updated_by        uuid,
    updated_at        timestamptz  NOT NULL DEFAULT now(),
    deleted_at        timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_wf_definition_code       ON wf_definition (code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_wf_definition_biz_active ON wf_definition (biz_type) WHERE deleted_at IS NULL AND status = 1 AND biz_type <> '';
CREATE INDEX IF NOT EXISTS idx_wf_definition_category         ON wf_definition (category) WHERE deleted_at IS NULL;

COMMENT ON COLUMN wf_definition.id                IS '主键ID（UUIDv7）';
COMMENT ON COLUMN wf_definition.code              IS '流程编码（租户内唯一）';
COMMENT ON COLUMN wf_definition.name              IS '流程名称';
COMMENT ON COLUMN wf_definition.biz_type          IS '绑定的业务对象标识（为空表示通用手工发起流程）';
COMMENT ON COLUMN wf_definition.category          IS '流程分类（字典 wf_category）';
COMMENT ON COLUMN wf_definition.description       IS '流程说明';
COMMENT ON COLUMN wf_definition.icon              IS '图标名称';
COMMENT ON COLUMN wf_definition.sort              IS '排序值（升序）';
COMMENT ON COLUMN wf_definition.status            IS '启停状态：1启用 0停用';
COMMENT ON COLUMN wf_definition.start_scope       IS '发起范围 JSON：{"mode":"all|custom","roleIds":[],"deptIds":[],"userIds":[]}';
COMMENT ON COLUMN wf_definition.settings          IS '高级设置 JSON，如 {"allowWithdrawAfterFirstApprove":false}';
COMMENT ON COLUMN wf_definition.draft_flow        IS '编辑中的结构化流程树 JSON';
COMMENT ON COLUMN wf_definition.draft_form        IS '编辑中的动态表单字段 Schema JSON 数组';
COMMENT ON COLUMN wf_definition.published_flow    IS '当前生效发布版的结构化流程树 JSON';
COMMENT ON COLUMN wf_definition.published_form    IS '当前生效发布版的动态表单字段 Schema JSON 数组';
COMMENT ON COLUMN wf_definition.published_version IS '已发布版本号（0表示尚未发布，每次发布递增）';
COMMENT ON COLUMN wf_definition.published_at      IS '最近一次发布时间，未发布为空';
COMMENT ON COLUMN wf_definition.version           IS '定义乐观锁版本号';
COMMENT ON COLUMN wf_definition.created_by        IS '创建人用户ID';
COMMENT ON COLUMN wf_definition.created_at        IS '创建时间';
COMMENT ON COLUMN wf_definition.updated_by        IS '更新人用户ID';
COMMENT ON COLUMN wf_definition.updated_at        IS '更新时间';
COMMENT ON COLUMN wf_definition.deleted_at        IS '软删除时间，为空表示未删除';

-- 2. 流程实例表（含草稿与发起时冻结的流程/表单快照）
CREATE TABLE IF NOT EXISTS wf_instance (
    id                  uuid         PRIMARY KEY,
    inst_no             varchar(64)  NOT NULL,
    def_id              uuid         NOT NULL,
    def_code            varchar(64)  NOT NULL,
    def_name            varchar(128) NOT NULL DEFAULT '',
    def_version         int          NOT NULL DEFAULT 1,
    biz_type            varchar(64)  NOT NULL DEFAULT '',
    biz_id              uuid,
    title               varchar(200) NOT NULL DEFAULT '',
    summary             varchar(500) NOT NULL DEFAULT '',
    flow_snapshot       jsonb        NOT NULL DEFAULT '{}'::jsonb,
    form_snapshot       jsonb        NOT NULL DEFAULT '[]'::jsonb,
    form_data           jsonb        NOT NULL DEFAULT '{}'::jsonb,
    self_assignees      jsonb        NOT NULL DEFAULT '{}'::jsonb,
    active_branches     jsonb        NOT NULL DEFAULT '[]'::jsonb,
    initiator_id        uuid         NOT NULL,
    initiator_name      varchar(64)  NOT NULL DEFAULT '',
    initiator_dept_id   uuid,
    initiator_dept_name varchar(64)  NOT NULL DEFAULT '',
    status              varchar(16)  NOT NULL DEFAULT 'running',
    current_node_names  varchar(512) NOT NULL DEFAULT '',
    initiator_deleted   boolean      NOT NULL DEFAULT false,
    started_at          timestamptz,
    finished_at         timestamptz,
    duration_sec        bigint       NOT NULL DEFAULT 0,
    lock_version        int          NOT NULL DEFAULT 1,
    created_by          uuid,
    created_at          timestamptz  NOT NULL DEFAULT now(),
    updated_by          uuid,
    updated_at          timestamptz  NOT NULL DEFAULT now(),
    deleted_at          timestamptz
);
CREATE INDEX IF NOT EXISTS idx_wf_instance_initiator ON wf_instance (initiator_id, status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_wf_instance_biz       ON wf_instance (biz_type, biz_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_wf_instance_status    ON wf_instance (status, created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_wf_instance_def       ON wf_instance (def_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_wf_instance_inst_no   ON wf_instance (inst_no) WHERE deleted_at IS NULL;

COMMENT ON COLUMN wf_instance.id                  IS '主键ID（UUIDv7）';
COMMENT ON COLUMN wf_instance.inst_no             IS '流程单号（重提复用）';
COMMENT ON COLUMN wf_instance.def_id              IS '流程定义ID';
COMMENT ON COLUMN wf_instance.def_code            IS '流程定义编码快照';
COMMENT ON COLUMN wf_instance.def_name            IS '流程定义名称快照';
COMMENT ON COLUMN wf_instance.def_version         IS '发起时锁定的发布版本号';
COMMENT ON COLUMN wf_instance.biz_type            IS '业务对象标识（通用流程为空）';
COMMENT ON COLUMN wf_instance.biz_id              IS '业务单据ID';
COMMENT ON COLUMN wf_instance.title               IS '申请标题';
COMMENT ON COLUMN wf_instance.summary             IS '申请摘要';
COMMENT ON COLUMN wf_instance.flow_snapshot       IS '发起时冻结的结构化流程树快照 JSON';
COMMENT ON COLUMN wf_instance.form_snapshot       IS '发起时冻结的动态表单 Schema 快照 JSON';
COMMENT ON COLUMN wf_instance.form_data           IS '表单数据 JSON（含预加载固化快照与 decimal 复算结果）';
COMMENT ON COLUMN wf_instance.self_assignees      IS '运行期自选审批人 JSON：{"nodeId":["userId"]}';
COMMENT ON COLUMN wf_instance.active_branches     IS '当前活跃分支状态 JSON 数组：[{"path":"root","nodeId":"...","status":"active|waiting_join"}]';
COMMENT ON COLUMN wf_instance.initiator_id        IS '发起人用户ID';
COMMENT ON COLUMN wf_instance.initiator_name      IS '发起人姓名快照';
COMMENT ON COLUMN wf_instance.initiator_dept_id   IS '发起人部门ID快照';
COMMENT ON COLUMN wf_instance.initiator_dept_name IS '发起人部门名称快照';
COMMENT ON COLUMN wf_instance.status              IS '实例状态：draft草稿 running审批中 approved已通过 rejected已驳回 withdrawn已撤回 terminated已终止';
COMMENT ON COLUMN wf_instance.current_node_names  IS '当前待处理节点名称（多分支以顿号分隔）';
COMMENT ON COLUMN wf_instance.initiator_deleted   IS '发起人是否已隐藏：true已隐藏 false未隐藏';
COMMENT ON COLUMN wf_instance.started_at          IS '发起时间（草稿为空）';
COMMENT ON COLUMN wf_instance.finished_at         IS '结束时间，未结束为空';
COMMENT ON COLUMN wf_instance.duration_sec        IS '审批总耗时（秒）';
COMMENT ON COLUMN wf_instance.lock_version        IS '实例乐观锁版本号';
COMMENT ON COLUMN wf_instance.created_by          IS '创建人用户ID';
COMMENT ON COLUMN wf_instance.created_at          IS '创建时间';
COMMENT ON COLUMN wf_instance.updated_by          IS '更新人用户ID';
COMMENT ON COLUMN wf_instance.updated_at          IS '更新时间';
COMMENT ON COLUMN wf_instance.deleted_at          IS '软删除时间，为空表示未删除';

-- 3. 审批任务表（待办 / 已办 / 加签子任务）
CREATE TABLE IF NOT EXISTS wf_task (
    id                     uuid          PRIMARY KEY,
    instance_id            uuid          NOT NULL,
    branch_path            varchar(128)  NOT NULL DEFAULT 'root',
    node_id                varchar(64)   NOT NULL,
    node_name              varchar(128)  NOT NULL,
    node_preset            varchar(64)   NOT NULL DEFAULT '',
    task_type              varchar(16)   NOT NULL DEFAULT 'approve',
    approve_mode           varchar(16)   NOT NULL DEFAULT 'any',
    approve_percent        int           NOT NULL DEFAULT 0,
    seq_order              int           NOT NULL DEFAULT 0,
    parent_task_id         uuid,
    add_sign_type          varchar(16)   NOT NULL DEFAULT '',
    assignee_id            uuid          NOT NULL,
    assignee_name          varchar(64)   NOT NULL DEFAULT '',
    original_assignee_id   uuid,
    original_assignee_name varchar(64)   NOT NULL DEFAULT '',
    status                 varchar(16)   NOT NULL DEFAULT 'pending',
    comment                varchar(1000) NOT NULL DEFAULT '',
    due_at                 timestamptz,
    remind_count           int           NOT NULL DEFAULT 0,
    handled_at             timestamptz,
    created_at             timestamptz   NOT NULL DEFAULT now(),
    updated_at             timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_wf_task_assignee ON wf_task (assignee_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_wf_task_instance ON wf_task (instance_id, branch_path, node_id);
CREATE INDEX IF NOT EXISTS idx_wf_task_due      ON wf_task (due_at) WHERE status = 'pending' AND due_at IS NOT NULL;

COMMENT ON COLUMN wf_task.id                     IS '主键ID（UUIDv7）';
COMMENT ON COLUMN wf_task.instance_id            IS '所属流程实例ID';
COMMENT ON COLUMN wf_task.branch_path            IS '所属并行分支路径（主干为 root，并行子分支如 p1/b1）';
COMMENT ON COLUMN wf_task.node_id                IS '节点ID';
COMMENT ON COLUMN wf_task.node_name              IS '节点名称快照';
COMMENT ON COLUMN wf_task.node_preset            IS '业务审批节点模板标识（普通审批为空）';
COMMENT ON COLUMN wf_task.task_type              IS '任务类型：approve审批 add_sign加签子任务';
COMMENT ON COLUMN wf_task.approve_mode           IS '审批模式：any或签 all会签 percent比例会签 sequential依次审批';
COMMENT ON COLUMN wf_task.approve_percent        IS '比例会签通过百分比（1~100）';
COMMENT ON COLUMN wf_task.seq_order              IS '依次审批顺序号';
COMMENT ON COLUMN wf_task.parent_task_id         IS '加签对应的父任务ID';
COMMENT ON COLUMN wf_task.add_sign_type          IS '加签类型：空普通任务 before前加签 after后加签';
COMMENT ON COLUMN wf_task.assignee_id            IS '当前处理人用户ID（含代理后的实际处理人）';
COMMENT ON COLUMN wf_task.assignee_name          IS '当前处理人姓名快照';
COMMENT ON COLUMN wf_task.original_assignee_id   IS '原审批人用户ID（转办或代理委托前）';
COMMENT ON COLUMN wf_task.original_assignee_name IS '原审批人姓名快照';
COMMENT ON COLUMN wf_task.status                 IS '任务状态：pending待处理 approved已同意 rejected已驳回 cancelled已取消 transferred已转办 waiting等待激活';
COMMENT ON COLUMN wf_task.comment                IS '处理意见';
COMMENT ON COLUMN wf_task.due_at                 IS '超时截止时间，为空表示不限时';
COMMENT ON COLUMN wf_task.remind_count           IS '催办次数';
COMMENT ON COLUMN wf_task.handled_at             IS '处理时间';
COMMENT ON COLUMN wf_task.created_at             IS '创建时间';
COMMENT ON COLUMN wf_task.updated_at             IS '更新时间';

-- 4. 审批流转记录表（只追加审计轨迹）
CREATE TABLE IF NOT EXISTS wf_history (
    id            uuid          PRIMARY KEY,
    instance_id   uuid          NOT NULL,
    task_id       uuid,
    node_id       varchar(64)   NOT NULL DEFAULT '',
    node_name     varchar(128)  NOT NULL DEFAULT '',
    action        varchar(32)   NOT NULL,
    operator_id   uuid,
    operator_name varchar(64)   NOT NULL DEFAULT '',
    comment       varchar(1000) NOT NULL DEFAULT '',
    target_info   varchar(256)  NOT NULL DEFAULT '',
    attachments   jsonb         NOT NULL DEFAULT '[]'::jsonb,
    duration_sec  bigint        NOT NULL DEFAULT 0,
    created_at    timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_wf_history_instance ON wf_history (instance_id, created_at ASC);

COMMENT ON COLUMN wf_history.id            IS '主键ID（UUIDv7）';
COMMENT ON COLUMN wf_history.instance_id   IS '所属流程实例ID';
COMMENT ON COLUMN wf_history.task_id       IS '关联任务ID';
COMMENT ON COLUMN wf_history.node_id       IS '节点ID';
COMMENT ON COLUMN wf_history.node_name     IS '节点名称';
COMMENT ON COLUMN wf_history.action        IS '动作：submit提交 resubmit重提 approve同意 reject驳回 withdraw撤回 terminate终止 transfer转办 add_sign加签 cc抄送 service自动业务节点 auto_pass自动通过 delegate代理 remind催办';
COMMENT ON COLUMN wf_history.operator_id   IS '操作人用户ID（系统动作为空）';
COMMENT ON COLUMN wf_history.operator_name IS '操作人姓名';
COMMENT ON COLUMN wf_history.comment       IS '处理意见';
COMMENT ON COLUMN wf_history.target_info   IS '目标信息（退回节点/转办对象/加签人/抄送人等）';
COMMENT ON COLUMN wf_history.attachments   IS '审批意见附件引用 JSON 数组：[{"fileId":"...","name":"...","size":123,"mime":"..."}]';
COMMENT ON COLUMN wf_history.duration_sec  IS '任务处理耗时（秒）';
COMMENT ON COLUMN wf_history.created_at    IS '创建时间';

-- 5. 抄送记录表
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

COMMENT ON COLUMN wf_cc.id          IS '主键ID（UUIDv7）';
COMMENT ON COLUMN wf_cc.instance_id IS '所属流程实例ID';
COMMENT ON COLUMN wf_cc.node_id     IS '抄送节点ID';
COMMENT ON COLUMN wf_cc.node_name   IS '抄送节点名称';
COMMENT ON COLUMN wf_cc.user_id     IS '接收人用户ID';
COMMENT ON COLUMN wf_cc.user_name   IS '接收人姓名快照';
COMMENT ON COLUMN wf_cc.is_read     IS '是否已读：true已读 false未读';
COMMENT ON COLUMN wf_cc.read_at     IS '已读时间，未读为空';
COMMENT ON COLUMN wf_cc.created_at  IS '创建时间';

-- 6. 审批代理规则表
CREATE TABLE IF NOT EXISTS wf_delegate (
    id             uuid         PRIMARY KEY,
    delegator_id   uuid         NOT NULL,
    delegator_name varchar(64)  NOT NULL DEFAULT '',
    delegatee_id   uuid         NOT NULL,
    delegatee_name varchar(64)  NOT NULL DEFAULT '',
    def_code       varchar(64)  NOT NULL DEFAULT '',
    start_at       timestamptz  NOT NULL,
    end_at         timestamptz  NOT NULL,
    status         smallint     NOT NULL DEFAULT 1,
    remark         varchar(500) NOT NULL DEFAULT '',
    created_by     uuid,
    created_at     timestamptz  NOT NULL DEFAULT now(),
    updated_by     uuid,
    updated_at     timestamptz  NOT NULL DEFAULT now(),
    deleted_at     timestamptz
);
CREATE INDEX IF NOT EXISTS idx_wf_delegate_active ON wf_delegate (delegator_id, status, start_at, end_at) WHERE deleted_at IS NULL;

COMMENT ON COLUMN wf_delegate.id             IS '主键ID（UUIDv7）';
COMMENT ON COLUMN wf_delegate.delegator_id   IS '委托人（被代理审批人）用户ID';
COMMENT ON COLUMN wf_delegate.delegator_name IS '委托人姓名快照';
COMMENT ON COLUMN wf_delegate.delegatee_id   IS '代理人用户ID';
COMMENT ON COLUMN wf_delegate.delegatee_name IS '代理人姓名快照';
COMMENT ON COLUMN wf_delegate.def_code       IS '适用流程编码（为空表示全部流程）';
COMMENT ON COLUMN wf_delegate.start_at       IS '代理生效开始时间';
COMMENT ON COLUMN wf_delegate.end_at         IS '代理生效结束时间';
COMMENT ON COLUMN wf_delegate.status         IS '状态：1启用 0停用';
COMMENT ON COLUMN wf_delegate.remark         IS '备注';
COMMENT ON COLUMN wf_delegate.created_by     IS '创建人用户ID';
COMMENT ON COLUMN wf_delegate.created_at     IS '创建时间';
COMMENT ON COLUMN wf_delegate.updated_by     IS '更新人用户ID';
COMMENT ON COLUMN wf_delegate.updated_at     IS '更新时间';
COMMENT ON COLUMN wf_delegate.deleted_at     IS '软删除时间，为空表示未删除';
