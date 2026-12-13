package pg

import (
	"context"
	"database/sql"
	"fmt"
	"ledger/internal/domain"
	"time"
)

type ReportRepository struct {
	db *sql.DB
}

func NewReportRepository(db *sql.DB) *ReportRepository {
	return &ReportRepository{
		db: db,
	}
}

var _ domain.ReportRepository = (*ReportRepository)(nil)

func (r *ReportRepository) ListCategories(
	ctx context.Context,
	from, to time.Time,
) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT DISTINCT category
		FROM expenses
		WHERE date BETWEEN $1 AND $2
		ORDER BY category
	`, from, to)
	if err != nil {
		return nil, fmt.Errorf("failed to list report categories: %w", err)
	}
	defer rows.Close()

	var categories []string
	for rows.Next() {
		var category string
		if err := rows.Scan(&category); err != nil {
			return nil, fmt.Errorf("failed to scan category: %w", err)
		}
		categories = append(categories, category)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read categories: %w", err)
	}
	return categories, nil
}

func (r *ReportRepository) SumByCategory(
	ctx context.Context,
	category string,
	from, to time.Time,
) (float64, error) {
	var total float64
	err := r.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(amount), 0)
		FROM expenses
		WHERE category = $1 AND date BETWEEN $2 AND $3
	`, category, from, to).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("failed to sum report expenses: %w", err)
	}
	return total, nil
}
