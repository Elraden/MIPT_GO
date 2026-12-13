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

func (r *ReportRepository) GetSummary(
	ctx context.Context,
	from time.Time,
	to time.Time,
) ([]domain.ReportSummaryItem, error) {

	rows, err := r.db.QueryContext(ctx, `
		SELECT
			category,
			COALESCE(SUM(amount), 0)
		FROM expenses
		WHERE date BETWEEN $1 AND $2
		GROUP BY category
		ORDER BY category
	`, from, to)

	if err != nil {
		return nil, fmt.Errorf("failed to build report: %w", err)
	}
	defer rows.Close()

	result := make([]domain.ReportSummaryItem, 0)

	for rows.Next() {
		var item domain.ReportSummaryItem

		if err := rows.Scan(
			&item.Category,
			&item.Total,
		); err != nil {
			return nil, fmt.Errorf("failed to scan report: %w", err)
		}

		result = append(result, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read report: %w", err)
	}

	return result, nil
}
