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
