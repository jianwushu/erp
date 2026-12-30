package schema

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// TableSpec 声明一张表及其必需列，并标注所属数据源与是否为租户隔离表。
type TableSpec struct {
	Source  string // 空表示主库 "default"
	Name    string
	Columns []string
	Tenant  bool // true 表示注册 tenant 模块时必须具备 tenant_id 列（由 tenant.sql 补齐）
}

// Requirement 由模块通过 SchemaDeclarer 接口声明，供启动只读自检使用。
type Requirement struct {
	Module     string
	Tables     []TableSpec
	SchemaFile string
	SeedFile   string
	TenantFile string
}

// CheckReport 汇总启动自检结果。
type CheckReport struct {
	Issues []string
}

func (r *CheckReport) OK() bool { return len(r.Issues) == 0 }

func (r *CheckReport) Add(format string, args ...any) {
	r.Issues = append(r.Issues, fmt.Sprintf(format, args...))
}

func (r *CheckReport) Error() error {
	if r.OK() {
		return nil
	}
	return fmt.Errorf("启动自检未通过（共 %d 项）：\n  - %s", len(r.Issues), strings.Join(r.Issues, "\n  - "))
}

// DBResolver 按数据源名返回对应的 *sql.DB。
type DBResolver func(source string) (*sql.DB, bool)

// Checker 执行只读数据库自检（绝不执行任何写库/建表操作）。
type Checker struct {
	resolve       DBResolver
	tenantEnabled bool
}

func NewChecker(resolve DBResolver, tenantEnabled bool) *Checker {
	return &Checker{resolve: resolve, tenantEnabled: tenantEnabled}
}

// Check 执行全部自检：表与列、权限码、租户 tenant_id 一致性。
func (c *Checker) Check(ctx context.Context, reqs []Requirement, permsByModule map[string][]string) *CheckReport {
	report := &CheckReport{}
	defaultDB, ok := c.resolve("default")
	if !ok || defaultDB == nil {
		report.Add("[appkit] 默认主数据源 default 不可用")
		return report
	}

	type tableKey struct{ source, name string }
	existingTables := make(map[tableKey]map[string]bool)

	type sourceMeta struct {
		tables map[string]map[string]bool
		err    error
	}
	sourceCache := make(map[string]*sourceMeta)

	// 1. 按数据源批量加载表元信息并检查所有模块声明的表与列（支持多数据源）
	for _, req := range reqs {
		for _, tbl := range req.Tables {
			src := tbl.Source
			if src == "" {
				src = "default"
			}
			db, exists := c.resolve(src)
			if !exists || db == nil {
				report.Add("[%s] 表 %s 依赖的数据源 %q 未在 database.extras 中配置", req.Module, tbl.Name, src)
				continue
			}
			meta, cached := sourceCache[src]
			if !cached {
				tables, err := loadSchemaTables(ctx, db)
				meta = &sourceMeta{tables: tables, err: err}
				sourceCache[src] = meta
				if err != nil {
					report.Add("[%s] 查询数据源 %q 元信息失败: %v", req.Module, src, err)
				}
			}
			if meta.err != nil {
				continue
			}
			cols := meta.tables[tbl.Name]
			if len(cols) == 0 {
				report.Add("[%s] 数据源 %q 缺少表 %s，请人工执行 %s", req.Module, src, tbl.Name, req.SchemaFile)
				continue
			}
			existingTables[tableKey{source: src, name: tbl.Name}] = cols
			for _, col := range tbl.Columns {
				if !cols[col] {
					report.Add("[%s] 数据源 %q 表 %s 缺少列 %s，请核对并执行 %s", req.Module, src, tbl.Name, col, req.SchemaFile)
				}
			}
		}
	}

	// 2. 检查租户一致性（tenant_id 列）
	for _, req := range reqs {
		for _, tbl := range req.Tables {
			src := tbl.Source
			if src == "" {
				src = "default"
			}
			cols, exists := existingTables[tableKey{source: src, name: tbl.Name}]
			if !exists {
				continue
			}
			if c.tenantEnabled && tbl.Tenant {
				if !cols["tenant_id"] {
					hint := req.TenantFile
					if hint == "" {
						hint = fmt.Sprintf("server/modules/%s/sql/tenant.sql", req.Module)
					}
					report.Add("[%s] 已注册 tenant 模块，但表 %s 缺少 tenant_id 列，请人工执行 %s", req.Module, tbl.Name, hint)
				}
			}
			if !c.tenantEnabled && src == "default" {
				if cols["tenant_id"] {
					report.Add("[%s] 未注册 tenant 模块，但表 %s 存在 tenant_id 列（代码与库结构不一致）", req.Module, tbl.Name)
				}
			}
		}
	}

	// 3. 检查权限码（sys_menu 位于主库 default）
	if _, hasMenu := existingTables[tableKey{source: "default", name: "sys_menu"}]; hasMenu {
		existingPerms, err := loadMenuPerms(ctx, defaultDB)
		if err != nil {
			report.Add("[core] 读取 sys_menu.perms 失败: %v", err)
		} else {
			seedFiles := make(map[string]string)
			for _, req := range reqs {
				seedFiles[req.Module] = req.SeedFile
			}
			for mod, perms := range permsByModule {
				var missing []string
				for _, p := range perms {
					if !existingPerms[p] {
						missing = append(missing, p)
					}
				}
				if len(missing) > 0 {
					hint := seedFiles[mod]
					if hint == "" {
						hint = fmt.Sprintf("server/modules/%s/sql/seed.sql", mod)
					}
					report.Add("[%s] sys_menu 缺少权限码 %v，请人工执行 %s", mod, missing, hint)
				}
			}
		}
	}

	return report
}

// loadSchemaTables 一次性从 pg_catalog 拉取当前 schema 下所有表及列元信息，
// 避免逐表串行查询 information_schema 造成 N 次网络往返与超时。
func loadSchemaTables(ctx context.Context, db *sql.DB) (map[string]map[string]bool, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT c.relname, a.attname
		FROM pg_catalog.pg_class c
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_catalog.pg_attribute a ON a.attrelid = c.oid
		WHERE n.nspname = current_schema()
		  AND c.relkind IN ('r', 'p', 'v', 'm', 'f')
		  AND a.attnum > 0
		  AND NOT a.attisdropped`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tables := make(map[string]map[string]bool)
	for rows.Next() {
		var tbl, col string
		if err := rows.Scan(&tbl, &col); err != nil {
			return nil, err
		}
		cols := tables[tbl]
		if cols == nil {
			cols = make(map[string]bool)
			tables[tbl] = cols
		}
		cols[col] = true
	}
	return tables, rows.Err()
}

func loadMenuPerms(ctx context.Context, db *sql.DB) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT DISTINCT perms
		FROM sys_menu
		WHERE deleted_at IS NULL AND perms IS NOT NULL AND perms <> ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]bool)
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out[p] = true
	}
	return out, rows.Err()
}
