package http_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	httpAdapter "github.com/kodahq-cloud/api-server/internal/adapters/http"
	kodaapihandler "github.com/kodahq-cloud/api-server/internal/apps/koda_api/http/handler"
	platformhandler "github.com/kodahq-cloud/api-server/internal/platform/http/handler"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	platformdomain "github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/security"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/validator"
	platformports "github.com/kodahq-cloud/api-server/internal/platform/ports"
)

type dummyAuthService struct {
	platformports.AuthService
}

func (d *dummyAuthService) Register(ctx context.Context, req platformdomain.RegisterRequest) (*platformdomain.UserResponse, error) {
	return &platformdomain.UserResponse{ID: "1"}, nil
}
func (d *dummyAuthService) VerifyOTP(ctx context.Context, req platformdomain.VerifyOTPRequest) error {
	return nil
}
func (d *dummyAuthService) ResendOTP(ctx context.Context, req platformdomain.ResendOTPRequest) error {
	return nil
}
func (d *dummyAuthService) ForgotPassword(ctx context.Context, req platformdomain.ForgotPasswordRequest) error {
	return nil
}
func (d *dummyAuthService) ResetPassword(ctx context.Context, req platformdomain.ResetPasswordRequest) error {
	return nil
}
func (d *dummyAuthService) Login(ctx context.Context, req platformdomain.LoginRequest) (*platformdomain.LoginResponse, error) {
	return &platformdomain.LoginResponse{}, nil
}
func (d *dummyAuthService) RefreshToken(ctx context.Context, req platformdomain.RefreshTokenRequest) (*platformdomain.RefreshTokenResponse, error) {
	return &platformdomain.RefreshTokenResponse{}, nil
}
func (d *dummyAuthService) UpdateProfile(ctx context.Context, userID, name, timezone, language, theme string) (*platformdomain.UserResponse, error) {
	return &platformdomain.UserResponse{ID: userID, Name: name, Timezone: timezone, Language: language, Theme: theme}, nil
}
func (d *dummyAuthService) RequestChangeEmail(ctx context.Context, userID, newEmail string) error {
	return nil
}
func (d *dummyAuthService) VerifyChangeEmail(ctx context.Context, userID, newEmail, otp string) (*platformdomain.UserResponse, error) {
	return &platformdomain.UserResponse{ID: userID, Email: newEmail}, nil
}
func (d *dummyAuthService) ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	return nil
}
func (d *dummyAuthService) ListSessions(ctx context.Context, userID, currentTokenID string) ([]*platformdomain.UserSessionResponse, error) {
	return []*platformdomain.UserSessionResponse{}, nil
}
func (d *dummyAuthService) RevokeSession(ctx context.Context, userID, sessionID string) error {
	return nil
}
func (d *dummyAuthService) RevokeAllOtherSessions(ctx context.Context, userID, currentTokenID string) error {
	return nil
}
func (d *dummyAuthService) Logout(ctx context.Context, tokenID string) error {
	return nil
}
func (d *dummyAuthService) DowngradeToFree(ctx context.Context, userID string) (*platformdomain.UserResponse, error) {
	return &platformdomain.UserResponse{ID: userID, Plan: platformdomain.SubscriptionPlanFree}, nil
}

type dummyUserService struct{}

func (d *dummyUserService) GetUserByID(ctx context.Context, id string) (*platformdomain.UserResponse, error) {
	return &platformdomain.UserResponse{ID: id, Name: "Test"}, nil
}
func (d *dummyUserService) ListUsers(ctx context.Context, page, limit int) ([]*platformdomain.UserResponse, error) {
	return []*platformdomain.UserResponse{}, nil
}
func (d *dummyUserService) LookupByEmail(ctx context.Context, email string) (*platformdomain.UserResponse, error) {
	return &platformdomain.UserResponse{ID: "usr-1", Email: email}, nil
}

type dummyWorkspaceService struct{}

func (d *dummyWorkspaceService) CreateWorkspace(ctx context.Context, userID, name string, seats int) (*domain.Workspace, error) {
	return nil, nil
}
func (d *dummyWorkspaceService) CreateWorkspaceWithDEK(ctx context.Context, userID, name, dekEncrypted string, seats int, isDefault ...bool) (*domain.Workspace, error) {
	return &domain.Workspace{ID: "ws-new", Name: name, Status: domain.WorkspaceStatusActive, Seats: seats}, nil
}
func (d *dummyWorkspaceService) GetWorkspaceByID(ctx context.Context, workspaceID, userID string) (*domain.Workspace, error) {
	return nil, nil
}
func (d *dummyWorkspaceService) UpdateWorkspace(ctx context.Context, workspaceID, userID, name string) (*domain.Workspace, error) {
	return &domain.Workspace{ID: workspaceID, Name: name, Status: domain.WorkspaceStatusActive}, nil
}
func (d *dummyWorkspaceService) DeleteWorkspace(ctx context.Context, workspaceID, userID, password string) error {
	return nil
}
func (d *dummyWorkspaceService) LeaveWorkspace(ctx context.Context, workspaceID, userID, password string) error {
	return nil
}
func (d *dummyWorkspaceService) DowngradeWorkspace(ctx context.Context, workspaceID, userID string) (*domain.Workspace, error) {
	return &domain.Workspace{ID: workspaceID, Type: domain.WorkspaceTypeFree, Seats: 2}, nil
}
func (d *dummyWorkspaceService) UpgradeWorkspace(ctx context.Context, workspaceID, userID string, seats int) (*domain.Workspace, error) {
	return &domain.Workspace{ID: workspaceID, Type: domain.WorkspaceTypePro, Seats: seats}, nil
}
func (d *dummyWorkspaceService) RemoveWorkspaceUser(ctx context.Context, workspaceID, currentUserID, targetUserID string) error {
	return nil
}
func (d *dummyWorkspaceService) HardDeleteExpiredWorkspaces(ctx context.Context) (int64, error) {
	return 0, nil
}
func (d *dummyWorkspaceService) ListTrashedWorkspaces(ctx context.Context, userID string) ([]*domain.WorkspaceWithUser, error) {
	return []*domain.WorkspaceWithUser{}, nil
}
func (d *dummyWorkspaceService) RestoreWorkspace(ctx context.Context, workspaceID, userID string) (*domain.WorkspaceWithUser, error) {
	return nil, nil
}
func (d *dummyWorkspaceService) ListUserWorkspaces(ctx context.Context, userID string, lastSync *time.Time) ([]*domain.WorkspaceWithUser, error) {
	return []*domain.WorkspaceWithUser{{
		Workspace: domain.Workspace{ID: "ws-1", Name: "Test Workspace", Status: domain.WorkspaceStatusActive},
		Role:      domain.WorkspaceRoleOwner,
	}}, nil
}
func (d *dummyWorkspaceService) AddWorkspaceUser(ctx context.Context, workspaceID, ownerUserID, targetUserID string, role domain.WorkspaceRole, dekEncrypted string) (*domain.WorkspaceUser, error) {
	return nil, nil
}
func (d *dummyWorkspaceService) InviteMemberByEmail(ctx context.Context, workspaceID, currentUserID, name, email string, role domain.WorkspaceRole, projects []string, dekEncrypted, inviteKey string) (*domain.TeamMember, error) {
	return &domain.TeamMember{ID: "tm-1", Email: email, Role: role}, nil
}
func (d *dummyWorkspaceService) ResendInvitation(ctx context.Context, workspaceID, currentUserID, targetUserID string) (int64, error) {
	return time.Now().Add(48 * time.Hour).Unix(), nil
}
func (d *dummyWorkspaceService) RevokeInvitation(ctx context.Context, workspaceID, currentUserID, targetUserID string) error {
	return nil
}
func (d *dummyWorkspaceService) ListUserInvitations(ctx context.Context, userID string) ([]*domain.WorkspaceInvitation, error) {
	return []*domain.WorkspaceInvitation{}, nil
}
func (d *dummyWorkspaceService) AcceptInvitation(ctx context.Context, invitationID, userID, dekEncrypted string) (*domain.Workspace, error) {
	return &domain.Workspace{ID: "ws-1", Name: "Test Workspace"}, nil
}
func (d *dummyWorkspaceService) RejectInvitation(ctx context.Context, invitationID, userID string) error {
	return nil
}
func (d *dummyWorkspaceService) GetTeams(ctx context.Context, workspaceID, userID string) (*domain.WorkspaceTeamsResponse, error) {
	return &domain.WorkspaceTeamsResponse{
		WorkspaceID:   workspaceID,
		WorkspaceName: "Test Workspace",
		Type:          domain.WorkspaceTypeFree,
		SeatsLimit:    2,
		SeatsUsed:     1,
		Members: []*domain.TeamMember{
			{
				ID:       "wu-1",
				UserID:   userID,
				Name:     "Test User",
				Email:    "test@example.com",
				Role:     domain.WorkspaceRoleOwner,
				Status:   domain.WorkspaceStatusActive,
				Projects: []string{"*"},
			},
		},
	}, nil
}
func (d *dummyWorkspaceService) GetUserResourceAccess(ctx context.Context, workspaceID, currentUserID, targetUserID, resourceType string) (*domain.UserResourceAccessResult, error) {
	return &domain.UserResourceAccessResult{Items: []*domain.ResourceAccessItem{}}, nil
}
func (d *dummyWorkspaceService) SetUserResourceAccess(ctx context.Context, workspaceID, currentUserID, targetUserID string, items []*domain.ResourceAccessItem) ([]*domain.ResourceAccessItem, error) {
	return items, nil
}

type dummyProjectService struct{}

func (d *dummyProjectService) PullProjects(ctx context.Context, workspaceID, userID string, lastSync *time.Time) ([]*domain.ProjectWithRole, error) {
	return []*domain.ProjectWithRole{}, nil
}

func (d *dummyProjectService) CreateProject(ctx context.Context, workspaceID, userID, name, description string) (*domain.Project, error) {
	return &domain.Project{ID: "p-1", WorkspaceID: workspaceID, Name: name, Description: description}, nil
}

func (d *dummyProjectService) UpdateProject(ctx context.Context, projectID, userID, name, description string) (*domain.Project, error) {
	return &domain.Project{ID: projectID, Name: name, Description: description}, nil
}

func (d *dummyProjectService) DeleteProject(ctx context.Context, projectID, userID string) error {
	return nil
}

func (d *dummyProjectService) GetProjectWorkspaceID(ctx context.Context, projectID, userID string) (string, error) {
	return "", nil
}

func (d *dummyProjectService) GetUserProjectAccess(ctx context.Context, workspaceID, currentUserID, targetUserID string) (*domain.UserProjectAccessResult, error) {
	return &domain.UserProjectAccessResult{}, nil
}

func (d *dummyProjectService) SetUserProjectAccess(ctx context.Context, workspaceID, currentUserID, targetUserID string, assignments []domain.ProjectAccessAssignment) ([]*domain.MemberProjectAccess, error) {
	return []*domain.MemberProjectAccess{}, nil
}

func (d *dummyProjectService) GetProjectMembers(ctx context.Context, workspaceID, projectID, currentUserID string) (*domain.ProjectMembersResult, error) {
	return &domain.ProjectMembersResult{}, nil
}

func (d *dummyProjectService) SetProjectMembers(ctx context.Context, workspaceID, projectID, currentUserID string, assignments []domain.ProjectMemberAssignment) ([]*domain.ProjectMemberDetail, error) {
	return []*domain.ProjectMemberDetail{}, nil
}

func (d *dummyProjectService) PullEnvironments(ctx context.Context, projectID, userID string) ([]*domain.Environment, error) {
	return []*domain.Environment{}, nil
}

func (d *dummyProjectService) UpsertEnvironment(ctx context.Context, projectID, userID string, env *domain.Environment) (*domain.Environment, error) {
	return env, nil
}

func (d *dummyProjectService) DeleteEnvironment(ctx context.Context, projectID, envID, userID string) error {
	return nil
}

func (d *dummyProjectService) SyncEnvironments(ctx context.Context, projectID, userID string, envs []*domain.Environment) ([]*domain.Environment, error) {
	return envs, nil
}

func (d *dummyProjectService) PullFolders(ctx context.Context, projectID, userID string) ([]*domain.Folder, error) {
	return []*domain.Folder{}, nil
}

func (d *dummyProjectService) UpsertFolder(ctx context.Context, projectID, userID string, folder *domain.Folder) (*domain.Folder, error) {
	return folder, nil
}

func (d *dummyProjectService) DeleteFolder(ctx context.Context, projectID, folderID, userID string) error {
	return nil
}

func (d *dummyProjectService) SyncFolders(ctx context.Context, projectID, userID string, folders []*domain.Folder) ([]*domain.Folder, error) {
	return folders, nil
}

func (d *dummyProjectService) PullRequests(ctx context.Context, projectID, userID string) ([]*domain.Request, error) {

	return []*domain.Request{}, nil
}

func (d *dummyProjectService) UpsertRequest(ctx context.Context, projectID, userID string, req *domain.Request) (*domain.Request, error) {
	return req, nil
}

func (d *dummyProjectService) DeleteRequest(ctx context.Context, projectID, requestID, userID string) error {
	return nil
}

func (d *dummyProjectService) SyncRequests(ctx context.Context, projectID, userID string, requests []*domain.Request) ([]*domain.Request, error) {
	return requests, nil
}

func (d *dummyProjectService) PullTestSuites(ctx context.Context, projectID, userID string) ([]*domain.TestSuite, error) {
	return []*domain.TestSuite{}, nil
}

func (d *dummyProjectService) UpsertTestSuite(ctx context.Context, projectID, userID string, suite *domain.TestSuite) (*domain.TestSuite, error) {
	return suite, nil
}

func (d *dummyProjectService) DeleteTestSuite(ctx context.Context, projectID, testSuiteID, userID string) error {
	return nil
}

func (d *dummyProjectService) SyncTestSuites(ctx context.Context, projectID, userID string, suites []*domain.TestSuite) ([]*domain.TestSuite, error) {
	return suites, nil
}


type dummyInvoiceService struct{}


func (d *dummyInvoiceService) CreateInvoice(ctx context.Context, workspaceID, userID string, req platformports.CreateInvoiceRequest) (*platformdomain.Invoice, error) {
	return &platformdomain.Invoice{ID: "inv-1", UserID: userID, WorkspaceID: &workspaceID, Type: req.Type, Seats: req.Seats, Price: req.Price}, nil
}

func (d *dummyInvoiceService) GetInvoiceByID(ctx context.Context, invoiceID, userID string) (*platformdomain.Invoice, error) {
	ws1 := "ws-1"
	return &platformdomain.Invoice{ID: invoiceID, UserID: userID, WorkspaceID: &ws1}, nil
}

func (d *dummyInvoiceService) CancelInvoice(ctx context.Context, invoiceID, userID string) (*platformdomain.Invoice, error) {
	return &platformdomain.Invoice{ID: invoiceID, UserID: userID, Status: platformdomain.InvoiceStatusCancelled}, nil
}

func (d *dummyInvoiceService) ListWorkspaceInvoices(ctx context.Context, workspaceID, userID string, filter platformports.ListInvoicesFilter) (*platformports.ListInvoicesResult, error) {
	return &platformports.ListInvoicesResult{
		Invoices:   []*platformdomain.Invoice{},
		Total:      0,
		Page:       1,
		Limit:      10,
		TotalPages: 0,
	}, nil
}

func (d *dummyInvoiceService) PayInvoice(ctx context.Context, invoiceID, userID, paymentMethod string) (*platformdomain.Invoice, error) {
	return &platformdomain.Invoice{ID: invoiceID, Status: platformdomain.InvoiceStatusPaid}, nil
}

func (d *dummyInvoiceService) PayInvoiceByCallback(ctx context.Context, invoiceID, paymentMethod string) (*platformdomain.Invoice, error) {
	return &platformdomain.Invoice{ID: invoiceID, Status: platformdomain.InvoiceStatusPaid}, nil
}

func (d *dummyInvoiceService) GetPlans(ctx context.Context) ([]*platformdomain.Plan, error) {
	return []*platformdomain.Plan{}, nil
}

type dummyPaymentService struct{}

func (d *dummyPaymentService) GetPaymentMethods(ctx context.Context, amount int64) (*platformdomain.PaymentMethodResponse, error) {
	return &platformdomain.PaymentMethodResponse{ResponseCode: "00", ResponseMessage: "SUCCESS"}, nil
}

func (d *dummyPaymentService) CreateTransaction(ctx context.Context, req platformdomain.PaymentTransactionRequest) (*platformdomain.PaymentTransactionResponse, error) {
	return &platformdomain.PaymentTransactionResponse{Provider: "duitku", Status: "pending"}, nil
}
func (d *dummyPaymentService) CheckPaymentStatus(ctx context.Context, merchantOrderID string, provider ...string) (*platformdomain.PaymentStatusResponse, error) {
	return &platformdomain.PaymentStatusResponse{Provider: "duitku", Status: "paid", IsPaid: true}, nil
}
func (d *dummyPaymentService) RequestTransaction(ctx context.Context, req platformdomain.DuitkuInquiryRequest) (*platformdomain.DuitkuInquiryResponse, error) {
	return &platformdomain.DuitkuInquiryResponse{Reference: "REF123", StatusCode: "00"}, nil
}

func (d *dummyPaymentService) CheckTransactionStatus(ctx context.Context, merchantOrderID string) (*platformdomain.DuitkuTransactionStatusResponse, error) {
	return &platformdomain.DuitkuTransactionStatusResponse{StatusCode: "00"}, nil
}

func (d *dummyPaymentService) VerifyCallbackSignature(merchantCode, amountStr, merchantOrderID, receivedSignature string) bool {
	return true
}

func (d *dummyPaymentService) ListPaymentMethodConfigs(ctx context.Context) ([]platformdomain.PaymentMethodConfig, error) {
	return []platformdomain.PaymentMethodConfig{}, nil
}

func (d *dummyPaymentService) UpsertPaymentMethodConfig(ctx context.Context, cfg *platformdomain.PaymentMethodConfig) error {
	return nil
}

func (d *dummyPaymentService) DeletePaymentMethodConfig(ctx context.Context, code string) error {
	return nil
}
func (d *dummyPaymentService) ListAdminPaymentMethods(ctx context.Context, amount int64) ([]platformdomain.AdminPaymentMethodItem, error) {
	return []platformdomain.AdminPaymentMethodItem{}, nil
}
func (d *dummyPaymentService) SetActivePaymentMethods(ctx context.Context, codes []string) ([]platformdomain.PaymentMethodConfig, error) {
	return []platformdomain.PaymentMethodConfig{}, nil
}
func (d *dummyPaymentService) SaveAdminPaymentMethodConfigs(ctx context.Context, items []platformdomain.SavePaymentMethodConfigItem) ([]platformdomain.AdminPaymentMethodItem, error) {
	return []platformdomain.AdminPaymentMethodItem{}, nil
}
func (d *dummyPaymentService) ListPaymentGroups(ctx context.Context) ([]platformdomain.PaymentGroup, error) {
	return []platformdomain.PaymentGroup{}, nil
}
func (d *dummyPaymentService) CreatePaymentGroup(ctx context.Context, req platformdomain.CreatePaymentGroupRequest) (*platformdomain.PaymentGroup, error) {
	return &platformdomain.PaymentGroup{ID: "g1", Name: req.Name, SortOrder: req.SortOrder}, nil
}
func (d *dummyPaymentService) UpdatePaymentGroup(ctx context.Context, id string, req platformdomain.UpdatePaymentGroupRequest) (*platformdomain.PaymentGroup, error) {
	return &platformdomain.PaymentGroup{ID: id, Name: req.Name, SortOrder: req.SortOrder}, nil
}
func (d *dummyPaymentService) DeletePaymentGroup(ctx context.Context, id string) error {
	return nil
}
func (d *dummyPaymentService) ReorderPaymentGroups(ctx context.Context, groupIDs []string) ([]platformdomain.PaymentGroup, error) {
	return []platformdomain.PaymentGroup{}, nil
}
func (d *dummyPaymentService) SetGroupMinAmount(ctx context.Context, groupID string, minAmount int64) error {
	return nil
}

func TestNewRouter(t *testing.T) {
	val := validator.NewValidator()
	authH := platformhandler.NewAuthHandler(&dummyAuthService{}, val)
	userH := platformhandler.NewUserHandler(&dummyUserService{}, val)
	wsH := kodaapihandler.NewWorkspaceHandler(&dummyWorkspaceService{})
	projH := kodaapihandler.NewProjectHandler(&dummyProjectService{})
	invH := platformhandler.NewInvoiceHandler(&dummyInvoiceService{}, val)
	payH := platformhandler.NewPaymentHandler(&dummyPaymentService{}, &dummyInvoiceService{})

	cfg := &config.Config{
		TokenSymmetricKey: "12345678901234567890123456789012",
	}
	tokenMaker, _ := security.NewPasetoMaker(cfg)

	r := httpAdapter.NewRouter(userH, authH, wsH, projH, invH, nil, payH, nil, nil, nil, nil, nil, tokenMaker)

	// 1. Health check
	req := httptest.NewRequest("GET", "/health", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 OK for /health, got %d", rec.Code)
	}

	// 2. Payment methods endpoint
	req = httptest.NewRequest("GET", "/v1/platform/payment", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 OK for /payment, got %d", rec.Code)
	}

	// 3. Protected route with valid token
	token, _, _ := tokenMaker.CreateToken("user-1", 1*time.Hour)
	req = httptest.NewRequest("GET", "/v1/platform/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 OK for /me, got %d", rec.Code)
	}

	// 4. Protected /workspaces/pull
	req = httptest.NewRequest("GET", "/v1/koda-api/workspaces/pull", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 OK for /workspaces/pull, got %d", rec.Code)
	}

	// 5. Protected PUT /workspaces/{id}
	req = httptest.NewRequest("PUT", "/v1/koda-api/workspaces/ws-1", bytes.NewReader([]byte(`{"name":"Renamed Workspace"}`)))
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 OK for PUT /workspaces/ws-1, got %d", rec.Code)
	}

	// 6. Protected GET /workspaces/{id}/teams
	req = httptest.NewRequest("GET", "/v1/koda-api/workspaces/ws-1/teams", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 OK for GET /workspaces/ws-1/teams, got %d", rec.Code)
	}

	// 7. Protected GET /teams?workspace_id=ws-1
	req = httptest.NewRequest("GET", "/v1/koda-api/teams?workspace_id=ws-1", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 OK for GET /teams?workspace_id=ws-1, got %d", rec.Code)
	}

	// 8. Admin-only route with regular user token must return 403 Forbidden
	req = httptest.NewRequest("GET", "/v1/platform/admin/payments", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden for GET /admin/payments with user token, got %d", rec.Code)
	}

	// 9. Admin-only route with admin token must return 200 OK
	adminToken, _, _ := tokenMaker.CreateTokenWithRole("admin-1", "admin", time.Minute)
	req = httptest.NewRequest("GET", "/v1/platform/admin/payments", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 OK for GET /admin/payments with admin token, got %d", rec.Code)
	}

	// 10. Public GET /assets/logo.png must return 200 OK with image/png
	req = httptest.NewRequest("GET", "/assets/logo.png", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 OK for GET /assets/logo.png, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("expected Content-Type image/png, got %q", ct)
	}
	if rec.Body.Len() == 0 {
		t.Errorf("expected non-empty logo body")
	}
}


