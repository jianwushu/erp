package pgdb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/config"
	"base-admin/pkg/appkit/event"
	"base-admin/pkg/appkit/ext"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// DefaultSource 默认主数据源名称。
const DefaultSource = "default"

// ErrReadOnly 尝试向只读数据源写入时返回。
var ErrReadOnly = errors.New("pgdb: 目标数据源为只读，禁止写操作")

// NewID 生成应用侧 UUIDv7 主键。
func NewID() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New()
	}
	return id
}

// BaseModel 通用持久化基类（应用侧生成 UUIDv7 + 审计字段 + 软删除；严禁包含 tenant_id）。
type BaseModel struct {
	ID        uuid.UUID      `gorm:"type:uuid;primaryKey" json:"id"`
	CreatedBy *uuid.UUID     `gorm:"type:uuid" json:"createdBy,omitempty"`
	CreatedAt time.Time      `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedBy *uuid.UUID     `gorm:"type:uuid" json:"updatedBy,omitempty"`
	UpdatedAt time.Time      `gorm:"autoUpdateTime" json:"updatedAt"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

func (m *BaseModel) BeforeCreate(tx *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = NewID()
	}
	if id, ok := auth.FromCtx(tx.Statement.Context); ok {
		uid := id.UserID
		if m.CreatedBy == nil {
			m.CreatedBy = &uid
		}
		m.UpdatedBy = &uid
	}
	return nil
}

func (m *BaseModel) BeforeUpdate(tx *gorm.DB) error {
	if id, ok := auth.FromCtx(tx.Statement.Context); ok {
		uid := id.UserID
		m.UpdatedBy = &uid
	}
	return nil
}

type (
	dbCtxKey     struct{}
	sourceCtxKey struct{}
	txMapCtxKey  struct{}
)

type sourceEntry struct {
	name     string
	raw      *gorm.DB
	sqlDB    *sql.DB
	readOnly bool
	rls      bool
}

// Database 管理默认主库及全部静态扩展数据源（零全局变量）。
type Database struct {
	mu      sync.RWMutex
	sources map[string]*sourceEntry
	scope   *ext.SingleSlot[ext.DBScope]
}

// Open 初始化主库（default）以及 database.extras 中配置的全部静态扩展数据源（禁止 AutoMigrate）。
func Open(cfg config.DatabaseConfig, scope *ext.SingleSlot[ext.DBScope]) (*Database, error) {
	d := &Database{
		sources: make(map[string]*sourceEntry, 1+len(cfg.Extras)),
		scope:   scope,
	}

	// 1. 打开主库 default（主库始终随 tenant 模块决定是否启用 RLS）
	mainEntry, err := openSingle(DefaultSource, config.DataSourceConfig{
		DSN:             cfg.DSN,
		MaxOpenConns:    cfg.MaxOpenConns,
		MaxIdleConns:    cfg.MaxIdleConns,
		ConnMaxLifetime: cfg.ConnMaxLifetime,
		LogSQL:          cfg.LogSQL,
		ReadOnly:        false,
		RLS:             true,
	})
	if err != nil {
		return nil, err
	}
	d.sources[DefaultSource] = mainEntry

	// 2. 打开全部扩展数据源
	for name, dsCfg := range cfg.Extras {
		if dsCfg.MaxOpenConns <= 0 {
			dsCfg.MaxOpenConns = cfg.MaxOpenConns
		}
		if dsCfg.MaxIdleConns <= 0 {
			dsCfg.MaxIdleConns = cfg.MaxIdleConns
		}
		if dsCfg.ConnMaxLifetime <= 0 {
			dsCfg.ConnMaxLifetime = cfg.ConnMaxLifetime
		}
		entry, err := openSingle(name, dsCfg)
		if err != nil {
			_ = d.Close()
			return nil, err
		}
		d.sources[name] = entry
	}
	return d, nil
}

func openSingle(name string, cfg config.DataSourceConfig) (*sourceEntry, error) {
	dsn := cfg.DSN
	if cfg.ReadOnly {
		dsn = appendReadOnlyOption(dsn)
	}
	gormLog := logger.Discard
	if cfg.LogSQL {
		gormLog = logger.Default.LogMode(logger.Info)
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger:                 gormLog,
		SkipDefaultTransaction: true,
	})
	if err != nil {
		return nil, fmt.Errorf("open postgres[%s]: %w", name, err)
	}
	if cfg.ReadOnly {
		registerReadOnlyGuard(db)
	}
	registerAuditCallbacks(db)
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get sql.DB[%s]: %w", name, err)
	}
	if cfg.MaxOpenConns > 0 {
		sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	}
	if cfg.MaxIdleConns > 0 {
		sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	}
	if cfg.ConnMaxLifetime > 0 {
		sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping postgres[%s]: %w", name, err)
	}
	return &sourceEntry{
		name:     name,
		raw:      db,
		sqlDB:    sqlDB,
		readOnly: cfg.ReadOnly,
		rls:      cfg.RLS,
	}, nil
}

// appendReadOnlyOption 为只读数据源追加 PG 会话级只读参数，数据库层硬拦截写操作。
func appendReadOnlyOption(dsn string) string {
	if strings.Contains(dsn, "default_transaction_read_only") {
		return dsn
	}
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		if err == nil {
			q := u.Query()
			q.Set("default_transaction_read_only", "on")
			u.RawQuery = q.Encode()
			return u.String()
		}
	}
	return strings.TrimSpace(dsn) + " default_transaction_read_only=on"
}

// registerAuditCallbacks 为所有支持 updated_by 字段的表自动填充更新人（兼容 Updates(map) 与软删除）。
func registerAuditCallbacks(db *gorm.DB) {
	_ = db.Callback().Update().Before("gorm:update").Register("pgdb:audit_updated_by", func(tx *gorm.DB) {
		if tx.Statement == nil || tx.Statement.Schema == nil || tx.Statement.Context == nil {
			return
		}
		if tx.Statement.Schema.LookUpField("updated_by") == nil {
			return
		}
		if id, ok := auth.FromCtx(tx.Statement.Context); ok {
			tx.Statement.SetColumn("updated_by", id.UserID)
		}
	})
}

// registerReadOnlyGuard 在 GORM 层拦截对只读数据源的写操作。
func registerReadOnlyGuard(db *gorm.DB) {
	guard := func(tx *gorm.DB) {
		_ = tx.AddError(ErrReadOnly)
	}
	_ = db.Callback().Create().Before("gorm:create").Register("pgdb:readonly_create", guard)
	_ = db.Callback().Update().Before("gorm:update").Register("pgdb:readonly_update", guard)
	_ = db.Callback().Delete().Before("gorm:delete").Register("pgdb:readonly_delete", guard)
}

// IntoCtx 将 Database 注入 ctx，供 pgdb.DB(ctx) / pgdb.DBOf(ctx, name) 获取。
func (d *Database) IntoCtx(ctx context.Context) context.Context {
	return context.WithValue(ctx, dbCtxKey{}, d)
}

func (d *Database) getEntry(name string) (*sourceEntry, bool) {
	if name == "" {
		name = DefaultSource
	}
	d.mu.RLock()
	e, ok := d.sources[name]
	d.mu.RUnlock()
	return e, ok
}

func (d *Database) Raw() *gorm.DB {
	e, _ := d.getEntry(DefaultSource)
	return e.raw
}

func (d *Database) SQLDB() *sql.DB {
	e, _ := d.getEntry(DefaultSource)
	return e.sqlDB
}

func (d *Database) SQLDBOf(name string) (*sql.DB, bool) {
	e, ok := d.getEntry(name)
	if !ok {
		return nil, false
	}
	return e.sqlDB, true
}

func (d *Database) Names() []string {
	d.mu.RLock()
	names := make([]string, 0, len(d.sources))
	for k := range d.sources {
		names = append(names, k)
	}
	d.mu.RUnlock()
	sort.Strings(names)
	return names
}

// ForEachRLSSource 遍历启用了租户隔离（rls=true）的数据源，供 tenant 模块为其注册 GORM 回调。
func (d *Database) ForEachRLSSource(fn func(name string, raw *gorm.DB)) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	for name, e := range d.sources {
		if e.rls && e.raw != nil {
			fn(name, e.raw)
		}
	}
}

func (d *Database) PingOf(ctx context.Context, name string) error {
	e, ok := d.getEntry(name)
	if !ok {
		return fmt.Errorf("pgdb: unknown datasource %q", name)
	}
	return e.sqlDB.PingContext(ctx)
}

func (d *Database) AllStats() map[string]sql.DBStats {
	d.mu.RLock()
	defer d.mu.RUnlock()
	out := make(map[string]sql.DBStats, len(d.sources))
	for name, e := range d.sources {
		out[name] = e.sqlDB.Stats()
	}
	return out
}

func (d *Database) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	var firstErr error
	for _, e := range d.sources {
		if err := e.sqlDB.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Use 返回绑定指定默认数据源名称的派生 ctx；该作用域内 pgdb.DB(subCtx) 与 Tx.InTx(subCtx, ...) 均指向该数据源。
func Use(ctx context.Context, name string) context.Context {
	if strings.TrimSpace(name) == "" {
		name = DefaultSource
	}
	return context.WithValue(ctx, sourceCtxKey{}, name)
}

// SourceName 返回当前 ctx 绑定的数据源名（未指定时为 "default"）。
func SourceName(ctx context.Context) string {
	if ctx != nil {
		if s, ok := ctx.Value(sourceCtxKey{}).(string); ok && s != "" {
			return s
		}
	}
	return DefaultSource
}

// DB 访问当前上下文默认数据源（优先复用该数据源的活动事务）。
func DB(ctx context.Context) *gorm.DB {
	return DBOf(ctx, SourceName(ctx))
}

// DBOf 显式访问指定命名数据源（按数据源名隔离事务，绝不误用其他数据源的 tx）。
func DBOf(ctx context.Context, name string) *gorm.DB {
	if ctx == nil {
		panic("pgdb.DBOf: nil context")
	}
	if name == "" {
		name = DefaultSource
	}
	if txMap, ok := ctx.Value(txMapCtxKey{}).(map[string]*gorm.DB); ok {
		if tx, exists := txMap[name]; exists && tx != nil {
			return tx.WithContext(ctx)
		}
	}
	d, ok := ctx.Value(dbCtxKey{}).(*Database)
	if !ok || d == nil {
		panic("pgdb.DBOf: database not attached to context")
	}
	e, exists := d.getEntry(name)
	if !exists {
		panic(fmt.Sprintf("pgdb.DBOf: datasource %q not configured in database.extras", name))
	}
	if e.rls && d.scope != nil {
		return d.scope.Get().DB(ctx, name, e.raw)
	}
	return e.raw.WithContext(ctx)
}

// TxManager 负责单数据源内的透明事务传播与 AfterCommit 事件派发（不支持跨库分布式事务）。
type TxManager struct {
	db  *Database
	bus *event.Bus
}

func NewTxManager(db *Database, bus *event.Bus) *TxManager {
	return &TxManager{db: db, bus: bus}
}

// InTx 在当前上下文默认数据源开启事务；若同一数据源外层已在事务中则自动复用。
func (t *TxManager) InTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return t.InTxOf(ctx, SourceName(ctx), fn)
}

// InTxOf 显式在指定命名数据源开启事务，按数据源名独立传播，互不串库。
func (t *TxManager) InTxOf(ctx context.Context, name string, fn func(txCtx context.Context) error) error {
	if name == "" {
		name = DefaultSource
	}
	var existing map[string]*gorm.DB
	if m, ok := ctx.Value(txMapCtxKey{}).(map[string]*gorm.DB); ok {
		existing = m
		if _, inTx := m[name]; inTx {
			return fn(ctx)
		}
	}
	if _, ok := ctx.Value(dbCtxKey{}).(*Database); !ok {
		ctx = t.db.IntoCtx(ctx)
	}
	e, ok := t.db.getEntry(name)
	if !ok {
		return fmt.Errorf("pgdb: unknown datasource %q", name)
	}
	if e.readOnly {
		return ErrReadOnly
	}

	txCtx, collect := event.WithAfterCommit(ctx)
	err := DBOf(ctx, name).Transaction(func(tx *gorm.DB) error {
		nextMap := make(map[string]*gorm.DB, len(existing)+1)
		for k, v := range existing {
			nextMap[k] = v
		}
		nextMap[name] = tx
		innerCtx := context.WithValue(txCtx, txMapCtxKey{}, nextMap)
		return fn(innerCtx)
	})
	if err != nil {
		return err
	}
	if t.bus != nil {
		t.bus.Flush(context.WithoutCancel(ctx), collect())
	}
	return nil
}

// 错误语义识别辅助（PG 错误码）。
var (
	ErrDuplicate = errors.New("数据已存在（唯一约束冲突）")
	ErrForeign   = errors.New("关联数据约束冲突")
	ErrDeadlock  = errors.New("并发更新冲突，请重试")
	ErrNotNull   = errors.New("必填字段不能为空")
	ErrInvalid   = errors.New("数据格式无效")
)

// TranslateError 将常见 PostgreSQL 错误码翻译为语义错误。
func TranslateError(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return fmt.Errorf("%w: %s", ErrDuplicate, pgErr.ConstraintName)
		case "23503":
			return fmt.Errorf("%w: %s", ErrForeign, pgErr.ConstraintName)
		case "23502":
			return fmt.Errorf("%w: %s", ErrNotNull, pgErr.ColumnName)
		case "22P02", "22001":
			return fmt.Errorf("%w: %s", ErrInvalid, pgErr.Message)
		case "40P01", "40001":
			return ErrDeadlock
		}
	}
	return err
}
