package tenant

import (
	"reflect"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ScopedModel 所有需要多租户隔离的实体实现此接口（嵌入 pgdb.TenantModel 即自动实现）。
type ScopedModel interface {
	TenantScoped() bool
}

// GormPlugin GORM Fail-Closed 租户隔离插件：
// - Create 时自动注入 tenant_id，且拒绝跨租户写入
// - Query / Update / Delete / Row 时自动注入 WHERE tenant_id = ?
// - 若操作 ScopedModel 表但 ctx 既无 TenantInfo 又未显式 WithoutScope，直接报错中止 SQL
type GormPlugin struct {
	Enabled bool
}

func NewGormPlugin(mode IsolationMode) *GormPlugin {
	return &GormPlugin{Enabled: mode != ModeDisabled}
}

func (p *GormPlugin) Name() string { return "appkit:tenant_isolation" }

func (p *GormPlugin) Initialize(db *gorm.DB) error {
	if !p.Enabled {
		return nil
	}
	if err := db.Callback().Create().Before("gorm:create").Register("appkit:tenant_create", p.onCreate); err != nil {
		return err
	}
	if err := db.Callback().Query().Before("gorm:query").Register("appkit:tenant_query", p.onFilter); err != nil {
		return err
	}
	if err := db.Callback().Update().Before("gorm:update").Register("appkit:tenant_update", p.onFilter); err != nil {
		return err
	}
	if err := db.Callback().Delete().Before("gorm:delete").Register("appkit:tenant_delete", p.onFilter); err != nil {
		return err
	}
	if err := db.Callback().Row().Before("gorm:row").Register("appkit:tenant_row", p.onFilter); err != nil {
		return err
	}
	return nil
}

func isScopedStatement(stmt *gorm.Statement) bool {
	if stmt == nil || stmt.Schema == nil {
		return false
	}
	if stmt.Model != nil {
		if sm, ok := stmt.Model.(ScopedModel); ok {
			return sm.TenantScoped()
		}
	}
	// 检查 Schema 中是否存在 tenant_id 字段且对应模型类型实现 ScopedModel
	modelType := stmt.Schema.ModelType
	if modelType != nil {
		zeroPtr := reflect.New(modelType).Interface()
		if sm, ok := zeroPtr.(ScopedModel); ok {
			return sm.TenantScoped()
		}
	}
	return false
}

func (p *GormPlugin) onCreate(db *gorm.DB) {
	if db.Error != nil || !isScopedStatement(db.Statement) {
		return
	}
	ctx := db.Statement.Context
	if IsScopeBypassed(ctx) {
		return
	}
	tid, err := MustTenantID(ctx)
	if err != nil {
		_ = db.AddError(err)
		return
	}
	rv := db.Statement.ReflectValue
	switch rv.Kind() {
	case reflect.Slice, reflect.Array:
		for i := 0; i < rv.Len(); i++ {
			if err := setOrVerifyTenantID(rv.Index(i), tid); err != nil {
				_ = db.AddError(err)
				return
			}
		}
	case reflect.Struct:
		if err := setOrVerifyTenantID(rv, tid); err != nil {
			_ = db.AddError(err)
			return
		}
	}
}

func setOrVerifyTenantID(rv reflect.Value, tid uuid.UUID) error {
	elem := rv
	for elem.Kind() == reflect.Ptr {
		elem = elem.Elem()
	}
	if elem.Kind() != reflect.Struct {
		return nil
	}
	f := elem.FieldByName("TenantID")
	if !f.IsValid() || !f.CanSet() {
		return nil
	}
	if cur, ok := f.Interface().(uuid.UUID); ok {
		if cur != uuid.Nil && cur != tid {
			return ErrTenantMismatch
		}
		f.Set(reflect.ValueOf(tid))
	}
	return nil
}

func (p *GormPlugin) onFilter(db *gorm.DB) {
	if db.Error != nil || !isScopedStatement(db.Statement) {
		return
	}
	ctx := db.Statement.Context
	if IsScopeBypassed(ctx) {
		return
	}
	tid, err := MustTenantID(ctx)
	if err != nil {
		_ = db.AddError(err)
		return
	}
	table := db.Statement.Table
	col := clause.Column{Table: table, Name: "tenant_id"}
	db.Statement.AddClause(clause.Where{
		Exprs: []clause.Expression{
			clause.Eq{Column: col, Value: tid},
		},
	})
}
