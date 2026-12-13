package domain

import (
	"errors"
	"testing"
	"time"
)

func TestTransactionValidate(t *testing.T) {
	validDate := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		tx      Transaction
		wantErr string
	}{
		{
			name: "out of range", tx: Transaction{Amount: 1e12, Date: validDate, Category: "Food"}, wantErr: "amount out of range",
		}, {
			name: "valid transaction",
			tx: Transaction{
				Amount:   1000,
				Category: "Food",
				Date:     validDate,
			},
		},
		{
			name:    "fraction of a cent",
			tx:      Transaction{Category: "Food", Amount: 0.001, Date: validDate},
			wantErr: "amount must have at most 2 decimal places",
		},
		{
			name: "zero amount",
			tx: Transaction{
				Amount:   0,
				Category: "Food",
				Date:     validDate,
			},
			wantErr: "amount must be > 0",
		},
		{
			name: "negative amount",
			tx: Transaction{
				Amount:   -100,
				Category: "Food",
				Date:     validDate,
			},
			wantErr: "amount must be > 0",
		},
		{
			name: "empty category",
			tx: Transaction{
				Amount:   1000,
				Category: "",
				Date:     validDate,
			},
			wantErr: "category cannot be empty",
		},
		{
			name: "empty date",
			tx: Transaction{
				Amount:   1000,
				Category: "Food",
			},
			wantErr: "date cannot be empty",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.tx.Validate()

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
