package service

import (
	"ledger/internal/domain"
	"math"
)

type CategorySummary struct {
	Category string
	Total    float64
	Budget   *float64
	Percent  *float64
}

func Summarize(items []domain.ReportSummaryItem, budgets []domain.Budget) (float64, []CategorySummary) {
	limits := make(map[string]float64, len(budgets))
	for _, budget := range budgets {
		limits[budget.Category] = budget.Limit
	}
	var cents int64
	categories := make([]CategorySummary, 0, len(items))
	for _, item := range items {
		cents += int64(math.Round(item.Total * 100))
		row := CategorySummary{Category: item.Category, Total: item.Total}
		if limit := limits[item.Category]; limit > 0 {
			percent := math.Round(item.Total*10000/limit) / 100
			row.Budget = &limit
			row.Percent = &percent
		}
		categories = append(categories, row)
	}
	return float64(cents) / 100, categories
}
