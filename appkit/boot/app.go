package boot

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/erp-base/appkit/approval"
	"github.com/erp-base/appkit/auth"
	"github.com/erp-base/appkit/authz"
	"github.com/erp-base/appkit/cache"
	"github.com/erp-base/appkit/coderule"
	"github.com/erp-base/appkit/config"
	"github.com/erp-base/appkit/event"
	"github.com/erp-base/appkit/httpx"
	"github.com/erp-base/appkit/log"
	"github.com/erp-base/appkit/pgdb"
	"github.com/erp-base/appkit/tenant"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// Module 业务模块必选契约（对齐 admin-hh 优秀装配模式）。
type Module interface {
	Name() string
	RegisterRoutes(public *gin.RouterGroup, authed *gin.RouterGroup)
}

type Dependent interface {
	DependsOn() []string
}

type OptionDepProvider interface {
	OptionDeps() []authz.OptionDep
}

type Lifecycle interface {
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
}

// App 系统底座核心容器，显式持有全部基础设施（零全局变量）。
type App struct {
	Config    config.BaseConfig
	Logger    *zap.Logger
	DBMgr     *tenant.DBManager
	Tx        *pgdb.TxManager
	Cache     *cache.Client
	JWT       *auth.JWTManager
	AuthzReg  *authz.Registry
	EventBus  *event.Bus
	CodeGen   *coderule.Generator
	Approval  approval.Gateway
	Engine    *gin.Engine
	modules   []Module

	metaResolver tenant.MetaResolver
	scopeLoader  authz.ScopeLoader
}

func NewApp(cfg config.BaseConfig) (*App, error) {
	logger := log.New(cfg.Log)
	dbMgr, err := tenant.NewDBManager(cfg, logger)
	if err != nil {
		return nil, err
	}
	txMgr := pgdb.NewTxManager(dbMgr)
	rdb := cache.New(cfg.Redis)
	jwtMgr := auth.NewJWTManager(cfg.JWT)
	authzReg := authz.NewRegistry()
	evBus := event.NewBus()
	codeGen := coderule.NewGenerator(txMgr, rdb)
	gw := approval.NewDirectGateway()

	if cfg.Server.Mode != "" {
		gin.SetMode(cfg.Server.Mode)
	}
	engine := gin.New()
	engine.Use(gin.Recovery(), httpx.CORS(), httpx.TraceAndLog(logger))

	return &App{
		Config:   cfg,
		Logger:   logger,
		DBMgr:    dbMgr,
		Tx:       txMgr,
		Cache:    rdb,
		JWT:      jwtMgr,
		AuthzReg: authzReg,
		EventBus: evBus,
		CodeGen:  codeGen,
		Approval: gw,
		Engine:   engine,
	}, nil
}

func (a *App) SetTenantMetaResolver(r tenant.MetaResolver) { a.metaResolver = r }
func (a *App) SetScopeLoader(l authz.ScopeLoader)          { a.scopeLoader = l }

func (a *App) RegisterModules(mods ...Module) {
	a.modules = append(a.modules, mods...)
}

func (a *App) Run() error {
	// 1. 收集 OptionDeps 并装配路由
	publicAPI := a.Engine.Group("/api/v1")
	publicAPI.GET("/health", func(c *gin.Context) {
		httpx.OK(c, gin.H{"status": "up", "time": time.Now().UTC()})
	})

	authedAPI := a.Engine.Group("/api/v1")
	authedAPI.Use(httpx.AuthAndTenant(a.JWT, a.metaResolver, a.scopeLoader))

	for _, m := range a.modules {
		if odp, ok := m.(OptionDepProvider); ok {
			a.AuthzReg.RegisterOptionDeps(odp.OptionDeps()...)
		}
		m.RegisterRoutes(publicAPI, authedAPI)
		a.Logger.Info("module registered", zap.String("module", m.Name()))
	}

	// 2. 正序启动模块生命周期
	ctx := context.Background()
	for _, m := range a.modules {
		if lc, ok := m.(Lifecycle); ok {
			if err := lc.Start(ctx); err != nil {
				return fmt.Errorf("start module %s: %w", m.Name(), err)
			}
		}
	}

	addr := a.Config.Server.Addr
	if addr == "" {
		addr = ":8080"
	}
	srv := &http.Server{
		Addr:         addr,
		Handler:      a.Engine,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		a.Logger.Info("server listening", zap.String("addr", addr))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		return err
	case <-quit:
		a.Logger.Info("shutting down server...")
	}

	shutCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)

	// 3. 逆序关闭模块与基础设施
	for i := len(a.modules) - 1; i >= 0; i-- {
		if lc, ok := a.modules[i].(Lifecycle); ok {
			_ = lc.Stop(shutCtx)
		}
	}
	_ = a.Cache.Close()
	a.DBMgr.Close()
	_ = a.Logger.Sync()
	return nil
}
