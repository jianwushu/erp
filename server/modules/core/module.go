package core

import (
	"context"

	coreapi "base-admin/modules/core/api"
	"base-admin/modules/core/internal/handler"
	"base-admin/modules/core/internal/notice"
	"base-admin/modules/core/internal/service"
	"base-admin/modules/core/locales"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"

	"github.com/google/uuid"
)

type Module struct {
	svc      *service.Service
	h        *handler.Handler
	operSink *service.AsyncOperLogSink
	notice   *notice.Module
}

func New() *Module {
	return &Module{svc: service.New(nil)}
}

// API 暴露 core 只读能力契约，供其他模块（如 platform/message）在装配阶段注入。
func (m *Module) API() coreapi.Service { return m.svc }

// AuthAPI 暴露 core 认证委托契约，供租户模块等独立登录入口复用核心登录流程。
func (m *Module) AuthAPI() coreapi.AuthService { return m.svc }

// OrgAPI 暴露组织目录只读契约（用户/角色/部门/主管链），供 workflow 等模块解析审批人与选项。
func (m *Module) OrgAPI() coreapi.OrgDirectory { return orgDirectory{} }

type orgDirectory struct{}

func (orgDirectory) ActiveUsersByIDs(ctx context.Context, ids []uuid.UUID) ([]coreapi.UserBrief, error) {
	return service.ActiveUsersByIDs(ctx, ids)
}

func (orgDirectory) UserBriefByID(ctx context.Context, id uuid.UUID) (*coreapi.UserBrief, error) {
	return service.UserBriefByID(ctx, id)
}

func (orgDirectory) ListUserOptions(ctx context.Context, keyword string) ([]coreapi.UserBrief, error) {
	return service.ListUserOptions(ctx, keyword)
}

func (orgDirectory) ListRoleOptions(ctx context.Context) ([]coreapi.RoleOption, error) {
	return service.ListRoleOptions(ctx)
}

func (orgDirectory) UserIDsByRoleIDs(ctx context.Context, roleIDs []uuid.UUID) ([]uuid.UUID, error) {
	return service.UserIDsByRoleIDs(ctx, roleIDs)
}

func (orgDirectory) ListDeptOptions(ctx context.Context) ([]coreapi.DeptBrief, error) {
	return service.ListDeptOptions(ctx)
}

func (orgDirectory) DeptChain(ctx context.Context, deptID uuid.UUID) ([]coreapi.DeptBrief, error) {
	return service.DeptChain(ctx, deptID)
}

func (orgDirectory) AdminUserIDs(ctx context.Context) ([]uuid.UUID, error) {
	return service.AdminUserIDs(ctx)
}

func (orgDirectory) UserRoleIDs(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	return service.UserRoleIDs(ctx, userID)
}

func (m *Module) Name() string { return "core" }

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}
	if m.svc == nil {
		m.svc = service.New(k)
	} else {
		m.svc.BindKernel(k)
	}
	m.h = handler.New(m.svc)
	m.operSink = service.NewAsyncOperLogSink(k.DB, k.Logger, k.Ext.TenantRunner.Get)

	k.SetSessionValidator(m.svc)
	k.SetPrincipalLoader(m.svc)
	k.SetScopeLoader(m.svc)
	k.SetOperLogSink(m.operSink)
	k.Ext.TenantInitHook.Add(m.Name(), m.svc.InitTenant)
	m.registerAgentTools(k)

	// 通知公告（原 notice 模块）并入 core，内部独立分包，路由/权限/表结构保持不变。
	m.notice = notice.New()
	if err := m.notice.Setup(k); err != nil {
		return err
	}
	return nil
}

func (m *Module) registerAgentTools(k *boot.Kernel) {
	type listUsersIn struct {
		httpx.PageQuery
		Keyword string `json:"keyword,omitempty" desc:"用户名、昵称或手机号关键字"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool[listUsersIn](
		"system_users_list",
		"按关键字分页查询系统用户（自动受当前账号数据权限与租户隔离约束）",
		PermUserList,
		ext.RiskRead,
		func(ctx context.Context, in listUsersIn) (any, error) {
			return m.svc.ListUsers(ctx, service.UserQuery{
				PageQuery: in.PageQuery,
				Keyword:   in.Keyword,
			})
		},
	))

	type emptyIn struct{}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool[emptyIn](
		"system_depts_tree",
		"获取组织部门树结构",
		PermDeptList,
		ext.RiskRead,
		func(ctx context.Context, _ emptyIn) (any, error) {
			return m.svc.ListDeptTree(ctx)
		},
	))

	type dictCodeIn struct {
		Code string `json:"code" binding:"required" desc:"字典类型编码，如 sys_user_status"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool[dictCodeIn](
		"system_dicts_get",
		"按字典编码查询启用中的字典项列表",
		authz.Perm{},
		ext.RiskRead,
		func(ctx context.Context, in dictCodeIn) (any, error) {
			return m.svc.ListDictData(ctx, in.Code, true)
		},
	))
}

func (m *Module) Start(_ context.Context) error {
	m.operSink.Start()
	return nil
}

func (m *Module) Stop(_ context.Context) error {
	m.operSink.Stop()
	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "core",
		SchemaFile: "server/modules/core/sql/schema.sql",
		SeedFile:   "server/modules/core/sql/seed.sql",
		TenantFile: "server/modules/core/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{Name: "sys_dept", Columns: []string{"id", "parent_id", "ancestors", "name", "status"}, Tenant: true},
			{Name: "sys_user", Columns: []string{"id", "dept_id", "username", "password_hash", "token_version", "ext"}, Tenant: true},
			{Name: "sys_role", Columns: []string{"id", "name", "code", "data_scope", "is_builtin"}, Tenant: true},
			{Name: "sys_menu", Columns: []string{"id", "parent_id", "module", "menu_type", "i18n_key", "perms"}, Tenant: false},
			{Name: "sys_user_role", Columns: []string{"user_id", "role_id"}, Tenant: true},
			{Name: "sys_role_menu", Columns: []string{"role_id", "menu_id"}, Tenant: true},
			{Name: "sys_role_dept", Columns: []string{"role_id", "dept_id"}, Tenant: true},
			{Name: "sys_dict_type", Columns: []string{"id", "name", "code"}, Tenant: false},
			{Name: "sys_dict_data", Columns: []string{"id", "dict_code", "label", "label_i18n", "value"}, Tenant: false},
			{Name: "sys_config", Columns: []string{"id", "name", "key", "value"}, Tenant: true},
			{Name: "sys_login_log", Columns: []string{"id", "username", "status", "login_at"}, Tenant: true},
			{Name: "sys_oper_log", Columns: []string{"id", "title", "op_type", "path"}, Tenant: true},
			{Name: "notice_item", Columns: []string{"id", "title", "type", "content", "status", "version"}, Tenant: true},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	pub := r.Public.Group("/system/auth")
	pub.GET("/captcha", m.h.Captcha)
	pub.POST("/login", m.h.Login)
	pub.POST("/refresh", m.h.Refresh)
	r.Public.GET("/system/site/config", m.h.SiteConfig)

	sys := r.Authed.Group("/system")
	sys.POST("/auth/logout", m.h.Logout)
	sys.GET("/auth/me", m.h.Me)
	sys.PUT("/profile", r.OperLog("个人资料", httpx.OpUpdate), m.h.UpdateProfile)
	sys.PUT("/profile/password", r.OperLog("修改密码", httpx.OpUpdate), m.h.ChangePassword)
	sys.GET("/dict/data/by-code/:code", m.h.DictDataByCode)
	sys.GET("/options", m.h.GetOptions)

	users := sys.Group("/users")
	users.GET("", r.Perm(PermUserList), m.h.ListUsers)
	users.POST("", r.Perm(PermUserAdd), r.OperLog("用户管理", httpx.OpCreate), m.h.CreateUser)
	users.PUT("/:id", r.Perm(PermUserEdit), r.OperLog("用户管理", httpx.OpUpdate), m.h.UpdateUser)
	users.DELETE("/:id", r.Perm(PermUserRemove), r.OperLog("用户管理", httpx.OpDelete), m.h.DeleteUser)
	users.PUT("/:id/reset-password", r.Perm(PermUserResetPwd), r.OperLog("重置密码", httpx.OpUpdate), m.h.ResetPassword)

	roles := sys.Group("/roles")
	roles.GET("", r.Perm(PermRoleList), m.h.ListRoles)
	roles.POST("", r.Perm(PermRoleAdd), r.OperLog("角色管理", httpx.OpCreate), m.h.CreateRole)
	roles.PUT("/:id", r.Perm(PermRoleEdit), r.OperLog("角色管理", httpx.OpUpdate), m.h.UpdateRole)
	roles.DELETE("/:id", r.Perm(PermRoleRemove), r.OperLog("角色管理", httpx.OpDelete), m.h.DeleteRole)

	menus := sys.Group("/menus")
	menus.GET("", r.Perm(PermMenuList), m.h.ListMenus)
	menus.POST("", r.Perm(PermMenuAdd), r.OperLog("菜单管理", httpx.OpCreate), m.h.CreateMenu)
	menus.PUT("/:id", r.Perm(PermMenuEdit), r.OperLog("菜单管理", httpx.OpUpdate), m.h.UpdateMenu)
	menus.DELETE("/:id", r.Perm(PermMenuRemove), r.OperLog("菜单管理", httpx.OpDelete), m.h.DeleteMenu)

	depts := sys.Group("/depts")
	depts.GET("", r.Perm(PermDeptList), m.h.ListDepts)
	depts.POST("", r.Perm(PermDeptAdd), r.OperLog("部门管理", httpx.OpCreate), m.h.CreateDept)
	depts.PUT("/:id", r.Perm(PermDeptEdit), r.OperLog("部门管理", httpx.OpUpdate), m.h.UpdateDept)
	depts.DELETE("/:id", r.Perm(PermDeptRemove), r.OperLog("部门管理", httpx.OpDelete), m.h.DeleteDept)

	dictTypes := sys.Group("/dict/types")
	dictTypes.GET("", r.Perm(PermDictList), m.h.ListDictTypes)
	dictTypes.POST("", r.Perm(PermDictAdd), r.OperLog("字典类型", httpx.OpCreate), m.h.CreateDictType)
	dictTypes.PUT("/:id", r.Perm(PermDictEdit), r.OperLog("字典类型", httpx.OpUpdate), m.h.UpdateDictType)
	dictTypes.DELETE("/:id", r.Perm(PermDictRemove), r.OperLog("字典类型", httpx.OpDelete), m.h.DeleteDictType)

	dictData := sys.Group("/dict/data")
	dictData.GET("", r.Perm(PermDictList), m.h.ListDictData)
	dictData.POST("", r.Perm(PermDictAdd), r.OperLog("字典数据", httpx.OpCreate), m.h.CreateDictData)
	dictData.PUT("/:id", r.Perm(PermDictEdit), r.OperLog("字典数据", httpx.OpUpdate), m.h.UpdateDictData)
	dictData.DELETE("/:id", r.Perm(PermDictRemove), r.OperLog("字典数据", httpx.OpDelete), m.h.DeleteDictData)

	configs := sys.Group("/configs")
	configs.GET("", r.Perm(PermConfigList), m.h.ListConfigs)
	configs.POST("", r.Perm(PermConfigAdd), r.OperLog("参数设置", httpx.OpCreate), m.h.CreateConfig)
	configs.PUT("/:id", r.Perm(PermConfigEdit), r.OperLog("参数设置", httpx.OpUpdate), m.h.UpdateConfig)
	configs.DELETE("/:id", r.Perm(PermConfigRemove), r.OperLog("参数设置", httpx.OpDelete), m.h.DeleteConfig)

	online := sys.Group("/online")
	online.GET("", r.Perm(PermOnlineList), m.h.ListOnline)
	online.DELETE("/:sid", r.Perm(PermOnlineForce), r.OperLog("强退用户", httpx.OpForce), m.h.ForceLogout)

	logs := sys.Group("/logs")
	logs.GET("/login", r.Perm(PermLogList), m.h.ListLoginLogs)
	logs.GET("/oper", r.Perm(PermLogList), m.h.ListOperLogs)

	m.notice.Routes(r)
}
