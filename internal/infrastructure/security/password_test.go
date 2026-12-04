package security_test

import (
	"testing"

	"github.com/kodahq-cloud/api-server/internal/infrastructure/security"
)

func TestPasswordHashing(t *testing.T) {
	password := "mySecretPass123"

	hashed, err := security.HashPassword(password)
	if err != nil {
		t.Fatalf("expected no error hashing password, got: %v", err)
	}

	if hashed == password {
		t.Error("hashed password should not equal original password")
	}

	if err := security.CheckPassword(password, hashed); err != nil {
		t.Errorf("expected correct password to pass check, got: %v", err)
	}

	if err := security.CheckPassword("wrongpassword", hashed); err == nil {
		t.Error("expected wrong password to fail check")
	}
}
