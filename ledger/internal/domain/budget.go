package domain

import (
	"math"
	"strings"
)

type Budget struct {
	Category string
	Limit    float64
	Period   string
}

func (b Budget) Validate() error {
	if math.IsNaN(b.Limit) || math.IsInf(b.Limit, 0) || b.Limit >= 1e12 {
		return validationError("budget limit out of range")
	}
	if b.Limit <= 0 {
		return validationError("budget limit must be > 0")
	}
	if math.Round(b.Limit*100)/100 != b.Limit {
		return validationError("budget limit must have at most 2 decimal places")
	}

	if strings.TrimSpace(b.Category) == "" {
		return validationError("category cannot be empty")
	}

	return nil
}
