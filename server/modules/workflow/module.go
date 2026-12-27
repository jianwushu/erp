package workflow

import (
	msgapi "base-admin/modules/platform/api"
	"base-admin/modules/workflow/internal/handler"
	"base-admin/modules/workflow/internal/service"
	"base-admin/modules/workflow/locales"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
)

type Module struct {
	svc *service.Service
	h   *handler.Handler
	msg msgapi.Sender
}

// New 创建 workflow 模块实例，可选注入消息中心 Sender 以发送审批流通知；
// 未注入或消息子域拆卸时自动使用 NoopSender，不影响审批核心功能。
func New(msgSender ...msgapi.Sender) *Module {
	var sender msgapi.Sender
	if len(msgSender) > 0 {
		sender = msgSender[0]
	}
	return &Module{msg: msgapi.OrNoop(sender)}
}

func (m *Module) Name() string        { return "workflow" }
func (m *Module) DependsOn() []string { return []string{"core"} }

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}
	m.svc = service.New(k, m.msg)
	m.h = handler.New(m.svc)

	// 注册审批流消息场景（供消息中心前台配置路由与推送渠道；拆卸消息子域时为空操作）
	m.msg.RegisterScene(msgapi.SceneMeta{
		Code:         service.NotifySceneCode,
		Module:       m.Name(),
		Name:         "审批流通知",
		Category:     msgapi.CategoryApproval,
		DefaultLevel: msgapi.LevelWarn,
		Description:  "覆盖审批待办、加签、转办、代理、抄送及审批通过/驳回/撤回等全流程状态通知",
		DefaultInbox: msgapi.BoolPtr(true),
		AudienceHint: "当前节点待办审批人（含代理人）、抄送人或流程发起人",
		VarHints: []msgapi.VarHint{
			{Key: "title", Label: "消息标题"},
			{Key: "content", Label: "消息摘要"},
			{Key: "actionUrl", Label: "跳转链接"},
		},
	})

	// 订阅审批通知事件：事务提交后统一写入站内信并按渠道订阅外推
	if k.Events != nil {
		k.Events.Subscribe(service.NotifyTopic, m.svc.HandleNotifyEvent)
	}

	// 替换内核默认直审网关：业务模块通过 k.Ext.ApprovalGateway.Get().Submit(...) 自动接入审批流
	if err := k.Ext.ApprovalGateway.Replace(m.Name(), m.svc); err != nil {
		return err
	}

	m.registerMCPTools(k)
	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "workflow",
		SchemaFile: "server/modules/workflow/sql/schema.sql",
		SeedFile:   "server/modules/workflow/sql/seed.sql",
		TenantFile: "server/modules/workflow/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{Name: "wf_definition", Columns: []string{"id", "code", "name", "biz_type", "category", "nodes", "graph", "settings", "form_schema", "status", "version"}, Tenant: true},
			{Name: "wf_instance", Columns: []string{"id", "definition_id", "definition_code", "nodes_snapshot", "graph_snapshot", "form_schema_snapshot", "active_nodes", "title", "initiator_id", "status", "version"}, Tenant: true},
			{Name: "wf_task", Columns: []string{"id", "instance_id", "node_index", "node_key", "node_id", "approve_mode", "approve_percent", "seq_order", "parent_task_id", "add_sign_type", "assignee_id", "original_assignee_id", "original_assignee_name", "status", "due_at"}, Tenant: true},
			{Name: "wf_history", Columns: []string{"id", "instance_id", "action", "operator_name", "created_at"}, Tenant: true},
			{Name: "wf_cc", Columns: []string{"id", "instance_id", "node_id", "node_name", "user_id", "user_name", "is_read", "read_at", "created_at"}, Tenant: true},
			{Name: "wf_delegate", Columns: []string{"id", "delegator_id", "delegator_name", "delegatee_id", "delegatee_name", "biz_type", "start_at", "end_at", "status", "remark"}, Tenant: true},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/workflow")

	// 供流程设计器、转办弹窗使用的轻量组织选项（无需额外授予 system:user:list 等系统管理权限）
	opts := g.Group("/options")
	opts.GET("/users", m.h.ListUserOptions)
	opts.GET("/roles", m.h.ListRoleOptions)
	opts.GET("/depts", m.h.ListDeptOptions)
	opts.GET("/biz-objects", m.h.ListBizObjectOptions)

	// 流程定义
	defs := g.Group("/definitions")
	defs.GET("/enabled", m.h.ListEnabledDefinitions) // 登录用户发起审批时可见
	defs.GET("", r.Perm(PermDefList), m.h.ListDefinitions)
	defs.GET("/:id", r.Perm(PermDefList), m.h.GetDefinition)
	defs.GET("/:id/export", r.Perm(PermDefExport), m.h.ExportDefinition)
	defs.POST("", r.Perm(PermDefAdd), r.OperLog("流程定义", httpx.OpCreate), m.h.CreateDefinition)
	defs.POST("/import", r.Perm(PermDefImport), r.OperLog("流程定义导入", httpx.OpCreate), m.h.ImportDefinition)
	defs.PUT("/:id", r.Perm(PermDefEdit), r.OperLog("流程定义", httpx.OpUpdate), m.h.UpdateDefinition)
	defs.PUT("/:id/status", r.Perm(PermDefEdit), r.OperLog("流程定义启停", httpx.OpUpdate), m.h.SetDefinitionStatus)
	defs.DELETE("/:id", r.Perm(PermDefRemove), r.OperLog("流程定义", httpx.OpDelete), m.h.DeleteDefinition)
	defs.POST("/simulate", r.Perm(PermDefList), m.h.SimulateDefinition)

	// 审批实例
	inst := g.Group("/instances")
	inst.GET("", r.Perm(PermInstanceList), m.h.ListAllInstances)
	inst.GET("/mine", r.Perm(PermInstanceMine), m.h.ListMyInstances)
	inst.POST("", r.Perm(PermInstanceStart), r.OperLog("发起审批", httpx.OpCreate), m.h.StartInstance)
	inst.GET("/:id", m.h.GetInstanceDetail) // 内部校验参与者/抄送人/管理员可见性
	inst.POST("/:id/withdraw", r.Perm(PermInstanceCancel), r.OperLog("撤回审批", httpx.OpUpdate), m.h.WithdrawInstance)

	// 待办 / 已办任务
	tasks := g.Group("/tasks")
	tasks.GET("/todo", r.Perm(PermTodoList), m.h.ListTodoTasks)
	tasks.GET("/done", r.Perm(PermDoneList), m.h.ListDoneTasks)
	tasks.POST("/:id/approve", r.Perm(PermTaskHandle), r.OperLog("同意审批", httpx.OpUpdate), m.h.ApproveTask)
	tasks.POST("/:id/reject", r.Perm(PermTaskHandle), r.OperLog("驳回审批", httpx.OpUpdate), m.h.RejectTask)
	tasks.POST("/:id/transfer", r.Perm(PermTaskHandle), r.OperLog("转办审批", httpx.OpUpdate), m.h.TransferTask)
	tasks.POST("/:id/return", r.Perm(PermTaskHandle), r.OperLog("退回审批", httpx.OpUpdate), m.h.ReturnTask)
	tasks.POST("/:id/add-sign", r.Perm(PermTaskHandle), r.OperLog("加签审批", httpx.OpUpdate), m.h.AddSignTask)

	// 抄送我的
	cc := g.Group("/cc")
	cc.GET("", r.Perm(PermCCList), m.h.ListMyCC)
	cc.POST("/:id/read", r.Perm(PermCCList), m.h.MarkCCRead)

	// 审批代理
	delegates := g.Group("/delegates")
	delegates.GET("", r.Perm(PermDelegateManage), m.h.ListMyDelegates)
	delegates.POST("", r.Perm(PermDelegateManage), r.OperLog("审批代理", httpx.OpCreate), m.h.CreateDelegate)
	delegates.PUT("/:id", r.Perm(PermDelegateManage), r.OperLog("审批代理", httpx.OpUpdate), m.h.UpdateDelegate)
	delegates.DELETE("/:id", r.Perm(PermDelegateManage), r.OperLog("审批代理", httpx.OpDelete), m.h.DeleteDelegate)
}
