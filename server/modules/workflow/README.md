# workflow 模块（V3 轻量化飞书式审批流引擎）

面向 `base-admin` 底座的轻量化公共工作流模块，兼顾常规 OA 审批（请假/报销）与复杂业务单据审批（表头+明细行/业务节点钩子），核心特性：

- **飞书式竖向结构化审批树**：零自由画布依赖，点击 `+` 号插入审批/业务节点/抄送/自动服务节点/条件分支/并行分支，天然无环、天然分叉汇聚配对。
- **单版本轻量快照**：`wf_definition` 保存草稿与发布态，点击「发布」递增 `published_version`；实例发起时冻结 `flow_snapshot / form_snapshot`，在途实例互不干扰。
- **6 张核心表**：`wf_definition`、`wf_instance`、`wf_task`、`wf_history`、`wf_cc`、`wf_delegate`（租户无感，另附 `sql/tenant.sql`）。
- **五大业务扩展注册契约**：`RegisterBizObject`、`RegisterBizHandler`（终态同事务回调）、`RegisterNodePreset`（自定义业务审批节点/自动服务节点 + `ConfigSchema` + 节点级同事务钩子）、`RegisterApproverResolver`（带元数据与参数）、`RegisterDataLoader`（安全预加载数据源 + 提交瞬间服务端快照固化）。
- **AI 友好规范与统一 JSON 导入导出**：提供 `GET /workflow/ai-spec` 与 MCP 工具 `workflow_ai_spec`，实时输出当前系统已注册扩展能力与完整范例，支持两段式预览校验导入（`roleCodes` 自动解析）。
- **单据式统一表单与附件**：支持表头分组、明细子表（`subtable` + 服务端 `math/big.Rat` 精确十进制公式与 `sumFrom` 复算）、预加载指标（`metric`）与 `platform/file` 附件绑定鉴权下载。

## 1. 人工执行 SQL（禁止自动迁移）

重建或首次启用前，请按顺序人工执行：

1. 若旧库存在历史旧表，先清理旧表与旧菜单：
   ```sql
   DROP TABLE IF EXISTS wf_delegate, wf_cc, wf_history, wf_task, wf_execution, wf_instance, wf_definition_scope, wf_definition_version, wf_definition;
   DELETE FROM sys_role_menu WHERE menu_id IN (SELECT id FROM sys_menu WHERE module = 'workflow');
   DELETE FROM sys_menu WHERE module = 'workflow';
   ```
2. 执行 `server/modules/workflow/sql/schema.sql`
3. 执行 `server/modules/workflow/sql/seed.sql`
4. 若启用多租户模块，执行 `server/modules/workflow/sql/tenant.sql`
5. 执行 `go run ./cmd/server --check` 自检通过后启动服务。

## 2. 业务模块注册示例

```go
gw := k.Ext.ApprovalGateway.Get()

// 1. 注册自定义业务审批节点模板（同事务钩子 + 自定义配置表单）
wfapi.RegisterNodePreset(gw, wfapi.NodePresetOption{
    NodePresetMeta: wfapi.NodePresetMeta{
        Key: "fin.budget_check", Name: "财务预算复核", NodeType: wfapi.NodeApprove,
        BizTypes: []string{"purchase_order"},
        ConfigSchema: []wfapi.FormField{
            {Key: "freezeBudget", Label: "进入时冻结预算", Type: "switch", DefaultValue: true},
        },
    },
    OnEnter:    func(txCtx context.Context, ev wfapi.NodeHookEvent) error { return svc.FreezeBudget(txCtx, ev) },
    OnApproved: func(txCtx context.Context, ev wfapi.NodeHookEvent) error { return svc.CommitBudget(txCtx, ev) },
    OnRejected: func(txCtx context.Context, ev wfapi.NodeHookEvent) error { return svc.ReleaseBudget(txCtx, ev) },
})

// 2. 注册表单预加载数据源（如自动带出剩余年假天数，提交时服务端固化快照）
wfapi.RegisterDataLoader(gw, wfapi.DataLoaderOption{
    DataLoaderMeta: wfapi.DataLoaderMeta{
        Key: "hr.annual_leave_balance", Name: "剩余年假查询",
        OutputFields: []wfapi.FormField{{Key: "remainingDays", Label: "剩余年假(天)", Type: "number"}},
    },
    Load: func(ctx context.Context, req wfapi.DataLoaderRequest) (map[string]any, error) {
        days, err := hrSvc.GetRemainingAnnualLeave(ctx, req.InitiatorID)
        return map[string]any{"remainingDays": days}, err
    },
})
```
