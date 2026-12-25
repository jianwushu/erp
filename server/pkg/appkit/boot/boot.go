package boot

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/cache"
	"base-admin/pkg/appkit/config"
	"base-admin/pkg/appkit/event"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/i18n"
	"base-admin/pkg/appkit/log"
	"base-admin/pkg/appkit/openapi"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/appkit/schema"
	"base-admin/pkg/appkit/tenant"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// Module 后端模块必选契约。
type Module interface {
	Name() string
	Setup(k *Kernel) error
	Routes(r *Router)
}

// 可选契约接口。
type Dependent interface{ DependsOn() []string }

// SubModules 由聚合模块（如 platform、scm）实现，暴露其内部子域模块。
// 启动装配会校验聚合模块的 DependsOn 与子域外部依赖声明一致，避免两处声明漂移。
type SubModules interface{ SubModules() []Module }
type SchemaDeclarer interface{ Schema() schema.Requirement }
type PermDeclarer interface{ Perms() []authz.Perm }
type Lifecycle interface {
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
}

// Kernel 持有内核基础设施与扩展点注册表，供各模块通过 Setup 注入与读取（零全局变量）。
type Kernel struct {
	Config  *config.Config
	Logger  *zap.Logger
	DB      *pgdb.Database
	Tx      *pgdb.TxManager
	Cache   *cache.Client
	JWT     *auth.JWTManager
	Events  *event.Bus
	I18n    *i18n.Bundle
	Metrics *httpx.Metrics
	Ext     *ext.Registry

	// 由 core 模块注册的会话校验、主体加载、权限加载与操作日志接收器
	sessionValidator auth.SessionValidator
	principalLoader  auth.PrincipalLoader
	scopeLoader      authz.ScopeLoader
	operLogSink      httpx.OperLogSink

	registeredModules map[string]bool
	moduleNames       []string
}

func (k *Kernel) SetSessionValidator(v auth.SessionValidator) { k.sessionValidator = v }
func (k *Kernel) SetPrincipalLoader(l auth.PrincipalLoader)   { k.principalLoader = l }
func (k *Kernel) SetScopeLoader(l authz.ScopeLoader)          { k.scopeLoader = l }
func (k *Kernel) SetOperLogSink(s httpx.OperLogSink)          { k.operLogSink = s }
func (k *Kernel) SessionValidator() auth.SessionValidator     { return k.sessionValidator }
func (k *Kernel) PrincipalLoader() auth.PrincipalLoader       { return k.principalLoader }
func (k *Kernel) ScopeLoader() authz.ScopeLoader              { return k.scopeLoader }
func (k *Kernel) OperLogSink() httpx.OperLogSink              { return k.operLogSink }
func (k *Kernel) HasModule(name string) bool                  { return k.registeredModules[name] }
func (k *Kernel) RegisteredModules() []string                 { return append([]string(nil), k.moduleNames...) }

// Router 封装公开路由组、鉴权路由组与根路由（供 /mcp 等协议端点使用），提供权限码与操作日志中间件辅助。
type Router struct {
	Root   gin.IRoutes
	Public *gin.RouterGroup
	Authed *gin.RouterGroup
	k      *Kernel

	declaredPerms map[string]bool
}

// Perm 校验功能权限码，同时校验该权限码已在模块 Perms() 中声明。
func (r *Router) Perm(p authz.Perm) gin.HandlerFunc {
	if !r.declaredPerms[p.Code] {
		panic(fmt.Sprintf("路由使用了未在 Perms() 中声明的权限码: %q", p.Code))
	}
	return func(c *gin.Context) {
		sc, ok := authz.FromCtx(c.Request.Context())
		if !ok || !sc.HasPerm(p.Code) {
			httpx.Fail(c, httpx.ForbiddenKey("appkit.forbidden", p.Code))
			c.Abort()
			return
		}
		c.Next()
	}
}

// OperLog 声明接口的操作日志记录。
func (r *Router) OperLog(title, opType string) gin.HandlerFunc {
	return httpx.OperLogMiddleware(func() httpx.OperLogSink { return r.k.operLogSink }, title, opType)
}

// App 系统启动容器。
type App struct {
	Kernel  *Kernel
	Engine  *gin.Engine
	modules []Module
}

func New(cfg *config.Config, mods []Module) (*App, error) {
	logger := log.New(cfg.Log)
	extReg := ext.NewRegistry()

	db, err := pgdb.Open(cfg.Database, extReg.DBScope)
	if err != nil {
		return nil, err
	}
	cacheClient, err := cache.New(cfg.Redis, extReg.CacheKeyer)
	if err != nil {
		_ = db.Close()
		return nil, err
	}

	bus := event.NewBus(logger)
	txMgr := pgdb.NewTxManager(db, bus)
	jwtMgr := auth.NewJWTManager(cfg.Auth)
	i18nBundle := i18n.NewBundle(cfg.I18n.DefaultLocale, cfg.I18n.SupportedLocales)
	registerBuiltinI18n(i18nBundle)
	metrics := &httpx.Metrics{}

	// 拓扑排序与基础校验
	sorted, regMap, names, err := resolveModules(mods)
	if err != nil {
		_ = cacheClient.Close()
		_ = db.Close()
		return nil, err
	}

	// 检查配置中是否存在未注册模块的配置段
	for _, unknown := range cfg.UnknownSections(regMap) {
		logger.Warn("配置文件包含未注册模块的配置段（如不需要请删除，或检查 modules/registry.go）",
			zap.String("section", unknown))
	}

	if cfg.Server.Mode != "" {
		gin.SetMode(cfg.Server.Mode)
	}
	engine := gin.New()

	k := &Kernel{
		Config:            cfg,
		Logger:            logger,
		DB:                db,
		Tx:                txMgr,
		Cache:             cacheClient,
		JWT:               jwtMgr,
		Events:            bus,
		I18n:              i18nBundle,
		Metrics:           metrics,
		Ext:               extReg,
		registeredModules: regMap,
		moduleNames:       names,
	}

	// 注册所有已配置数据源与缓存的健康检查
	for _, dsName := range db.Names() {
		name := dsName
		extReg.HealthChecker.Add("appkit", ext.HealthChecker{
			Name:  "postgres:" + name,
			Check: func(ctx context.Context) error { return db.PingOf(ctx, name) },
		})
	}
	extReg.HealthChecker.Add("appkit", ext.HealthChecker{
		Name:  "cache(" + cacheClient.Mode + ")",
		Check: cacheClient.Ping,
	})

	return &App{Kernel: k, Engine: engine, modules: sorted}, nil
}

// resolveModules 校验 core 必选、名称唯一、依赖存在且无环，并按拓扑顺序返回。
func resolveModules(mods []Module) ([]Module, map[string]bool, []string, error) {
	if len(mods) == 0 {
		return nil, nil, nil, errors.New("未注册任何模块，必须至少注册 core 模块")
	}
	byName := make(map[string]Module, len(mods))
	orderHint := make([]string, 0, len(mods))
	for _, m := range mods {
		name := strings.TrimSpace(m.Name())
		if name == "" {
			return nil, nil, nil, errors.New("模块名称不能为空")
		}
		if _, dup := byName[name]; dup {
			return nil, nil, nil, fmt.Errorf("模块名称重复: %q", name)
		}
		byName[name] = m
		orderHint = append(orderHint, name)
	}
	if _, hasCore := byName["core"]; !hasCore {
		return nil, nil, nil, errors.New("必须注册 core 模块")
	}

	// 聚合模块与子域的依赖声明一致性校验（DependsOn 与 SubModules 两处不得漂移）
	for _, m := range mods {
		if sm, ok := m.(SubModules); ok {
			if err := checkSubModuleDeps(m.Name(), sm.SubModules(), byName); err != nil {
				return nil, nil, nil, err
			}
		}
	}

	// Kahn / DFS 拓扑排序（保持注册顺序作为稳定次序，core 始终最前）
	visited := make(map[string]int) // 0未访问 1访问中 2已完成
	var sorted []Module
	var visit func(name string) error
	visit = func(name string) error {
		switch visited[name] {
		case 1:
			return fmt.Errorf("检测到模块循环依赖，涉及模块: %q", name)
		case 2:
			return nil
		}
		visited[name] = 1
		m := byName[name]
		if dep, ok := m.(Dependent); ok {
			for _, d := range dep.DependsOn() {
				if _, exists := byName[d]; !exists {
					return fmt.Errorf("模块 %q 依赖未注册的模块 %q", name, d)
				}
				if err := visit(d); err != nil {
					return err
				}
			}
		}
		visited[name] = 2
		sorted = append(sorted, m)
		return nil
	}

	// 先访问 core 确保其排第一
	if err := visit("core"); err != nil {
		return nil, nil, nil, err
	}
	for _, name := range orderHint {
		if err := visit(name); err != nil {
			return nil, nil, nil, err
		}
	}

	regMap := make(map[string]bool, len(sorted))
	names := make([]string, 0, len(sorted))
	for _, m := range sorted {
		regMap[m.Name()] = true
		names = append(names, m.Name())
	}
	return sorted, regMap, names, nil
}

// ValidateModules 执行模块装配校验（core 必选、名称唯一、依赖存在无环、聚合模块与子域依赖声明一致），不连接数据库。
func ValidateModules(mods []Module) error {
	_, _, _, err := resolveModules(mods)
	return err
}

// checkSubModuleDeps 校验聚合模块的 DependsOn 等于其子域声明的外部依赖并集。
// 子域之间的内部依赖（如 pur -> inv）不要求出现在聚合模块的 DependsOn 中，但必须指向已声明的子域。
func checkSubModuleDeps(parent string, subs []Module, byName map[string]Module) error {
	if len(subs) == 0 {
		return fmt.Errorf("聚合模块 %q 的 SubModules() 不能为空", parent)
	}
	subNames := make(map[string]bool, len(subs))
	for _, s := range subs {
		n := strings.TrimSpace(s.Name())
		if n == "" {
			return fmt.Errorf("聚合模块 %q 存在名称为空的子域模块", parent)
		}
		if n == parent {
			return fmt.Errorf("聚合模块 %q 的子域不能与自身同名", parent)
		}
		if subNames[n] {
			return fmt.Errorf("聚合模块 %q 子域模块名称重复: %q", parent, n)
		}
		subNames[n] = true
	}

	want := make(map[string]bool) // 子域声明的外部依赖并集
	for _, s := range subs {
		dep, ok := s.(Dependent)
		if !ok {
			continue
		}
		for _, raw := range dep.DependsOn() {
			d := strings.TrimSpace(raw)
			if d == "" || d == parent || subNames[d] {
				continue
			}
			if _, exists := byName[d]; !exists {
				return fmt.Errorf("聚合模块 %q 的子域 %q 依赖未知模块 %q", parent, s.Name(), d)
			}
			want[d] = true
		}
	}

	declared := make(map[string]bool)
	if dep, ok := byName[parent].(Dependent); ok {
		for _, raw := range dep.DependsOn() {
			if d := strings.TrimSpace(raw); d != "" {
				declared[d] = true
			}
		}
	}

	var missing, extra []string
	for d := range want {
		if !declared[d] {
			missing = append(missing, d)
		}
	}
	for d := range declared {
		if !want[d] {
			extra = append(extra, d)
		}
	}
	if len(missing) > 0 || len(extra) > 0 {
		sort.Strings(missing)
		sort.Strings(extra)
		return fmt.Errorf("聚合模块 %q 的 DependsOn 与子域声明不一致：缺少 %v，多余 %v（应以子域 DependsOn 的外部依赖并集为准）", parent, missing, extra)
	}
	return nil
}

// setupAll 执行第 3 阶段：依次调用模块 Setup。
func (a *App) setupAll() error {
	for _, m := range a.modules {
		if err := m.Setup(a.Kernel); err != nil {
			return fmt.Errorf("setup module %q: %w", m.Name(), err)
		}
	}
	return nil
}

// checkSchema 执行第 4 阶段：只读数据库与权限码自检。
func (a *App) checkSchema(ctx context.Context) (*schema.CheckReport, map[string]bool) {
	var reqs []schema.Requirement
	permsByMod := make(map[string][]string)
	allPerms := make(map[string]bool)

	for _, m := range a.modules {
		if sd, ok := m.(SchemaDeclarer); ok {
			reqs = append(reqs, sd.Schema())
		}
		if pd, ok := m.(PermDeclarer); ok {
			for _, p := range pd.Perms() {
				permsByMod[m.Name()] = append(permsByMod[m.Name()], p.Code)
				allPerms[p.Code] = true
			}
		}
	}

	checker := schema.NewChecker(a.Kernel.DB.SQLDBOf, a.Kernel.HasModule("tenant"))
	return checker.Check(ctx, reqs, permsByMod), allPerms
}

// CheckOnly 仅执行装配与自检（对应 --check 参数），不启动 HTTP 服务。
func (a *App) CheckOnly() error {
	defer a.Close()
	if err := a.setupAll(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	report, _ := a.checkSchema(ctx)
	return report.Error()
}

// Run 执行完整 7 阶段生命周期并阻塞直至收到退出信号。
func (a *App) Run() error {
	defer a.Close()

	// 3. 装配 Setup
	if err := a.setupAll(); err != nil {
		return err
	}

	// 4. 只读自检
	checkCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	report, allPerms := a.checkSchema(checkCtx)
	cancel()
	if !report.OK() {
		return report.Error()
	}

	// 5. 路由注册
	a.mountRoutes(allPerms)

	// 6. 正序启动 Lifecycle
	startCtx := tenant.WithRunner(log.IntoCtx(a.Kernel.DB.IntoCtx(context.Background()), a.Kernel.Logger), a.Kernel.Ext.TenantRunner.Get())
	var started []Lifecycle
	for _, m := range a.modules {
		if lc, ok := m.(Lifecycle); ok {
			if err := lc.Start(startCtx); err != nil {
				stopCtx, c := context.WithTimeout(context.Background(), 10*time.Second)
				for i := len(started) - 1; i >= 0; i-- {
					_ = started[i].Stop(stopCtx)
				}
				c()
				return fmt.Errorf("start module %q: %w", m.Name(), err)
			}
			started = append(started, lc)
		}
		a.Kernel.Logger.Info("module ready", zap.String("module", m.Name()))
	}

	addr := a.Kernel.Config.Server.Addr
	srv := &http.Server{
		Addr:         addr,
		Handler:      a.Engine,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 60 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		a.Kernel.Logger.Info("server listening",
			zap.String("addr", addr),
			zap.String("cache", a.Kernel.Cache.Mode),
			zap.Strings("modules", a.Kernel.RegisteredModules()),
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(quit)

	stopModules := func() {
		stopCtx, stopCancel := context.WithTimeout(log.IntoCtx(a.Kernel.DB.IntoCtx(context.Background()), a.Kernel.Logger), 10*time.Second)
		defer stopCancel()
		for i := len(started) - 1; i >= 0; i-- {
			_ = started[i].Stop(stopCtx)
		}
	}

	select {
	case err := <-errCh:
		stopModules()
		return err
	case <-quit:
		a.Kernel.Logger.Info("shutting down server...")
	}

	// 7. 逆序停机
	shutCtx, shutCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutCancel()
	_ = srv.Shutdown(shutCtx)
	stopModules()
	return nil
}

func (a *App) Close() {
	_ = a.Kernel.Cache.Close()
	_ = a.Kernel.DB.Close()
	_ = a.Kernel.Logger.Sync()
}

func (a *App) mountRoutes(declaredPerms map[string]bool) {
	maxBodyBytes := int64(a.Kernel.Config.Server.MaxBodyMB) * 1024 * 1024
	if maxBodyBytes <= 0 {
		maxBodyBytes = 32 * 1024 * 1024
	}
	a.Engine.Use(
		httpx.TraceAndLog(a.Kernel.Logger, a.Kernel.DB, a.Kernel.I18n, a.Kernel.Metrics),
		httpx.BodyLimit(maxBodyBytes),
		httpx.CORS(a.Kernel.Config.Server.CORSOrigins),
		gin.CustomRecovery(func(c *gin.Context, rec any) {
			a.Kernel.Logger.Error("panic recovered",
				zap.Any("panic", rec),
				zap.Stack("stack"),
				zap.String("method", c.Request.Method),
				zap.String("path", c.Request.URL.Path),
			)
			if !c.Writer.Written() {
				httpx.Fail(c, httpx.InternalKey("appkit.internal_error", nil))
			}
			c.Abort()
		}),
		func(c *gin.Context) {
			c.Request = c.Request.WithContext(tenant.WithRunner(c.Request.Context(), a.Kernel.Ext.TenantRunner.Get()))
			c.Next()
		},
	)

	// 运维探针与指标
	a.Engine.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	a.Engine.GET("/readyz", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
		defer cancel()
		checks := make(map[string]string)
		allOK := true
		for _, item := range a.Kernel.Ext.HealthChecker.Items() {
			if err := item.Value.Check(ctx); err != nil {
				a.Kernel.Logger.Warn("readyz check failed", zap.String("check", item.Value.Name), zap.Error(err))
				checks[item.Value.Name] = "unhealthy"
				allOK = false
			} else {
				checks[item.Value.Name] = "ok"
			}
		}
		status := http.StatusOK
		if !allOK {
			status = http.StatusServiceUnavailable
		}
		c.JSON(status, gin.H{"ready": allOK, "checks": checks})
	})
	a.Engine.GET("/metrics", func(c *gin.Context) {
		text := a.Kernel.Metrics.Render(a.Kernel.DB.AllStats())
		c.Data(http.StatusOK, "text/plain; version=0.0.4; charset=utf-8", []byte(text))
	})

	publicAPI := a.Engine.Group("/api/v1")
	publicAPI.Use(a.Kernel.Ext.DBScope.Get().WrapMiddleware())
	// 前端模块能力发现端点（公开，登录前即可获取已注册模块与公开配置如登录模式）
	publicAPI.GET("/system/capabilities", func(c *gin.Context) {
		extra := make(map[string]any)
		for _, item := range a.Kernel.Ext.Capability.Items() {
			if m := item.Value(); m != nil {
				extra[item.Owner] = m
			}
		}
		httpx.OK(c, gin.H{
			"modules": a.Kernel.RegisteredModules(),
			"config":  extra,
			"i18n": gin.H{
				"defaultLocale":    a.Kernel.I18n.DefaultLocale(),
				"supportedLocales": a.Kernel.I18n.SupportedLocales(),
			},
		})
	})

	authedAPI := a.Engine.Group("/api/v1")
	authedAPI.Use(a.Kernel.Ext.DBScope.Get().WrapMiddleware())
	authedAPI.Use(a.authMiddleware())

	// 挂载模块追加的有序中间件
	mws := append([]ext.SlotItem[ext.OrderedMiddleware](nil), a.Kernel.Ext.Middleware.Items()...)
	sort.SliceStable(mws, func(i, j int) bool { return mws[i].Value.Order < mws[j].Value.Order })
	for _, mw := range mws {
		authedAPI.Use(mw.Value.Handler)
	}

	router := &Router{
		Root:          a.Engine,
		Public:        publicAPI,
		Authed:        authedAPI,
		k:             a.Kernel,
		declaredPerms: declaredPerms,
	}
	for _, m := range a.modules {
		m.Routes(router)
	}
	if a.Kernel.Config.Server.Mode == "debug" {
		openapi.MountRoutes(a.Engine, "base-admin", "v1")
	}
}

func (a *App) authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := c.GetHeader("Authorization")
		if !strings.HasPrefix(raw, "Bearer ") {
			httpx.Fail(c, httpx.UnauthorizedKey("appkit.unauthorized"))
			c.Abort()
			return
		}
		tokenStr := strings.TrimSpace(strings.TrimPrefix(raw, "Bearer "))
		id, err := a.Kernel.JWT.ParseAccess(tokenStr)
		if err != nil {
			httpx.Fail(c, httpx.UnauthorizedKey("appkit.token_expired"))
			c.Abort()
			return
		}

		ctx := auth.IntoCtx(c.Request.Context(), id)
		ctx = log.WithFields(ctx, zap.String("uid", id.UserID.String()), zap.String("usr", id.Username))

		if a.Kernel.sessionValidator != nil {
			if err := a.Kernel.sessionValidator.ValidateSession(ctx, id); err != nil {
				httpx.Fail(c, err)
				c.Abort()
				return
			}
		}

		if a.Kernel.scopeLoader != nil {
			sc, err := a.Kernel.scopeLoader.LoadScope(ctx, id.UserID, id.DeptID, id.IsAdmin)
			if err != nil {
				httpx.Fail(c, httpx.Internal("加载用户权限失败", err))
				c.Abort()
				return
			}
			ctx = authz.IntoCtx(ctx, sc)
		}

		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}
