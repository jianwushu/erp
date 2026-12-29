package workflow

import (
	coreapi "base-admin/modules/core/api"
	platapi "base-admin/modules/platform/api"
	"base-admin/modules/workflow/internal/handler"
	"base-admin/modules/workflow/internal/service"
	"base-admin/modules/workflow/locales"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
)

// Module 轻量化工作流公共模块（V3：飞书式结构化审批树 + 单版本快照 + 业务节点/预加载注册 + AI JSON 规范）。
type Module struct {
	org    coreapi.OrgDirectory
	sender platapi.Sender
	files  platapi.Service
	svc    *service.Service
	h      *handler.Handler
}

// New 创建工作流模块实例（sender 与 files 可为 nil，未注册 platform 时自动降级跳过）。
func New(org coreapi.OrgDirectory, sender platapi.Sender, files platapi.Service) *Module {
	return &Module{org: org, sender: platapi.OrNoop(sender), files: files}
}

func (m *Module) Name() string { return "workflow" }

func (m *Module) DependsOn() []string { return []string{"core"} }

func (m *Module) Perms() []authz.Perm { return modulePerms() }

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}
	m.svc = service.New(k.Tx, k.Events, m.org, m.sender, m.files)
	// 注册审批流消息场景（供消息中心前台配置路由与推送渠道；拆卸消息子域时为空操作）
	platapi.OrNoop(m.sender).RegisterScene(platapi.SceneMeta{
		Code:         service.NotifySceneCode,
		Module:       m.Name(),
		Name:         "审批流通知",
		Category:     platapi.CategoryApproval,
		DefaultLevel: platapi.LevelWarn,
		Description:  "覆盖审批待办、加签、转办、代理、抄送及审批通过/驳回/撤回等全流程状态通知",
		DefaultInbox: platapi.BoolPtr(true),
		AudienceHint: "当前节点待办审批人（含代理人）、抄送人或流程发起人",
		VarHints: []platapi.VarHint{
			{Key: "title", Label: "消息标题"},
			{Key: "content", Label: "消息摘要"},
			{Key: "actionUrl", Label: "跳转链接"},
		},
	})
	m.svc.SubscribeNotify()
	if err := k.Ext.ApprovalGateway.Replace(m.Name(), m.svc); err != nil {
		return err
	}
	m.h = handler.New(m.svc)
	m.registerTimeoutJob(k)
	m.registerMCPTools(k)
	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     m.Name(),
		SchemaFile: "server/modules/workflow/sql/schema.sql",
		SeedFile:   "server/modules/workflow/sql/seed.sql",
		TenantFile: "server/modules/workflow/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{
				Name:    "wf_definition",
				Columns: []string{"id", "code", "name", "biz_type", "category", "description", "icon", "sort", "status", "start_scope", "settings", "draft_flow", "draft_form", "published_flow", "published_form", "published_version", "published_at", "version"},
				Tenant:  true,
			},
			{
				Name:    "wf_instance",
				Columns: []string{"id", "inst_no", "def_id", "def_code", "def_name", "def_version", "biz_type", "biz_id", "title", "summary", "flow_snapshot", "form_snapshot", "form_data", "self_assignees", "active_branches", "initiator_id", "initiator_name", "initiator_dept_id", "initiator_dept_name", "status", "current_node_names", "initiator_deleted", "started_at", "finished_at", "duration_sec", "lock_version"},
				Tenant:  true,
			},
			{
				Name:    "wf_task",
				Columns: []string{"id", "instance_id", "branch_path", "node_id", "node_name", "node_preset", "task_type", "approve_mode", "approve_percent", "seq_order", "parent_task_id", "add_sign_type", "assignee_id", "assignee_name", "original_assignee_id", "original_assignee_name", "status", "comment", "due_at", "remind_count", "handled_at"},
				Tenant:  true,
			},
			{
				Name:    "wf_history",
				Columns: []string{"id", "instance_id", "task_id", "node_id", "node_name", "action", "operator_id", "operator_name", "comment", "target_info", "attachments", "duration_sec"},
				Tenant:  true,
			},
			{
				Name:    "wf_cc",
				Columns: []string{"id", "instance_id", "node_id", "node_name", "user_id", "user_name", "is_read", "read_at"},
				Tenant:  true,
			},
			{
				Name:    "wf_delegate",
				Columns: []string{"id", "delegator_id", "delegator_name", "delegatee_id", "delegatee_name", "def_code", "start_at", "end_at", "status", "remark"},
				Tenant:  true,
			},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/workflow")

	// 元数据、组织选项、预加载、AI 规范
	g.GET("/extensions", m.h.ListExtensions)
	g.GET("/org-options", m.h.ListOrgOptions)
	g.GET("/ai-spec", r.Perm(PermDefList), m.h.GetAISpec)
	g.POST("/preload", m.h.ExecutePreload)

	// 流程定义管理
	defs := g.Group("/definitions")
	defs.GET("", r.Perm(PermDefList), m.h.ListDefinitions)
	defs.POST("", r.Perm(PermDefAdd), r.OperLog("流程定义", httpx.OpCreate), m.h.CreateDefinition)
	defs.POST("/import/preview", r.Perm(PermDefIO), m.h.PreviewImport)
	defs.POST("/import", r.Perm(PermDefIO), r.OperLog("流程导入", httpx.OpCreate), m.h.ImportDefinition)
	defs.GET("/:id", m.h.GetDefinition)
	defs.PUT("/:id", r.Perm(PermDefEdit), r.OperLog("流程定义", httpx.OpUpdate), m.h.UpdateDefinition)
	defs.PUT("/:id/design", r.Perm(PermDefEdit), r.OperLog("流程设计", httpx.OpUpdate), m.h.SaveDesign)
	defs.POST("/:id/validate", r.Perm(PermDefEdit), m.h.ValidateDesign)
	defs.POST("/:id/publish", r.Perm(PermDefPublish), r.OperLog("流程发布", httpx.OpUpdate), m.h.PublishDefinition)
	defs.PUT("/:id/status", r.Perm(PermDefPublish), r.OperLog("流程启停", httpx.OpUpdate), m.h.SetDefinitionStatus)
	defs.DELETE("/:id", r.Perm(PermDefRemove), r.OperLog("流程定义", httpx.OpDelete), m.h.DeleteDefinition)
	defs.GET("/:id/export", r.Perm(PermDefIO), m.h.ExportDefinition)
	defs.POST("/:id/predict", m.h.PredictPath)
	defs.POST("/:id/simulate", r.Perm(PermDefList), m.h.SimulateDefinition)

	// 发起申请与流程实例
	g.GET("/apply/catalog", r.Perm(PermInstanceStart), m.h.ListApplyCatalog)
	insts := g.Group("/instances")
	insts.GET("", r.Perm(PermInstanceList), m.h.ListInstances)
	insts.GET("/mine", r.Perm(PermCenterView), m.h.ListMyInstances)
	insts.GET("/export", r.Perm(PermInstanceExport), m.h.ExportInstances)
	insts.POST("", r.Perm(PermInstanceStart), r.OperLog("发起审批", httpx.OpCreate), m.h.StartInstance)
	insts.POST("/purge", r.Perm(PermInstanceRemove), r.OperLog("实例清理", httpx.OpDelete), m.h.PurgeInstances)
	insts.GET("/:id", m.h.GetInstanceDetail)
	insts.DELETE("/:id", r.Perm(PermInstanceStart), r.OperLog("删除审批草稿", httpx.OpDelete), m.h.DeleteDraftInstance)
	insts.GET("/:id/attachments/:fileId", m.h.DownloadAttachment)
	insts.POST("/:id/resubmit", r.Perm(PermInstanceStart), r.OperLog("重提审批", httpx.OpUpdate), m.h.ResubmitInstance)
	insts.POST("/:id/withdraw", r.Perm(PermInstanceWithdraw), r.OperLog("撤回审批", httpx.OpUpdate), m.h.WithdrawInstance)
	insts.POST("/:id/remind", r.Perm(PermInstanceRemind), m.h.RemindInstance)
	insts.POST("/:id/terminate", r.Perm(PermInstanceTerminate), r.OperLog("终止审批", httpx.OpUpdate), m.h.TerminateInstance)

	// 待办 / 已办任务
	g.GET("/center/counts", r.Perm(PermCenterView), m.h.GetCenterCounts)
	tasks := g.Group("/tasks")
	tasks.GET("/todo", r.Perm(PermCenterView), m.h.ListTodoTasks)
	tasks.GET("/done", r.Perm(PermCenterView), m.h.ListDoneTasks)
	tasks.POST("/:id/handle", r.Perm(PermTaskHandle), r.OperLog("审批处理", httpx.OpUpdate), m.h.HandleTask)

	// 抄送
	cc := g.Group("/cc")
	cc.GET("", r.Perm(PermCenterView), m.h.ListMyCC)
	cc.POST("/:id/read", r.Perm(PermCenterView), m.h.MarkCCRead)

	// 审批代理
	del := g.Group("/delegates")
	del.GET("", r.Perm(PermDelegateManage), m.h.ListMyDelegates)
	del.POST("", r.Perm(PermDelegateManage), r.OperLog("审批代理", httpx.OpCreate), m.h.SaveDelegate)
	del.PUT("/:id", r.Perm(PermDelegateManage), r.OperLog("审批代理", httpx.OpUpdate), m.h.SaveDelegate)
	del.DELETE("/:id", r.Perm(PermDelegateManage), r.OperLog("审批代理", httpx.OpDelete), m.h.DeleteDelegate)
}
