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
			date, user_id
		)
		VALUES($1, $2, $3, $4, $5)
		RETURNING id
	`
	err := r.db.QueryRowContext(
		ctx,
		query,
		tx.Amount,
		tx.Category,
		tx.Description,
		tx.Date, domain.Owner(ctx),
	).Scan(&tx.ID)

	if err != nil {
		return domain.Transaction{}, fmt.Errorf("failed to save transaction: %w", err)
	}

	if _, err = r.db.ExecContext(ctx, "UPDATE users SET report_version=report_version+1 WHERE id=$1", domain.Owner(ctx)); err != nil {
		return domain.Transaction{}, fmt.Errorf("failed to update report version: %w", err)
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
		FROM expenses WHERE user_id=$1
		ORDER BY date DESC, id DESC;
	`

	rows, err := r.db.QueryContext(ctx, query, domain.Owner(ctx))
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
		WHERE category = $1 AND user_id=$2;
	`
	var totalAmount int64
	err := r.db.QueryRowContext(ctx, query, category, domain.Owner(ctx)).Scan(&totalAmount)

	if err != nil {
		return 0, fmt.Errorf("failed to calculate expenses: %w", err)
	}

	return totalAmount, nil

}
