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

	"github.com/kodahq-cloud/api-server/internal/adapters/http/handler"
	"github.com/kodahq-cloud/api-server/internal/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/validator"
	"github.com/kodahq-cloud/api-server/internal/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"

	"github.com/go-chi/chi/v5"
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

type mockWorkspaceService struct {
	listUserWorkspacesFunc     func(ctx context.Context, userID string, lastSync *time.Time) ([]*domain.WorkspaceWithUser, error)
	updateWorkspaceFunc        func(ctx context.Context, workspaceID, userID, name string) (*domain.Workspace, error)
	createWorkspaceWithDEKFunc func(ctx context.Context, userID, name, dekEncrypted string, seats int) (*domain.Workspace, error)
	deleteWorkspaceFunc        func(ctx context.Context, workspaceID, userID, password string) error
	leaveWorkspaceFunc         func(ctx context.Context, workspaceID, userID, password string) error
	getTeamsFunc               func(ctx context.Context, workspaceID, userID string) (*domain.WorkspaceTeamsResponse, error)
}

func (m *mockWorkspaceService) CreateWorkspace(ctx context.Context, userID, name string, seats int) (*domain.Workspace, error) {
	return nil, nil
}
func (m *mockWorkspaceService) CreateWorkspaceWithDEK(ctx context.Context, userID, name, dekEncrypted string, seats int, isDefault ...bool) (*domain.Workspace, error) {
	if m.createWorkspaceWithDEKFunc != nil {
		return m.createWorkspaceWithDEKFunc(ctx, userID, name, dekEncrypted, seats)
	}
	return &domain.Workspace{ID: "ws-new", Name: name, Status: domain.WorkspaceStatusActive, Seats: seats}, nil
}
func (m *mockWorkspaceService) GetWorkspaceByID(ctx context.Context, workspaceID, userID string) (*domain.Workspace, error) {
	return nil, nil
}
func (m *mockWorkspaceService) UpdateWorkspace(ctx context.Context, workspaceID, userID, name string) (*domain.Workspace, error) {
	if m.updateWorkspaceFunc != nil {
		return m.updateWorkspaceFunc(ctx, workspaceID, userID, name)
	}
	return &domain.Workspace{ID: workspaceID, Name: name, Status: domain.WorkspaceStatusActive}, nil
}
func (m *mockWorkspaceService) DeleteWorkspace(ctx context.Context, workspaceID, userID, password string) error {
	if m.deleteWorkspaceFunc != nil {
		return m.deleteWorkspaceFunc(ctx, workspaceID, userID, password)
	}
	return nil
}
func (m *mockWorkspaceService) LeaveWorkspace(ctx context.Context, workspaceID, userID, password string) error {
	if m.leaveWorkspaceFunc != nil {
		return m.leaveWorkspaceFunc(ctx, workspaceID, userID, password)
	}
	return nil
}
func (m *mockWorkspaceService) DowngradeWorkspace(ctx context.Context, workspaceID, userID string) (*domain.Workspace, error) {
	return &domain.Workspace{ID: workspaceID, Type: domain.WorkspaceTypeFree, Seats: 2}, nil
}
func (m *mockWorkspaceService) UpgradeWorkspace(ctx context.Context, workspaceID, userID string, seats int) (*domain.Workspace, error) {
	return &domain.Workspace{ID: workspaceID, Type: domain.WorkspaceTypePro, Seats: seats}, nil
}
func (m *mockWorkspaceService) RemoveWorkspaceUser(ctx context.Context, workspaceID, currentUserID, targetUserID string) error {
	return nil
}
func (m *mockWorkspaceService) HardDeleteExpiredWorkspaces(ctx context.Context) (int64, error) {
	return 0, nil
}
func (m *mockWorkspaceService) ListTrashedWorkspaces(ctx context.Context, userID string) ([]*domain.WorkspaceWithUser, error) {
	return []*domain.WorkspaceWithUser{}, nil
}
func (m *mockWorkspaceService) RestoreWorkspace(ctx context.Context, workspaceID, userID string) (*domain.WorkspaceWithUser, error) {
	return nil, nil
}
func (m *mockWorkspaceService) ListUserWorkspaces(ctx context.Context, userID string, lastSync *time.Time) ([]*domain.WorkspaceWithUser, error) {
	if m.listUserWorkspacesFunc != nil {
		return m.listUserWorkspacesFunc(ctx, userID, lastSync)
	}
	return []*domain.WorkspaceWithUser{}, nil
}
func (m *mockWorkspaceService) AddWorkspaceUser(ctx context.Context, workspaceID, ownerUserID, targetUserID string, role domain.WorkspaceRole, dekEncrypted string) (*domain.WorkspaceUser, error) {
	return nil, nil
}
func (m *mockWorkspaceService) InviteMemberByEmail(ctx context.Context, workspaceID, currentUserID, name, email string, role domain.WorkspaceRole, projects []string, dekEncrypted, inviteKey string) (*domain.TeamMember, error) {
	return &domain.TeamMember{ID: "tm-1", Email: email, Role: role}, nil
}
func (m *mockWorkspaceService) ResendInvitation(ctx context.Context, workspaceID, currentUserID, targetUserID string) (int64, error) {
	return time.Now().Add(48 * time.Hour).Unix(), nil
}
func (m *mockWorkspaceService) RevokeInvitation(ctx context.Context, workspaceID, currentUserID, targetUserID string) error {
	return nil
}
func (m *mockWorkspaceService) ListUserInvitations(ctx context.Context, userID string) ([]*domain.WorkspaceInvitation, error) {
	return []*domain.WorkspaceInvitation{}, nil
}
func (m *mockWorkspaceService) AcceptInvitation(ctx context.Context, invitationID, userID, dekEncrypted string) (*domain.Workspace, error) {
	return &domain.Workspace{ID: "ws-1", Name: "Test Workspace"}, nil
}
func (m *mockWorkspaceService) RejectInvitation(ctx context.Context, invitationID, userID string) error {
	return nil
}
func (m *mockWorkspaceService) GetTeams(ctx context.Context, workspaceID, userID string) (*domain.WorkspaceTeamsResponse, error) {
	if m.getTeamsFunc != nil {
		return m.getTeamsFunc(ctx, workspaceID, userID)
	}
	return &domain.WorkspaceTeamsResponse{Members: []*domain.TeamMember{}}, nil
}

func TestWorkspaceHandler_PullWorkspaces(t *testing.T) {
	wsSvc := &mockWorkspaceService{}
	h := handler.NewWorkspaceHandler(wsSvc)

	// 1. Success with Auth Payload
	var passedLastSync *time.Time
	wsSvc.listUserWorkspacesFunc = func(ctx context.Context, userID string, lastSync *time.Time) ([]*domain.WorkspaceWithUser, error) {
		passedLastSync = lastSync
		return []*domain.WorkspaceWithUser{
			{
				Workspace: domain.Workspace{
					ID:        "ws-100",
					Name:      "Triyana's Workspace",
					Status:    domain.WorkspaceStatusActive,
					CreatedAt: time.Now(),
					UpdatedAt: time.Now(),
				},
				Role:         domain.WorkspaceRoleOwner,
				DEKEncrypted: "enc-dek-123",
				MemberStatus: domain.WorkspaceStatusActive,
			},
		}, nil
	}

	payload := &domain.TokenPayload{
		UserID: "usr-triyana-1",
	}
	ctx := context.WithValue(context.Background(), domain.AuthorizationPayloadKey, payload)
	req := httptest.NewRequest("GET", "/api/workspaces/pull?last_sync=2026-08-16T10:00:00Z", nil).WithContext(ctx)
	rec := httptest.NewRecorder()

	h.PullWorkspaces(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("PullWorkspaces success: expected 200, got %d", rec.Code)
	}
	if passedLastSync == nil {
		t.Error("expected lastSync to be parsed and passed to workspace service")
	}

	// 2. Unauthorized (No payload)
	req = httptest.NewRequest("GET", "/api/workspaces/pull", nil)
	rec = httptest.NewRecorder()
	h.PullWorkspaces(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("PullWorkspaces unauthorized: expected 401, got %d", rec.Code)
	}

	// 3. Service Error
	wsSvc.listUserWorkspacesFunc = func(ctx context.Context, userID string, lastSync *time.Time) ([]*domain.WorkspaceWithUser, error) {
		return nil, errors.New("db error")
	}
	req = httptest.NewRequest("GET", "/api/workspaces/pull", nil).WithContext(ctx)
	rec = httptest.NewRecorder()
	h.PullWorkspaces(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("PullWorkspaces error: expected 500, got %d", rec.Code)
	}
}

func TestWorkspaceHandler_UpdateWorkspace(t *testing.T) {
	wsSvc := &mockWorkspaceService{}
	h := handler.NewWorkspaceHandler(wsSvc)

	payload := &domain.TokenPayload{UserID: "usr-triyana-1"}
	ctx := context.WithValue(context.Background(), domain.AuthorizationPayloadKey, payload)

	// Setup chi routing context for URL Param "id"
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "ws-100")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)

	body, _ := json.Marshal(map[string]string{"name": "Renamed Workspace"})
	req := httptest.NewRequest("PUT", "/api/workspaces/ws-100", bytes.NewReader(body)).WithContext(ctx)
	rec := httptest.NewRecorder()

	h.UpdateWorkspace(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("UpdateWorkspace: expected 200, got %d", rec.Code)
	}

	// Unauthorized
	reqUnauth := httptest.NewRequest("PUT", "/api/workspaces/ws-100", bytes.NewReader(body))
	recUnauth := httptest.NewRecorder()
	h.UpdateWorkspace(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Errorf("UpdateWorkspace unauth: expected 401, got %d", recUnauth.Code)
	}

	// Invalid JSON
	reqBad := httptest.NewRequest("PUT", "/api/workspaces/ws-100", bytes.NewReader([]byte("bad"))).WithContext(ctx)
	recBad := httptest.NewRecorder()
	h.UpdateWorkspace(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Errorf("UpdateWorkspace bad json: expected 400, got %d", recBad.Code)
	}

	// Service Error
	wsSvc.updateWorkspaceFunc = func(ctx context.Context, workspaceID, userID, name string) (*domain.Workspace, error) {
		return nil, domain.ErrWorkspaceNotFound
	}
	reqErr := httptest.NewRequest("PUT", "/api/workspaces/ws-100", bytes.NewReader(body)).WithContext(ctx)
	recErr := httptest.NewRecorder()
	h.UpdateWorkspace(recErr, reqErr)
	if recErr.Code != http.StatusNotFound {
		t.Errorf("UpdateWorkspace not found: expected 404, got %d", recErr.Code)
	}
}

func TestWorkspaceHandler_CreateWorkspace(t *testing.T) {
	wsSvc := &mockWorkspaceService{}
	h := handler.NewWorkspaceHandler(wsSvc)

	payload := &domain.TokenPayload{UserID: "usr-1"}
	ctx := context.WithValue(context.Background(), domain.AuthorizationPayloadKey, payload)

	body, _ := json.Marshal(map[string]string{"name": "New WS", "dek_encrypted": "enc-dek"})
	req := httptest.NewRequest("POST", "/api/workspaces", bytes.NewReader(body)).WithContext(ctx)
	rec := httptest.NewRecorder()

	h.CreateWorkspace(rec, req)
	if rec.Code != http.StatusCreated {
		t.Errorf("CreateWorkspace: expected 201, got %d", rec.Code)
	}

	// Unauthorized
	reqUnauth := httptest.NewRequest("POST", "/api/workspaces", bytes.NewReader(body))
	recUnauth := httptest.NewRecorder()
	h.CreateWorkspace(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Errorf("CreateWorkspace unauth: expected 401, got %d", recUnauth.Code)
	}

	// Bad input
	reqBad := httptest.NewRequest("POST", "/api/workspaces", bytes.NewReader([]byte("bad"))).WithContext(ctx)
	recBad := httptest.NewRecorder()
	h.CreateWorkspace(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Errorf("CreateWorkspace bad input: expected 400, got %d", recBad.Code)
	}
}

func TestWorkspaceHandler_DeleteWorkspace(t *testing.T) {
	wsSvc := &mockWorkspaceService{}
	h := handler.NewWorkspaceHandler(wsSvc)

	payload := &domain.TokenPayload{UserID: "usr-1"}
	ctx := context.WithValue(context.Background(), domain.AuthorizationPayloadKey, payload)

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "ws-100")
	ctxWithRoute := context.WithValue(ctx, chi.RouteCtxKey, rctx)

	req := httptest.NewRequest("DELETE", "/api/workspaces/ws-100", nil).WithContext(ctxWithRoute)
	rec := httptest.NewRecorder()

	h.DeleteWorkspace(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("DeleteWorkspace: expected 200, got %d", rec.Code)
	}

	// Unauthorized
	reqUnauth := httptest.NewRequest("DELETE", "/api/workspaces/ws-100", nil)
	recUnauth := httptest.NewRecorder()
	h.DeleteWorkspace(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Errorf("DeleteWorkspace unauth: expected 401, got %d", recUnauth.Code)
	}
}

func TestWorkspaceHandler_LeaveWorkspace(t *testing.T) {
	wsSvc := &mockWorkspaceService{}
	h := handler.NewWorkspaceHandler(wsSvc)

	payload := &domain.TokenPayload{UserID: "usr-1"}
	ctx := context.WithValue(context.Background(), domain.AuthorizationPayloadKey, payload)

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "ws-100")
	ctxWithRoute := context.WithValue(ctx, chi.RouteCtxKey, rctx)

	req := httptest.NewRequest("POST", "/api/workspaces/ws-100/leave", nil).WithContext(ctxWithRoute)
	rec := httptest.NewRecorder()

	h.LeaveWorkspace(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("LeaveWorkspace: expected 200, got %d", rec.Code)
	}

	// Unauthorized
	reqUnauth := httptest.NewRequest("POST", "/api/workspaces/ws-100/leave", nil)
	recUnauth := httptest.NewRecorder()
	h.LeaveWorkspace(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Errorf("LeaveWorkspace unauth: expected 401, got %d", recUnauth.Code)
	}
}

func TestWorkspaceHandler_GetTeams(t *testing.T) {
	wsSvc := &mockWorkspaceService{
		getTeamsFunc: func(ctx context.Context, workspaceID, userID string) (*domain.WorkspaceTeamsResponse, error) {
			if workspaceID == "err-ws" {
				return nil, errors.New("db error")
			}
			return &domain.WorkspaceTeamsResponse{
				WorkspaceID:   workspaceID,
				WorkspaceName: "Workspace 100",
				Type:          domain.WorkspaceTypeFree,
				SeatsLimit:    2,
				SeatsUsed:     2,
				Members: []*domain.TeamMember{
					{
						ID:       "wu-1",
						UserID:   userID,
						Name:     "Alice",
						Email:    "alice@example.com",
						Role:     domain.WorkspaceRoleOwner,
						Status:   domain.WorkspaceStatusActive,
						Projects: []string{"*"},
					},
					{
						ID:       "wu-2",
						UserID:   "usr-2",
						Name:     "Bob",
						Email:    "bob@example.com",
						Role:     domain.WorkspaceRoleMember,
						Status:   domain.WorkspaceStatusActive,
						Projects: []string{"Project Alpha", "Project Beta"},
					},
				},
			}, nil
		},
	}
	h := handler.NewWorkspaceHandler(wsSvc)

	payload := &domain.TokenPayload{UserID: "usr-1"}
	ctx := context.WithValue(context.Background(), domain.AuthorizationPayloadKey, payload)

	// 1. Success via URL param /workspaces/{id}/teams
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "ws-100")
	ctxWithRoute := context.WithValue(ctx, chi.RouteCtxKey, rctx)

	req := httptest.NewRequest("GET", "/workspaces/ws-100/teams", nil).WithContext(ctxWithRoute)
	rec := httptest.NewRecorder()

	h.GetTeams(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("GetTeams: expected 200, got %d", rec.Code)
	}

	// 2. Success via query param /teams?workspace_id=ws-100
	reqQuery := httptest.NewRequest("GET", "/teams?workspace_id=ws-100", nil).WithContext(ctx)
	recQuery := httptest.NewRecorder()

	h.GetTeams(recQuery, reqQuery)
	if recQuery.Code != http.StatusOK {
		t.Errorf("GetTeams with query: expected 200, got %d", recQuery.Code)
	}

	// 3. Missing workspace ID
	reqMissing := httptest.NewRequest("GET", "/teams", nil).WithContext(ctx)
	recMissing := httptest.NewRecorder()
	h.GetTeams(recMissing, reqMissing)
	if recMissing.Code != http.StatusBadRequest {
		t.Errorf("GetTeams missing wsID: expected 400, got %d", recMissing.Code)
	}

	// 4. Unauthorized
	reqUnauth := httptest.NewRequest("GET", "/workspaces/ws-100/teams", nil)
	recUnauth := httptest.NewRecorder()
	h.GetTeams(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Errorf("GetTeams unauth: expected 401, got %d", recUnauth.Code)
	}

	// 5. Service error
	rctxErr := chi.NewRouteContext()
	rctxErr.URLParams.Add("id", "err-ws")
	ctxWithRouteErr := context.WithValue(ctx, chi.RouteCtxKey, rctxErr)

	reqErr := httptest.NewRequest("GET", "/workspaces/err-ws/teams", nil).WithContext(ctxWithRouteErr)
	recErr := httptest.NewRecorder()
	h.GetTeams(recErr, reqErr)
	if recErr.Code != http.StatusInternalServerError {
		t.Errorf("GetTeams db error: expected 500, got %d", recErr.Code)
	}
}


