package cache

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"
)

type memItem struct {
	val      string
	expireAt time.Time // zero 表示永不过期
}

type memLock struct {
	token    string
	expireAt time.Time
}

type memoryBackend struct {
	mu      sync.RWMutex
	items   map[string]memItem
	locks   map[string]memLock
	lockSeq uint64

	subMu sync.RWMutex
	subs  map[string]map[int]func(string)
	subID int

	stopCh chan struct{}
}

func newMemoryBackend() *memoryBackend {
	m := &memoryBackend{
		items:  make(map[string]memItem),
		locks:  make(map[string]memLock),
		subs:   make(map[string]map[int]func(string)),
		stopCh: make(chan struct{}),
	}
	go m.gcLoop()
	return m
}

func (m *memoryBackend) gcLoop() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-m.stopCh:
			return
		case now := <-ticker.C:
			m.mu.Lock()
			for k, it := range m.items {
				if !it.expireAt.IsZero() && now.After(it.expireAt) {
					delete(m.items, k)
				}
			}
			for k, lk := range m.locks {
				if now.After(lk.expireAt) {
					delete(m.locks, k)
				}
			}
			m.mu.Unlock()
		}
	}
}

func (m *memoryBackend) Get(_ context.Context, key string) (string, error) {
	m.mu.RLock()
	it, ok := m.items[key]
	m.mu.RUnlock()
	if !ok {
		return "", ErrNotFound
	}
	now := time.Now()
	if !it.expireAt.IsZero() && now.After(it.expireAt) {
		m.mu.Lock()
		if cur, exists := m.items[key]; exists && !cur.expireAt.IsZero() && now.After(cur.expireAt) {
			delete(m.items, key)
		}
		m.mu.Unlock()
		return "", ErrNotFound
	}
	return it.val, nil
}

func (m *memoryBackend) Set(_ context.Context, key, val string, ttl time.Duration) error {
	var exp time.Time
	if ttl > 0 {
		exp = time.Now().Add(ttl)
	}
	m.mu.Lock()
	m.items[key] = memItem{val: val, expireAt: exp}
	m.mu.Unlock()
	return nil
}

func (m *memoryBackend) Del(_ context.Context, keys ...string) error {
	m.mu.Lock()
	for _, k := range keys {
		delete(m.items, k)
	}
	m.mu.Unlock()
	return nil
}

func (m *memoryBackend) Incr(_ context.Context, key string, ttl time.Duration) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	var n int64
	var exp time.Time
	if it, ok := m.items[key]; ok && (it.expireAt.IsZero() || now.Before(it.expireAt)) {
		n, _ = strconv.ParseInt(it.val, 10, 64)
		exp = it.expireAt
		n++
	} else {
		// 与 Redis 实现保持一致：仅首次创建（或过期重建）时设置 TTL。
		n = 1
		if ttl > 0 {
			exp = now.Add(ttl)
		}
	}
	m.items[key] = memItem{val: strconv.FormatInt(n, 10), expireAt: exp}
	return n, nil
}

func (m *memoryBackend) Keys(_ context.Context, prefix string) ([]string, error) {
	now := time.Now()
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []string
	for k, it := range m.items {
		if !it.expireAt.IsZero() && now.After(it.expireAt) {
			continue
		}
		if strings.HasPrefix(k, prefix) {
			out = append(out, k)
		}
	}
	return out, nil
}

func (m *memoryBackend) TryLock(_ context.Context, key string, ttl time.Duration) (func(), bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	if lk, ok := m.locks[key]; ok && now.Before(lk.expireAt) {
		return nil, false, nil
	}
	m.lockSeq++
	tok := strconv.FormatUint(m.lockSeq, 10)
	m.locks[key] = memLock{token: tok, expireAt: now.Add(ttl)}
	return func() {
		m.mu.Lock()
		if cur, ok := m.locks[key]; ok && cur.token == tok {
			delete(m.locks, key)
		}
		m.mu.Unlock()
	}, true, nil
}

func (m *memoryBackend) Publish(_ context.Context, channel, message string) error {
	m.subMu.RLock()
	cbs := make([]func(string), 0, len(m.subs[channel]))
	for _, fn := range m.subs[channel] {
		cbs = append(cbs, fn)
	}
	m.subMu.RUnlock()
	for _, fn := range cbs {
		func() {
			defer func() { _ = recover() }()
			fn(message)
		}()
	}
	return nil
}

func (m *memoryBackend) Subscribe(_ context.Context, channel string, fn func(string)) (func(), error) {
	m.subMu.Lock()
	m.subID++
	id := m.subID
	if m.subs[channel] == nil {
		m.subs[channel] = make(map[int]func(string))
	}
	m.subs[channel][id] = fn
	m.subMu.Unlock()
	return func() {
		m.subMu.Lock()
		delete(m.subs[channel], id)
		m.subMu.Unlock()
	}, nil
}

func (m *memoryBackend) Ping(_ context.Context) error { return nil }

func (m *memoryBackend) Close() error {
	select {
	case <-m.stopCh:
	default:
		close(m.stopCh)
	}
	return nil
}
