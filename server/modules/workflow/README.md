# workflow 模块（V2 DAG 审批流引擎）

提供基于 DAG 图模型的企业级审批流引擎，支持 6 类节点（开始 / 审批 / 排他条件网关 / 并行分叉汇聚网关 / 抄送 / 结束）、6 类审批人解析（指定用户 / 角色 / 部门主管 / 多级上级主管 / 表单字段 / 自定义解析器）、4 种审批模式（或签 / 会签 / 比例会签 / 依次审批）、退回、前/后加签、转办、抄送、审批代理、模拟试跑，以及**同事务同步业务回调（`BizHandler`）**，并无缝兼容 V1 线性节点定义。

## 1. 集成与升级步骤

1. 确保 `server/modules/workflow/` 与 `web/src/modules/workflow/` 存在；
2. 在 `server/modules/registry.go` 中注册 `workflow.New()`；
3. 人工执行 SQL（禁止自动迁移；脚本内含 `ADD COLUMN IF NOT EXISTS` 与 `CREATE TABLE IF NOT EXISTS`，支持旧库幂等升级）：
   - `server/modules/workflow/sql/schema.sql`（建表与 V2 字段升级）
   - `server/modules/workflow/sql/seed.sql`（菜单、按钮权限与业务字典，可重复执行）
   - 若项目已注册 `tenant` 模块，再执行 `server/modules/workflow/sql/tenant.sql`（为含 `wf_cc`、`wf_delegate` 在内的 6 张表开启租户隔离）
4. 执行 `go run ./cmd/server --check` 自检通过后启动服务。

## 2. 业务模块对接方式

### 2.1 提交审批

业务模块通过内核扩展点提交审批，无需依赖 `workflow` 内部实现：

```go
res, err := k.Ext.ApprovalGateway.Get().Submit(ctx, ext.ApprovalRequest{
    BizType:  "purchase_order", // 对应流程定义的 biz_type（而非 code）
    BizID:    order.ID,
    Title:    "采购单审批 - PO2026040001",
    Summary:  "金额 ¥120,000.00",
    FormData: map[string]any{"amount": 120000, "dept": "supply"},
})
```

### 2.1.1 业务对象注册与默认表单展示（插拔通用）

`workflow` 本身不内置任何业务类型（零 ERP 耦合），由宿主/业务模块通过 `workflow/api` 主动注册：

```go
wfapi.RegisterBizObject(k.Ext.ApprovalGateway.Get(), wfapi.BizObjectOption{
    Code:   "purchase_order",
    Name:   "采购订单",
    Module: "pur",
    FormSchema: []wfapi.FormField{
        {Key: "billNo", Label: "单据编号", Type: "text", Readonly: true},
    },
})
```

**审批解析与启停语义**：
- 未注册任何工作流模块 → 内核默认 `DirectApprovalGateway` 直审；
- 已注册本模块，但 `biz_type` 未绑定任何定义 → 直审（平滑兼容）；
- 已注册本模块，且 `biz_type` 存在绑定定义但全部停用 → 返回 `workflow.definition_disabled` 拦截提交（禁止静默直审）；
- 同一 `biz_type` 可有多条流程定义，数据库唯一索引保证同一时刻最多一条启用（多租户下由 `sql/tenant.sql` 改为 `(tenant_id, biz_type)` 唯一）；
- 启停切换统一走 `PUT /workflow/definitions/:id/status`，启用时自动在单事务内停用同业务其他启用流程；编辑保存 `PUT /workflow/definitions/:id` 不再修改 `status`；
- 仅停用状态且无 `pending` 实例的定义允许删除。

**替换外部 OA 工作流**：
只需在 `server/modules/registry.go` 中将 `workflow.New(...)` 替换为实现 `ext.ApprovalGateway` 与 `wfapi.BizHandlerRegistry` 的 OA 适配器模块（`BizObjectRegistry` 可选实现），业务模块无需改动。

### 2.1.2 流程定义导入导出

- 新增按钮权限：`workflow:definition:export`、`workflow:definition:import`（已在 `sql/seed.sql` 中追加）；
- 导出接口：`GET /workflow/definitions/:id/export`（不含 `id/status/version/审计字段`）；
- 导入接口：`POST /workflow/definitions/import`（校验 `schemaVersion: 1`、`kind: "workflow.definition"`、图结构与 `formSchema`，强制以 `status = 0`、`version = 1` 创建）。

### 2.1.3 人工升级提醒与沉淀 `base-admin` 说明

- 旧库升级执行 `sql/schema.sql` 与 `sql/tenant.sql`（若启用多租户）后，若旧库存在按 `code == 业务类型` 命名的历史定义，请在宿主项目内人工执行 `biz_type` 回填 SQL（参考 `plan/工作流业务关联与流程管理优化方案.md` §4.3）；创建唯一索引前如遇历史同业务多条启用脏数据，需先人工停用多余定义；
- 新增前端组件 `FormDataView.vue`、`DefinitionImportDialog.vue` 保持零 `@/erp-kit` 依赖；既有 7 个列表页对 `@/erp-kit`（`ListPageLayout` 等）的依赖在回馈 `base-admin` 时按需替换为底座布局组件。

### 2.2 同事务同步回调（V2 推荐）

业务模块在 `Setup` 阶段通过 `workflow/api` 公开契约注册 `BizHandler`；审批通过 / 驳回 / 撤回时将在**同一个数据库事务**内同步回调，回调返回错误则整笔审批事务回滚：

```go
wfapi.RegisterBizHandler(k.Ext.ApprovalGateway.Get(), "purchase_order", wfapi.BizHandlerFunc{
    Approved: func(txCtx context.Context, ev wfapi.CompletedEvent) error {
        return svc.OnOrderApproved(txCtx, *ev.BizID)
    },
    Rejected: func(txCtx context.Context, ev wfapi.CompletedEvent) error {
        return svc.OnOrderRejected(txCtx, *ev.BizID, ev.Comment)
    },
})
```

### 2.3 自定义审批人解析器

```go
wfapi.RegisterApproverResolver(k.Ext.ApprovalGateway.Get(), "warehouse_owner",
    func(ctx context.Context, formData map[string]any, initiatorID uuid.UUID) ([]uuid.UUID, error) {
        return svc.ResolveWarehouseOwners(ctx, formData)
    },
)
```

同时仍保留事务提交后的异步事件 `wfapi.TopicCompleted`（`workflow.instance.completed`）。

### 2.4 审批消息通知

workflow 模块在 `registry.go` 中通过 `workflow.New(platformMod.Sender())` 注入消息中心 `api.Sender`，并在模块内订阅 `workflow.notify` 事件；审批操作在**事务内**通过 `PublishAfterCommit` 发布通知事件，**事务提交后**统一调用 `Sender.Send`（`Category = approval`，默认 `Level = warn`），写入站内信并按消息中心的推送渠道订阅配置外推。

| 触发场景 | 接收人 | 站内跳转 | 去重键 |
|---|---|---|---|
| 发起审批 / 流转到下一审批节点 / 退回重生成待办 | 新产生的待办处理人（含代理后的实际处理人） | `/workflow/todo` | `wf:todo:<taskId>` |
| 依次审批激活下一位 / 后加签激活 | 被激活的待办处理人 | `/workflow/todo` | `wf:todo:<taskId>` |
| 前加签全部通过恢复父任务 | 原审批人 | `/workflow/todo` | `wf:todo:<taskId>:resume` |
| 加签（前加签立即生效） | 加签人 | `/workflow/todo` | `wf:todo:<taskId>` |
| 转办 | 被转办人 | `/workflow/todo` | `wf:todo:<taskId>` |
| 抄送节点 | 抄送接收人 | `/workflow/cc` | `wf:cc:<ccId>` |
| 审批通过（终态） | 发起人 | `/workflow/mine` | `wf:result:<instanceId>:approved` |
| 驳回（终态） | 发起人 | `/workflow/mine` | `wf:result:<instanceId>:rejected` |
| 发起人撤回 | 尚未处理的待办审批人 | `/workflow/todo` | `wf:withdraw:<instanceId>:<taskId>` |

注意：
- 未注入 `Sender` 或未注册 `platform` 模块时通知事件会被安全忽略，不影响审批主流程；
- 站内信始终落库；外部推送需在「消息中心 → 推送渠道」配置订阅了 `approval`（审批通知）分类且 `min_level <= warn` 的渠道；
- 如需企业微信 / 飞书**专人推送**（而不是群机器人广播），请使用消息中心的自建应用渠道类型 `wecom_app` / `feishu_app`，并在 `sys_user.ext` 中配置 `wecomUserId` / `feishuOpenId`（飞书缺省可回退邮箱），详见 `server/modules/platform/message/README.md`。

## 3. 配置参数

本模块无需额外配置项（消息通知依赖 `platform` 模块提供的 `Sender`，由 `registry.go` 装配时注入）。

## 4. 移除方式

1. 从 `server/modules/registry.go` 中移除 `workflow.New()` 并重新编译；
2. 菜单将因模块未注册而自动隐藏，历史数据保留；
3. 如需彻底清理数据表与种子数据，请人工执行：

```sql
DROP TABLE IF EXISTS wf_delegate, wf_cc, wf_history, wf_task, wf_instance, wf_definition;
DELETE FROM sys_menu WHERE module = 'workflow';
DELETE FROM sys_dict_data WHERE dict_code IN ('wf_instance_status', 'wf_task_status', 'wf_category');
DELETE FROM sys_dict_type WHERE code IN ('wf_instance_status', 'wf_task_status', 'wf_category');
```
