package pg

import (
	"context"
	"database/sql"
	"fmt"
	"ledger/internal/domain"
)

type dbExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type CategoryWriter struct {
	db *sql.DB
}

func NewCategoryWriter(db *sql.DB) *CategoryWriter {
	return &CategoryWriter{db: db}
}

func (w *CategoryWriter) WithCategory(
	ctx context.Context,
	category string,
	fn func(domain.BudgetRepository, domain.TransactionRepository) error,
) error {
	tx, err := w.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("failed to begin category transaction: %w", err)
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, $2))", category, domain.Owner(ctx))
	if err != nil {
		return fmt.Errorf("failed to lock category: %w", err)
	}
	if err := fn(NewBudgetRepository(tx), NewTransactionRepository(tx)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit category transaction: %w", err)
	}
	return nil
}
