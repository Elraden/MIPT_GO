package domain

import (
	"math"
	"time"
)

type Transaction struct {
	ID          int
	Amount      float64
	Category    string
	Description string
	Date        time.Time
}

func (tx Transaction) Validate() error {
	if tx.Amount <= 0 {
		return validationError("amount must be > 0")
	}
	if math.Round(tx.Amount*100)/100 != tx.Amount {
		return validationError("amount must have at most 2 decimal places")
	}

	if tx.Category == "" {
		return validationError("category cannot be empty")
	}

	if tx.Date.IsZero() {
		return validationError("date cannot be empty")
	}
	return nil
}
