package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"ledger/internal/domain"
)

type fakeBudgetCache struct {
	items             map[string][]domain.Budget
	ttl               time.Duration
	reads, writes     int
	readErr, writeErr error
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
	cache.items["budgets:all:7:0"] = []domain.Budget{{Category: "Food", Limit: 50}}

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
		version, err := repo.Version(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if version != int64(i+1) {
			t.Fatalf("unexpected budget version: %d", version)
		}

		key := fmt.Sprintf("budgets:all:42:%d", version)

		for range 2 {
			items, err := svc.ListBudgets(ctx)
			if err != nil || len(items) != 1 || items[0] != budget {
				t.Fatalf("unexpected budgets: %v, %v", items, err)
			}
		}

		cached := cache.items[key]

		if len(cached) != 1 || cached[0] != budget || repo.calls != i+2 {
			t.Fatal("unexpected cached budget or repeated database query")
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
	svc, repo, cache := budgetFixture()
	ctx := domain.WithOwner(t.Context(), 1)
	if _, err := svc.ListBudgets(ctx); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("rollback")
	svc.writer.(*fakeCategoryWriter).beforeWrite = func(context.Context, string) error { return failure }
	if err := svc.SetBudget(ctx, domain.Budget{}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatal(err)
	}
	if err := svc.SetBudget(ctx, domain.Budget{Category: "Food", Limit: 100}); !errors.Is(err, failure) {
		t.Fatal(err)
	}

	version, err := repo.Version(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if version != 0 {
		t.Fatalf("version changed after failed write: %d", version)
	}

	items, err := svc.ListBudgets(ctx)

	if err != nil {
		t.Fatal(err)
	}

	if len(items) != 0 || repo.calls != 1 || cache.writes != 1 {
		t.Fatal("cache changed after failed write")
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
	first, repo, cache := budgetFixture()

	writer := &fakeCategoryWriter{budgets: repo}
	second := NewLedgerService(repo, nil, writer, nil, nil, cache)

	ctx := domain.WithOwner(t.Context(), 9)

	started := make(chan struct{})
	release := make(chan struct{})
	complete := make(chan error, 1)

	repo.afterRead = func() {
		close(started)
		<-release
	}

	go func() {
		_, err := first.ListBudgets(ctx)
		complete <- err
	}()

	<-started

	want := domain.Budget{Category: "Food", Limit: 400}

	writeErr := second.SetBudget(ctx, want)

	close(release)

	if err := <-complete; err != nil {
		t.Fatal(err)
	}
	if writeErr != nil {
		t.Fatal(writeErr)
	}

	repo.afterRead = nil

	stale, ok := cache.items["budgets:all:9:0"]
	if !ok || len(stale) != 0 {
		t.Fatal("expected stale cache entry for version 0")
	}

	got, err := second.ListBudgets(ctx)
	if err != nil || len(got) != 1 || got[0] != want {
		t.Fatalf("stale list after update: %v, %v", got, err)
	}

	fresh, ok := cache.items["budgets:all:9:1"]
	if !ok || len(fresh) != 1 || fresh[0] != want {
		t.Fatal("expected updated cache entry for version 1")
	}
}
