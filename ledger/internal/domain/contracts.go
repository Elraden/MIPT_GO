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
	Version(ctx context.Context) (int64, error)
	ListCategories(ctx context.Context, from, to time.Time) ([]string, error)
	SumByCategory(ctx context.Context, category string, from, to time.Time) (float64, error)
}

type ListCache[T any] interface {
	Get(ctx context.Context, key string) ([]T, bool, error)
	Set(ctx context.Context, key string, items []T, ttl time.Duration) error
}

type ReportCache = ListCache[ReportSummaryItem]

type BudgetCache interface {
	ListCache[Budget]
	Delete(ctx context.Context, key string) error
}
