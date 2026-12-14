package service

import (
	"context"
	"ledger/internal/domain"
	"math"
	"sync"
	"time"
)

type fakeCategoryWriter struct {
	mu           sync.Mutex
	beforeWrite  func(context.Context, string) error
	budgets      domain.BudgetRepository
	transactions domain.TransactionRepository
}

func (w *fakeCategoryWriter) WithCategory(
	ctx context.Context,
	category string,
	fn func(domain.BudgetRepository, domain.TransactionRepository) error,
) error {
	if w.beforeWrite != nil {
		if err := w.beforeWrite(ctx, category); err != nil {
			return err
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return fn(w.budgets, w.transactions)
}

func newTestService(budgets domain.BudgetRepository, transactions domain.TransactionRepository) *LedgerService {
	writer := &fakeCategoryWriter{budgets: budgets, transactions: transactions}
	return NewLedgerService(budgets, transactions, writer, nil, nil, nil)
}

type fakeBudgetRepository struct {
	mu       sync.RWMutex
	budgets  map[string]domain.Budget
	versions map[int64]int64
}

func newFakeBudgetRepository() *fakeBudgetRepository {
	return &fakeBudgetRepository{
		budgets:  make(map[string]domain.Budget),
		versions: make(map[int64]int64),
	}
}

var _ domain.BudgetRepository = (*fakeBudgetRepository)(nil)
var _ domain.TransactionRepository = (*fakeTransactionRepository)(nil)

type fakeTransactionRepository struct {
	transactions []domain.Transaction
	nextID       int
}

func newFakeTransactionRepository() *fakeTransactionRepository {
	return &fakeTransactionRepository{
		transactions: make([]domain.Transaction, 0),
		nextID:       1,
	}
}

func (r *fakeBudgetRepository) Upsert(
	ctx context.Context,
	budget domain.Budget,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.budgets[budget.Category] = budget
	r.versions[domain.Owner(ctx)]++

	return nil
}

func (r *fakeBudgetRepository) GetByCategory(
	ctx context.Context,
	category string,
) (*domain.Budget, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	value, exists := r.budgets[category]
	if !exists {
		return nil, nil
	}

	return &value, nil
}

func (r *fakeBudgetRepository) List(
	ctx context.Context,
) ([]domain.Budget, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]domain.Budget, 0, len(r.budgets))
	for _, budget := range r.budgets {
		result = append(result, budget)
	}
	return result, nil
}

func (r *fakeBudgetRepository) Version(ctx context.Context) (int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.versions[domain.Owner(ctx)], nil
}

func (r *fakeTransactionRepository) Add(
	ctx context.Context,
	tx domain.Transaction,
) (domain.Transaction, error) {
	tx.ID = r.nextID
	r.nextID++
	r.transactions = append(r.transactions, tx)
	return tx, nil
}

func (r *fakeTransactionRepository) List(
	ctx context.Context,
) ([]domain.Transaction, error) {
	result := make([]domain.Transaction, len(r.transactions))
	copy(result, r.transactions)

	return result, nil
}

func (r *fakeTransactionRepository) SumCentsByCategory(
	ctx context.Context,
	category string,
) (int64, error) {

	var total int64
	for _, tx := range r.transactions {
		if tx.Category == category {
			total += int64(math.Round(tx.Amount * 100))
		}
	}

	return total, nil
}

type fakeReportRepository struct {
	items []domain.ReportSummaryItem
	err   error
	calls int
	sum   func(context.Context, string, time.Time, time.Time) (float64, error)
}

var _ domain.ReportRepository = (*fakeReportRepository)(nil)

func (r *fakeReportRepository) ListCategories(
	ctx context.Context,
	from time.Time,
	to time.Time,
) ([]string, error) {
	r.calls++
	categories := make([]string, len(r.items))
	for i, item := range r.items {
		categories[i] = item.Category
	}
	return categories, r.err
}

func (r *fakeReportRepository) SumByCategory(
	ctx context.Context,
	category string,
	from, to time.Time,
) (float64, error) {
	if r.sum != nil {
		return r.sum(ctx, category, from, to)
	}
	for _, item := range r.items {
		if item.Category == category {
			return item.Total, nil
		}
	}
	return 0, nil
}

type fakeReportCache struct {
	items      []domain.ReportSummaryItem
	found      bool
	getErr     error
	setErr     error
	getCalls   int
	setCalls   int
	lastGetKey string
	lastSetKey string
	lastTTL    time.Duration
	savedItems []domain.ReportSummaryItem
}

var _ domain.ReportCache = (*fakeReportCache)(nil)

func (c *fakeReportCache) Get(
	ctx context.Context,
	key string,
) ([]domain.ReportSummaryItem, bool, error) {
	c.getCalls++
	c.lastGetKey = key

	if c.getErr != nil {
		return nil, false, c.getErr
	}

	if !c.found {
		return nil, false, nil
	}

	return c.items, true, nil
}

func (c *fakeReportCache) Set(
	ctx context.Context,
	key string,
	items []domain.ReportSummaryItem,
	ttl time.Duration,
) error {
	c.setCalls++
	c.lastSetKey = key
	c.lastTTL = ttl

	if c.setErr != nil {
		return c.setErr
	}

	c.savedItems = make([]domain.ReportSummaryItem, len(items))
	copy(c.savedItems, items)

	c.items = c.savedItems
	c.found = true

	return nil
}

func (r *fakeReportRepository) Version(ctx context.Context) (int64, error) { return 0, nil }
