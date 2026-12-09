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

func TestDefaultAdminBcryptHash(t *testing.T) {
	hash := "$2b$10$bFOny39i3AHJv./B/sCEAeuOOtbMtjP6iRdw6rcV1vnyilPf7TyOa"
	if err := security.CheckPassword("sa@passsa", hash); err != nil {
		t.Errorf("expected default admin password to match hash, got: %v", err)
	}
}
