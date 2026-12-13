package service

import (
	"context"
	"fmt"
	"log"
	"time"

	"ledger/internal/domain"
)

const budgetCacheTTL = 20 * time.Second

func budgetKey(ctx context.Context) string {
	return fmt.Sprintf("budgets:all:%d", domain.Owner(ctx))
}

func (s *LedgerService) SetBudget(ctx context.Context, budget domain.Budget) error {
	if err := budget.Validate(); err != nil {
		return err
	}

	upsert := func(budgets domain.BudgetRepository, _ domain.TransactionRepository) error {
		return budgets.Upsert(ctx, budget)
	}
	if err := s.writer.WithCategory(ctx, budget.Category, upsert); err != nil {
		return err
	}
	if s.budgetCache != nil {
		s.budgetRefresh.Lock()
		defer s.budgetRefresh.Unlock()
		if err := s.budgetCache.Delete(ctx, budgetKey(ctx)); err != nil {
			log.Printf("budgets cache delete error: %v", err)
		} else {
			log.Println("budgets cache invalidated")
		}
	}
	return nil
}

func (s *LedgerService) ListBudgets(ctx context.Context) ([]domain.Budget, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.budgetCache == nil {
		return s.budgets.List(ctx)
	}

	key := budgetKey(ctx)
	cached, found, err := s.budgetCache.Get(ctx, key)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		log.Printf("budgets cache read error: %v", err)
	} else if found {
		log.Println("budgets cache hit")
		return cached, nil
	} else {
		log.Println("budgets cache miss")
	}

	s.budgetRefresh.RLock()
	defer s.budgetRefresh.RUnlock()
	items, err := s.budgets.List(ctx)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := s.budgetCache.Set(ctx, key, items, budgetCacheTTL); err != nil {
		log.Printf("budgets cache write error: %v", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return items, nil
}
