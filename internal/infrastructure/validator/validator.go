package validator

import (
	"github.com/go-playground/validator/v10"
)

// NewValidator initializes and returns a new go-playground/validator instance
func NewValidator() *validator.Validate {
	return validator.New(validator.WithRequiredStructEnabled())
}
