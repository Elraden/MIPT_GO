package rediscache

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func newTestRedis(t *testing.T) *redis.Client {
	t.Helper()

	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	addr := os.Getenv("REDIS_TEST_ADDR")
	if addr == "" {
		t.Fatal("REDIS_TEST_ADDR is required")
	}

	client := redis.NewClient(&redis.Options{
		Addr:                  addr,
		ContextTimeoutEnabled: true,
		MaxRetries:            -1,
		DialerRetries:         1,
	})

	t.Cleanup(func() {
		client.Close()
	})

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		t.Fatalf("failed to connect to test Redis: %v", err)
	}

	return client
}

func TestRedisCacheMiss(t *testing.T) {
	client := newTestRedis(t)
	cache := NewListCache[string](client)

	key := "test:missing:" + rand.Text()

	items, found, err := cache.Get(t.Context(), key)

	if err != nil {
		t.Fatal(err)
	}

	if found {
		t.Fatal("expected cache miss")
	}

	if items != nil {
		t.Fatalf("expected nil, got %v", items)
	}
}

func TestRedisCacheSetGet(t *testing.T) {
	client := newTestRedis(t)
	cache := NewListCache[string](client)

	ctx := t.Context()
	key := "test:setget:" + rand.Text()

	expected := []string{"Еда", "Транспорт", "Развлечения"}

	err := cache.Set(ctx, key, expected, time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	items, found, err := cache.Get(ctx, key)
	if err != nil {
		t.Fatal(err)
	}

	if !found {
		t.Fatal("expected cache hit")
	}

	if !slices.Equal(items, expected) {
		t.Fatalf("expected %v, got %v", expected, items)
	}
}

func TestRedisCacheTTL(t *testing.T) {
	client := newTestRedis(t)
	cache := NewListCache[string](client)

	ctx := t.Context()
	key := "test:ttl:" + rand.Text()

	err := cache.Set(ctx, key, []string{"Еда"}, time.Second)
	if err != nil {
		t.Fatal(err)
	}

	_, found, err := cache.Get(ctx, key)
	if err != nil {
		t.Fatal(err)
	}

	if !found {
		t.Fatal("expected cache hit before expiration")
	}

	time.Sleep(1500 * time.Millisecond)

	items, found, err := cache.Get(ctx, key)
	if err != nil {
		t.Fatal(err)
	}

	if found || items != nil {
		t.Fatal("expected cache miss after expiration")
	}
}

func TestRedisCacheInvalidJSON(t *testing.T) {
	client := newTestRedis(t)
	cache := NewListCache[string](client)

	ctx := t.Context()
	key := "test:invalidjson:" + rand.Text()

	err := client.Set(ctx, key, "{invalid json", time.Minute).Err()
	if err != nil {
		t.Fatal(err)
	}

	items, found, err := cache.Get(ctx, key)

	var syntaxErr *json.SyntaxError
	if !errors.As(err, &syntaxErr) {
		t.Fatalf("expected JSON syntax error, got %v", err)
	}

	if found || items != nil {
		t.Fatal("expected no items for invalid JSON")
	}
}

func TestRedisCacheCancelledContext(t *testing.T) {
	client := newTestRedis(t)
	cache := NewListCache[string](client)

	ctx, cancel := context.WithCancel(t.Context())
	key := "test:cancelled:" + rand.Text()

	cancel()

	items, found, err := cache.Get(ctx, key)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation, got %v", err)
	}

	if found || items != nil {
		t.Fatal("expected no items after cancellation")
	}

	err = cache.Set(ctx, key, []string{"Еда"}, time.Minute)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation, got %v", err)
	}
}

func TestRedisCacheTimeout(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	client := redis.NewClient(&redis.Options{
		Addr:                  listener.Addr().String(),
		ContextTimeoutEnabled: true,
		MaxRetries:            -1,
		DialerRetries:         1,
	})
	defer client.Close()

	cache := NewListCache[string](client)

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	start := time.Now()

	_, _, err = cache.Get(ctx, "test:timeout")

	elapsed := time.Since(start)

	var netErr net.Error
	if !errors.As(err, &netErr) || !netErr.Timeout() {
		t.Fatalf("expected timeout, got %v", err)
	}

	if ctx.Err() != nil {
		t.Fatal("cache operation exhausted request timeout")
	}

	if elapsed > 500*time.Millisecond {
		t.Fatalf("cache operation took too long: %v", elapsed)
	}

	t.Logf("cache timeout after %v", elapsed)
}
