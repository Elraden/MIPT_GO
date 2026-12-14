package service

import (
	"context"
	"fmt"
	"ledger/internal/domain"
	"ledger/internal/metrics"
	"log"
	"time"
)

const budgetCacheTTL = 20 * time.Second

func budgetKey(ctx context.Context, version int64) string {
	return fmt.Sprintf("budgets:all:%d:%d", domain.Owner(ctx), version)
}

func (s *LedgerService) SetBudget(ctx context.Context, budget domain.Budget) error {
	if err := budget.Validate(); err != nil {
		return err
	}

	upsert := func(budgets domain.BudgetRepository, _ domain.TransactionRepository) error {
		return budgets.Upsert(ctx, budget)
	}
	return s.writer.WithCategory(ctx, budget.Category, upsert)
}

func (s *LedgerService) ListBudgets(ctx context.Context) ([]domain.Budget, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.budgetCache == nil {
		return s.budgets.List(ctx)
	}

	version, err := s.budgets.Version(ctx)
	if err != nil {
		return nil, err
	}

	key := budgetKey(ctx, version)

	start := time.Now()

	cached, found, err := s.budgetCache.Get(ctx, key)

	metrics.ObserveCacheDuration("budgets", "get", time.Since(start))

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	metrics.RecordCacheRead("budgets", found, err)

	if err != nil {
		log.Printf("budgets cache read error: %v", err)
	} else if found {
		log.Println("budgets cache hit")
		return cached, nil
	} else {
		log.Println("budgets cache miss")
	}

	items, err := s.budgets.List(ctx)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	start = time.Now()

	err = s.budgetCache.Set(ctx, key, items, budgetCacheTTL)

	metrics.ObserveCacheDuration("budgets", "set", time.Since(start))

	if err != nil {
		log.Printf("budgets cache write error: %v", err)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return items, nil
}
