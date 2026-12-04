package security_test

import (
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/security"
)

func TestPasetoMaker(t *testing.T) {
	cfg := &config.Config{
		TokenSymmetricKey: "12345678901234567890123456789012",
	}

	maker, err := security.NewPasetoMaker(cfg)
	if err != nil {
		t.Fatalf("expected no error creating paseto maker, got %v", err)
	}

	userID := "usr-v7-123456"
	duration := 1 * time.Minute

	token, payload, err := maker.CreateToken(userID, duration)
	if err != nil {
		t.Fatalf("expected no error creating token, got %v", err)
	}
	if token == "" {
		t.Error("expected non-empty token string")
	}
	if payload == nil {
		t.Fatal("expected non-nil token payload")
	}

	verifiedPayload, err := maker.VerifyToken(token)
	if err != nil {
		t.Fatalf("expected token verification to succeed, got %v", err)
	}

	if verifiedPayload.UserID != userID {
		t.Errorf("expected user ID '%s', got '%s'", userID, verifiedPayload.UserID)
	}
}

func TestPasetoMaker_ExpiredToken(t *testing.T) {
	cfg := &config.Config{
		TokenSymmetricKey: "12345678901234567890123456789012",
	}

	maker, _ := security.NewPasetoMaker(cfg)
	token, _, err := maker.CreateToken("usr-123", -1*time.Minute)
	if err != nil {
		t.Fatalf("expected no error creating expired token, got %v", err)
	}

	_, err = maker.VerifyToken(token)
	if err == nil {
		t.Error("expected error for expired token, got nil")
	}
}
