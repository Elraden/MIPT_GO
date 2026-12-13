package service

import (
	"context"
	"errors"
	"ledger/internal/domain"
	"slices"
	"sync"
	"sync/atomic"
)

const MaxImportWorkers = 64

type ImportItem struct {
	Transaction domain.Transaction
	Err         error
}

type ImportError struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

type ImportSummary struct {
	Accepted int64         `json:"accepted"`
	Rejected int64         `json:"rejected"`
	Errors   []ImportError `json:"errors"`
}

type importJob struct {
	index int
	item  ImportItem
}

type importResult struct {
	index int
	err   error
}

func (s *LedgerService) ImportTransactions(
	ctx context.Context,
	items []ImportItem,
	workers int,
) (ImportSummary, error) {
	summary := ImportSummary{Errors: []ImportError{}}
	if err := ctx.Err(); err != nil {
		return summary, err
	}
	if workers <= 0 || workers > MaxImportWorkers {
		return summary, domain.ErrInvalidInput
	}
	if len(items) == 0 {
		return summary, nil
	}

	jobs := make(chan importJob)
	results := make(chan importResult)
	var pool, collector sync.WaitGroup
	collector.Go(func() {
		for result := range results {
			if result.err == nil {
				atomic.AddInt64(&summary.Accepted, 1)
				continue
			}
			atomic.AddInt64(&summary.Rejected, 1)
			summary.Errors = append(summary.Errors, ImportError{
				Index: result.index,
				Error: result.err.Error(),
			})
		}
	})

	for range workers {
		pool.Go(func() {
			s.importWorker(ctx, jobs, results)
		})
	}

send:
	for index, item := range items {
		select {
		case <-ctx.Done():
			break send
		case jobs <- importJob{index: index, item: item}:
		}
	}
	close(jobs)
	pool.Wait()
	close(results)
	collector.Wait()

	slices.SortFunc(summary.Errors, func(a, b ImportError) int {
		return a.Index - b.Index
	})
	return summary, ctx.Err()
}

func (s *LedgerService) importWorker(
	ctx context.Context,
	jobs <-chan importJob,
	results chan<- importResult,
) {
	for job := range jobs {
		select {
		case <-ctx.Done():
			return
		default:
		}
		err := job.item.Err
		if err == nil {
			_, err = s.AddTransaction(ctx, job.item.Transaction)
		}
		if err != nil && job.item.Err == nil && ctx.Err() == nil && !errors.Is(err, domain.ErrInvalidInput) && !errors.Is(err, domain.ErrBudgetExceeded) {
			err = errors.New("internal server error")
		}
		if err != nil && errors.Is(err, ctx.Err()) {
			return
		}
		results <- importResult{index: job.index, err: err}
	}
}
