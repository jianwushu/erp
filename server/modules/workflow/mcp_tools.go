package workflow

import (
	"context"
	"strings"
	"time"

	mcpapi "base-admin/modules/mcp/api"
	"base-admin/modules/workflow/internal/service"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"github.com/google/uuid"
)

func clampWorkflowPage(page, pageSize int) httpx.PageQuery {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 50 {
		pageSize = 50
	}
	return httpx.PageQuery{Page: page, PageSize: pageSize}
}

type wfInstanceBrief struct {
	ID              string     `json:"id"`
	DefinitionID    string     `json:"definitionId"`
	DefinitionCode  string     `json:"definitionCode"`
	DefinitionName  string     `json:"definitionName"`
	BizType         string     `json:"bizType,omitempty"`
	BizID           *string    `json:"bizId,omitempty"`
	Title           string     `json:"title"`
	Summary         string     `json:"summary"`
	InitiatorID     string     `json:"initiatorId"`
	InitiatorName   string     `json:"initiatorName"`
	CurrentNodeName string     `json:"currentNodeName"`
	ActiveNodes     []string   `json:"activeNodes,omitempty"`
	Status          string     `json:"status"`
	CreatedAt       time.Time  `json:"createdAt"`
	FinishedAt      *time.Time `json:"finishedAt,omitempty"`
}

func toInstanceBrief(inst model.WfInstance) wfInstanceBrief {
	var bizID *string
	if inst.BizID != nil {
		s := inst.BizID.String()
		bizID = &s
	}
	return wfInstanceBrief{
		ID:              inst.ID.String(),
		DefinitionID:    inst.DefinitionID.String(),
		DefinitionCode:  inst.DefinitionCode,
		DefinitionName:  inst.DefinitionName,
		BizType:         inst.BizType,
		BizID:           bizID,
		Title:           inst.Title,
		Summary:         inst.Summary,
		InitiatorID:     inst.InitiatorID.String(),
		InitiatorName:   inst.InitiatorName,
		CurrentNodeName: inst.CurrentNodeName,
		ActiveNodes:     inst.ActiveNodes,
		Status:          inst.Status,
		CreatedAt:       inst.CreatedAt,
		FinishedAt:      inst.FinishedAt,
	}
}

func (m *Module) registerMCPTools(k *boot.Kernel) {
	// 1. 待办审批任务
	type listTodoIn struct {
		Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
		Keyword  string `json:"keyword,omitempty" desc:"审批标题、流程名称或发起人关键字"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"workflow_todo_list",
		"分页查询当前用户的待办审批任务（每页最多 50 条）",
		PermTodoList,
		ext.RiskRead,
		func(ctx context.Context, in listTodoIn) (any, error) {
			pq := clampWorkflowPage(in.Page, in.PageSize)
			return m.svc.ListMyTasks(ctx, service.TaskQuery{
				PageQuery: pq,
				Keyword:   in.Keyword,
			}, true)
		},
	))

	// 2. 已办审批任务
	type listDoneIn struct {
		Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
		Keyword  string `json:"keyword,omitempty" desc:"审批标题、流程名称或发起人关键字"`
		Status   string `json:"status,omitempty" desc:"任务状态筛选：approved/rejected/transferred/returned"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"workflow_done_list",
		"分页查询当前用户的已办审批任务（每页最多 50 条）",
		PermDoneList,
		ext.RiskRead,
		func(ctx context.Context, in listDoneIn) (any, error) {
			pq := clampWorkflowPage(in.Page, in.PageSize)
			return m.svc.ListMyTasks(ctx, service.TaskQuery{
				PageQuery: pq,
				Keyword:   in.Keyword,
				Status:    in.Status,
			}, false)
		},
	))

	// 3. 我发起的审批实例
	type listInstancesIn struct {
		Page           int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize       int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
		Keyword        string `json:"keyword,omitempty" desc:"审批标题、流程名称或发起人关键字"`
		DefinitionCode string `json:"definitionCode,omitempty" desc:"流程定义编码筛选，例如 pur_order"`
		Status         string `json:"status,omitempty" desc:"实例状态：pending/approved/rejected/withdrawn"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"workflow_my_instances",
		"分页查询当前用户发起的审批流程实例（每页最多 50 条）",
		PermInstanceMine,
		ext.RiskRead,
		func(ctx context.Context, in listInstancesIn) (any, error) {
			ident, ok := auth.FromCtx(ctx)
			if !ok {
				return nil, httpx.UnauthorizedKey("appkit.unauthorized")
			}
			pq := clampWorkflowPage(in.Page, in.PageSize)
			uid := ident.UserID
			res, err := m.svc.ListInstances(ctx, service.InstanceQuery{
				PageQuery:      pq,
				Keyword:        in.Keyword,
				DefinitionCode: in.DefinitionCode,
				Status:         in.Status,
				InitiatorID:    &uid,
			})
			if err != nil {
				return nil, err
			}
			briefs := make([]wfInstanceBrief, 0, len(res.List))
			for _, it := range res.List {
				briefs = append(briefs, toInstanceBrief(it))
			}
			return map[string]any{"list": briefs, "total": res.Total, "page": pq.Page, "pageSize": pq.PageSize}, nil
		},
	))

	// 4. 全部审批实例
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"workflow_instance_list",
		"分页查询系统全部审批流程实例（需具备 workflow:instance:list 权限，每页最多 50 条）",
		PermInstanceList,
		ext.RiskRead,
		func(ctx context.Context, in listInstancesIn) (any, error) {
			pq := clampWorkflowPage(in.Page, in.PageSize)
			res, err := m.svc.ListInstances(ctx, service.InstanceQuery{
				PageQuery:      pq,
				Keyword:        in.Keyword,
				DefinitionCode: in.DefinitionCode,
				Status:         in.Status,
			})
			if err != nil {
				return nil, err
			}
			briefs := make([]wfInstanceBrief, 0, len(res.List))
			for _, it := range res.List {
				briefs = append(briefs, toInstanceBrief(it))
			}
			return map[string]any{"list": briefs, "total": res.Total, "page": pq.Page, "pageSize": pq.PageSize}, nil
		},
	))

	// 5. 审批实例详情（内部校验发起人/参与者/抄送人或 workflow:instance:list）
	type getInstanceIn struct {
		InstanceID string `json:"instanceId" binding:"required" desc:"审批流程实例 UUID"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"workflow_instance_get",
		"查询单个审批流程实例的任务节点、审批历史与抄送记录（仅限发起人、审批参与者、抄送人或具全量查看权者）",
		authz.Perm{},
		ext.RiskRead,
		func(ctx context.Context, in getInstanceIn) (any, error) {
			id, err := uuid.Parse(strings.TrimSpace(in.InstanceID))
			if err != nil {
				return nil, httpx.BadRequest("instanceId 格式无效")
			}
			allowAll := false
			if sc, ok := authz.FromCtx(ctx); ok && sc.HasPerm(PermInstanceList.Code) && mcpapi.AllowsPerm(ctx, PermInstanceList.Code) {
				allowAll = true
			}
			detail, err := m.svc.GetInstanceDetail(ctx, id, allowAll)
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"instance":        toInstanceBrief(detail.Instance),
				"tasks":           detail.Tasks,
				"history":         detail.History,
				"ccs":             detail.CCs,
				"returnableNodes": detail.ReturnableNodes,
			}, nil
		},
	))

	// 6. 抄送我的审批
	type listCCIn struct {
		Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
		Keyword  string `json:"keyword,omitempty" desc:"标题/流程名称/发起人关键词"`
		IsRead   *bool  `json:"isRead,omitempty" desc:"是否已读筛选"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"workflow_cc_list",
		"分页查询抄送给当前用户的审批记录（每页最多 50 条）",
		PermCCList,
		ext.RiskRead,
		func(ctx context.Context, in listCCIn) (any, error) {
			pq := clampWorkflowPage(in.Page, in.PageSize)
			return m.svc.ListMyCC(ctx, service.CCQuery{
				PageQuery: pq,
				Keyword:   in.Keyword,
				IsRead:    in.IsRead,
			})
		},
	))

	// 7. 流程定义列表
	type listDefsIn struct {
		Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
		Keyword  string `json:"keyword,omitempty" desc:"流程编码或名称关键词"`
		Category string `json:"category,omitempty" desc:"流程分类筛选"`
		Status   *int16 `json:"status,omitempty" desc:"状态筛选：1 启用 / 0 停用"`
	}
	type defBrief struct {
		ID          string `json:"id"`
		Code        string `json:"code"`
		Name        string `json:"name"`
		Category    string `json:"category"`
		Description string `json:"description"`
		Status      int16  `json:"status"`
		Version     int    `json:"version"`
		NodeCount   int    `json:"nodeCount"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"workflow_definition_list",
		"分页查询审批流程定义列表（返回编码、名称、状态等摘要，每页最多 50 条）",
		PermDefList,
		ext.RiskRead,
		func(ctx context.Context, in listDefsIn) (any, error) {
			pq := clampWorkflowPage(in.Page, in.PageSize)
			res, err := m.svc.ListDefinitions(ctx, service.DefinitionQuery{
				PageQuery: pq,
				Keyword:   in.Keyword,
				Category:  in.Category,
				Status:    in.Status,
			})
			if err != nil {
				return nil, err
			}
			list := make([]defBrief, 0, len(res.List))
			for _, d := range res.List {
				nodeCount := len(d.Nodes)
				if len(d.Graph.Nodes) > 0 {
					nodeCount = len(d.Graph.Nodes)
				}
				list = append(list, defBrief{
					ID:          d.ID.String(),
					Code:        d.Code,
					Name:        d.Name,
					Category:    d.Category,
					Description: d.Description,
					Status:      d.Status,
					Version:     d.Version,
					NodeCount:   nodeCount,
				})
			}
			return map[string]any{"list": list, "total": res.Total, "page": pq.Page, "pageSize": pq.PageSize}, nil
		},
	))

	// 8. 审批代理配置
	type listDelegateIn struct {
		Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
		Status   *int16 `json:"status,omitempty" desc:"状态筛选：1 启用 / 0 停用"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"workflow_delegate_list",
		"分页查询当前用户的审批代理设置（每页最多 50 条）",
		PermDelegateManage,
		ext.RiskRead,
		func(ctx context.Context, in listDelegateIn) (any, error) {
			pq := clampWorkflowPage(in.Page, in.PageSize)
			return m.svc.ListMyDelegates(ctx, service.DelegateQuery{
				PageQuery: pq,
				Status:    in.Status,
			})
		},
	))
}
