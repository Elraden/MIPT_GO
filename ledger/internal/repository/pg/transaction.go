package pg

import (
	"context"
	"fmt"
	"ledger/internal/domain"
)

type TransactionRepository struct {
	db dbExecutor
}

var _ domain.TransactionRepository = (*TransactionRepository)(nil)

func NewTransactionRepository(db dbExecutor) *TransactionRepository {
	return &TransactionRepository{
		db: db,
	}
}

func (r *TransactionRepository) Add(
	ctx context.Context,
	tx domain.Transaction,
) (domain.Transaction, error) {

	query := `
		INSERT INTO expenses(
			amount,
			category,
			description,
			date
		)
		VALUES($1, $2, $3, $4)
		RETURNING id
	`
	err := r.db.QueryRowContext(
		ctx,
		query,
		tx.Amount,
		tx.Category,
		tx.Description,
		tx.Date,
	).Scan(&tx.ID)

	if err != nil {
		return domain.Transaction{}, fmt.Errorf("failed to save transaction: %w", err)
	}

	return tx, nil
}

func (r *TransactionRepository) List(ctx context.Context) ([]domain.Transaction, error) {
	query := `
		SELECT
			id,
			amount,
			category,
			COALESCE(description, ''),
			date
		FROM expenses
		ORDER BY date DESC, id DESC;
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to load transactions: %w", err)
	}
	defer rows.Close()
	result := make([]domain.Transaction, 0)
	for rows.Next() {
		var transaction domain.Transaction
		if err := rows.Scan(
			&transaction.ID,
			&transaction.Amount,
			&transaction.Category,
			&transaction.Description,
			&transaction.Date,
		); err != nil {
			return nil, fmt.Errorf("failed to scan transaction: %w", err)
		}

		result = append(result, transaction)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read transactions: %w", err)
	}

	return result, nil
}

func (r *TransactionRepository) SumCentsByCategory(
	ctx context.Context,
	category string,
) (int64, error) {
	query := `
		SELECT (COALESCE(SUM(amount), 0) * 100)::bigint
		FROM expenses
		WHERE category = $1;
	`
	var totalAmount int64
	err := r.db.QueryRowContext(ctx, query, category).Scan(&totalAmount)

	if err != nil {
		return 0, fmt.Errorf("failed to calculate expenses: %w", err)
	}

	return totalAmount, nil

}
