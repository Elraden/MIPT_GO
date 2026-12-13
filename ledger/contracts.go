package ledger

import (
	"ledger/internal/domain"
	"ledger/internal/service"
)

type Budget = domain.Budget
type Transaction = domain.Transaction
type ReportSummaryItem = domain.ReportSummaryItem
type Validatable = domain.Validatable

type BudgetService = service.BudgetService
type TransactionService = service.TransactionService
type ReportService = service.ReportService
type Service = service.Service

var (
	ErrInvalidInput   = domain.ErrInvalidInput
	ErrBudgetExceeded = domain.ErrBudgetExceeded
)
