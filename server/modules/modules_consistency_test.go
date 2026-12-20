package modules

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"base-admin/pkg/appkit/boot"
)

var (
	uniqueIndexRe = regexp.MustCompile(`(?is)CREATE\s+UNIQUE\s+INDEX\s+(?:IF\s+NOT\s+EXISTS\s+)?("?[a-zA-Z0-9_]+"?)\s+ON\s+("?[a-zA-Z0-9_]+"?)\s*\(`)
	sqlCommentRe  = regexp.MustCompile(`(?m)--.*$`)
)

func resolveModuleSQLPath(rel string) string {
	trimmed := strings.TrimPrefix(rel, "server/modules/")
	return filepath.FromSlash(trimmed)
}

func stripSQLComments(sqlText string) string {
	return sqlCommentRe.ReplaceAllString(sqlText, "")
}

// TestAllModulesTenantSQLAndUniqueIndexes 校验全部已注册模块的多租户 SQL 契约：
// 1. schema.sql（非注释 DDL）严禁包含 tenant_id 列；
// 2. 所有 Tenant=true 表均在 sql/tenant.sql 中调用了 tenant_enable(...)；
// 3. Tenant=true 表在 schema.sql 中的全部 UNIQUE INDEX 均已在 tenant.sql 中重建为 (tenant_id, ...)。
func readModuleSQLFiles(t *testing.T, rawPath, mod string) (string, string) {
	t.Helper()
	resolved := resolveModuleSQLPath(rawPath)
	start := strings.IndexByte(resolved, '{')
	end := strings.IndexByte(resolved, '}')
	if start >= 0 && end > start {
		var buf strings.Builder
		prefix := resolved[:start]
		suffix := resolved[end+1:]
		for _, part := range strings.Split(resolved[start+1:end], ",") {
			p := prefix + strings.TrimSpace(part) + suffix
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatalf("[%s] read %s failed: %v", mod, p, err)
			}
			buf.Write(b)
			buf.WriteByte('\n')
		}
		return resolved, buf.String()
	}
	b, err := os.ReadFile(resolved)
	if err != nil {
		t.Fatalf("[%s] read %s failed: %v", mod, resolved, err)
	}
	return resolved, string(b)
}

func TestAllModulesTenantSQLAndUniqueIndexes(t *testing.T) {
	for _, m := range All() {
		decl, ok := m.(boot.SchemaDeclarer)
		if !ok {
			continue
		}
		req := decl.Schema()
		tenantTables := make(map[string]bool)
		for _, tbl := range req.Tables {
			if tbl.Tenant {
				tenantTables[strings.ToLower(tbl.Name)] = true
			}
		}
		if len(tenantTables) == 0 {
			continue
		}

		schemaPath, schemaRaw := readModuleSQLFiles(t, req.SchemaFile, req.Module)
		schemaDDL := stripSQLComments(schemaRaw)
		if strings.Contains(strings.ToLower(schemaDDL), "tenant_id") {
			t.Errorf("[%s] %s 严禁包含 tenant_id 列", req.Module, schemaPath)
		}

		tenantPath, tenantRaw := readModuleSQLFiles(t, req.TenantFile, req.Module)
		tenantSQL := stripSQLComments(tenantRaw)

		for tbl := range tenantTables {
			if !strings.Contains(tenantSQL, "tenant_enable('"+tbl+"')") {
				t.Errorf("[%s] %s 缺少 tenant_enable('%s')", req.Module, tenantPath, tbl)
			}
		}

		for _, match := range uniqueIndexRe.FindAllStringSubmatch(schemaDDL, -1) {
			idxName := strings.Trim(match[1], `"`)
			tblName := strings.ToLower(strings.Trim(match[2], `"`))
			if !tenantTables[tblName] {
				continue
			}
			dropStmt := "DROP INDEX IF EXISTS " + idxName
			if !strings.Contains(tenantSQL, dropStmt) {
				t.Errorf("[%s] %s 缺少 %s（租户表 %s 的唯一索引必须改造为租户内唯一）", req.Module, tenantPath, dropStmt, tblName)
			}
			recreateRe := regexp.MustCompile(`(?is)CREATE\s+UNIQUE\s+INDEX\s+(?:IF\s+NOT\s+EXISTS\s+)?` + regexp.QuoteMeta(idxName) + `\s+ON\s+` + regexp.QuoteMeta(tblName) + `\s*\(\s*tenant_id\b`)
			if !recreateRe.MatchString(tenantSQL) {
				t.Errorf("[%s] %s 中唯一索引 %s 未包含 tenant_id 前缀列", req.Module, tenantPath, idxName)
			}
		}
	}
}

// TestAllModulesDependencyDeclaration 校验实际模块装配清单的依赖声明一致性
// （含 platform/scm 聚合模块 DependsOn 与子域外部依赖并集的校验，不连接数据库）。
func TestAllModulesDependencyDeclaration(t *testing.T) {
	if err := boot.ValidateModules(All()); err != nil {
		t.Fatalf("模块依赖声明不一致: %v", err)
	}
}
