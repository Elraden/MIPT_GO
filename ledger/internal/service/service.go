package service

import (
	"context"
	"ledger/internal/domain"
	"math"
	"sync"
)

type LedgerService struct {
	budgets       domain.BudgetRepository
	transactions  domain.TransactionRepository
	writer        domain.CategoryWriter
	reports       domain.ReportRepository
	cache         domain.ReportCache
	budgetCache   domain.BudgetCache
	budgetRefresh sync.RWMutex
}

func NewLedgerService(
	budgets domain.BudgetRepository,
	transactions domain.TransactionRepository,
	writer domain.CategoryWriter,
	reports domain.ReportRepository,
	cache domain.ReportCache,
	budgetCache domain.BudgetCache,
) *LedgerService {
	return &LedgerService{
		budgets:      budgets,
		transactions: transactions,
		writer:       writer,
		reports:      reports,
		cache:        cache,
		budgetCache:  budgetCache,
	}
}

var _ Service = (*LedgerService)(nil)

func (s *LedgerService) ListTransactions(
	ctx context.Context,
) ([]domain.Transaction, error) {
	return s.transactions.List(ctx)
}

func (s *LedgerService) AddTransaction(
	ctx context.Context,
	tx domain.Transaction,
) (domain.Transaction, error) {
	if err := tx.Validate(); err != nil {
		return domain.Transaction{}, err
	}

	var saved domain.Transaction
	add := func(budgets domain.BudgetRepository, expenses domain.TransactionRepository) error {
		budget, err := budgets.GetByCategory(ctx, tx.Category)
		if err != nil {
			return err
		}
		if budget != nil {
			spent, err := expenses.SumCentsByCategory(ctx, tx.Category)
			if err != nil {
				return err
			}
			limit := int64(math.Round(budget.Limit * 100))
			amount := int64(math.Round(tx.Amount * 100))
			if spent > limit-amount {
				return domain.ErrBudgetExceeded
			}
		}
		saved, err = expenses.Add(ctx, tx)
		return err
	}
	if err := s.writer.WithCategory(ctx, tx.Category, add); err != nil {
		return domain.Transaction{}, err
	}
	return saved, nil
}
