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
    BizType:  "purchase_order", // 对应流程定义的 code
    BizID:    order.ID,
    Title:    "采购单审批 - PO2026040001",
    Summary:  "金额 ¥120,000.00",
    FormData: map[string]any{"amount": 120000, "dept": "supply"},
})
```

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

## 3. 配置参数

本模块无需额外配置项。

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
