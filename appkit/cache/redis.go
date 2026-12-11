package cache

import (
	"context"
	"fmt"
	"time"

	"github.com/erp-base/appkit/config"
	"github.com/erp-base/appkit/tenant"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// Client 租户命名空间隔离的 Redis 封装；若未配置 Redis 地址则安全降级为 nil（允许本地无 Redis 运行）。
type Client struct {
	rdb    *redis.Client
	prefix string
}

func New(cfg config.RedisConfig) *Client {
	prefix := cfg.KeyPrefix
	if prefix == "" {
		prefix = "erp"
	}
	if cfg.Addr == "" {
		return &Client{prefix: prefix}
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.Addr,
		Password: cfg.Password,
		DB:       cfg.DB,
	})
	return &Client{rdb: rdb, prefix: prefix}
}

func (c *Client) Enabled() bool { return c != nil && c.rdb != nil }

func (c *Client) Raw() *redis.Client { return c.rdb }

// Key 构造带租户隔离前缀的 Key：{prefix}:t:{tenantID}:{module}:{key}
func (c *Client) Key(ctx context.Context, module, key string) string {
	tid := "global"
	if id, err := tenant.MustTenantID(ctx); err == nil && id != uuid.Nil {
		tid = id.String()
	}
	return fmt.Sprintf("%s:t:%s:%s:%s", c.prefix, tid, module, key)
}

func (c *Client) Get(ctx context.Context, module, key string) (string, error) {
	if !c.Enabled() {
		return "", redis.Nil
	}
	return c.rdb.Get(ctx, c.Key(ctx, module, key)).Result()
}

func (c *Client) Set(ctx context.Context, module, key string, val any, ttl time.Duration) error {
	if !c.Enabled() {
		return nil
	}
	return c.rdb.Set(ctx, c.Key(ctx, module, key), val, ttl).Err()
}

func (c *Client) Del(ctx context.Context, module, key string) error {
	if !c.Enabled() {
		return nil
	}
	return c.rdb.Del(ctx, c.Key(ctx, module, key)).Err()
}

func (c *Client) IncrWithTTL(ctx context.Context, module, key string, ttl time.Duration) (int64, error) {
	if !c.Enabled() {
		return 0, fmt.Errorf("redis disabled")
	}
	fullKey := c.Key(ctx, module, key)
	val, err := c.rdb.Incr(ctx, fullKey).Result()
	if err != nil {
		return 0, err
	}
	if val == 1 && ttl > 0 {
		_ = c.rdb.Expire(ctx, fullKey, ttl).Err()
	}
	return val, nil
}

func (c *Client) Close() error {
	if c.Enabled() {
		return c.rdb.Close()
	}
	return nil
}
