package service

import (
	"context"
	"errors"
	"ledger/internal/domain"
	"testing"
	"time"
)

func TestAddTransactionBudgetExceeded(t *testing.T) {
	ctx := context.Background()

	budgetsRepo := newFakeBudgetRepository()
	transactionsRepo := newFakeTransactionRepository()

	svc := newTestService(budgetsRepo, transactionsRepo)

	err := svc.SetBudget(ctx, domain.Budget{
		Category: "Food",
		Limit:    5000,
	})
	if err != nil {
		t.Fatalf("failed to set budget: %v", err)
	}

	firstTransaction := domain.Transaction{
		Amount:   3000,
		Category: "Food",
		Date:     time.Now(),
	}

	savedTx, err := svc.AddTransaction(ctx, firstTransaction)
	if err != nil {
		t.Fatalf("failed to add first transaction: %v", err)
	}

	if savedTx.ID == 0 {
		t.Error("expected transaction ID to be assigned")
	}

	secondTransaction := domain.Transaction{
		Amount:   2500,
		Category: "Food",
		Date:     time.Now(),
	}

	_, err = svc.AddTransaction(ctx, secondTransaction)

	if !errors.Is(err, domain.ErrBudgetExceeded) {
		t.Errorf("expected ErrBudgetExceeded, got %v", err)
	}

	transactions, err := svc.ListTransactions(ctx)
	if err != nil {
		t.Fatalf("failed to load transactions: %v", err)
	}

	if len(transactions) != 1 {
		t.Fatalf(
			"expected 1 transaction, got %d",
			len(transactions),
		)
	}

	if transactions[0] != savedTx {
		t.Error("expected only the first transaction to be saved")
	}
}

func TestAddTransaction(t *testing.T) {
	validDate := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name         string
		budget       *domain.Budget
		transactions []domain.Transaction
		tx           domain.Transaction
		wantErr      error
	}{
		{
			name:   "exact decimal limit",
			budget: &domain.Budget{Category: "Food", Limit: 0.30},
			transactions: []domain.Transaction{
				{Amount: 0.10, Category: "Food", Date: validDate},
			},
			tx: domain.Transaction{Amount: 0.20, Category: "Food", Date: validDate},
		},
		{
			name:   "one cent over decimal limit",
			budget: &domain.Budget{Category: "Food", Limit: 0.30},
			transactions: []domain.Transaction{
				{Amount: 0.10, Category: "Food", Date: validDate},
				{Amount: 0.20, Category: "Food", Date: validDate},
			},
			tx:      domain.Transaction{Amount: 0.01, Category: "Food", Date: validDate},
			wantErr: domain.ErrBudgetExceeded,
		},
		{
			name: "within budget",
			budget: &domain.Budget{
				Category: "Food",
				Limit:    5000,
			},
			transactions: []domain.Transaction{
				{
					Amount:   3000,
					Category: "Food",
					Date:     validDate,
				},
			},
			tx: domain.Transaction{
				Amount:   1000,
				Category: "Food",
				Date:     validDate,
			},
			wantErr: nil,
		},
		{
			name: "budget exceeded",
			budget: &domain.Budget{
				Category: "Food",
				Limit:    5000,
			},
			transactions: []domain.Transaction{
				{
					Amount:   3000,
					Category: "Food",
					Date:     validDate,
				},
			},
			tx: domain.Transaction{
				Amount:   2500,
				Category: "Food",
				Date:     validDate,
			},
			wantErr: domain.ErrBudgetExceeded,
		},
		{
			name: "exact budget limit",
			budget: &domain.Budget{
				Category: "Food",
				Limit:    5000,
			},
			transactions: []domain.Transaction{
				{
					Amount:   3000,
					Category: "Food",
					Date:     validDate,
				},
			},
			tx: domain.Transaction{
				Amount:   2000,
				Category: "Food",
				Date:     validDate,
			},
			wantErr: nil,
		},
		{
			name:         "no budget",
			budget:       nil,
			transactions: nil,
			tx: domain.Transaction{
				Amount:   1000,
				Category: "Food",
				Date:     validDate,
			},
			wantErr: nil,
		},
		{
			name: "invalid transaction",
			budget: &domain.Budget{
				Category: "Food",
				Limit:    5000,
			},
			transactions: nil,
			tx: domain.Transaction{
				Amount:   0,
				Category: "Food",
				Date:     validDate,
			},
			wantErr: domain.ErrInvalidInput,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()

			budgetsRepo := newFakeBudgetRepository()
			transactionsRepo := newFakeTransactionRepository()

			svc := newTestService(budgetsRepo, transactionsRepo)
			if tt.budget != nil {
				if err := svc.SetBudget(ctx, *tt.budget); err != nil {
					t.Fatalf("failed to set budget: %v", err)
				}
			}

			for _, tx := range tt.transactions {
				if _, err := svc.AddTransaction(ctx, tx); err != nil {
					t.Fatalf("failed to prepare transaction: %v", err)
				}
			}

			savedTx, err := svc.AddTransaction(ctx, tt.tx)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected error %v, got %v",
					tt.wantErr,
					err,
				)
			}

			transactions, err := svc.ListTransactions(ctx)
			if err != nil {
				t.Fatalf("failed to load transactions: %v", err)
			}

			expectedCount := len(tt.transactions)

			if tt.wantErr == nil {
				expectedCount++

				if savedTx.ID == 0 {
					t.Error("expected transaction ID to be assigned")
				}
			}

			if len(transactions) != expectedCount {
				t.Errorf(
					"expected %d transactions, got %d",
					expectedCount,
					len(transactions),
				)
			}
		})
	}
}

func TestSetBudget(t *testing.T) {
	tests := []struct {
		name    string
		budget  domain.Budget
		wantErr error
	}{
		{
			name: "valid budget",
			budget: domain.Budget{
				Category: "Food",
				Limit:    5000,
			},
		},
		{
			name: "zero limit",
			budget: domain.Budget{
				Category: "Food",
				Limit:    0,
			},
			wantErr: domain.ErrInvalidInput,
		},
		{
			name: "negative limit",
			budget: domain.Budget{
				Category: "Food",
				Limit:    -1000,
			},
			wantErr: domain.ErrInvalidInput,
		},
		{
			name: "empty category",
			budget: domain.Budget{
				Limit: 5000,
			},
			wantErr: domain.ErrInvalidInput,
		},
	}

	for _, tt := range tests {
		tt := tt

		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			budgetsRepo := newFakeBudgetRepository()

			svc := newTestService(budgetsRepo, nil)

			err := svc.SetBudget(ctx, tt.budget)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected error %v, got %v",
					tt.wantErr,
					err,
				)
			}

			budgets, err := svc.ListBudgets(ctx)
			if err != nil {
				t.Fatalf("failed to list budgets: %v", err)
			}

			if tt.wantErr != nil {
				if len(budgets) != 0 {
					t.Errorf(
						"expected empty repository, got %d budgets",
						len(budgets),
					)
				}

				return
			}

			if len(budgets) != 1 {
				t.Fatalf(
					"expected 1 budget, got %d",
					len(budgets),
				)
			}

			if budgets[0] != tt.budget {
				t.Errorf(
					"expected budget %v, got %v",
					tt.budget,
					budgets[0],
				)
			}
		})
	}
}

func TestUpdateBudget(t *testing.T) {
	ctx := context.Background()

	budgetsRepo := newFakeBudgetRepository()

	svc := newTestService(budgetsRepo, nil)

	original := domain.Budget{
		Category: "Food",
		Limit:    5000,
	}

	updated := domain.Budget{
		Category: "Food",
		Limit:    7000,
	}

	if err := svc.SetBudget(ctx, original); err != nil {
		t.Fatalf("failed to create budget: %v", err)
	}

	if err := svc.SetBudget(ctx, updated); err != nil {
		t.Fatalf("failed to update budget: %v", err)
	}

	budgets, err := svc.ListBudgets(ctx)
	if err != nil {
		t.Fatalf("failed to list budgets: %v", err)
	}

	if len(budgets) != 1 {
		t.Fatalf("expected 1 budget, got %d", len(budgets))
	}

	if budgets[0] != updated {
		t.Errorf("expected budget %v, got %v", updated, budgets[0])
	}
}
