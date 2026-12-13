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

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/http/handler"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	platformdomain "github.com/kodahq-cloud/api-server/internal/platform/domain"

	"github.com/go-chi/chi/v5"
)

type mockProjectService struct {
	pullProjectsFunc  func(ctx context.Context, workspaceID, userID string, lastSync *time.Time) ([]*domain.ProjectWithRole, error)
	createProjectFunc func(ctx context.Context, workspaceID, userID, name, description string) (*domain.Project, error)
	updateProjectFunc func(ctx context.Context, projectID, userID, name, description string) (*domain.Project, error)
}

func (m *mockProjectService) PullProjects(ctx context.Context, workspaceID, userID string, lastSync *time.Time) ([]*domain.ProjectWithRole, error) {
	if m.pullProjectsFunc != nil {
		return m.pullProjectsFunc(ctx, workspaceID, userID, lastSync)
	}
	return []*domain.ProjectWithRole{}, nil
}

func (m *mockProjectService) CreateProject(ctx context.Context, workspaceID, userID, name, description string) (*domain.Project, error) {
	if m.createProjectFunc != nil {
		return m.createProjectFunc(ctx, workspaceID, userID, name, description)
	}
	return &domain.Project{
		ID:          "p-1",
		WorkspaceID: workspaceID,
		Name:        name,
		Description: description,
		Status:      domain.ProjectStatusActive,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}, nil
}

func (m *mockProjectService) GetProjectWorkspaceID(ctx context.Context, projectID, userID string) (string, error) {
	return "", nil
}
func (m *mockProjectService) GetUserProjectAccess(ctx context.Context, workspaceID, currentUserID, targetUserID string) (*domain.UserProjectAccessResult, error) {
	return &domain.UserProjectAccessResult{}, nil
}

func (m *mockProjectService) SetUserProjectAccess(ctx context.Context, workspaceID, currentUserID, targetUserID string, assignments []domain.ProjectAccessAssignment) ([]*domain.MemberProjectAccess, error) {
	return []*domain.MemberProjectAccess{}, nil
}

func (m *mockProjectService) GetProjectMembers(ctx context.Context, workspaceID, projectID, currentUserID string) (*domain.ProjectMembersResult, error) {
	return &domain.ProjectMembersResult{}, nil
}

func (m *mockProjectService) SetProjectMembers(ctx context.Context, workspaceID, projectID, currentUserID string, assignments []domain.ProjectMemberAssignment) ([]*domain.ProjectMemberDetail, error) {
	return []*domain.ProjectMemberDetail{}, nil
}

func (m *mockProjectService) UpdateProject(ctx context.Context, projectID, userID, name, description string) (*domain.Project, error) {
	if m.updateProjectFunc != nil {
		return m.updateProjectFunc(ctx, projectID, userID, name, description)
	}
	return &domain.Project{
		ID:          projectID,
		Name:        name,
		Description: description,
		Status:      domain.ProjectStatusActive,
		UpdatedAt:   time.Now(),
	}, nil
}

func (m *mockProjectService) DeleteProject(ctx context.Context, projectID, userID string) error {
	return nil
}

func (m *mockProjectService) PullEnvironments(ctx context.Context, projectID, userID string) ([]*domain.Environment, error) {
	return []*domain.Environment{}, nil
}

func (m *mockProjectService) UpsertEnvironment(ctx context.Context, projectID, userID string, env *domain.Environment) (*domain.Environment, error) {
	return env, nil
}

func (m *mockProjectService) DeleteEnvironment(ctx context.Context, projectID, envID, userID string) error {
	return nil
}

func (m *mockProjectService) SyncEnvironments(ctx context.Context, projectID, userID string, envs []*domain.Environment) ([]*domain.Environment, error) {
	return envs, nil
}

func (m *mockProjectService) PullFolders(ctx context.Context, projectID, userID string) ([]*domain.Folder, error) {
	return []*domain.Folder{}, nil
}

func (m *mockProjectService) UpsertFolder(ctx context.Context, projectID, userID string, folder *domain.Folder) (*domain.Folder, error) {
	return folder, nil
}

func (m *mockProjectService) DeleteFolder(ctx context.Context, projectID, folderID, userID string) error {
	return nil
}

func (m *mockProjectService) SyncFolders(ctx context.Context, projectID, userID string, folders []*domain.Folder) ([]*domain.Folder, error) {
	return folders, nil
}

func (m *mockProjectService) PullRequests(ctx context.Context, projectID, userID string) ([]*domain.Request, error) {

	return []*domain.Request{}, nil
}

func (m *mockProjectService) UpsertRequest(ctx context.Context, projectID, userID string, req *domain.Request) (*domain.Request, error) {
	return req, nil
}

func (m *mockProjectService) DeleteRequest(ctx context.Context, projectID, requestID, userID string) error {
	return nil
}

func (m *mockProjectService) SyncRequests(ctx context.Context, projectID, userID string, requests []*domain.Request) ([]*domain.Request, error) {
	return requests, nil
}

func (m *mockProjectService) PullTestSuites(ctx context.Context, projectID, userID string) ([]*domain.TestSuite, error) {
	return []*domain.TestSuite{}, nil
}

func (m *mockProjectService) UpsertTestSuite(ctx context.Context, projectID, userID string, suite *domain.TestSuite) (*domain.TestSuite, error) {
	return suite, nil
}

func (m *mockProjectService) DeleteTestSuite(ctx context.Context, projectID, testSuiteID, userID string) error {
	return nil
}

func (m *mockProjectService) SyncTestSuites(ctx context.Context, projectID, userID string, suites []*domain.TestSuite) ([]*domain.TestSuite, error) {
	return suites, nil
}



func TestProjectHandler_PullProjects(t *testing.T) {
	mockSvc := &mockProjectService{}
	h := handler.NewProjectHandler(mockSvc)

	payload := &platformdomain.TokenPayload{UserID: "usr-123"}
	ctxWithAuth := context.WithValue(context.Background(), platformdomain.AuthorizationPayloadKey, payload)

	// 1. Success
	var passedLastSync *time.Time
	mockSvc.pullProjectsFunc = func(ctx context.Context, workspaceID, userID string, lastSync *time.Time) ([]*domain.ProjectWithRole, error) {
		passedLastSync = lastSync
		return []*domain.ProjectWithRole{
			{
				ID:          "p-1",
				WorkspaceID: workspaceID,
				Name:        "Test API",
				Role:        domain.ProjectRoleOwner,
			},
		}, nil
	}

	req := httptest.NewRequest("GET", "/projects/pull?workspace_id=ws-1&last_sync=2026-08-16T10:00:00Z", nil).WithContext(ctxWithAuth)
	rec := httptest.NewRecorder()
	h.PullProjects(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
	if passedLastSync == nil {
		t.Error("expected lastSync to be parsed and passed")
	}

	// 2. Unauthorized (no token payload)
	req = httptest.NewRequest("GET", "/projects/pull?workspace_id=ws-1", nil)
	rec = httptest.NewRecorder()
	h.PullProjects(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}

	// 3. Missing workspace_id parameter
	req = httptest.NewRequest("GET", "/projects/pull", nil).WithContext(ctxWithAuth)
	rec = httptest.NewRecorder()
	h.PullProjects(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rec.Code)
	}

	// 4. Service Error
	mockSvc.pullProjectsFunc = func(ctx context.Context, workspaceID, userID string, lastSync *time.Time) ([]*domain.ProjectWithRole, error) {
		return nil, errors.New("db failure")
	}
	req = httptest.NewRequest("GET", "/projects/pull?workspace_id=ws-1", nil).WithContext(ctxWithAuth)
	rec = httptest.NewRecorder()
	h.PullProjects(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rec.Code)
	}
}

func TestProjectHandler_CreateProject(t *testing.T) {
	mockSvc := &mockProjectService{}
	h := handler.NewProjectHandler(mockSvc)

	payload := &platformdomain.TokenPayload{UserID: "usr-123"}
	ctxWithAuth := context.WithValue(context.Background(), platformdomain.AuthorizationPayloadKey, payload)

	// 1. Success
	body, _ := json.Marshal(map[string]string{
		"workspace_id": "ws-1",
		"name":         "New Project",
		"description":  "New Description",
	})
	req := httptest.NewRequest("POST", "/projects", bytes.NewBuffer(body)).WithContext(ctxWithAuth)
	rec := httptest.NewRecorder()
	h.CreateProject(rec, req)

	if rec.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Unauthorized
	req = httptest.NewRequest("POST", "/projects", bytes.NewBuffer(body))
	rec = httptest.NewRecorder()
	h.CreateProject(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}

	// 3. Invalid JSON Body
	req = httptest.NewRequest("POST", "/projects", bytes.NewBufferString("{invalid")).WithContext(ctxWithAuth)
	rec = httptest.NewRecorder()
	h.CreateProject(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rec.Code)
	}

	// 4. Service Error
	mockSvc.createProjectFunc = func(ctx context.Context, workspaceID, userID, name, description string) (*domain.Project, error) {
		return nil, errors.New("creation failed")
	}
	req = httptest.NewRequest("POST", "/projects", bytes.NewBuffer(body)).WithContext(ctxWithAuth)
	rec = httptest.NewRecorder()
	h.CreateProject(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rec.Code)
	}
}

func TestProjectHandler_UpdateProject(t *testing.T) {
	mockSvc := &mockProjectService{}
	h := handler.NewProjectHandler(mockSvc)

	payload := &platformdomain.TokenPayload{UserID: "usr-123"}
	ctxWithAuth := context.WithValue(context.Background(), platformdomain.AuthorizationPayloadKey, payload)

	body, _ := json.Marshal(map[string]string{
		"name":        "Updated Project Name",
		"description": "Updated Desc",
	})

	// 1. Success
	req := httptest.NewRequest("PUT", "/projects/p-100", bytes.NewBuffer(body)).WithContext(ctxWithAuth)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "p-100")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	rec := httptest.NewRecorder()

	h.UpdateProject(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Unauthorized
	req = httptest.NewRequest("PUT", "/projects/p-100", bytes.NewBuffer(body))
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	rec = httptest.NewRecorder()
	h.UpdateProject(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}

	// 3. Missing project ID parameter
	emptyRctx := chi.NewRouteContext()
	req = httptest.NewRequest("PUT", "/projects/", bytes.NewBuffer(body)).WithContext(ctxWithAuth)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, emptyRctx))
	rec = httptest.NewRecorder()
	h.UpdateProject(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rec.Code)
	}

	// 4. Invalid JSON
	req = httptest.NewRequest("PUT", "/projects/p-100", bytes.NewBufferString("{invalid")).WithContext(ctxWithAuth)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	rec = httptest.NewRecorder()
	h.UpdateProject(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rec.Code)
	}

	// 5. Service Error
	mockSvc.updateProjectFunc = func(ctx context.Context, projectID, userID, name, description string) (*domain.Project, error) {
		return nil, errors.New("update failed")
	}
	req = httptest.NewRequest("PUT", "/projects/p-100", bytes.NewBuffer(body)).WithContext(ctxWithAuth)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	rec = httptest.NewRecorder()
	h.UpdateProject(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rec.Code)
	}
}
