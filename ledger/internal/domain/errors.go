package domain

import "errors"

var ErrInvalidInput = errors.New("invalid input")
var ErrBudgetExceeded = errors.New("budget exceeded")

type validationError string

func (e validationError) Error() string { return string(e) }
func (e validationError) Unwrap() error { return ErrInvalidInput }
