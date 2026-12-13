package service

import (
	"context"
	"errors"
	"ledger/internal/domain"
	"reflect"
	"testing"
	"time"
)

func TestGetReportSummary(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)

	expectedKey := "report:summary:2026-12-01:2026-12-31"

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
