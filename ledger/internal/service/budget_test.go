package service

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"ledger/internal/domain"
)

type fakeBudgetCache struct {
	items                        map[string][]domain.Budget
	ttl                          time.Duration
	reads, writes, deletes       int
	readErr, writeErr, deleteErr error
}

func (c *fakeBudgetCache) Get(ctx context.Context, key string) ([]domain.Budget, bool, error) {
	c.reads++
	items, ok := c.items[key]
	return slices.Clone(items), ok, c.readErr
}

func (c *fakeBudgetCache) Set(ctx context.Context, key string, items []domain.Budget, ttl time.Duration) error {
	c.writes++
	if c.writeErr != nil {
		return c.writeErr
	}
	c.ttl = ttl
	c.items[key] = slices.Clone(items)
	return nil
}

func (c *fakeBudgetCache) Delete(ctx context.Context, key string) error {
	c.deletes++
	if c.deleteErr != nil {
		return c.deleteErr
	}
	delete(c.items, key)
	return nil
}

type budgetListProbe struct {
	*fakeBudgetRepository
	calls     int
	err       error
	afterRead func()
}

func (r *budgetListProbe) List(ctx context.Context) ([]domain.Budget, error) {
	r.calls++
	items, err := r.fakeBudgetRepository.List(ctx)
	if r.afterRead != nil {
		r.afterRead()
	}
	if r.err != nil {
		return nil, r.err
	}
	return items, err
}

func budgetFixture() (*LedgerService, *budgetListProbe, *fakeBudgetCache) {
	repo := &budgetListProbe{fakeBudgetRepository: newFakeBudgetRepository()}
	cache := &fakeBudgetCache{items: make(map[string][]domain.Budget)}
	writer := &fakeCategoryWriter{budgets: repo}
	return NewLedgerService(repo, nil, writer, nil, nil, cache), repo, cache
}

func TestBudgetCache(t *testing.T) {
	svc, repo, cache := budgetFixture()
	ctx := domain.WithOwner(t.Context(), 42)
	other := domain.WithOwner(t.Context(), 7)
	cache.items["budgets:all:7"] = []domain.Budget{{Category: "Food", Limit: 50}}

	for range 2 {
		items, err := svc.ListBudgets(ctx)
		if err != nil || items == nil || len(items) != 0 {
			t.Fatalf("expected empty list, got %v, %v", items, err)
		}
	}
	if repo.calls != 1 || cache.writes != 1 || cache.ttl != 20*time.Second {
		t.Fatalf("list calls=%d, cache writes=%d, ttl=%v", repo.calls, cache.writes, cache.ttl)
	}
	for i, limit := range []float64{100, 200} {
		budget := domain.Budget{Category: "Food", Limit: limit}
		if err := svc.SetBudget(ctx, budget); err != nil {
			t.Fatal(err)
		}
		if _, ok := cache.items["budgets:all:42"]; ok || cache.deletes != i+1 {
			t.Fatal("cache not invalidated")
		}
		for range 2 {
			items, err := svc.ListBudgets(ctx)
			if err != nil || len(items) != 1 || items[0] != budget {
				t.Fatalf("unexpected budgets: %v, %v", items, err)
			}
		}
		if len(cache.items["budgets:all:42"]) != 1 || repo.calls != i+2 {
			t.Fatal("unexpected key or repeated database query")
		}
	}
	items, err := svc.ListBudgets(other)
	if err != nil || len(items) != 1 || items[0].Limit != 50 || repo.calls != 3 {
		t.Fatalf("other user cache changed: %v %v", items, err)
	}
}

func TestBudgetCacheFailures(t *testing.T) {
	failure := errors.New("unavailable")
	for _, tt := range []struct {
		name                     string
		readErr, writeErr, dbErr error
		writes                   int
	}{
		{"read failure", failure, nil, nil, 1},
		{"write failure", nil, failure, nil, 1},
		{"database failure", nil, nil, failure, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo, cache := budgetFixture()
			cache.readErr, cache.writeErr, repo.err = tt.readErr, tt.writeErr, tt.dbErr
			ctx := domain.WithOwner(t.Context(), 1)
			cache.deleteErr = failure
			want := domain.Budget{Category: "Food", Limit: 99}
			if err := svc.SetBudget(ctx, want); err != nil {
				t.Fatalf("committed budget: %v", err)
			}
			got, err := svc.ListBudgets(ctx)
			if !errors.Is(err, tt.dbErr) || repo.calls != 1 || cache.writes != tt.writes {
				t.Fatalf("got %v, %v, writes=%d", got, err, cache.writes)
			}
			if tt.dbErr == nil && (len(got) != 1 || got[0] != want) {
				t.Fatalf("expected database fallback, got %v", got)
			}
		})
	}
}

func TestFailedBudgetWriteKeepsCache(t *testing.T) {
	svc, _, cache := budgetFixture()
	ctx := domain.WithOwner(t.Context(), 1)
	failure := errors.New("rollback")
	svc.writer.(*fakeCategoryWriter).beforeWrite = func(context.Context, string) error { return failure }
	if err := svc.SetBudget(ctx, domain.Budget{}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatal(err)
	}
	if err := svc.SetBudget(ctx, domain.Budget{Category: "Food", Limit: 100}); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if cache.deletes != 0 {
		t.Fatal("invalidated cache despite failed write")
	}
}

func TestCancelledBudgetList(t *testing.T) {
	svc, repo, cache := budgetFixture()
	ctx, cancel := context.WithCancel(t.Context())
	repo.afterRead = cancel
	for range 2 {
		if _, err := svc.ListBudgets(ctx); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
	if repo.calls != 1 || cache.reads != 1 || cache.writes != 0 {
		t.Fatal("continued after cancellation")
	}
}

func TestBudgetInvalidationDuringCacheFill(t *testing.T) {

	svc, repo, _ := budgetFixture()
	ctx := domain.WithOwner(t.Context(), 9)
	release := make(chan struct{})
	started := make(chan struct{})
	repo.afterRead = func() { close(started); <-release }
	writing := make(chan struct{})
	svc.writer.(*fakeCategoryWriter).beforeWrite = func(context.Context, string) error {
		close(writing)
		return nil
	}
	complete := make(chan error, 2)
	go func() { _, err := svc.ListBudgets(ctx); complete <- err }()
	<-started
	want := domain.Budget{Category: "Food", Limit: 400}
	go func() { complete <- svc.SetBudget(ctx, want) }()
	<-writing
	close(release)
	for range 2 {
		if err := <-complete; err != nil {
			t.Fatal(err)
		}
	}
	repo.afterRead = nil
	got, err := svc.ListBudgets(ctx)
	if err != nil || len(got) != 1 || got[0] != want {
		t.Fatalf("stale list after update: %v, %v", got, err)
	}
}
