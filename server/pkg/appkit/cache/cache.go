package cache

import (
	"context"
	"errors"
	"strings"
	"time"

	"base-admin/pkg/appkit/config"
	"base-admin/pkg/appkit/ext"
)

var ErrNotFound = errors.New("cache: key not found")

// Store KV 缓存接口。
type Store interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key string, val string, ttl time.Duration) error
	Del(ctx context.Context, keys ...string) error
	Incr(ctx context.Context, key string, ttl time.Duration) (int64, error)
	Keys(ctx context.Context, prefix string) ([]string, error)
	Ping(ctx context.Context) error
	Close() error
}

// Locker 分布式锁接口。
type Locker interface {
	TryLock(ctx context.Context, key string, ttl time.Duration) (unlock func(), ok bool, err error)
}

// PubSub 缓存失效广播接口。
type PubSub interface {
	Publish(ctx context.Context, channel, message string) error
	Subscribe(ctx context.Context, channel string, fn func(message string)) (cancel func(), err error)
}

// Client 组合 Store / Locker / PubSub，并自动通过 CacheKeyer 扩展点添加命名空间前缀。
type Client struct {
	Store
	Locker
	PubSub
	Mode   string // memory | redis
	keyer  *ext.SingleSlot[ext.CacheKeyer]
}

// New 根据 Redis 配置自动选择 memory 或 redis 实现。
func New(cfg config.RedisConfig, keyer *ext.SingleSlot[ext.CacheKeyer]) (*Client, error) {
	if strings.TrimSpace(cfg.Addr) == "" {
		mem := newMemoryBackend()
		return &Client{
			Store:  &prefixedStore{inner: mem, keyer: keyer},
			Locker: &prefixedLocker{inner: mem, keyer: keyer},
			PubSub: mem,
			Mode:   "memory",
			keyer:  keyer,
		}, nil
	}
	rdb, err := newRedisBackend(cfg)
	if err != nil {
		return nil, err
	}
	return &Client{
		Store:  &prefixedStore{inner: rdb, keyer: keyer},
		Locker: &prefixedLocker{inner: rdb, keyer: keyer},
		PubSub: rdb,
		Mode:   "redis",
		keyer:  keyer,
	}, nil
}

type prefixedStore struct {
	inner Store
	keyer *ext.SingleSlot[ext.CacheKeyer]
}

func (p *prefixedStore) wrap(ctx context.Context, key string) string {
	if p.keyer == nil {
		return key
	}
	return p.keyer.Get()(ctx, key)
}

func (p *prefixedStore) Get(ctx context.Context, key string) (string, error) {
	return p.inner.Get(ctx, p.wrap(ctx, key))
}

func (p *prefixedStore) Set(ctx context.Context, key, val string, ttl time.Duration) error {
	return p.inner.Set(ctx, p.wrap(ctx, key), val, ttl)
}

func (p *prefixedStore) Del(ctx context.Context, keys ...string) error {
	wrapped := make([]string, len(keys))
	for i, k := range keys {
		wrapped[i] = p.wrap(ctx, k)
	}
	return p.inner.Del(ctx, wrapped...)
}

func (p *prefixedStore) Incr(ctx context.Context, key string, ttl time.Duration) (int64, error) {
	return p.inner.Incr(ctx, p.wrap(ctx, key), ttl)
}

func (p *prefixedStore) Keys(ctx context.Context, prefix string) ([]string, error) {
	wp := p.wrap(ctx, prefix)
	keys, err := p.inner.Keys(ctx, wp)
	if err != nil {
		return nil, err
	}
	// 去除命名空间前缀，返回业务视角 Key
	ns := strings.TrimSuffix(wp, prefix)
	if ns == "" {
		return keys, nil
	}
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, strings.TrimPrefix(k, ns))
	}
	return out, nil
}

func (p *prefixedStore) Ping(ctx context.Context) error { return p.inner.Ping(ctx) }
func (p *prefixedStore) Close() error                   { return p.inner.Close() }

type prefixedLocker struct {
	inner Locker
	keyer *ext.SingleSlot[ext.CacheKeyer]
}

func (p *prefixedLocker) TryLock(ctx context.Context, key string, ttl time.Duration) (func(), bool, error) {
	if p.keyer != nil {
		key = p.keyer.Get()(ctx, key)
	}
	return p.inner.TryLock(ctx, key, ttl)
}
