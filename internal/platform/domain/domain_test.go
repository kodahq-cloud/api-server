package domain_test

import (
	"context"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
)

func TestTokenPayload_Valid(t *testing.T) {
	validPayload := &domain.TokenPayload{
		ID:        "token-1",
		UserID:    "user-1",
		IssuedAt:  time.Now().Add(-1 * time.Hour),
		ExpiredAt: time.Now().Add(1 * time.Hour),
	}
	if err := validPayload.Valid(); err != nil {
		t.Errorf("expected valid payload, got error: %v", err)
	}

	expiredPayload := &domain.TokenPayload{
		ID:        "token-2",
		UserID:    "user-2",
		IssuedAt:  time.Now().Add(-2 * time.Hour),
		ExpiredAt: time.Now().Add(-1 * time.Hour),
	}
	if err := expiredPayload.Valid(); err == nil {
		t.Error("expected error for expired payload, got nil")
	}
}

func TestGetAuthPayload(t *testing.T) {
	payload := &domain.TokenPayload{
		ID:     "tok-123",
		UserID: "usr-456",
	}

	ctx := context.WithValue(context.Background(), domain.AuthorizationPayloadKey, payload)
	extracted, ok := domain.GetAuthPayload(ctx)
	if !ok || extracted == nil || extracted.UserID != "usr-456" {
		t.Errorf("expected to extract valid auth payload from context")
	}

	emptyCtx := context.Background()
	_, ok = domain.GetAuthPayload(emptyCtx)
	if ok {
		t.Error("expected ok=false for context without auth payload")
	}
}

func TestUser_ToResponse(t *testing.T) {
	now := time.Now()
	user := &domain.User{
		ID:                  "usr-1",
		Name:                "John",
		Email:               "john@example.com",
		EmailVerified:       true,
		Password:            "secret",
		PublicKey:           "pub-key",
		EncryptedPrivateKey: "enc-priv-key",
		CreatedAt:           now,
		UpdatedAt:           now,
	}

	resp := user.ToResponse()
	if resp.ID != user.ID || resp.Name != user.Name || resp.Email != user.Email || !resp.EmailVerified || resp.PublicKey != user.PublicKey || resp.EncryptedPrivateKey != user.EncryptedPrivateKey {
		t.Errorf("unexpected user response mapping: %+v", resp)
	}
}
