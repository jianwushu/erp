package pgdb

import (
	"context"
	"errors"

	"github.com/erp-base/appkit/tenant"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

type (
	txCtxKey          struct{}
	afterCommitCtxKey struct{}
)

type afterCommitQueue struct {
	fns []func(ctx context.Context)
}

var (
	ErrDuplicateKey = errors.New("duplicate unique key")
	ErrDeadlock     = errors.New("database deadlock detected")
	ErrNotFound     = errors.New("record not found")
)

// TxManager 统一多租户数据库访问与跨模块透明事务传播器。
type TxManager struct {
	mgr *tenant.DBManager
}

func NewTxManager(mgr *tenant.DBManager) *TxManager {
	return &TxManager{mgr: mgr}
}

func (t *TxManager) PlatformDB(ctx context.Context) *gorm.DB {
	return t.mgr.PlatformDB(ctx)
}

// WriteDB 获取当前租户写库；若 ctx 已在 InTx 事务中则自动复用同一事务。
func (t *TxManager) WriteDB(ctx context.Context) (*gorm.DB, error) {
	if tx, ok := ctx.Value(txCtxKey{}).(*gorm.DB); ok && tx != nil {
		return tx.WithContext(ctx), nil
	}
	return t.mgr.TenantDB(ctx)
}

// ReadDB 获取当前租户读库（事务中自动复用写事务保障读写一致）。
func (t *TxManager) ReadDB(ctx context.Context) (*gorm.DB, error) {
	return t.WriteDB(ctx)
}

// InTx 开启或加入当前租户库事务；事务成功提交后自动执行注册的 AfterCommit 钩子。
func (t *TxManager) InTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	// 已在外层事务中则直接复用（避免嵌套开新连接）
	if _, ok := ctx.Value(txCtxKey{}).(*gorm.DB); ok {
		return fn(ctx)
	}
	if info, ok := tenant.FromContext(ctx); ok && info.Status == "migrating" {
		return tenant.ErrTenantReadOnly
	}
	db, err := t.mgr.TenantDB(ctx)
	if err != nil {
		return err
	}
	q := &afterCommitQueue{}
	err = db.Transaction(func(tx *gorm.DB) error {
		txCtx := context.WithValue(ctx, txCtxKey{}, tx)
		txCtx = context.WithValue(txCtx, afterCommitCtxKey{}, q)
		return fn(txCtx)
	})
	if err != nil {
		return TranslateError(err)
	}
	// 事务已提交，触发所有 AfterCommit 回调（如发布领域事件）
	for _, hook := range q.fns {
		hook(ctx)
	}
	return nil
}

// OnAfterCommit 注册事务提交后的回调；若当前不在事务中则立即执行。
func OnAfterCommit(ctx context.Context, fn func(ctx context.Context)) {
	if q, ok := ctx.Value(afterCommitCtxKey{}).(*afterCommitQueue); ok && q != nil {
		q.fns = append(q.fns, fn)
		return
	}
	fn(ctx)
}

// TranslateError 将 PostgreSQL 18 原生错误码翻译为标准领域错误。
func TranslateError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return ErrDuplicateKey
		case "40P01":
			return ErrDeadlock
		}
	}
	return err
}
