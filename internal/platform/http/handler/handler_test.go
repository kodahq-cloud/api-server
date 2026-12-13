package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/http/handler"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/validator"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"

)

type mockAuthService struct {
	ports.AuthService
	registerFunc       func(ctx context.Context, req domain.RegisterRequest) (*domain.UserResponse, error)
	verifyOTPFunc      func(ctx context.Context, req domain.VerifyOTPRequest) error
	resendOTPFunc      func(ctx context.Context, req domain.ResendOTPRequest) error
	forgotPasswordFunc func(ctx context.Context, req domain.ForgotPasswordRequest) error
	resetPasswordFunc  func(ctx context.Context, req domain.ResetPasswordRequest) error
	loginFunc          func(ctx context.Context, req domain.LoginRequest) (*domain.LoginResponse, error)
	refreshTokenFunc   func(ctx context.Context, req domain.RefreshTokenRequest) (*domain.RefreshTokenResponse, error)
}

func (m *mockAuthService) Register(ctx context.Context, req domain.RegisterRequest) (*domain.UserResponse, error) {
	if m.registerFunc != nil {
		return m.registerFunc(ctx, req)
	}
	return &domain.UserResponse{ID: "usr-1", Email: req.Email}, nil
}

func (m *mockAuthService) VerifyOTP(ctx context.Context, req domain.VerifyOTPRequest) error {
	if m.verifyOTPFunc != nil {
		return m.verifyOTPFunc(ctx, req)
	}
	return nil
}

func (m *mockAuthService) ResendOTP(ctx context.Context, req domain.ResendOTPRequest) error {
	if m.resendOTPFunc != nil {
		return m.resendOTPFunc(ctx, req)
	}
	return nil
}

func (m *mockAuthService) ForgotPassword(ctx context.Context, req domain.ForgotPasswordRequest) error {
	if m.forgotPasswordFunc != nil {
		return m.forgotPasswordFunc(ctx, req)
	}
	return nil
}

func (m *mockAuthService) ResetPassword(ctx context.Context, req domain.ResetPasswordRequest) error {
	if m.resetPasswordFunc != nil {
		return m.resetPasswordFunc(ctx, req)
	}
	return nil
}

func (m *mockAuthService) Login(ctx context.Context, req domain.LoginRequest) (*domain.LoginResponse, error) {
	if m.loginFunc != nil {
		return m.loginFunc(ctx, req)
	}
	return &domain.LoginResponse{AccessToken: "acc", RefreshToken: "ref"}, nil
}

func (m *mockAuthService) RefreshToken(ctx context.Context, req domain.RefreshTokenRequest) (*domain.RefreshTokenResponse, error) {
	if m.refreshTokenFunc != nil {
		return m.refreshTokenFunc(ctx, req)
	}
	return &domain.RefreshTokenResponse{AccessToken: "new-acc", RefreshToken: "new-ref"}, nil
}

func (m *mockAuthService) UpdateProfile(ctx context.Context, userID, name, timezone, language, theme string) (*domain.UserResponse, error) {
	return &domain.UserResponse{ID: userID, Name: name, Timezone: timezone, Language: language, Theme: theme}, nil
}

func (m *mockAuthService) RequestChangeEmail(ctx context.Context, userID, newEmail string) error {
	return nil
}

func (m *mockAuthService) VerifyChangeEmail(ctx context.Context, userID, newEmail, otp string) (*domain.UserResponse, error) {
	return &domain.UserResponse{ID: userID, Email: newEmail}, nil
}

func (m *mockAuthService) ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	return nil
}

func (m *mockAuthService) ListSessions(ctx context.Context, userID, currentTokenID string) ([]*domain.UserSessionResponse, error) {
	return []*domain.UserSessionResponse{}, nil
}

func (m *mockAuthService) RevokeSession(ctx context.Context, userID, sessionID string) error {
	return nil
}

func (m *mockAuthService) RevokeAllOtherSessions(ctx context.Context, userID, currentTokenID string) error {
	return nil
}

func (m *mockAuthService) Logout(ctx context.Context, tokenID string) error {
	return nil
}

func (m *mockAuthService) DowngradeToFree(ctx context.Context, userID string) (*domain.UserResponse, error) {
	return &domain.UserResponse{ID: userID, Plan: domain.SubscriptionPlanFree}, nil
}

type mockUserService struct {
	getUserByIDFunc   func(ctx context.Context, id string) (*domain.UserResponse, error)
	lookupByEmailFunc func(ctx context.Context, email string) (*domain.UserResponse, error)
	listUsersFunc     func(ctx context.Context, page, limit int) ([]*domain.UserResponse, error)
}

func (m *mockUserService) GetUserByID(ctx context.Context, id string) (*domain.UserResponse, error) {
	if m.getUserByIDFunc != nil {
		return m.getUserByIDFunc(ctx, id)
	}
	return &domain.UserResponse{ID: id, Name: "Test User"}, nil
}

func (m *mockUserService) LookupByEmail(ctx context.Context, email string) (*domain.UserResponse, error) {
	if m.lookupByEmailFunc != nil {
		return m.lookupByEmailFunc(ctx, email)
	}
	return &domain.UserResponse{ID: "usr-1", Email: email, Name: "Test User"}, nil
}

func (m *mockUserService) ListUsers(ctx context.Context, page, limit int) ([]*domain.UserResponse, error) {
	if m.listUsersFunc != nil {
		return m.listUsersFunc(ctx, page, limit)
	}
	return []*domain.UserResponse{}, nil
}

func TestAuthHandler_AllEndpoints(t *testing.T) {
	val := validator.NewValidator()
	authSvc := &mockAuthService{}
	h := handler.NewAuthHandler(authSvc, val)

	// 1. Register Success
	regBody, _ := json.Marshal(domain.RegisterRequest{
		Name:     "Test",
		Email:    "test@example.com",
		Password: "password123",
	})
	req := httptest.NewRequest("POST", "/api/auth/register", bytes.NewReader(regBody))
	rec := httptest.NewRecorder()
	h.Register(rec, req)
	if rec.Code != http.StatusCreated {
		t.Errorf("Register: expected 201 Created, got %d", rec.Code)
	}

	// Register Invalid Body
	req = httptest.NewRequest("POST", "/api/auth/register", bytes.NewReader([]byte("invalid json")))
	rec = httptest.NewRecorder()
	h.Register(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("Register invalid json: expected 400, got %d", rec.Code)
	}

	// Register Validation Error
	badReg, _ := json.Marshal(domain.RegisterRequest{Email: "not-an-email"})
	req = httptest.NewRequest("POST", "/api/auth/register", bytes.NewReader(badReg))
	rec = httptest.NewRecorder()
	h.Register(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("Register bad validation: expected 400, got %d", rec.Code)
	}

	// Register Service Error
	authSvc.registerFunc = func(ctx context.Context, req domain.RegisterRequest) (*domain.UserResponse, error) {
		return nil, domain.ErrUserAlreadyExists
	}
	req = httptest.NewRequest("POST", "/api/auth/register", bytes.NewReader(regBody))
	rec = httptest.NewRecorder()
	h.Register(rec, req)
	if rec.Code != http.StatusConflict {
		t.Errorf("Register conflict: expected 409, got %d", rec.Code)
	}

	// 2. VerifyOTP
	verifyBody, _ := json.Marshal(domain.VerifyOTPRequest{
		Email: "test@example.com",
		OTP:   "123456",
	})
	req = httptest.NewRequest("POST", "/api/auth/verify-otp", bytes.NewReader(verifyBody))
	rec = httptest.NewRecorder()
	h.VerifyOTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("VerifyOTP: expected 200, got %d", rec.Code)
	}

	// VerifyOTP invalid body & validation & error
	req = httptest.NewRequest("POST", "/api/auth/verify-otp", bytes.NewReader([]byte("{bad json")))
	rec = httptest.NewRecorder()
	h.VerifyOTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("VerifyOTP bad json: expected 400, got %d", rec.Code)
	}

	req = httptest.NewRequest("POST", "/api/auth/verify-otp", bytes.NewReader([]byte("{}")))
	rec = httptest.NewRecorder()
	h.VerifyOTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("VerifyOTP empty: expected 400, got %d", rec.Code)
	}

	authSvc.verifyOTPFunc = func(ctx context.Context, req domain.VerifyOTPRequest) error {
		return domain.ErrOTPInvalid
	}
	req = httptest.NewRequest("POST", "/api/auth/verify-otp", bytes.NewReader(verifyBody))
	rec = httptest.NewRecorder()
	h.VerifyOTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("VerifyOTP invalid OTP: expected 400, got %d", rec.Code)
	}

	// 3. ResendOTP
	resendBody, _ := json.Marshal(domain.ResendOTPRequest{
		Email: "test@example.com",
	})
	req = httptest.NewRequest("POST", "/api/auth/resend-otp", bytes.NewReader(resendBody))
	rec = httptest.NewRecorder()
	h.ResendOTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("ResendOTP: expected 200, got %d", rec.Code)
	}

	req = httptest.NewRequest("POST", "/api/auth/resend-otp", bytes.NewReader([]byte("{bad json")))
	rec = httptest.NewRecorder()
	h.ResendOTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("ResendOTP bad json: expected 400, got %d", rec.Code)
	}

	req = httptest.NewRequest("POST", "/api/auth/resend-otp", bytes.NewReader([]byte("{}")))
	rec = httptest.NewRecorder()
	h.ResendOTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("ResendOTP empty: expected 400, got %d", rec.Code)
	}

	authSvc.resendOTPFunc = func(ctx context.Context, req domain.ResendOTPRequest) error {
		return domain.ErrOTPTooFrequent
	}
	req = httptest.NewRequest("POST", "/api/auth/resend-otp", bytes.NewReader(resendBody))
	rec = httptest.NewRecorder()
	h.ResendOTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("ResendOTP too frequent: expected 429, got %d", rec.Code)
	}

	// 4. ForgotPassword
	forgotBody, _ := json.Marshal(domain.ForgotPasswordRequest{
		Email: "test@example.com",
	})
	req = httptest.NewRequest("POST", "/api/auth/forgot-password", bytes.NewReader(forgotBody))
	rec = httptest.NewRecorder()
	h.ForgotPassword(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("ForgotPassword: expected 200, got %d", rec.Code)
	}

	req = httptest.NewRequest("POST", "/api/auth/forgot-password", bytes.NewReader([]byte("{bad json")))
	rec = httptest.NewRecorder()
	h.ForgotPassword(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("ForgotPassword bad json: expected 400, got %d", rec.Code)
	}

	req = httptest.NewRequest("POST", "/api/auth/forgot-password", bytes.NewReader([]byte("{}")))
	rec = httptest.NewRecorder()
	h.ForgotPassword(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("ForgotPassword empty: expected 400, got %d", rec.Code)
	}

	authSvc.forgotPasswordFunc = func(ctx context.Context, req domain.ForgotPasswordRequest) error {
		return domain.ErrUserNotFound
	}
	req = httptest.NewRequest("POST", "/api/auth/forgot-password", bytes.NewReader(forgotBody))
	rec = httptest.NewRecorder()
	h.ForgotPassword(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("ForgotPassword user not found: expected 404, got %d", rec.Code)
	}

	// 5. ResetPassword
	resetBody, _ := json.Marshal(domain.ResetPasswordRequest{
		Email:       "test@example.com",
		OTP:         "123456",
		NewPassword: "newpassword123",
	})
	req = httptest.NewRequest("POST", "/api/auth/reset-password", bytes.NewReader(resetBody))
	rec = httptest.NewRecorder()
	h.ResetPassword(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("ResetPassword: expected 200, got %d", rec.Code)
	}

	req = httptest.NewRequest("POST", "/api/auth/reset-password", bytes.NewReader([]byte("{bad json")))
	rec = httptest.NewRecorder()
	h.ResetPassword(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("ResetPassword bad json: expected 400, got %d", rec.Code)
	}

	req = httptest.NewRequest("POST", "/api/auth/reset-password", bytes.NewReader([]byte("{}")))
	rec = httptest.NewRecorder()
	h.ResetPassword(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("ResetPassword empty: expected 400, got %d", rec.Code)
	}

	authSvc.resetPasswordFunc = func(ctx context.Context, req domain.ResetPasswordRequest) error {
		return domain.ErrOTPExpired
	}
	req = httptest.NewRequest("POST", "/api/auth/reset-password", bytes.NewReader(resetBody))
	rec = httptest.NewRecorder()
	h.ResetPassword(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("ResetPassword expired: expected 400, got %d", rec.Code)
	}

	// 6. Login
	loginBody, _ := json.Marshal(domain.LoginRequest{
		Email:    "test@example.com",
		Password: "password123",
	})
	req = httptest.NewRequest("POST", "/api/auth/login", bytes.NewReader(loginBody))
	rec = httptest.NewRecorder()
	h.Login(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("Login: expected 200, got %d", rec.Code)
	}

	req = httptest.NewRequest("POST", "/api/auth/login", bytes.NewReader([]byte("{bad json")))
	rec = httptest.NewRecorder()
	h.Login(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("Login bad json: expected 400, got %d", rec.Code)
	}

	req = httptest.NewRequest("POST", "/api/auth/login", bytes.NewReader([]byte("{}")))
	rec = httptest.NewRecorder()
	h.Login(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("Login empty: expected 400, got %d", rec.Code)
	}

	authSvc.loginFunc = func(ctx context.Context, req domain.LoginRequest) (*domain.LoginResponse, error) {
		return nil, domain.ErrInvalidCredentials
	}
	req = httptest.NewRequest("POST", "/api/auth/login", bytes.NewReader(loginBody))
	rec = httptest.NewRecorder()
	h.Login(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("Login invalid creds: expected 401, got %d", rec.Code)
	}

	// 7. RefreshToken
	refreshBody, _ := json.Marshal(domain.RefreshTokenRequest{
		RefreshToken: "refresh-token-sample",
	})
	req = httptest.NewRequest("POST", "/api/auth/refresh-token", bytes.NewReader(refreshBody))
	rec = httptest.NewRecorder()
	h.RefreshToken(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("RefreshToken: expected 200, got %d", rec.Code)
	}

	req = httptest.NewRequest("POST", "/api/auth/refresh-token", bytes.NewReader([]byte("{bad json")))
	rec = httptest.NewRecorder()
	h.RefreshToken(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("RefreshToken bad json: expected 400, got %d", rec.Code)
	}

	req = httptest.NewRequest("POST", "/api/auth/refresh-token", bytes.NewReader([]byte("{}")))
	rec = httptest.NewRecorder()
	h.RefreshToken(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("RefreshToken empty: expected 400, got %d", rec.Code)
	}

	authSvc.refreshTokenFunc = func(ctx context.Context, req domain.RefreshTokenRequest) (*domain.RefreshTokenResponse, error) {
		return nil, domain.ErrUnauthorized
	}
	req = httptest.NewRequest("POST", "/api/auth/refresh-token", bytes.NewReader(refreshBody))
	rec = httptest.NewRecorder()
	h.RefreshToken(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("RefreshToken unauthorized: expected 401, got %d", rec.Code)
	}
}

func TestUserHandler_GetMe(t *testing.T) {
	val := validator.NewValidator()
	userSvc := &mockUserService{}
	h := handler.NewUserHandler(userSvc, val)

	// With Auth context
	ctx := context.WithValue(context.Background(), domain.AuthorizationPayloadKey, &domain.TokenPayload{
		ID:        "tok-1",
		UserID:    "usr-1",
		IssuedAt:  time.Now(),
		ExpiredAt: time.Now().Add(1 * time.Hour),
	})
	req := httptest.NewRequest("GET", "/api/me", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	h.GetMe(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("GetMe: expected 200, got %d", rec.Code)
	}

	// Without Auth context
	req = httptest.NewRequest("GET", "/api/me", nil)
	rec = httptest.NewRecorder()
	h.GetMe(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("GetMe without auth: expected 401, got %d", rec.Code)
	}

	// Service Error
	userSvc.getUserByIDFunc = func(ctx context.Context, id string) (*domain.UserResponse, error) {
		return nil, domain.ErrUserNotFound
	}
	req = httptest.NewRequest("GET", "/api/me", nil).WithContext(ctx)
	rec = httptest.NewRecorder()
	h.GetMe(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("GetMe not found: expected 404, got %d", rec.Code)
	}
}

func TestResponseHelpers(t *testing.T) {
	req := httptest.NewRequest("GET", "/test", nil)
	rec := httptest.NewRecorder()
	handler.ResponseCreated(rec, req, "Created item", map[string]string{"id": "1"})
	if rec.Code != http.StatusCreated {
		t.Errorf("expected 201 Created, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	handler.ResponseError(rec, req, errors.New("generic internal error"))
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected 500 Internal Server Error, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	handler.ResponseError(rec, req, utils.NewAppError(http.StatusForbidden, "forbidden custom"))
	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden, got %d", rec.Code)
	}
}

