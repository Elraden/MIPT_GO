package domain

import (
	"context"
	"time"
)

type Validatable interface {
	Validate() error
}

type BudgetRepository interface {
	Upsert(ctx context.Context, budget Budget) error
	GetByCategory(ctx context.Context, category string) (*Budget, error)
	List(ctx context.Context) ([]Budget, error)
}

type TransactionRepository interface {
	Add(ctx context.Context, tx Transaction) (Transaction, error)
	List(ctx context.Context) ([]Transaction, error)
	SumCentsByCategory(ctx context.Context, category string) (int64, error)
}

type CategoryWriter interface {
	WithCategory(
		ctx context.Context,
		category string,
		fn func(BudgetRepository, TransactionRepository) error,
	) error
}

type ReportRepository interface {
	GetSummary(ctx context.Context, from time.Time, to time.Time) ([]ReportSummaryItem, error)
}

type ReportCache interface {
	Get(ctx context.Context, key string) ([]ReportSummaryItem, bool, error)
	Set(ctx context.Context, key string, items []ReportSummaryItem, ttl time.Duration) error
}
