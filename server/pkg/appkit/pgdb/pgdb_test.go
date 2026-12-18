package pgdb

import (
	"context"
	"errors"
	"strings"
	"testing"

	"base-admin/pkg/appkit/config"
	"gorm.io/gorm"
)

func TestUseAndSourceName(t *testing.T) {
	ctx := context.Background()
	if got := SourceName(ctx); got != DefaultSource {
		t.Fatalf("expected %q, got %q", DefaultSource, got)
	}
	sub := Use(ctx, "replica")
	if got := SourceName(sub); got != "replica" {
		t.Fatalf("expected replica, got %q", got)
	}
	back := Use(sub, "")
	if got := SourceName(back); got != DefaultSource {
		t.Fatalf("expected %q, got %q", DefaultSource, got)
	}
}

func TestAppendReadOnlyOption(t *testing.T) {
	urlDSN := "postgres://u:p@127.0.0.1:5432/db?sslmode=disable"
	got := appendReadOnlyOption(urlDSN)
	if !strings.Contains(got, "default_transaction_read_only=on") {
		t.Fatalf("expected read-only query param, got %q", got)
	}

	kvDSN := "host=127.0.0.1 dbname=db sslmode=disable"
	got2 := appendReadOnlyOption(kvDSN)
	if !strings.Contains(got2, "default_transaction_read_only=on") {
		t.Fatalf("expected read-only kv option, got %q", got2)
	}
}

func TestTxIsolationAcrossSources(t *testing.T) {
	mainCfg := &gorm.Config{DryRun: true}
	replicaCfg := &gorm.Config{DryRun: true}
	txCfg := &gorm.Config{DryRun: true}

	mainGorm := &gorm.DB{Config: mainCfg, Statement: &gorm.Statement{Table: "main"}}
	replicaGorm := &gorm.DB{Config: replicaCfg, Statement: &gorm.Statement{Table: "replica"}}
	mainTx := &gorm.DB{Config: txCfg, Statement: &gorm.Statement{Table: "main_tx"}}

	d := &Database{
		sources: map[string]*sourceEntry{
			DefaultSource: {name: DefaultSource, raw: mainGorm, rls: true},
			"replica":     {name: "replica", raw: replicaGorm, readOnly: true, rls: false},
		},
	}

	ctx := d.IntoCtx(context.Background())
	// 模拟 default 源处于活动事务中
	txCtx := context.WithValue(ctx, txMapCtxKey{}, map[string]*gorm.DB{
		DefaultSource: mainTx,
	})

	// 1. 访问 default 应命中 mainTx（不回退到 mainGorm）
	if got := DB(txCtx); got.Statement.Table != "main_tx" {
		t.Fatalf("expected default DB(txCtx) to reuse active default tx, got %q", got.Statement.Table)
	}

	// 2. 在 default 事务中访问 replica，绝不串用 default 的 tx
	if got := DBOf(txCtx, "replica"); got.Statement.Table != "replica" {
		t.Fatalf("expected DBOf(txCtx, replica) to resolve to replica, got %q", got.Statement.Table)
	}

	// 3. 在只读库开事务直接报 ErrReadOnly
	txMgr := NewTxManager(d, nil)
	err := txMgr.InTxOf(txCtx, "replica", func(context.Context) error { return nil })
	if !errors.Is(err, ErrReadOnly) {
		t.Fatalf("expected ErrReadOnly on readOnly datasource, got %v", err)
	}
}

func TestConfigExtrasValidation(t *testing.T) {
	cfg := &config.Config{
		Server:   config.ServerConfig{Mode: "test"},
		Deploy:   "single",
		Database: config.DatabaseConfig{DSN: "postgres://u:p@localhost/db", Extras: map[string]config.DataSourceConfig{"default": {DSN: "x"}}},
		Auth:     config.AuthConfig{Secret: "secret"},
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error when extra datasource uses reserved name 'default'")
	}

	cfg.Database.Extras = map[string]config.DataSourceConfig{"replica": {DSN: ""}}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error when extra datasource DSN is empty")
	}

	cfg.Database.Extras = map[string]config.DataSourceConfig{"replica": {DSN: "postgres://ro@localhost/db", ReadOnly: true}}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
}
