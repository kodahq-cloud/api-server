package utils_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/kodahq-cloud/api-server/pkg/utils"
)

func TestAppError(t *testing.T) {
	origErr := errors.New("token expired")
	err := utils.NewAppError(http.StatusForbidden, "access denied", origErr)
	if err.Code != http.StatusForbidden {
		t.Errorf("expected status code 403, got %d", err.Code)
	}
	if err.Error() != "access denied: token expired" {
		t.Errorf("expected formatted error message, got %s", err.Error())
	}
	if !errors.Is(err.Unwrap(), origErr) {
		t.Errorf("expected unwrapped error to match original error")
	}

	errNoOrig := utils.NewAppError(http.StatusBadRequest, "bad request")
	if errNoOrig.Error() != "bad request" {
		t.Errorf("expected 'bad request', got '%s'", errNoOrig.Error())
	}
	if errNoOrig.Unwrap() != nil {
		t.Errorf("expected nil unwrapped error")
	}
}
