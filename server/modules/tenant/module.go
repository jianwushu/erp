package tenant

import (
	"context"

	coreapi "base-admin/modules/core/api"
	"base-admin/modules/tenant/locales"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
	"gorm.io/gorm"
)

type Module struct {
	svc     *Service
	h       *handler
	scope   *callbackDBScope
	tables  *tenantTableRegistry
	k       *boot.Kernel
	cfg     Config
	userDir coreapi.UserDirectory
	authSvc coreapi.AuthService
}

func New(userDirs ...coreapi.UserDirectory) *Module {
	var userDir coreapi.UserDirectory
	if len(userDirs) > 0 {
		userDir = userDirs[0]
	}
	return &Module{userDir: userDir}
}

// WithAuthAPI 注入 core 认证委托契约，供平台专属登录入口复用核心登录流程。
func (m *Module) WithAuthAPI(authSvc coreapi.AuthService) *Module {
	m.authSvc = authSvc
	return m
}

func (m *Module) Name() string { return "tenant" }

func (m *Module) DependsOn() []string { return []string{"core"} }

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}

	var cfg Config
	if err := k.Config.Section(m.Name(), &cfg); err != nil {
		return err
	}
	cfg.normalize()
	m.cfg = cfg
	m.k = k

	m.tables = newTenantTableRegistry()
	// 主库与所有开启 rls 的扩展数据源都必须注册租户回调，避免扩展源跨租户读写。
	k.DB.ForEachRLSSource(func(_ string, raw *gorm.DB) {
		registerTenantCallbacks(raw, m.tables)
	})

	m.scope = newCallbackDBScope()
	runner := newCallbackTenantRunner(k.DB, k.Logger)
	m.svc = newService(k, cfg, m.scope, runner, m.userDir)
	m.h = newHandler(m.svc, m.authSvc)

	// 替换单槽扩展点
	if err := k.Ext.DBScope.Replace(m.Name(), m.scope); err != nil {
		return err
	}
	if err := k.Ext.TenantRunner.Replace(m.Name(), runner); err != nil {
		return err
	}
	if err := k.Ext.CacheKeyer.Replace(m.Name(), tenantCacheKeyer); err != nil {
		return err
	}
	if err := k.Ext.IdentityResolver.Replace(m.Name(), m.svc.ResolveIdentity); err != nil {
		return err
	}

	// 注册多槽扩展点
	k.Ext.Middleware.Add(m.Name(), ext.OrderedMiddleware{
		Order:   -100,
		Handler: m.svc.AuthTenantMiddleware(),
	})
	k.Ext.MenuFilter.Add(m.Name(), m.svc.FilterMenus)
	k.Ext.MeExtender.Add(m.Name(), m.svc.ExtendMe)
	k.Ext.Capability.Add(m.Name(), func() map[string]any {
		return map[string]any{
			"loginMode":   m.cfg.LoginMode,
			"defaultCode": m.cfg.DefaultCode,
		}
	})

	return nil
}

func (m *Module) Start(ctx context.Context) error {
	if err := m.tables.LoadFromDB(ctx, m.k.DB.SQLDB()); err != nil {
		return err
	}
	return m.svc.EnsurePlatformTenantExists(ctx)
}

func (m *Module) Stop(_ context.Context) error {
	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "tenant",
		SchemaFile: "server/modules/tenant/sql/schema.sql",
		SeedFile:   "server/modules/tenant/sql/seed.sql",
		Tables: []schema.TableSpec{
			{Name: "sys_tenant_package", Columns: []string{"id", "name", "menu_ids", "status"}, Tenant: false},
			{Name: "sys_tenant", Columns: []string{"id", "code", "name", "domain", "package_id", "expire_at", "status"}, Tenant: false},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	// 登录页公开租户下拉列表（仅返回启用且未过期普通租户的 code/name，排除平台租户）
	r.Public.GET("/tenant/public/options", m.h.listPublicTenants)
	// 平台管理专属登录入口（与普通租户 /system/auth/login 完全隔离）
	r.Public.POST("/tenant/platform/auth/login", m.h.platformLogin)
	// 当前已登录租户只读摘要（含绑定套餐名称与有效期，所有已登录租户可访问）
	r.Authed.GET("/tenant/current", m.h.getCurrentTenant)

	g := r.Authed.Group("/tenant", m.svc.PlatformOnlyMiddleware())

	tenants := g.Group("/tenants")
	tenants.GET("", r.Perm(PermList), m.h.listTenants)
	tenants.POST("", r.Perm(PermAdd), r.OperLog("租户管理", httpx.OpCreate), m.h.createTenant)
	tenants.PUT("/:id", r.Perm(PermEdit), r.OperLog("租户管理", httpx.OpUpdate), m.h.updateTenant)
	tenants.DELETE("/:id", r.Perm(PermRemove), r.OperLog("租户管理", httpx.OpDelete), m.h.deleteTenant)

	pkgs := g.Group("/packages")
	pkgs.GET("", r.Perm(PermPackageList), m.h.listPackages)
	pkgs.GET("/options", r.Perm(PermList), m.h.listActivePackages)
	pkgs.POST("", r.Perm(PermPackageAdd), r.OperLog("租户套餐", httpx.OpCreate), m.h.createPackage)
	pkgs.PUT("/:id", r.Perm(PermPackageEdit), r.OperLog("租户套餐", httpx.OpUpdate), m.h.updatePackage)
	pkgs.DELETE("/:id", r.Perm(PermPackageRemove), r.OperLog("租户套餐", httpx.OpDelete), m.h.deletePackage)
}
