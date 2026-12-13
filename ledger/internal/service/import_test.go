package service

import (
	"context"
	"errors"
	"ledger/internal/domain"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func importItem(category string, amount float64) ImportItem {
	return ImportItem{Transaction: domain.Transaction{
		Category: category,
		Amount:   amount,
		Date:     time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC),
	}}
}

func TestImportTransactions(t *testing.T) {
	svc := newTestService(newFakeBudgetRepository(), newFakeTransactionRepository())
	ctx := t.Context()
	if err := svc.SetBudget(ctx, domain.Budget{Category: "Food", Limit: 5}); err != nil {
		t.Fatal(err)
	}
	svc.writer.(*fakeCategoryWriter).beforeWrite = func(ctx context.Context, category string) error {
		if category == "Failed" {
			return errors.New("storage unavailable")
		}
		return nil
	}
	items := []ImportItem{
		importItem("Food", 5),
		importItem("Food", 6),
		importItem("Other", 0),
		{Err: errors.New("invalid date")},
		importItem("Failed", 10),
		importItem("Other", 0.25),
	}
	summary, err := svc.ImportTransactions(ctx, items, 4)
	want := []ImportError{
		{Index: 1, Error: "budget exceeded"},
		{Index: 2, Error: "amount must be > 0"},
		{Index: 3, Error: "invalid date"},
		{Index: 4, Error: "internal server error"},
	}
	if err != nil || summary.Accepted != 2 || summary.Rejected != 4 || !slices.Equal(summary.Errors, want) {
		t.Fatalf("unexpected summary: %+v, %v", summary, err)
	}
	saved, err := svc.ListTransactions(ctx)
	if err != nil || len(saved) != 2 {
		t.Fatalf("unexpected saved transactions: %v, %v", saved, err)
	}
}

func TestImportPoolSize(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc := newTestService(newFakeBudgetRepository(), newFakeTransactionRepository())
		svc.writer.(*fakeCategoryWriter).beforeWrite = func(context.Context, string) error {
			time.Sleep(time.Second)
			return nil
		}
		items := make([]ImportItem, 7)
		for i := range items {
			items[i] = importItem("Food", 1)
		}
		start := time.Now()
		summary, err := svc.ImportTransactions(t.Context(), items, 3)
		if err != nil || summary.Accepted != 7 || summary.Rejected != 0 || summary.Errors == nil {
			t.Fatalf("unexpected summary: %+v, %v", summary, err)
		}
		if elapsed := time.Since(start); elapsed != 3*time.Second {
			t.Errorf("expected three batches with three workers, got %v", elapsed)
		}
	})
}

func TestImportPartialResult(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc := newTestService(newFakeBudgetRepository(), newFakeTransactionRepository())
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		svc.writer.(*fakeCategoryWriter).beforeWrite = func(ctx context.Context, category string) error {
			if category == "Slow" {
				<-ctx.Done()
				return ctx.Err()
			}
			return nil
		}
		items := []ImportItem{
			importItem("Food", 1),
			importItem("Food", -1),
			importItem("Slow", 1),
			importItem("Skipped", 1),
		}
		summary, err := svc.ImportTransactions(ctx, items, 1)
		if !errors.Is(err, context.DeadlineExceeded) || summary.Accepted != 1 || summary.Rejected != 1 ||
			len(summary.Errors) != 1 || summary.Errors[0].Index != 1 {
			t.Fatalf("unexpected partial result: %+v, %v", summary, err)
		}
		saved, err := svc.ListTransactions(t.Context())
		if err != nil || len(saved) != 1 || saved[0].Category != "Food" {
			t.Fatalf("unexpected saved transactions: %v, %v", saved, err)
		}
	})
}

func TestImportCancelsBusyPool(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc := newTestService(newFakeBudgetRepository(), newFakeTransactionRepository())
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		const workers = 4
		started := make(chan struct{}, workers)
		stopped := make(chan struct{}, workers)
		svc.writer.(*fakeCategoryWriter).beforeWrite = func(ctx context.Context, category string) error {
			started <- struct{}{}
			<-ctx.Done()
			stopped <- struct{}{}
			return ctx.Err()
		}
		items := make([]ImportItem, workers*2)
		for i := range items {
			items[i] = importItem("Food", 1)
		}
		go func() {
			for range workers {
				<-started
			}
			cancel()
		}()
		summary, err := svc.ImportTransactions(ctx, items, workers)
		if !errors.Is(err, context.Canceled) || len(stopped) != workers ||
			summary.Accepted != 0 || summary.Rejected != 0 || len(summary.Errors) != 0 {
			t.Fatalf("stopped %d workers, summary %+v, error %v", len(stopped), summary, err)
		}
	})
}

func TestImportNoWork(t *testing.T) {
	svc := newTestService(nil, nil)
	summary, err := svc.ImportTransactions(t.Context(), nil, 4)
	if err != nil || summary.Accepted != 0 || summary.Rejected != 0 || summary.Errors == nil {
		t.Fatalf("unexpected empty result: %+v, %v", summary, err)
	}
	items := []ImportItem{importItem("Food", 1)}
	for _, workers := range []int{0, MaxImportWorkers + 1} {
		if _, err := svc.ImportTransactions(t.Context(), items, workers); !errors.Is(err, domain.ErrInvalidInput) {
			t.Fatalf("invalid worker count %d: %v", workers, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	summary, err = svc.ImportTransactions(ctx, items, 4)
	if !errors.Is(err, context.Canceled) || summary.Accepted != 0 || summary.Rejected != 0 {
		t.Fatalf("unexpected cancelled result: %+v, %v", summary, err)
	}
}
