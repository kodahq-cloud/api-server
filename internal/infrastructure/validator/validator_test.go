package validator_test

import (
	"testing"

	"github.com/kodahq-cloud/api-server/internal/infrastructure/validator"
)

func TestNewValidator(t *testing.T) {
	v := validator.NewValidator()
	if v == nil {
		t.Fatal("expected non-nil validator instance")
	}

	type sample struct {
		Email string `validate:"required,email"`
	}

	err := v.Struct(sample{Email: "invalid-email"})
	if err == nil {
		t.Error("expected validation error for invalid email")
	}

	err = v.Struct(sample{Email: "valid@example.com"})
	if err != nil {
		t.Errorf("expected validation to pass, got: %v", err)
	}
}
