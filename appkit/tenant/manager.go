package tenant

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/erp-base/appkit/config"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// DatasourceResolver 由业务控制面（plat）注入，按 datasourceID 查询并解密独立库 DSN。
type DatasourceResolver func(ctx context.Context, dsID uuid.UUID) (dsn string, maxOpen, maxIdle int, err error)

// MetaResolver 由业务控制面（plat）注入，按 tenantCode 或 tenantID 解析租户元数据。
type MetaResolver interface {
	ResolveByID(ctx context.Context, tenantID uuid.UUID) (*Info, error)
	ResolveByCode(ctx context.Context, tenantCode string) (*Info, error)
}

type poolEntry struct {
	db       *gorm.DB
	lastUsed time.Time
}

// DBManager 混合多租户数据库管理器：管理平台库、共享库与独立库 LRU 动态连接池。
type DBManager struct {
	mode       IsolationMode
	platformDB *gorm.DB
	sharedDB   *gorm.DB
	resolver   DatasourceResolver
	logger     *zap.Logger
	idleTTL    time.Duration
	maxPools   int

	mu      sync.RWMutex
	pools   map[uuid.UUID]*poolEntry
	sfGroup singleflight.Group
	stopCh  chan struct{}
}

func OpenPostgres(dsn string, maxOpen, maxIdle int, mode IsolationMode, attachTenantPlugin bool) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger:                 gormlogger.Default.LogMode(gormlogger.Warn),
		SkipDefaultTransaction: true,
		PrepareStmt:            true,
	})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	if maxOpen <= 0 {
		maxOpen = 20
	}
	if maxIdle <= 0 {
		maxIdle = 5
	}
	sqlDB.SetMaxOpenConns(maxOpen)
	sqlDB.SetMaxIdleConns(maxIdle)
	sqlDB.SetConnMaxIdleTime(10 * time.Minute)
	sqlDB.SetConnMaxLifetime(60 * time.Minute)

	if attachTenantPlugin {
		if err := db.Use(NewGormPlugin(mode)); err != nil {
			return nil, err
		}
	}
	return db, nil
}

func NewDBManager(cfg config.BaseConfig, logger *zap.Logger) (*DBManager, error) {
	mode := IsolationMode(cfg.Tenant.Mode)
	if mode == "" {
		mode = ModeHybrid
	}
	platDB, err := OpenPostgres(cfg.Platform.DSN(), cfg.Platform.MaxOpenConns, cfg.Platform.MaxIdleConns, mode, false)
	if err != nil {
		return nil, fmt.Errorf("open platform db: %w", err)
	}
	sharedCfg := cfg.SharedDB
	if sharedCfg.Host == "" {
		sharedCfg = cfg.Platform
	}
	sharedDB, err := OpenPostgres(sharedCfg.DSN(), sharedCfg.MaxOpenConns, sharedCfg.MaxIdleConns, mode, true)
	if err != nil {
		return nil, fmt.Errorf("open shared db: %w", err)
	}

	idleMin := cfg.Tenant.PoolIdleMin
	if idleMin <= 0 {
		idleMin = 30
	}
	maxPools := cfg.Tenant.MaxDedicatedDB
	if maxPools <= 0 {
		maxPools = 64
	}

	mgr := &DBManager{
		mode:       mode,
		platformDB: platDB,
		sharedDB:   sharedDB,
		logger:     logger,
		idleTTL:    time.Duration(idleMin) * time.Minute,
		maxPools:   maxPools,
		pools:      make(map[uuid.UUID]*poolEntry),
		stopCh:     make(chan struct{}),
	}
	go mgr.evictLoop()
	return mgr, nil
}

func (m *DBManager) SetDatasourceResolver(fn DatasourceResolver) {
	m.resolver = fn
}

func (m *DBManager) Mode() IsolationMode { return m.mode }

// PlatformDB 返回平台控制面数据库连接（不挂租户隔离插件）。
func (m *DBManager) PlatformDB(ctx context.Context) *gorm.DB {
	return m.platformDB.WithContext(ctx)
}

// TenantDB 按 ctx 中的租户元数据路由至共享库或租户专属独立库。
func (m *DBManager) TenantDB(ctx context.Context) (*gorm.DB, error) {
	if m.mode == ModeDisabled {
		return m.sharedDB.WithContext(ctx), nil
	}
	info, ok := FromContext(ctx)
	if !ok {
		if IsScopeBypassed(ctx) {
			return m.sharedDB.WithContext(ctx), nil
		}
		return nil, ErrMissingTenant
	}
	if info.IsolationMode != ModeDedicated || info.DatasourceID == nil || *info.DatasourceID == uuid.Nil {
		return m.sharedDB.WithContext(ctx), nil
	}
	db, err := m.getDedicatedDB(ctx, *info.DatasourceID)
	if err != nil {
		return nil, err
	}
	return db.WithContext(ctx), nil
}

func (m *DBManager) getDedicatedDB(ctx context.Context, dsID uuid.UUID) (*gorm.DB, error) {
	m.mu.RLock()
	entry, ok := m.pools[dsID]
	m.mu.RUnlock()
	if ok {
		m.mu.Lock()
		entry.lastUsed = time.Now()
		m.mu.Unlock()
		return entry.db, nil
	}
	if m.resolver == nil {
		return nil, fmt.Errorf("datasource resolver not configured for dedicated ds %s", dsID)
	}
	v, err, _ := m.sfGroup.Do(dsID.String(), func() (any, error) {
		dsn, maxOpen, maxIdle, err := m.resolver(ctx, dsID)
		if err != nil {
			return nil, err
		}
		db, err := OpenPostgres(dsn, maxOpen, maxIdle, m.mode, true)
		if err != nil {
			return nil, err
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		m.pools[dsID] = &poolEntry{db: db, lastUsed: time.Now()}
		return db, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*gorm.DB), nil
}

// InvalidateDatasource 当数据源配置变更时平滑关闭并移除缓存连接池。
func (m *DBManager) InvalidateDatasource(dsID uuid.UUID) {
	m.mu.Lock()
	entry, ok := m.pools[dsID]
	if ok {
		delete(m.pools, dsID)
	}
	m.mu.Unlock()
	if ok && entry.db != nil {
		if sqlDB, err := entry.db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}
}

func (m *DBManager) evictLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			m.evictIdle()
		case <-m.stopCh:
			return
		}
	}
}

func (m *DBManager) evictIdle() {
	cutoff := time.Now().Add(-m.idleTTL)
	var expired []*gorm.DB
	m.mu.Lock()
	for id, entry := range m.pools {
		if entry.lastUsed.Before(cutoff) {
			expired = append(expired, entry.db)
			delete(m.pools, id)
		}
	}
	m.mu.Unlock()
	for _, db := range expired {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}
}

func (m *DBManager) Close() {
	close(m.stopCh)
	m.mu.Lock()
	for id, entry := range m.pools {
		if sqlDB, err := entry.db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		delete(m.pools, id)
	}
	m.mu.Unlock()
	if m.sharedDB != nil {
		if sqlDB, err := m.sharedDB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}
	if m.platformDB != nil {
		if sqlDB, err := m.platformDB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}
}
