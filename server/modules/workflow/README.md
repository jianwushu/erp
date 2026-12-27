# `workflow` 审批流引擎模块（V2 DAG）

提供基于 DAG 图模型的企业级审批流引擎，支持 6 类节点（开始 / 审批 / 排他条件网关 / 并行分叉汇聚网关 / 抄送 / 结束）、6 类审批人解析（指定用户 / 角色 / 部门主管 / 多级上级主管 / 表单字段 / 自定义解析器）、4 种审批模式（或签 / 会签 / 比例会签 / 依次审批）、退回、前/后加签、转办、抄送、审批代理、流程导入导出、模拟试跑，以及**同事务同步业务回调（`BizHandler`）**，并兼容 V1 线性定义。

## 1. 模块装配与 SQL 初始化

- **依赖**：`DependsOn = ["core"]`。
- **装配**：在 `server/modules/registry.go` 中注册 `workflow.New(platformMod.Sender())`（未传 `Sender` 时自动降级为 `NoopSender`，不影响审批主流程）。
- **人工执行 SQL**（含幂等升级语句）：
  ```powershell
  psql "$DB_DSN" -f server/modules/workflow/sql/schema.sql
  psql "$DB_DSN" -f server/modules/workflow/sql/seed.sql
  # 启用 tenant 模块时执行：
  psql "$DB_DSN" -f server/modules/workflow/sql/tenant.sql
  ```
- **数据表（6 张，全部租户隔离）**：`wf_definition`、`wf_instance`、`wf_task`、`wf_history`、`wf_cc`、`wf_delegate`（含唯一启用约束 `uk_wf_definition_biz_active`）。
- **业务字典（3 组）**：`wf_instance_status`、`wf_task_status`、`wf_category`。`seed.sql` 默认授予内置 `user` 角色 9 项审批中心基础菜单与操作权限。
- **配置参数**：无 `config.yaml` 配置段。

## 2. 业务模块对接方式

### 2.1 提交审批与启停语义

业务模块通过内核扩展点 `k.Ext.ApprovalGateway.Get().Submit(ctx, ext.ApprovalRequest{...})` 提交审批（`BizType` 对应流程定义的 `biz_type`），无需依赖 `workflow` 内部实现：

- 未注册任何工作流模块 → 内核默认 `DirectApprovalGateway` 直审；
- 已注册本模块，但 `biz_type` 未绑定定义或定义均处于停用状态 → 视为不启用审批流，提交单据默认同事务直审通过；
- 同一 `biz_type` 同一时刻最多一条定义处于启用状态（租户内由 `uk_wf_definition_biz_active` 保证）；启停切换走 `PUT /api/v1/workflow/definitions/:id/status`（自动停用同业务其他启用定义，不递增 `version`）；仅停用且无 `pending` 实例的定义允许删除。

### 2.2 业务对象注册、同步回调与自定义解析器（`workflow/api`）

- **注册业务对象与表单结构**：`wfapi.RegisterBizObject(gw, wfapi.BizObjectOption{Code, Name, Module, FormSchema})`。
- **同事务同步回调（推荐）**：`wfapi.RegisterBizHandler(gw, bizType, wfapi.BizHandlerFunc{Approved, Rejected, Withdrawn})`；审批终态与业务审核（如库存过账、反写）在同一事务内提交或回滚。
- **自定义审批人解析器**：`wfapi.RegisterApproverResolver(gw, key, fn)`。
- **事务提交后异步事件**：仍保留 `wfapi.TopicCompleted`（`workflow.instance.completed`）。
- **替换外部 OA 工作流**：在 `registry.go` 中替换为实现 `ext.ApprovalGateway` 与 `wfapi.BizHandlerRegistry` 的适配器模块，业务模块零改动。

### 2.3 审批消息通知

本模块在 `Setup` 中向 `platform/message` 注册 `workflow.notify` 场景，审批动作在事务内通过 `k.Events.PublishAfterCommit` 发布通知事件，事务提交后调用 `Sender.Send`（`Category = approval`，默认 `Level = warn`）：

| 触发场景 | 接收人 | 站内跳转 | 去重键 |
|---|---|---|---|
| 发起 / 流转 / 退回 / 激活下一位 / 加签 / 转办 | 对应待办处理人（含代理后实际处理人） | `/workflow/todo` | `wf:todo:<taskId>`（前加签恢复带 `:resume`） |
| 抄送节点 | 抄送接收人 | `/workflow/cc` | `wf:cc:<ccId>` |
| 审批通过 / 驳回 | 发起人 | `/workflow/mine` | `wf:result:<instanceId>:{approved,rejected}` |
| 发起人撤回 | 未处理的待办审批人 | `/workflow/todo` | `wf:withdraw:<instanceId>:<taskId>` |

站内信开关与外部推送渠道统一在「消息中心 → 推送渠道 → 场景路由」的 `workflow.notify` 中配置。

## 3. 权限码、路由、MCP 与前端

- **权限码（共 15 个）**：`workflow:todo:list`、`workflow:done:list`、`workflow:task:handle`、`workflow:instance:{mine,start,withdraw,list}`、`workflow:definition:{list,add,edit,remove,export,import}`、`workflow:cc:list`、`workflow:delegate:manage`。
- **HTTP 路由（`/api/v1/workflow`）**：
  - 只读选项：`/options/{users,roles,depts,biz-objects}`
  - 流程定义：`/definitions`（`GET /enabled`、CRUD、`GET /:id/export`、`POST /import`、`PUT /:id/status`、`POST /simulate`）
  - 流程实例：`/instances`（`GET ""`、`GET /mine`、`POST ""`、`GET /:id`、`POST /:id/withdraw`）
  - 审批任务：`/tasks`（`GET /todo`、`GET /done`、`POST /:id/{approve,reject,transfer,return,add-sign}`）
  - 抄送与代理：`/cc`（`GET ""`、`POST /:id/read`）、`/delegates`（CRUD）
- **MCP 工具（8 个，全部只读）**：`workflow_todo_list`、`workflow_done_list`、`workflow_my_instances`、`workflow_instance_list`、`workflow_instance_get`、`workflow_cc_list`、`workflow_definition_list`、`workflow_delegate_list`。
- **前端（`web/src/modules/workflow`）**：视图 `todo`、`done`、`mine`、`cc`、`delegates`、`instances`、`definitions` 与隐藏设计页 `/workflow/definitions/design`（`DefinitionEditView.vue`）；首页插槽 `dashboard:cards`（`PendingTodoCard.vue`）。

## 4. 移除方式

1. 从 `server/modules/registry.go` 中移除 `workflow.New(...)` 并重新编译；
2. 如需彻底清理数据表与种子数据，人工执行：
   ```sql
   DROP TABLE IF EXISTS wf_delegate, wf_cc, wf_history, wf_task, wf_instance, wf_definition;
   DELETE FROM sys_role_menu WHERE menu_id IN (SELECT id FROM sys_menu WHERE module = 'workflow');
   DELETE FROM sys_menu WHERE module = 'workflow';
   DELETE FROM sys_dict_data WHERE dict_code IN ('wf_instance_status', 'wf_task_status', 'wf_category');
   DELETE FROM sys_dict_type WHERE code IN ('wf_instance_status', 'wf_task_status', 'wf_category');
   ```
