package service

import (
	"context"
	"fmt"
	"ledger/internal/domain"
	"log"
	"time"
)

func (s *LedgerService) GetReportSummary(
	ctx context.Context,
	from time.Time,
	to time.Time,
) ([]domain.ReportSummaryItem, error) {
	key := fmt.Sprintf(
		"report:summary:%s:%s",
		from.Format("2006-01-02"),
		to.Format("2006-01-02"),
	)

	cached, found, err := s.cache.Get(ctx, key)
	if err != nil {
		log.Printf("cache read error: %v", err)
	}
	if err == nil && found {
		log.Println("report cache hit")
		return cached, nil
	}

	if err == nil && !found {
		log.Println("report cache miss")
	}

	result, err := s.reports.GetSummary(ctx, from, to)
	if err != nil {
		return nil, err
	}

	const reportCacheTTL = 30 * time.Second

	err = s.cache.Set(ctx, key, result, reportCacheTTL)
	if err != nil {
		log.Printf("cache write error: %v", err)
	}

	return result, nil
}
