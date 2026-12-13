package domain

import "math"

type Budget struct {
	Category string
	Limit    float64
	Period   string
}

func (b Budget) Validate() error {
	if b.Limit <= 0 {
		return validationError("budget limit must be > 0")
	}
	if math.Round(b.Limit*100)/100 != b.Limit {
		return validationError("budget limit must have at most 2 decimal places")
	}

	if b.Category == "" {
		return validationError("category cannot be empty")
	}

	return nil
}
