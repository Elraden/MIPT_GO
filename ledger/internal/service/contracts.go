package service

import (
	"context"
	"ledger/internal/domain"
	"time"
)

type BudgetService interface {
	SetBudget(ctx context.Context, budget domain.Budget) error
	ListBudgets(ctx context.Context) ([]domain.Budget, error)
}

type TransactionService interface {
	AddTransaction(ctx context.Context, tx domain.Transaction) (domain.Transaction, error)
	ImportTransactions(ctx context.Context, items []ImportItem, workers int) (ImportSummary, error)
	ListTransactions(ctx context.Context) ([]domain.Transaction, error)
}

type ReportService interface {
	GetReportSummary(ctx context.Context, from time.Time, to time.Time) ([]domain.ReportSummaryItem, error)
}

type Service interface {
	BudgetService
	TransactionService
	ReportService
}
