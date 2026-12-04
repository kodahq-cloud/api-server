package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/security"
	"github.com/kodahq-cloud/api-server/internal/service"
)

func TestAuthService_RefreshToken_Comprehensive(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	// Create verified user
	_ = repo.Create(context.Background(), &domain.User{
		ID:            "usr-refresh-1",
		Email:         "refresh@example.com",
		EmailVerified: true,
	})

	// 1. Success
	validRefreshToken, payload, _ := pasetoMaker.CreateToken("usr-refresh-1", 24*time.Hour)
	_ = cacheStore.SetRefreshToken(context.Background(), payload.ID, "usr-refresh-1", 24*time.Hour)

	tokens, err := authSvc.RefreshToken(context.Background(), domain.RefreshTokenRequest{RefreshToken: validRefreshToken})
	if err != nil {
		t.Fatalf("expected RefreshToken to succeed: %v", err)
	}
	if tokens.AccessToken == "" || tokens.RefreshToken == "" {
		t.Errorf("expected non-empty tokens: %+v", tokens)
	}

	// 2. Empty token
	_, err = authSvc.RefreshToken(context.Background(), domain.RefreshTokenRequest{RefreshToken: ""})
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}

	// 3. Corrupted token
	_, err = authSvc.RefreshToken(context.Background(), domain.RefreshTokenRequest{RefreshToken: "invalid-token-string"})
	if !errors.Is(err, domain.ErrInvalidRefreshToken) {
		t.Errorf("expected ErrInvalidRefreshToken, got %v", err)
	}

	// 4. Token without Redis session
	validTokenNoSession, _, _ := pasetoMaker.CreateToken("usr-refresh-1", 24*time.Hour)
	_, err = authSvc.RefreshToken(context.Background(), domain.RefreshTokenRequest{RefreshToken: validTokenNoSession})
	if !errors.Is(err, domain.ErrInvalidRefreshToken) {
		t.Errorf("expected ErrInvalidRefreshToken without session, got %v", err)
	}
}

func TestAuthService_ResendOTP_EdgeCases(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	// 1. Empty email
	err := authSvc.ResendOTP(context.Background(), domain.ResendOTPRequest{Email: ""})
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}

	// 2. User not found
	err = authSvc.ResendOTP(context.Background(), domain.ResendOTPRequest{Email: "missing@example.com"})
	if !errors.Is(err, domain.ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound, got %v", err)
	}
}

func TestAuthService_VerifyOTP_EdgeCases(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	// 1. Empty input
	err := authSvc.VerifyOTP(context.Background(), domain.VerifyOTPRequest{Email: "", OTP: "123456"})
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}

	// 2. User not found
	err = authSvc.VerifyOTP(context.Background(), domain.VerifyOTPRequest{Email: "unknown@example.com", OTP: "123456"})
	if !errors.Is(err, domain.ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound, got %v", err)
	}
}
