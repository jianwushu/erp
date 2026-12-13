package cache

import (
	"context"
	"testing"
	"time"

	"base-admin/pkg/appkit/config"
	"base-admin/pkg/appkit/ext"
)

func TestMemoryCacheWithKeyer(t *testing.T) {
	keyer := ext.NewSingleSlot[ext.CacheKeyer]("CacheKeyer", func(_ context.Context, k string) string {
		return "t:demo:" + k
	})
	c, err := New(config.RedisConfig{}, keyer)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer c.Close()

	if c.Mode != "memory" {
		t.Fatalf("expected memory mode, got %s", c.Mode)
	}
	ctx := context.Background()
	if err := c.Set(ctx, "core:session:s1", "ok", time.Minute); err != nil {
		t.Fatalf("Set failed: %v", err)
	}
	val, err := c.Get(ctx, "core:session:s1")
	if err != nil || val != "ok" {
		t.Fatalf("Get mismatch: %q, %v", val, err)
	}
	keys, err := c.Keys(ctx, "core:session:")
	if err != nil || len(keys) != 1 || keys[0] != "core:session:s1" {
		t.Fatalf("Keys mismatch: %v, %v", keys, err)
	}
	unlock, ok, err := c.TryLock(ctx, "job:demo", time.Minute)
	if err != nil || !ok {
		t.Fatalf("TryLock failed: ok=%v err=%v", ok, err)
	}
	if _, ok2, _ := c.TryLock(ctx, "job:demo", time.Minute); ok2 {
		t.Fatal("expected second TryLock to fail")
	}
	unlock()
}
