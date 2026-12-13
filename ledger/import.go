package ledger

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
)

func LoadBudgets(ctx context.Context, r io.Reader, s BudgetService) error {
	var loadedBudgets []Budget

	decoder := json.NewDecoder(r)
	err := decoder.Decode(&loadedBudgets)
	if err != nil {
		return fmt.Errorf("failed to load budgets: %w", err)
	}

	for _, budget := range loadedBudgets {
		if err := s.SetBudget(ctx, budget); err != nil {
			return err
		}
	}

	return nil
}
