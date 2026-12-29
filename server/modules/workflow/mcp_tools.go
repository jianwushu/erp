package workflow

import (
	"context"
	"time"

	"base-admin/modules/workflow/internal/aispec"
	"base-admin/modules/workflow/internal/service"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"

	"github.com/google/uuid"
)

func clampPage(page, size int) httpx.PageQuery {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	if size > 50 {
		size = 50
	}
	return httpx.PageQuery{Page: page, PageSize: size}
}

func currentUID(ctx context.Context) uuid.UUID {
	if ident, ok := auth.FromCtx(ctx); ok && ident != nil {
		return ident.UserID
	}
	return uuid.Nil
}

func (m *Module) registerTimeoutJob(k *boot.Kernel) {
	k.Ext.JobRegistry.Add(m.Name(), ext.Job{
		Key:         "workflow.timeout_scan",
		Name:        "审批超时扫描",
		Description: "扫描超时未处理的审批任务，按节点超时策略执行提醒 / 自动通过 / 自动驳回",
		DefaultCron: "*/5 * * * *",
		Timeout:     5 * time.Minute,
		Scope:       ext.JobScopeTenant,
		Run: func(ctx context.Context, _ map[string]any) error {
			return m.svc.RunTimeoutScan(ctx)
		},
	})
}

func (m *Module) registerMCPTools(k *boot.Kernel) {
	type listIn struct {
		Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
		Keyword  string `json:"keyword,omitempty" desc:"标题、流程名称或单号关键字"`
		Status   string `json:"status,omitempty" desc:"状态过滤"`
	}

	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"workflow_todo_list",
		"分页查询当前用户的待办审批任务",
		PermCenterView,
		ext.RiskRead,
		func(ctx context.Context, in listIn) (any, error) {
			return m.svc.ListMyTasks(ctx, currentUID(ctx), service.TaskQuery{
				PageQuery: clampPage(in.Page, in.PageSize),
				Keyword:   in.Keyword,
			}, true)
		},
	))

	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"workflow_done_list",
		"分页查询当前用户的已办审批任务",
		PermCenterView,
		ext.RiskRead,
		func(ctx context.Context, in listIn) (any, error) {
			return m.svc.ListMyTasks(ctx, currentUID(ctx), service.TaskQuery{
				PageQuery: clampPage(in.Page, in.PageSize),
				Keyword:   in.Keyword,
				Status:    in.Status,
			}, false)
		},
	))

	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"workflow_my_instances",
		"分页查询当前用户发起的审批流程实例",
		PermCenterView,
		ext.RiskRead,
		func(ctx context.Context, in listIn) (any, error) {
			uid := currentUID(ctx)
			return m.svc.ListInstances(ctx, service.InstanceQuery{
				PageQuery:   clampPage(in.Page, in.PageSize),
				Keyword:     in.Keyword,
				Status:      in.Status,
				InitiatorID: &uid,
			})
		},
	))

	type getIn struct {
		ID string `json:"id" desc:"流程实例 UUID"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"workflow_instance_get",
		"查看指定流程实例详情（含表单数据、审批历史与后续路径预测）",
		PermCenterView,
		ext.RiskRead,
		func(ctx context.Context, in getIn) (any, error) {
			id, err := uuid.Parse(in.ID)
			if err != nil {
				return nil, httpx.BadRequest("无效的实例 ID")
			}
			ident, _ := auth.FromCtx(ctx)
			return m.svc.GetInstanceDetail(ctx, ident, id)
		},
	))

	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"workflow_cc_list",
		"分页查询抄送给当前用户的流程记录",
		PermCenterView,
		ext.RiskRead,
		func(ctx context.Context, in listIn) (any, error) {
			return m.svc.ListMyCC(ctx, currentUID(ctx), service.TaskQuery{
				PageQuery: clampPage(in.Page, in.PageSize),
				Keyword:   in.Keyword,
			}, false)
		},
	))

	type specIn struct {
		BizType string `json:"bizType,omitempty" desc:"可选业务对象编码，为空返回全部已注册扩展"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"workflow_ai_spec",
		"获取当前系统可用的工作流与动态表单 AI 生成规范文档（含实时已注册业务节点、审批人解析器、预加载数据源与范例）",
		PermDefList,
		ext.RiskRead,
		func(ctx context.Context, in specIn) (any, error) {
			return aispec.Build(ctx, m.svc, in.BizType)
		},
	))
}
