package tenant

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	appkitTenant "base-admin/pkg/appkit/tenant"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/callbacks"
	"gorm.io/gorm/clause"
)

// ErrNoTenantContext 未设置租户 ID 且未显式声明平台上下文时触发（失败即安全）。
var ErrNoTenantContext = errors.New("tenant: 缺少租户上下文且未声明平台上下文，拒绝访问租户表")

type platformCtxKey struct{}

func withPlatformFlag(ctx context.Context, bypass bool) context.Context {
	return context.WithValue(ctx, platformCtxKey{}, bypass)
}

func isPlatformCtx(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(platformCtxKey{}).(bool)
	return v
}

// resolveTenantID 依次从 tenant.IDFromCtx 与 auth.FromCtx(Extra["tid"]) 中提取租户 ID。
func resolveTenantID(ctx context.Context) (uuid.UUID, bool) {
	if tid, ok := appkitTenant.IDFromCtx(ctx); ok {
		return tid, true
	}
	if id, ok := auth.FromCtx(ctx); ok && id.Extra != nil {
		if raw, ok := id.Extra["tid"].(string); ok && raw != "" {
			if parsed, err := uuid.Parse(raw); err == nil && parsed != uuid.Nil {
				return parsed, true
			}
		}
	}
	return uuid.Nil, false
}

// tenantTableRegistry 缓存当前 schema 中所有包含 tenant_id 列的表名（含 core 与所有业务表）。
type tenantTableRegistry struct {
	mu     sync.RWMutex
	tables map[string]bool
}

func newTenantTableRegistry() *tenantTableRegistry {
	return &tenantTableRegistry{
		tables: make(map[string]bool),
	}
}

func (r *tenantTableRegistry) SetTables(names ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tables = make(map[string]bool, len(names))
	for _, n := range names {
		r.tables[strings.ToLower(strings.TrimSpace(n))] = true
	}
}

func (r *tenantTableRegistry) LoadFromDB(ctx context.Context, sqlDB *sql.DB) error {
	rows, err := sqlDB.QueryContext(ctx, `
		SELECT table_name
		FROM information_schema.columns
		WHERE table_schema = current_schema() AND column_name = 'tenant_id'
	`)
	if err != nil {
		return fmt.Errorf("tenant: load tenant tables from information_schema: %w", err)
	}
	defer rows.Close()

	next := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		next[strings.ToLower(strings.TrimSpace(name))] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}

	r.mu.Lock()
	r.tables = next
	r.mu.Unlock()
	return nil
}

func (r *tenantTableRegistry) Has(table string) bool {
	if table == "" {
		return false
	}
	r.mu.RLock()
	ok := r.tables[strings.ToLower(table)]
	r.mu.RUnlock()
	return ok
}

// registerTenantCallbacks 在 GORM 实例上注册 Create / Query / Update / Delete / Row 租户隔离回调。
func registerTenantCallbacks(db *gorm.DB, reg *tenantTableRegistry) {
	_ = db.Callback().Create().Before("gorm:create").Register("tenant:create", func(tx *gorm.DB) {
		onTenantCreate(tx, reg)
	})
	_ = db.Callback().Query().Before("gorm:query").Register("tenant:query", func(tx *gorm.DB) {
		onTenantFilter(tx, reg)
	})
	_ = db.Callback().Row().Before("gorm:row").Register("tenant:row", func(tx *gorm.DB) {
		onTenantFilter(tx, reg)
	})
	_ = db.Callback().Update().Before("gorm:update").Register("tenant:update", func(tx *gorm.DB) {
		onTenantFilter(tx, reg)
	})
	_ = db.Callback().Delete().Before("gorm:delete").Register("tenant:delete", func(tx *gorm.DB) {
		onTenantFilter(tx, reg)
	})
}

func onTenantCreate(tx *gorm.DB, reg *tenantTableRegistry) {
	if tx.Error != nil || tx.Statement == nil || tx.Statement.SQL.Len() > 0 {
		return
	}
	table, _ := extractBaseTable(tx.Statement)
	if !reg.Has(table) {
		return
	}
	ctx := tx.Statement.Context
	tid, hasTID := resolveTenantID(ctx)
	if !hasTID {
		if isPlatformCtx(ctx) {
			tid = PlatformTenantID
		} else {
			_ = tx.AddError(ErrNoTenantContext)
			return
		}
	}

	values := callbacks.ConvertToCreateValues(tx.Statement)
	if len(values.Values) == 0 {
		return
	}
	colIdx := -1
	for i, col := range values.Columns {
		if strings.EqualFold(col.Name, "tenant_id") {
			colIdx = i
			break
		}
	}
	if colIdx >= 0 {
		for i := range values.Values {
			values.Values[i][colIdx] = tid
		}
	} else {
		values.Columns = append(values.Columns, clause.Column{Name: "tenant_id"})
		for i := range values.Values {
			values.Values[i] = append(values.Values[i], tid)
		}
	}

	tx.Statement.AddClauseIfNotExists(clause.Insert{})
	tx.Statement.AddClause(values)
	tx.Statement.Build(tx.Statement.BuildClauses...)
}

func onTenantFilter(tx *gorm.DB, reg *tenantTableRegistry) {
	if tx.Error != nil || tx.Statement == nil || tx.Statement.SQL.Len() > 0 {
		return
	}
	targets := collectTenantTargets(tx.Statement, reg)
	if len(targets) == 0 {
		return
	}
	ctx := tx.Statement.Context
	if isPlatformCtx(ctx) {
		return
	}
	tid, hasTID := resolveTenantID(ctx)
	if !hasTID {
		_ = tx.AddError(ErrNoTenantContext)
		return
	}

	exprs := make([]clause.Expression, 0, len(targets))
	for _, qual := range targets {
		exprs = append(exprs, clause.Eq{
			Column: clause.Column{Table: qual, Name: "tenant_id"},
			Value:  tid,
		})
	}
	tx.Statement.AddClause(clause.Where{Exprs: exprs})
}

type tableRef struct {
	table string
	qual  string
}

var joinTableRe = regexp.MustCompile(`(?i)\bJOIN\s+("?[\w.]+"?)(?:\s+(?:AS\s+)?("?[A-Za-z_]\w*"?))?`)

// collectTenantTargets 提取主表及 JOIN 子句中所有属于租户表的限定名（表名或别名）。
func collectTenantTargets(stmt *gorm.Statement, reg *tenantTableRegistry) []string {
	var refs []tableRef
	if baseTable, baseQual := extractBaseTable(stmt); baseTable != "" && reg.Has(baseTable) {
		refs = append(refs, tableRef{table: baseTable, qual: baseQual})
	}
	for _, j := range stmt.Joins {
		for _, m := range joinTableRe.FindAllStringSubmatch(j.Name, -1) {
			tbl := normalizeIdent(m[1])
			if !reg.Has(tbl) {
				continue
			}
			qual := tbl
			if len(m) > 2 && m[2] != "" {
				cand := normalizeIdent(m[2])
				if !strings.EqualFold(cand, "ON") && !strings.EqualFold(cand, "USING") {
					qual = cand
				}
			}
			refs = append(refs, tableRef{table: tbl, qual: qual})
		}
	}
	if len(refs) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(refs))
	out := make([]string, 0, len(refs))
	for _, r := range refs {
		if !seen[r.qual] {
			seen[r.qual] = true
			out = append(out, r.qual)
		}
	}
	return out
}

// extractBaseTable 解析 stmt.Table / stmt.Schema.Table，返回 (真实表名, SQL 限定名/别名)。
func extractBaseTable(stmt *gorm.Statement) (table string, qual string) {
	raw := strings.TrimSpace(stmt.Table)
	if raw == "" && stmt.Schema != nil {
		raw = strings.TrimSpace(stmt.Schema.Table)
	}
	if raw == "" {
		return "", ""
	}
	fields := strings.Fields(raw)
	table = normalizeIdent(fields[0])
	qual = table
	if len(fields) == 2 {
		qual = normalizeIdent(fields[1])
	} else if len(fields) >= 3 && strings.EqualFold(fields[1], "AS") {
		qual = normalizeIdent(fields[2])
	}
	return table, qual
}

func normalizeIdent(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, `"`)
	if idx := strings.LastIndex(s, "."); idx >= 0 {
		s = strings.Trim(s[idx+1:], `"`)
	}
	return strings.ToLower(s)
}

// callbackDBScope 实现 ext.DBScope（基于 GORM 回调过滤，无需占用专用连接或 PG RLS）。
type callbackDBScope struct{}

func newCallbackDBScope() *callbackDBScope {
	return &callbackDBScope{}
}

func (s *callbackDBScope) WrapMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) { c.Next() }
}

func (s *callbackDBScope) Enter(ctx context.Context) (context.Context, func()) {
	return ctx, func() {}
}

func (s *callbackDBScope) DB(ctx context.Context, _ string, base *gorm.DB) *gorm.DB {
	return base.WithContext(ctx)
}

// callbackTenantRunner 实现 ext.TenantRunner：支持非 HTTP 场景的 Each / With / AsPlatform。
type callbackTenantRunner struct {
	db     *pgdb.Database
	logger *zap.Logger
}

func newCallbackTenantRunner(db *pgdb.Database, logger *zap.Logger) *callbackTenantRunner {
	return &callbackTenantRunner{db: db, logger: logger}
}

func (r *callbackTenantRunner) Each(ctx context.Context, fn func(tctx context.Context) error) error {
	baseCtx := r.db.IntoCtx(ctx)
	var tenants []SysTenant
	err := pgdb.DB(r.AsPlatform(baseCtx)).Select("id", "code").
		Where("status = 1 AND (expire_at IS NULL OR expire_at > now())").
		Order("created_at ASC").
		Find(&tenants).Error
	if err != nil {
		return err
	}

	var errs []error
	for _, t := range tenants {
		if runErr := r.With(baseCtx, t.ID, fn); runErr != nil {
			if r.logger != nil {
				r.logger.Error("tenant.Each execution failed",
					zap.String("tenantId", t.ID.String()),
					zap.String("tenantCode", t.Code),
					zap.Error(runErr))
			}
			errs = append(errs, fmt.Errorf("tenant %s(%s): %w", t.Code, t.ID, runErr))
		}
	}
	return errors.Join(errs...)
}

func (r *callbackTenantRunner) With(ctx context.Context, tenantID uuid.UUID, fn func(tctx context.Context) error) error {
	if tenantID == uuid.Nil {
		return ErrNoTenantContext
	}
	baseCtx := r.db.IntoCtx(ctx)
	tctx := withPlatformFlag(appkitTenant.WithID(baseCtx, tenantID), false)
	return fn(tctx)
}

func (r *callbackTenantRunner) AsPlatform(ctx context.Context) context.Context {
	return withPlatformFlag(ctx, true)
}

// PlatformTenantID 返回平台租户固定 ID（实现 ext.TenantRunner）。
func (r *callbackTenantRunner) PlatformTenantID() uuid.UUID {
	return PlatformTenantID
}

// Validate 校验租户存在、启用且未过期；平台表 sys_tenant 需在平台上下文中查询。
func (r *callbackTenantRunner) Validate(ctx context.Context, tenantID uuid.UUID) error {
	if tenantID == uuid.Nil {
		return ErrNoTenantContext
	}
	baseCtx := r.db.IntoCtx(ctx)
	var t SysTenant
	err := pgdb.DB(r.AsPlatform(baseCtx)).Where("id = ?", tenantID).First(&t).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.UnauthorizedKey("tenant.not_found")
		}
		return err
	}
	return checkTenantUsable(t.Status, t.ExpireAt)
}

// 全局缓存 Key 前缀（登录前或跨租户全局唯一，不加租户命名空间）。
var globalCachePrefixes = []string{
	"core:refresh:",
	"core:refresh_lock:",
	"core:captcha:",
	"tenant:meta:",
	"mcp:pat:",
}

// tenantCacheKeyer 实现 ext.CacheKeyer：自动为租户缓存 Key 加 t:{tid}: 前缀。
func tenantCacheKeyer(ctx context.Context, key string) string {
	for _, p := range globalCachePrefixes {
		if strings.HasPrefix(key, p) {
			return key
		}
	}
	if tid, ok := resolveTenantID(ctx); ok {
		return "t:" + tid.String() + ":" + key
	}
	return key
}
