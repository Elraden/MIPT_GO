package service

import (
	"context"
	"fmt"
	"ledger/internal/domain"
	"ledger/internal/metrics"
	"log"
	"sync"
	"time"
)

func (s *LedgerService) GetReportSummary(
	ctx context.Context,
	from time.Time,
	to time.Time,
) ([]domain.ReportSummaryItem, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	version, err := s.reports.Version(ctx)
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf(
		"report:summary:%d:%d:%s:%s", domain.Owner(ctx), version,
		from.Format("2006-01-02"),
		to.Format("2006-01-02"),
	)

	start := time.Now()
	cached, found, err := s.cache.Get(ctx, key)

	metrics.ObserveCacheDuration("reports", "get", time.Since(start))

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	metrics.RecordCacheRead("reports", found, err)

	if err != nil {
		log.Printf("cache read error: %v", err)
	} else if found {
		log.Println("report cache hit")
		return cached, nil
	} else {
		log.Println("report cache miss")
	}

	result, err := s.calculateSummary(ctx, from, to)
	if ctx.Err() != nil {
		log.Printf("report calculation cancelled: %v", ctx.Err())
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}

	const reportCacheTTL = 30 * time.Second

	start = time.Now()

	err = s.cache.Set(ctx, key, result, reportCacheTTL)

	metrics.ObserveCacheDuration("reports", "set", time.Since(start))

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		log.Printf("cache write error: %v", err)
	}

	return result, nil
}

func (s *LedgerService) calculateSummary(
	ctx context.Context,
	from, to time.Time,
) ([]domain.ReportSummaryItem, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	var heartbeat sync.WaitGroup
	heartbeat.Go(func() { reportHeartbeat(ctx) })
	defer func() {
		cancel(nil)
		heartbeat.Wait()
	}()

	categories, err := s.reports.ListCategories(ctx, from, to)
	if err != nil {
		return nil, err
	}

	items := make([]domain.ReportSummaryItem, len(categories))
	var workers sync.WaitGroup
	for i, category := range categories {
		if ctx.Err() != nil {
			break
		}
		workers.Go(func() {
			if ctx.Err() != nil {
				return
			}
			total, err := s.reports.SumByCategory(ctx, category, from, to)
			if err != nil {
				cancel(err)
				return
			}
			items[i] = domain.ReportSummaryItem{Category: category, Total: total}
		})
	}
	workers.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	return items, nil
}

func reportHeartbeat(ctx context.Context) {
	ticker := time.NewTicker(400 * time.Millisecond)
	defer log.Println("report heartbeat stopped")
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			log.Println("report calculation in progress")
		}
	}
}
