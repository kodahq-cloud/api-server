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

	"github.com/go-chi/chi/v5"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/http/handler"
	platformdomain "github.com/kodahq-cloud/api-server/internal/platform/domain"
)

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
func (m *mockWorkspaceService) GetUserResourceAccess(ctx context.Context, workspaceID, currentUserID, targetUserID, resourceType string) (*domain.UserResourceAccessResult, error) {
	return &domain.UserResourceAccessResult{Items: []*domain.ResourceAccessItem{}}, nil
}
func (m *mockWorkspaceService) SetUserResourceAccess(ctx context.Context, workspaceID, currentUserID, targetUserID string, items []*domain.ResourceAccessItem) ([]*domain.ResourceAccessItem, error) {
	return items, nil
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

	payload := &platformdomain.TokenPayload{
		UserID: "usr-triyana-1",
	}
	ctx := context.WithValue(context.Background(), platformdomain.AuthorizationPayloadKey, payload)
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

	payload := &platformdomain.TokenPayload{UserID: "usr-triyana-1"}
	ctx := context.WithValue(context.Background(), platformdomain.AuthorizationPayloadKey, payload)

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

	payload := &platformdomain.TokenPayload{UserID: "usr-1"}
	ctx := context.WithValue(context.Background(), platformdomain.AuthorizationPayloadKey, payload)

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

	payload := &platformdomain.TokenPayload{UserID: "usr-1"}
	ctx := context.WithValue(context.Background(), platformdomain.AuthorizationPayloadKey, payload)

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

	payload := &platformdomain.TokenPayload{UserID: "usr-1"}
	ctx := context.WithValue(context.Background(), platformdomain.AuthorizationPayloadKey, payload)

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

	payload := &platformdomain.TokenPayload{UserID: "usr-1"}
	ctx := context.WithValue(context.Background(), platformdomain.AuthorizationPayloadKey, payload)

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


