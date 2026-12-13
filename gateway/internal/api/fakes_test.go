package api

import (
	"context"
	"ledger"
	"time"
)

type fakeService struct {
	budgets         []ledger.Budget
	transactions    []ledger.Transaction
	report          []ledger.ReportSummaryItem
	setBudgetErr    error
	listBudgetsErr  error
	addTxErr        error
	listTxErr       error
	reportErr       error
	setBudgetCalls  int
	listBudgetCalls int
	addTxCalls      int
	listTxCalls     int
	reportCalls     int
	reportFrom      time.Time
	reportTo        time.Time
	importItems     []ledger.ImportItem
	importWorkers   int
	importSummary   ledger.ImportSummary
	importErr       error
}

var _ ledger.Service = (*fakeService)(nil)

func (s *fakeService) ImportTransactions(
	ctx context.Context,
	items []ledger.ImportItem,
	workers int,
) (ledger.ImportSummary, error) {
	s.importItems = items
	s.importWorkers = workers
	return s.importSummary, s.importErr
}

func (s *fakeService) SetBudget(
	ctx context.Context,
	budget ledger.Budget,
) error {
	s.setBudgetCalls++

	if s.setBudgetErr != nil {
		return s.setBudgetErr
	}

	s.budgets = append(s.budgets, budget)

	return nil
}

func (s *fakeService) ListBudgets(
	ctx context.Context,
) ([]ledger.Budget, error) {
	s.listBudgetCalls++

	if s.listBudgetsErr != nil {
		return nil, s.listBudgetsErr
	}

	return s.budgets, nil
}

func (s *fakeService) AddTransaction(
	ctx context.Context,
	tx ledger.Transaction,
) (ledger.Transaction, error) {
	s.addTxCalls++

	if s.addTxErr != nil {
		return ledger.Transaction{}, s.addTxErr
	}

	tx.ID = len(s.transactions) + 1
	s.transactions = append(s.transactions, tx)

	return tx, nil
}

func (s *fakeService) ListTransactions(
	ctx context.Context,
) ([]ledger.Transaction, error) {
	s.listTxCalls++

	if s.listTxErr != nil {
		return nil, s.listTxErr
	}

	return s.transactions, nil
}

func (s *fakeService) GetReportSummary(
	ctx context.Context,
	from time.Time,
	to time.Time,
) ([]ledger.ReportSummaryItem, error) {
	s.reportCalls++
	s.reportFrom = from
	s.reportTo = to

	if s.reportErr != nil {
		return nil, s.reportErr
	}

	return s.report, nil
}
