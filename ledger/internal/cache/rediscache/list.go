package rediscache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const operationTimeout = 100 * time.Millisecond

type ListCache[T any] struct {
	client *redis.Client
}

func NewListCache[T any](client *redis.Client) *ListCache[T] {
	return &ListCache[T]{client: client}
}

func (c *ListCache[T]) Get(
	ctx context.Context,
	key string,
) ([]T, bool, error) {

	cacheCtx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()

	cached, err := c.client.Get(cacheCtx, key).Bytes()

	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, fmt.Errorf("failed to read cache: %w", err)
	}

	var result []T

	if err := json.Unmarshal(cached, &result); err != nil {
		return nil, false, fmt.Errorf("failed to decode cached list: %w", err)
	}

	return result, true, nil
}

func (c *ListCache[T]) Set(
	ctx context.Context,
	key string,
	items []T,
	ttl time.Duration,
) error {

	data, err := json.Marshal(items)
	if err != nil {
		return fmt.Errorf("failed to encode list: %w", err)
	}

	cacheCtx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()

	if err := c.client.Set(
		cacheCtx,
		key,
		data,
		ttl,
	).Err(); err != nil {
		return fmt.Errorf("failed to write cache: %w", err)
	}

	return nil
}

func (c *ListCache[T]) Delete(ctx context.Context, key string) error {
	return c.client.Del(ctx, key).Err()
}
