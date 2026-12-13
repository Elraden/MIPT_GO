package rediscache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"ledger/internal/domain"
	"time"

	"github.com/redis/go-redis/v9"
)

type ReportCache struct {
	client *redis.Client
}

func NewReportCache(client *redis.Client) *ReportCache {
	return &ReportCache{
		client: client,
	}
}

var _ domain.ReportCache = (*ReportCache)(nil)

func (c *ReportCache) Get(
	ctx context.Context,
	key string,
) ([]domain.ReportSummaryItem, bool, error) {
	cached, err := c.client.Get(ctx, key).Bytes()

	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, fmt.Errorf("failed to read cache: %w", err)
	}

	var result []domain.ReportSummaryItem

	if err := json.Unmarshal(cached, &result); err != nil {
		return nil, false, fmt.Errorf("failed to decode cached report: %w", err)
	}

	return result, true, nil
}

func (c *ReportCache) Set(
	ctx context.Context,
	key string,
	items []domain.ReportSummaryItem,
	ttl time.Duration,
) error {
	data, err := json.Marshal(items)
	if err != nil {
		return fmt.Errorf("failed to encode report: %w", err)
	}
	if err := c.client.Set(
		ctx,
		key,
		data,
		ttl,
	).Err(); err != nil {
		return fmt.Errorf("failed to write cache: %w", err)
	}

	return nil
}
