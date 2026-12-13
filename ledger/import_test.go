package ledger

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeBudgetService struct {
	budgets []Budget
	err     error
}

var _ BudgetService = (*fakeBudgetService)(nil)

func (s *fakeBudgetService) SetBudget(
	ctx context.Context,
	budget Budget,
) error {
	if s.err != nil {
		return s.err
	}

	if err := budget.Validate(); err != nil {
		return err
	}

	s.budgets = append(s.budgets, budget)

	return nil
}

func (s *fakeBudgetService) ListBudgets(
	ctx context.Context,
) ([]Budget, error) {
	return s.budgets, nil
}

func TestLoadBudgets(t *testing.T) {
	ctx := context.Background()

	data := `[
        {
            "Category": "Food",
            "Limit": 5000,
            "Period": "monthly"
        },
        {
            "Category": "Transport",
            "Limit": 3000,
            "Period": "monthly"
        }
    ]`

	svc := &fakeBudgetService{}

	err := LoadBudgets(ctx, strings.NewReader(data), svc)
	if err != nil {
		t.Fatalf("failed to load budgets: %v", err)
	}

	if len(svc.budgets) != 2 {
		t.Fatalf(
			"expected 2 budgets, got %d",
			len(svc.budgets),
		)
	}

	if svc.budgets[0].Category != "Food" ||
		svc.budgets[0].Limit != 5000 {
		t.Errorf("unexpected first budget: %v", svc.budgets[0])
	}

	if svc.budgets[1].Category != "Transport" ||
		svc.budgets[1].Limit != 3000 {
		t.Errorf("unexpected second budget: %v", svc.budgets[1])
	}
}

func TestLoadBudgetsInvalidJSON(t *testing.T) {
	ctx := context.Background()

	svc := &fakeBudgetService{}

	err := LoadBudgets(
		ctx,
		strings.NewReader(`invalid json`),
		svc,
	)

	if err == nil {
		t.Fatal("expected JSON decoding error")
	}

	if len(svc.budgets) != 0 {
		t.Error("expected no saved budgets")
	}
}

func TestLoadBudgetsInvalidBudget(t *testing.T) {
	ctx := context.Background()

	svc := &fakeBudgetService{}

	data := `[
        {
            "Category": "Food",
            "Limit": 0
        }
    ]`

	err := LoadBudgets(ctx, strings.NewReader(data), svc)

	if !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}

	if len(svc.budgets) != 0 {
		t.Error("expected no saved budgets")
	}
}

func TestLoadBudgetsServiceError(t *testing.T) {
	ctx := context.Background()

	expectedErr := errors.New("service error")

	svc := &fakeBudgetService{
		err: expectedErr,
	}

	data := `[
        {
            "Category": "Food",
            "Limit": 5000
        }
    ]`

	err := LoadBudgets(ctx, strings.NewReader(data), svc)

	if !errors.Is(err, expectedErr) {
		t.Errorf("expected %v, got %v", expectedErr, err)
	}

	if len(svc.budgets) != 0 {
		t.Error("expected no saved budgets")
	}
}
