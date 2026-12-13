package service

import (
	"bytes"
	"context"
	"errors"
	"ledger/internal/domain"
	"log"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestReportParallelCategories(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
		to := from.AddDate(0, 0, 29)
		want := []domain.ReportSummaryItem{
			{Category: "Food", Total: 12.34},
			{Category: "Transport", Total: 78},
		}
		repo := &fakeReportRepository{items: want}
		repo.sum = func(ctx context.Context, category string, start, end time.Time) (float64, error) {
			if start != from || end != to {
				t.Error("unexpected date range")
			}
			if category == "Food" {
				time.Sleep(500 * time.Millisecond)
				return 12.34, nil
			}
			time.Sleep(200 * time.Millisecond)
			return 78, nil
		}
		svc := NewLedgerService(nil, nil, nil, repo, &fakeReportCache{}, nil)
		var output bytes.Buffer
		defer log.SetOutput(log.Writer())
		log.SetOutput(&output)
		start := time.Now()
		got, err := svc.GetReportSummary(t.Context(), from, to)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, %v", got, err)
		}
		if elapsed := time.Since(start); elapsed != 500*time.Millisecond {
			t.Errorf("expected parallel calculations, got %v", elapsed)
		}
		time.Sleep(time.Second)
		if strings.Count(output.String(), "report calculation in progress") != 1 ||
			strings.Count(output.String(), "report heartbeat stopped") != 1 {
			t.Errorf("unexpected heartbeat log: %s", output.String())
		}
	})
}

func TestReportEmptyRange(t *testing.T) {
	svc := NewLedgerService(nil, nil, nil, &fakeReportRepository{}, &fakeReportCache{}, nil)
	now := time.Now()
	items, err := svc.GetReportSummary(t.Context(), now, now)
	if err != nil || items == nil || len(items) != 0 {
		t.Fatalf("expected empty list, got %v, %v", items, err)
	}
}

func TestReportAlreadyCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	cache := &fakeReportCache{found: true}
	repo := &fakeReportRepository{}
	svc := NewLedgerService(nil, nil, nil, repo, cache, nil)
	now := time.Now()
	items, err := svc.GetReportSummary(ctx, now, now)
	if !errors.Is(err, context.Canceled) || items != nil || cache.getCalls != 0 || repo.calls != 0 {
		t.Fatalf("cancelled report: %v, %v, cache=%d, repo=%d", items, err, cache.getCalls, repo.calls)
	}
}

func TestReportCancelsWorkers(t *testing.T) {
	queryErr := errors.New("category query failed")
	for _, tt := range []struct {
		name string
		want error
	}{
		{"deadline", context.DeadlineExceeded},
		{"query failure", queryErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
				defer cancel()
				repo := &fakeReportRepository{items: []domain.ReportSummaryItem{
					{Category: "Food"}, {Category: "Transport"},
				}}
				started := make(chan struct{})
				stopped := make(chan struct{})
				repo.sum = func(ctx context.Context, category string, from, to time.Time) (float64, error) {
					if category == "Food" {
						close(started)
						<-ctx.Done()
						close(stopped)
						return 0, ctx.Err()
					}
					<-started
					if tt.want == queryErr {
						return 0, queryErr
					}
					<-ctx.Done()
					return 0, ctx.Err()
				}
				cache := &fakeReportCache{}
				svc := NewLedgerService(nil, nil, nil, repo, cache, nil)
				now := time.Now()
				items, err := svc.GetReportSummary(ctx, now, now)
				if !errors.Is(err, tt.want) || items != nil || cache.setCalls != 0 {
					t.Fatalf("got %v, %v, cache writes %d", items, err, cache.setCalls)
				}
				select {
				case <-stopped:
				default:
					t.Fatal("worker still running")
				}
			})
		})
	}
}

func TestGetReportSummary(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)

	expectedKey := "report:summary:0:0:2026-12-01:2026-12-31"

	cachedItems := []domain.ReportSummaryItem{
		{Category: "Food", Total: 3000},
	}

	repositoryItems := []domain.ReportSummaryItem{
		{Category: "Food", Total: 5000},
		{Category: "Transport", Total: 1000},
	}

	cacheReadErr := errors.New("cache read error")
	cacheWriteErr := errors.New("cache write error")
	repositoryErr := errors.New("repository error")

	tests := []struct {
		name          string
		cacheFound    bool
		cacheGetErr   error
		cacheSetErr   error
		repoErr       error
		wantItems     []domain.ReportSummaryItem
		wantErr       error
		wantRepoCalls int
		wantSetCalls  int
	}{
		{
			name:          "cache hit",
			cacheFound:    true,
			wantItems:     cachedItems,
			wantRepoCalls: 0,
			wantSetCalls:  0,
		},
		{
			name:          "cache miss",
			wantItems:     repositoryItems,
			wantRepoCalls: 1,
			wantSetCalls:  1,
		},
		{
			name:          "cache read error",
			cacheGetErr:   cacheReadErr,
			wantItems:     repositoryItems,
			wantRepoCalls: 1,
			wantSetCalls:  1,
		},
		{
			name:          "repository error",
			repoErr:       repositoryErr,
			wantErr:       repositoryErr,
			wantRepoCalls: 1,
			wantSetCalls:  0,
		},
		{
			name:          "cache write error",
			cacheSetErr:   cacheWriteErr,
			wantItems:     repositoryItems,
			wantRepoCalls: 1,
			wantSetCalls:  1,
		},
	}

	for _, tt := range tests {
		tt := tt

		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()

			reportsRepo := &fakeReportRepository{
				items: repositoryItems,
				err:   tt.repoErr,
			}

			cache := &fakeReportCache{
				items:  cachedItems,
				found:  tt.cacheFound,
				getErr: tt.cacheGetErr,
				setErr: tt.cacheSetErr,
			}

			svc := NewLedgerService(
				nil,
				nil,
				nil,
				reportsRepo,
				cache,
				nil,
			)

			result, err := svc.GetReportSummary(ctx, from, to)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected error %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if !reflect.DeepEqual(result, tt.wantItems) {
				t.Errorf(
					"expected report %v, got %v",
					tt.wantItems,
					result,
				)
			}

			if cache.getCalls != 1 {
				t.Errorf(
					"expected 1 cache get call, got %d",
					cache.getCalls,
				)
			}

			if reportsRepo.calls != tt.wantRepoCalls {
				t.Errorf(
					"expected %d repository calls, got %d",
					tt.wantRepoCalls,
					reportsRepo.calls,
				)
			}

			if cache.setCalls != tt.wantSetCalls {
				t.Errorf(
					"expected %d cache set calls, got %d",
					tt.wantSetCalls,
					cache.setCalls,
				)
			}

			if cache.lastGetKey != expectedKey {
				t.Errorf(
					"expected cache key %s, got %s",
					expectedKey,
					cache.lastGetKey,
				)
			}

			if tt.wantSetCalls > 0 {
				if cache.lastSetKey != expectedKey {
					t.Errorf(
						"expected cache set key %s, got %s",
						expectedKey,
						cache.lastSetKey,
					)
				}

				if cache.lastTTL != 30*time.Second {
					t.Errorf(
						"expected TTL 30s, got %v",
						cache.lastTTL,
					)
				}

				if tt.cacheSetErr == nil &&
					!reflect.DeepEqual(cache.savedItems, repositoryItems) {
					t.Errorf(
						"expected cached items %v, got %v",
						repositoryItems,
						cache.savedItems,
					)
				}
			}
		})
	}
}

func TestGetReportSummaryRepeatedRequest(t *testing.T) {
	ctx := context.Background()

	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)

	items := []domain.ReportSummaryItem{
		{Category: "Food", Total: 5000},
	}

	reportsRepo := &fakeReportRepository{
		items: items,
	}

	cache := &fakeReportCache{}

	svc := NewLedgerService(
		nil,
		nil,
		nil,
		reportsRepo,
		cache,
		nil,
	)

	firstResult, err := svc.GetReportSummary(ctx, from, to)
	if err != nil {
		t.Fatalf("first request failed: %v", err)
	}

	secondResult, err := svc.GetReportSummary(ctx, from, to)
	if err != nil {
		t.Fatalf("second request failed: %v", err)
	}

	if !reflect.DeepEqual(firstResult, items) {
		t.Errorf("unexpected first result: %v", firstResult)
	}

	if !reflect.DeepEqual(secondResult, items) {
		t.Errorf("unexpected second result: %v", secondResult)
	}

	if reportsRepo.calls != 1 {
		t.Errorf(
			"expected 1 repository call, got %d",
			reportsRepo.calls,
		)
	}

	if cache.getCalls != 2 {
		t.Errorf(
			"expected 2 cache get calls, got %d",
			cache.getCalls,
		)
	}

	if cache.setCalls != 1 {
		t.Errorf(
			"expected 1 cache set call, got %d",
			cache.setCalls,
		)
	}
}
