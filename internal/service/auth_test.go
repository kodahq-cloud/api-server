package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/security"
	"github.com/kodahq-cloud/api-server/internal/service"
)

func TestAuthService_Register_Success(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	pubPEM, privPEM, err := security.GenerateRSAKeyPair()
	if err != nil {
		t.Fatalf("failed to generate RSA key pair: %v", err)
	}

	resp, err := authSvc.Register(context.Background(), domain.RegisterRequest{
		Name:      "John Doe",
		Email:     "john@example.com",
		Password:  "password123",
		PublicKey: pubPEM,
	})
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	if resp.Name != "John Doe" {
		t.Errorf("expected name 'John Doe', got '%s'", resp.Name)
	}
	if resp.Email != "john@example.com" {
		t.Errorf("expected email 'john@example.com', got '%s'", resp.Email)
	}
	if resp.PublicKey == "" {
		t.Error("expected non-empty public_key in response")
	}
	if resp.EmailVerified != false {
		t.Errorf("expected email_verified to be false, got %v", resp.EmailVerified)
	}

	// Verify workspace and owner member were created
	workspaces, err := wsRepo.ListUserWorkspaces(context.Background(), resp.ID, nil)
	if err != nil {
		t.Fatalf("failed to list user workspaces: %v", err)
	}
	if len(workspaces) != 1 {
		t.Fatalf("expected 1 default workspace, got %d", len(workspaces))
	}

	ws := workspaces[0]
	if ws.Name == "" {
		t.Error("expected non-empty workspace name")
	}
	if ws.Role != domain.WorkspaceRoleOwner {
		t.Errorf("expected role '%s', got '%s'", domain.WorkspaceRoleOwner, ws.Role)
	}
	if ws.Status != domain.WorkspaceStatusActive {
		t.Errorf("expected workspace status 'active', got '%s'", ws.Status)
	}
	if ws.DEKEncrypted == "" {
		t.Error("expected non-empty encrypted DEK")
	}

	// Verify DEK can be decrypted using the user's RSA private key
	decryptedDEK, err := security.DecryptWithPrivateKey(ws.DEKEncrypted, privPEM)
	if err != nil {
		t.Fatalf("failed to decrypt DEK with RSA private key: %v", err)
	}
	if len(decryptedDEK) == 0 {
		t.Error("expected non-empty decrypted DEK")
	}

	// Verify workspace name is encrypted and decryptable with DEK
	decryptedWSName, err := security.DecryptAES(ws.Name, string(decryptedDEK))
	if err != nil {
		t.Fatalf("failed to decrypt workspace name with DEK: %v", err)
	}
	if decryptedWSName != "John's Workspace" {
		t.Errorf("expected decrypted workspace name \"John's Workspace\", got '%s'", decryptedWSName)
	}

	// Verify OTP email was sent and OTP saved in cache
	sentOTP, ok := emailSender.sentOTPs["john@example.com"]
	if !ok || len(sentOTP) != 6 {
		t.Errorf("expected 6-digit OTP email to be sent, got: %s", sentOTP)
	}

	cachedOTP, _ := cacheStore.GetOTP(context.Background(), "john@example.com")
	if cachedOTP == "" {
		t.Error("expected OTP to be stored in cache store")
	}
}

func TestAuthService_VerifyOTP_Success(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	_, err := authSvc.Register(context.Background(), domain.RegisterRequest{
		Name:     "Jane Doe",
		Email:    "jane@example.com",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("failed to register user: %v", err)
	}

	sentOTP := emailSender.sentOTPs["jane@example.com"]

	err = authSvc.VerifyOTP(context.Background(), domain.VerifyOTPRequest{
		Email: "jane@example.com",
		OTP:   sentOTP,
	})
	if err != nil {
		t.Fatalf("expected OTP verification to succeed, got: %v", err)
	}

	u, _ := repo.FindByEmail(context.Background(), "jane@example.com")
	if !u.EmailVerified {
		t.Error("expected user email_verified to be true")
	}
}

func TestAuthService_ResendOTP_RateLimit(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	_, _ = authSvc.Register(context.Background(), domain.RegisterRequest{
		Name:     "Rate Limit User",
		Email:    "ratelimit@example.com",
		Password: "password123",
	})

	// Immediate resend should fail due to 3-minute rate limit in Redis
	err := authSvc.ResendOTP(context.Background(), domain.ResendOTPRequest{
		Email: "ratelimit@example.com",
	})
	if err == nil {
		t.Error("expected rate limit error on immediate resend OTP")
	}

	// Expire cooldown manually in mockCacheStore
	delete(cacheStore.cooldowns, "ratelimit@example.com")

	// Now resend should succeed
	err = authSvc.ResendOTP(context.Background(), domain.ResendOTPRequest{
		Email: "ratelimit@example.com",
	})
	if err != nil {
		t.Errorf("expected resend OTP to succeed after cooldown, got: %v", err)
	}
}

func TestAuthService_Register_ValidationError(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	_, err := authSvc.Register(context.Background(), domain.RegisterRequest{
		Name:     "",
		Email:    "john@example.com",
		Password: "password123",
	})

	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}
}

func TestAuthService_Login_Success(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := &config.Config{
		TokenSymmetricKey:    "12345678901234567890123456789012",
		TokenDuration:        1 * time.Hour,
		RefreshTokenDuration: 48 * time.Hour,
		OTPEncryptionKey:     "12345678901234567890123456789012",
		OTPExpiration:        10 * time.Minute,
		OTPCooldown:          3 * time.Minute,
		MaxLoginAttempts:     3,
		LoginLockoutDuration: 5 * time.Minute,
	}
	pasetoMaker, _ := security.NewPasetoMaker(cfg)

	// Seed verified user with pre-hashed password
	_ = repo.Create(context.Background(), &domain.User{
		ID:            "usr-100",
		Name:          "Test User",
		Email:         "test@example.com",
		EmailVerified: true,
		Password:      "secretpassword",
	})

	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	resp, err := authSvc.Login(context.Background(), domain.LoginRequest{
		Email:    "test@example.com",
		Password: "secretpassword",
	})
	if err != nil {
		t.Fatalf("expected login to succeed, got %v", err)
	}

	if resp.AccessToken == "" {
		t.Error("expected non-empty PASETO access token")
	}
	if resp.RefreshToken == "" {
		t.Error("expected non-empty PASETO refresh token")
	}
	if resp.User.Email != "test@example.com" {
		t.Errorf("expected user email 'test@example.com', got '%s'", resp.User.Email)
	}
}

func TestAuthService_RefreshToken_Success(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := &config.Config{
		TokenSymmetricKey:    "12345678901234567890123456789012",
		TokenDuration:        1 * time.Hour,
		RefreshTokenDuration: 48 * time.Hour,
		OTPEncryptionKey:     "12345678901234567890123456789012",
		OTPExpiration:        10 * time.Minute,
		OTPCooldown:          3 * time.Minute,
		MaxLoginAttempts:     3,
		LoginLockoutDuration: 5 * time.Minute,
	}
	pasetoMaker, _ := security.NewPasetoMaker(cfg)

	_ = repo.Create(context.Background(), &domain.User{
		ID:            "usr-100",
		Name:          "Refresh User",
		Email:         "refresh@example.com",
		EmailVerified: true,
		Password:      "secretpassword",
	})

	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	loginResp, err := authSvc.Login(context.Background(), domain.LoginRequest{
		Email:    "refresh@example.com",
		Password: "secretpassword",
	})
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}

	refreshResp, err := authSvc.RefreshToken(context.Background(), domain.RefreshTokenRequest{
		RefreshToken: loginResp.RefreshToken,
	})
	if err != nil {
		t.Fatalf("expected refresh token to succeed, got %v", err)
	}

	if refreshResp.AccessToken == "" || refreshResp.RefreshToken == "" {
		t.Error("expected non-empty rotated access and refresh tokens")
	}

	// Old refresh token should be revoked (rotation)
	_, err = authSvc.RefreshToken(context.Background(), domain.RefreshTokenRequest{
		RefreshToken: loginResp.RefreshToken,
	})
	if !errors.Is(err, domain.ErrInvalidRefreshToken) {
		t.Errorf("expected reused refresh token to fail with ErrInvalidRefreshToken, got %v", err)
	}
}

func TestAuthService_Login_UnverifiedEmail(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := &config.Config{
		TokenSymmetricKey:    "12345678901234567890123456789012",
		TokenDuration:        1 * time.Hour,
		RefreshTokenDuration: 48 * time.Hour,
		OTPEncryptionKey:     "12345678901234567890123456789012",
		OTPExpiration:        10 * time.Minute,
		OTPCooldown:          3 * time.Minute,
		MaxLoginAttempts:     3,
		LoginLockoutDuration: 5 * time.Minute,
	}
	pasetoMaker, _ := security.NewPasetoMaker(cfg)

	// Seed unverified user
	_ = repo.Create(context.Background(), &domain.User{
		ID:            "usr-101",
		Name:          "Unverified User",
		Email:         "unverified@example.com",
		EmailVerified: false,
		Password:      "secretpassword",
	})

	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	_, err := authSvc.Login(context.Background(), domain.LoginRequest{
		Email:    "unverified@example.com",
		Password: "secretpassword",
	})

	if !errors.Is(err, domain.ErrEmailNotVerified) {
		t.Errorf("expected ErrEmailNotVerified, got %v", err)
	}
}

func TestAuthService_Login_LockoutAfter3FailedAttempts(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := &config.Config{
		TokenSymmetricKey:    "12345678901234567890123456789012",
		TokenDuration:        1 * time.Hour,
		RefreshTokenDuration: 48 * time.Hour,
		OTPEncryptionKey:     "12345678901234567890123456789012",
		OTPExpiration:        10 * time.Minute,
		OTPCooldown:          3 * time.Minute,
		MaxLoginAttempts:     3,
		LoginLockoutDuration: 5 * time.Minute,
	}
	pasetoMaker, _ := security.NewPasetoMaker(cfg)

	_ = repo.Create(context.Background(), &domain.User{
		ID:            "usr-102",
		Name:          "Lockout User",
		Email:         "lockout@example.com",
		EmailVerified: true,
		Password:      "secretpassword",
	})

	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	// Fail 1
	_, err := authSvc.Login(context.Background(), domain.LoginRequest{Email: "lockout@example.com", Password: "wrong1"})
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Errorf("attempt 1: expected ErrInvalidCredentials, got %v", err)
	}

	// Fail 2
	_, err = authSvc.Login(context.Background(), domain.LoginRequest{Email: "lockout@example.com", Password: "wrong2"})
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Errorf("attempt 2: expected ErrInvalidCredentials, got %v", err)
	}

	// Fail 3 -> Should block account for 5 minutes in Redis
	_, err = authSvc.Login(context.Background(), domain.LoginRequest{Email: "lockout@example.com", Password: "wrong3"})
	if !errors.Is(err, domain.ErrAccountLocked) {
		t.Errorf("attempt 3: expected ErrAccountLocked, got %v", err)
	}

	// Attempt 4 even with correct password should be rejected while locked in Redis
	_, err = authSvc.Login(context.Background(), domain.LoginRequest{Email: "lockout@example.com", Password: "secretpassword"})
	if !errors.Is(err, domain.ErrAccountLocked) {
		t.Errorf("attempt 4 (correct pwd while locked): expected ErrAccountLocked, got %v", err)
	}
}

func TestAuthService_ForgotPassword_Success(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	_ = repo.Create(context.Background(), &domain.User{
		ID:            "usr-300",
		Name:          "Forgot User",
		Email:         "forgot@example.com",
		EmailVerified: true,
		Password:      "oldpassword",
	})

	err := authSvc.ForgotPassword(context.Background(), domain.ForgotPasswordRequest{
		Email: "forgot@example.com",
	})
	if err != nil {
		t.Fatalf("expected forgot password to succeed, got %v", err)
	}

	otp, ok := emailSender.sentOTPs["forgot@example.com"]
	if !ok || len(otp) != 6 {
		t.Errorf("expected 6-digit OTP in sent emails, got '%s'", otp)
	}
}

func TestAuthService_ForgotPassword_UserNotFound(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	err := authSvc.ForgotPassword(context.Background(), domain.ForgotPasswordRequest{
		Email: "notfound@example.com",
	})
	if !errors.Is(err, domain.ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound, got %v", err)
	}
}

func TestAuthService_ResetPassword_Success(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	_ = repo.Create(context.Background(), &domain.User{
		ID:            "usr-400",
		Name:          "Reset User",
		Email:         "reset@example.com",
		EmailVerified: true,
		Password:      "oldpassword",
	})

	_ = authSvc.ForgotPassword(context.Background(), domain.ForgotPasswordRequest{
		Email: "reset@example.com",
	})

	sentOTP := emailSender.sentOTPs["reset@example.com"]

	err := authSvc.ResetPassword(context.Background(), domain.ResetPasswordRequest{
		Email:       "reset@example.com",
		OTP:         sentOTP,
		NewPassword: "newsecretpassword",
	})
	if err != nil {
		t.Fatalf("expected reset password to succeed, got %v", err)
	}

	// Verify user can now log in with new password
	loginResp, err := authSvc.Login(context.Background(), domain.LoginRequest{
		Email:    "reset@example.com",
		Password: "newsecretpassword",
	})
	if err != nil {
		t.Fatalf("expected login with new password to succeed, got %v", err)
	}
	if loginResp.AccessToken == "" {
		t.Error("expected valid access token after login with reset password")
	}
}

func TestAuthService_ResetPassword_InvalidOTP(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	_ = repo.Create(context.Background(), &domain.User{
		ID:            "usr-500",
		Name:          "Reset User 2",
		Email:         "reset2@example.com",
		EmailVerified: true,
		Password:      "oldpassword",
	})

	_ = authSvc.ForgotPassword(context.Background(), domain.ForgotPasswordRequest{
		Email: "reset2@example.com",
	})

	err := authSvc.ResetPassword(context.Background(), domain.ResetPasswordRequest{
		Email:       "reset2@example.com",
		OTP:         "000000",
		NewPassword: "newsecretpassword",
	})
	if !errors.Is(err, domain.ErrOTPInvalid) {
		t.Errorf("expected ErrOTPInvalid, got %v", err)
	}
}

func TestAuthService_Register_UserAlreadyExists(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	_ = repo.Create(context.Background(), &domain.User{
		ID:    "existing-1",
		Email: "duplicate@example.com",
	})

	_, err := authSvc.Register(context.Background(), domain.RegisterRequest{
		Name:     "Duplicate",
		Email:    "duplicate@example.com",
		Password: "password123",
	})
	if !errors.Is(err, domain.ErrUserAlreadyExists) {
		t.Errorf("expected ErrUserAlreadyExists, got %v", err)
	}
}

func TestAuthService_VerifyOTP_Errors(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	// Invalid input (empty)
	err := authSvc.VerifyOTP(context.Background(), domain.VerifyOTPRequest{})
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}

	// User not found
	err = authSvc.VerifyOTP(context.Background(), domain.VerifyOTPRequest{
		Email: "nonexistent@example.com",
		OTP:   "123456",
	})
	if !errors.Is(err, domain.ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound, got %v", err)
	}

	// User exists but OTP expired/not found in Redis
	_ = repo.Create(context.Background(), &domain.User{
		ID:    "usr-otp-exp",
		Email: "expired@example.com",
	})
	err = authSvc.VerifyOTP(context.Background(), domain.VerifyOTPRequest{
		Email: "expired@example.com",
		OTP:   "123456",
	})
	if !errors.Is(err, domain.ErrOTPExpired) {
		t.Errorf("expected ErrOTPExpired, got %v", err)
	}
}

func TestAuthService_ResendOTP_Errors(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	// Empty input
	err := authSvc.ResendOTP(context.Background(), domain.ResendOTPRequest{})
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}

	// User not found
	err = authSvc.ResendOTP(context.Background(), domain.ResendOTPRequest{Email: "missing@example.com"})
	if !errors.Is(err, domain.ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound, got %v", err)
	}
}

func TestAuthService_RefreshToken_Errors(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	// Empty input
	_, err := authSvc.RefreshToken(context.Background(), domain.RefreshTokenRequest{})
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}

	// Invalid token string
	_, err = authSvc.RefreshToken(context.Background(), domain.RefreshTokenRequest{RefreshToken: "invalid-token"})
	if !errors.Is(err, domain.ErrInvalidRefreshToken) {
		t.Errorf("expected ErrInvalidRefreshToken, got %v", err)
	}

	// Valid token format but not in Redis cache (revoked)
	token, _, _ := pasetoMaker.CreateToken("usr-x", 1*time.Hour)
	_, err = authSvc.RefreshToken(context.Background(), domain.RefreshTokenRequest{RefreshToken: token})
	if !errors.Is(err, domain.ErrInvalidRefreshToken) {
		t.Errorf("expected ErrInvalidRefreshToken for revoked token, got %v", err)
	}
}

func TestAuthService_ForgotPassword_RateLimitAndValidation(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	// Empty input
	err := authSvc.ForgotPassword(context.Background(), domain.ForgotPasswordRequest{})
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}

	_ = repo.Create(context.Background(), &domain.User{
		ID:            "usr-rate",
		Email:         "rate@example.com",
		EmailVerified: true,
		Password:      "pwd",
	})

	// First request succeeds
	err = authSvc.ForgotPassword(context.Background(), domain.ForgotPasswordRequest{Email: "rate@example.com"})
	if err != nil {
		t.Fatalf("expected first forgot password request to succeed: %v", err)
	}

	// Immediate second request triggers rate limit cooldown
	err = authSvc.ForgotPassword(context.Background(), domain.ForgotPasswordRequest{Email: "rate@example.com"})
	if err == nil {
		t.Error("expected rate limit error on immediate second forgot password request")
	}
}

func TestAuthService_ResetPassword_Errors(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	// Empty input
	err := authSvc.ResetPassword(context.Background(), domain.ResetPasswordRequest{})
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}

	// User not found
	err = authSvc.ResetPassword(context.Background(), domain.ResetPasswordRequest{
		Email:       "missing@example.com",
		OTP:         "123456",
		NewPassword: "newpassword123",
	})
	if !errors.Is(err, domain.ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound, got %v", err)
	}

	// User found, but OTP expired in Redis
	_ = repo.Create(context.Background(), &domain.User{
		ID:    "usr-reset-exp",
		Email: "expired-reset@example.com",
	})
	err = authSvc.ResetPassword(context.Background(), domain.ResetPasswordRequest{
		Email:       "expired-reset@example.com",
		OTP:         "123456",
		NewPassword: "newpassword123",
	})
	if !errors.Is(err, domain.ErrOTPExpired) {
		t.Errorf("expected ErrOTPExpired, got %v", err)
	}
}

func TestAuthService_Register_WithoutPublicKey(t *testing.T) {
	repo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	resp, err := authSvc.Register(context.Background(), domain.RegisterRequest{
		Name:      "No Key User",
		Email:     "nokey@example.com",
		Password:  "password123",
		PublicKey: "", // empty
	})
	if err != nil {
		t.Fatalf("expected register without public key to succeed: %v", err)
	}

	workspaces, _ := wsRepo.ListUserWorkspaces(context.Background(), resp.ID, nil)
	if len(workspaces) != 1 {
		t.Fatalf("expected 1 workspace created: got %d", len(workspaces))
	}
	if workspaces[0].DEKEncrypted == "" {
		t.Error("expected non-empty fallback encrypted DEK")
	}
}

func TestAuthService_Register_NilWorkspaceRepo(t *testing.T) {
	repo := newMockUserRepository()
	sessionRepo := newMockSessionRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, sessionRepo, nil, pasetoMaker, cacheStore, emailSender, cfg)

	resp, err := authSvc.Register(context.Background(), domain.RegisterRequest{
		Name:     "Standalone User",
		Email:    "standalone@example.com",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("expected register with nil ws repo to succeed: %v", err)
	}
	if resp.Email != "standalone@example.com" {
		t.Errorf("expected email 'standalone@example.com', got '%s'", resp.Email)
	}
	if resp.Theme != "system" {
		t.Errorf("expected default theme 'system', got '%s'", resp.Theme)
	}
}

func TestAuthService_Register_DefaultTimezoneAndLanguage(t *testing.T) {
	repo := newMockUserRepository()
	sessionRepo := newMockSessionRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, sessionRepo, nil, pasetoMaker, cacheStore, emailSender, cfg)

	resp, err := authSvc.Register(context.Background(), domain.RegisterRequest{
		Name:     "UTC User",
		Email:    "utc@example.com",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("expected register to succeed: %v", err)
	}
	if resp.Timezone != "UTC" {
		t.Errorf("expected default timezone 'UTC', got '%s'", resp.Timezone)
	}
	if resp.Language != "en" {
		t.Errorf("expected default language 'en', got '%s'", resp.Language)
	}
	if resp.Theme != "system" {
		t.Errorf("expected default theme 'system', got '%s'", resp.Theme)
	}

	saved, _ := repo.FindByID(context.Background(), resp.ID)
	if saved.Timezone != "UTC" {
		t.Errorf("expected saved user timezone 'UTC', got '%s'", saved.Timezone)
	}
	if saved.Language != "en" {
		t.Errorf("expected saved user language 'en', got '%s'", saved.Language)
	}
	if saved.Theme != "system" {
		t.Errorf("expected saved user theme 'system', got '%s'", saved.Theme)
	}
}

func TestAuthService_UpdateProfile_TimezoneLanguageTheme(t *testing.T) {
	repo := newMockUserRepository()
	sessionRepo := newMockSessionRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, sessionRepo, nil, pasetoMaker, cacheStore, emailSender, cfg)

	_ = repo.Create(context.Background(), &domain.User{
		ID:       "usr-profile-1",
		Name:     "Old Name",
		Email:    "profile@example.com",
		Timezone: "UTC",
		Language: "en",
		Theme:    "system",
	})

	// 1. Success updating name, timezone, language, and theme
	resp, err := authSvc.UpdateProfile(context.Background(), "usr-profile-1", "New Name", "Asia/Jakarta", "id", "dark")
	if err != nil {
		t.Fatalf("expected UpdateProfile to succeed: %v", err)
	}
	if resp.Name != "New Name" || resp.Timezone != "Asia/Jakarta" || resp.Language != "id" || resp.Theme != "dark" {
		t.Errorf("expected Name 'New Name', Timezone 'Asia/Jakarta', Language 'id', Theme 'dark', got '%s', '%s', '%s', '%s'", resp.Name, resp.Timezone, resp.Language, resp.Theme)
	}

	// 2. Error on invalid timezone
	_, err = authSvc.UpdateProfile(context.Background(), "usr-profile-1", "New Name", "Invalid/Timezone_X", "en", "light")
	if err == nil {
		t.Error("expected error for invalid timezone, got nil")
	}

	// 3. Error on unsupported language
	_, err = authSvc.UpdateProfile(context.Background(), "usr-profile-1", "New Name", "Asia/Tokyo", "fr", "light")
	if err == nil {
		t.Error("expected error for unsupported language, got nil")
	}

	// 4. Error on unsupported theme
	_, err = authSvc.UpdateProfile(context.Background(), "usr-profile-1", "New Name", "Asia/Tokyo", "ja", "neon")
	if err == nil {
		t.Error("expected error for unsupported theme, got nil")
	}

	// 5. Success updating to other supported themes (system, light)
	respSys, err := authSvc.UpdateProfile(context.Background(), "usr-profile-1", "", "", "", "system")
	if err != nil || respSys.Theme != "system" {
		t.Errorf("expected Theme 'system', got '%s', err: %v", respSys.Theme, err)
	}

	respLight, err := authSvc.UpdateProfile(context.Background(), "usr-profile-1", "", "", "", "light")
	if err != nil || respLight.Theme != "light" {
		t.Errorf("expected Theme 'light', got '%s', err: %v", respLight.Theme, err)
	}

	// 6. Error on all empty inputs
	_, err = authSvc.UpdateProfile(context.Background(), "usr-profile-1", "", "", "", "")
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput for empty inputs, got %v", err)
	}
}

func TestAuthService_SessionManagement_Max3Sessions(t *testing.T) {
	repo := newMockUserRepository()
	sessionRepo := newMockSessionRepository()
	cacheStore := newMockCacheStore()
	emailSender := newMockEmailSender()
	cfg := testConfig()
	pasetoMaker, _ := security.NewPasetoMaker(cfg)
	authSvc := service.NewAuthService(repo, sessionRepo, nil, pasetoMaker, cacheStore, emailSender, cfg)

	hashedPassword, _ := security.HashPassword("password123")
	_ = repo.Create(context.Background(), &domain.User{
		ID:            "usr-sess-1",
		Email:         "sessions@example.com",
		Password:      hashedPassword,
		EmailVerified: true,
	})

	// Login Session 1
	login1, err := authSvc.Login(context.Background(), domain.LoginRequest{
		Email:      "sessions@example.com",
		Password:   "password123",
		DeviceName: "MacBook Pro",
	})
	if err != nil {
		t.Fatalf("login 1 failed: %v", err)
	}

	// Login Session 2
	login2, err := authSvc.Login(context.Background(), domain.LoginRequest{
		Email:      "sessions@example.com",
		Password:   "password123",
		DeviceName: "Windows Desktop",
	})
	if err != nil {
		t.Fatalf("login 2 failed: %v", err)
	}

	// Login Session 3
	login3, err := authSvc.Login(context.Background(), domain.LoginRequest{
		Email:      "sessions@example.com",
		Password:   "password123",
		DeviceName: "Linux Laptop",
	})
	if err != nil {
		t.Fatalf("login 3 failed: %v", err)
	}

	// List sessions for user
	tokenPayload3, _ := pasetoMaker.VerifyToken(login3.RefreshToken)
	sessions, err := authSvc.ListSessions(context.Background(), "usr-sess-1", tokenPayload3.ID)
	if err != nil {
		t.Fatalf("list sessions failed: %v", err)
	}
	if len(sessions) != 3 {
		t.Fatalf("expected 3 active sessions, got %d", len(sessions))
	}

	// Login Session 4 -> Should evict oldest (Session 1)
	_, err = authSvc.Login(context.Background(), domain.LoginRequest{
		Email:      "sessions@example.com",
		Password:   "password123",
		DeviceName: "iPhone Client",
	})
	if err != nil {
		t.Fatalf("login 4 failed: %v", err)
	}

	// List sessions again -> should remain at 3
	sessionsAfter4, err := authSvc.ListSessions(context.Background(), "usr-sess-1", tokenPayload3.ID)
	if err != nil {
		t.Fatalf("list sessions after 4 failed: %v", err)
	}
	if len(sessionsAfter4) > 3 {
		t.Errorf("expected max 3 active sessions after 4th login, got %d", len(sessionsAfter4))
	}

	// Oldest token should be revoked from cache
	tokenPayload1, _ := pasetoMaker.VerifyToken(login1.RefreshToken)
	cached1, _ := cacheStore.GetRefreshToken(context.Background(), tokenPayload1.ID)
	if cached1 != "" {
		t.Errorf("expected session 1 refresh token to be deleted from cache, got %s", cached1)
	}

	// Test Revoke Session
	targetToRevoke := sessionsAfter4[0].ID
	err = authSvc.RevokeSession(context.Background(), "usr-sess-1", targetToRevoke)
	if err != nil {
		t.Fatalf("revoke session failed: %v", err)
	}

	// Test Revoke All Other Sessions
	tokenPayload2, _ := pasetoMaker.VerifyToken(login2.RefreshToken)
	err = authSvc.RevokeAllOtherSessions(context.Background(), "usr-sess-1", tokenPayload2.ID)
	if err != nil {
		t.Fatalf("revoke all other sessions failed: %v", err)
	}
}





