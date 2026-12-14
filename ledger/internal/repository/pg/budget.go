package pg

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"ledger/internal/domain"
)

type BudgetRepository struct {
	db dbExecutor
}

var _ domain.BudgetRepository = (*BudgetRepository)(nil)

func NewBudgetRepository(db dbExecutor) *BudgetRepository {
	return &BudgetRepository{
		db: db,
	}
}

func (r *BudgetRepository) Upsert(
	ctx context.Context,
	budget domain.Budget,
) error {
	query := `
		INSERT INTO budgets(category, limit_amount,user_id)
		VALUES($1, $2,$3)
		ON CONFLICT(user_id, category)
		DO UPDATE SET limit_amount = EXCLUDED.limit_amount
	`

	_, err := r.db.ExecContext(ctx, query, budget.Category, budget.Limit, domain.Owner(ctx))
	if err != nil {
		return fmt.Errorf("failed to save budget: %w", err)
	}

	budgetVersionQuery := "UPDATE users SET budget_version = budget_version + 1 WHERE id = $1"
	_, err = r.db.ExecContext(ctx, budgetVersionQuery, domain.Owner(ctx))

	if err != nil {
		return fmt.Errorf("failed to update budget version: %w", err)
	}

	return nil
}

func (r *BudgetRepository) GetByCategory(
	ctx context.Context,
	category string,
) (*domain.Budget, error) {

	var budget domain.Budget

	query := `
		SELECT category, limit_amount
		FROM budgets
		WHERE category = $1 AND user_id=$2
	`

	err := r.db.QueryRowContext(ctx, query, category, domain.Owner(ctx)).Scan(
		&budget.Category, &budget.Limit,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to load budget: %w", err)
	}
	return &budget, nil

}

func (r *BudgetRepository) List(
	ctx context.Context,
) ([]domain.Budget, error) {
	query := `SELECT category, limit_amount
			FROM budgets WHERE user_id=$1
			ORDER BY category
	`

	rows, err := r.db.QueryContext(ctx, query, domain.Owner(ctx))
	if err != nil {
		return nil, fmt.Errorf("failed to load budgets: %w", err)
	}
	defer rows.Close()
	result := make([]domain.Budget, 0)
	for rows.Next() {
		var budget domain.Budget
		if err := rows.Scan(
			&budget.Category,
			&budget.Limit,
		); err != nil {
			return nil, fmt.Errorf("failed to scan budget: %w", err)
		}

		result = append(result, budget)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read budgets: %w", err)
	}

	return result, nil
}

func (r *BudgetRepository) Version(ctx context.Context) (int64, error) {
	var version int64
	query := "SELECT budget_version FROM users WHERE id = $1"
	err := r.db.QueryRowContext(ctx, query, domain.Owner(ctx)).Scan(&version)
	if err != nil {
		return 0, fmt.Errorf("failed to load budget version: %w", err)
	}
	return version, nil
}
