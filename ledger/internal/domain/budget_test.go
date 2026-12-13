package domain

import (
	"errors"
	"testing"
)

func TestBudgetValidate(t *testing.T) {
	tests := []struct {
		name    string
		budget  Budget
		wantErr string
	}{
		{name: "out of range", budget: Budget{Limit: 1e12, Category: "Food"}, wantErr: "budget limit out of range"},
		{
			name: "valid budget",
			budget: Budget{
				Category: "Food",
				Limit:    5000,
			},
		},
		{
			name:    "fraction of a cent",
			budget:  Budget{Category: "Food", Limit: 0.001},
			wantErr: "budget limit must have at most 2 decimal places",
		},
		{
			name: "zero limit",
			budget: Budget{
				Category: "Food",
				Limit:    0,
			},
			wantErr: "budget limit must be > 0",
		},
		{
			name: "negative limit",
			budget: Budget{
				Category: "Food",
				Limit:    -1000,
			},
			wantErr: "budget limit must be > 0",
		},
		{
			name: "empty category",
			budget: Budget{
				Category: "",
				Limit:    5000,
			},
			wantErr: "category cannot be empty",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.budget.Validate()

			if tt.wantErr == "" {
				if err != nil {
					t.Errorf("expected nil, got %v", err)
				}
				return
			}
			if !errors.Is(err, ErrInvalidInput) || err.Error() != tt.wantErr {
				t.Errorf("expected ErrInvalidInput with message %q, got %v", tt.wantErr, err)
			}
		})
	}
}
