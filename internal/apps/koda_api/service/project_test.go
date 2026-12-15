package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	platformdomain "github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/service"
)

type mockProjectRepository struct {
	projects     map[string]*domain.Project
	projectUsers map[string]*domain.ProjectUser
}

func newMockProjectRepository() *mockProjectRepository {
	return &mockProjectRepository{
		projects:     make(map[string]*domain.Project),
		projectUsers: make(map[string]*domain.ProjectUser),
	}
}

func (m *mockProjectRepository) CreateProject(ctx context.Context, project *domain.Project) error {
	m.projects[project.ID] = project
	return nil
}

func (m *mockProjectRepository) GetProjectByID(ctx context.Context, id string) (*domain.Project, error) {
	p, ok := m.projects[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return p, nil
}

func (m *mockProjectRepository) UpdateProject(ctx context.Context, project *domain.Project) error {
	m.projects[project.ID] = project
	return nil
}

func (m *mockProjectRepository) DeleteProject(ctx context.Context, id string) error {
	if p, ok := m.projects[id]; ok {
		p.Status = "deleted"
	}
	return nil
}

func (m *mockProjectRepository) CreateProjectUser(ctx context.Context, pu *domain.ProjectUser) error {
	m.projectUsers[pu.ProjectID+":"+pu.UserID] = pu
	return nil
}

func (m *mockProjectRepository) GetProjectUser(ctx context.Context, projectID, userID string) (*domain.ProjectUser, error) {
	pu, ok := m.projectUsers[projectID+":"+userID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return pu, nil
}

func (m *mockProjectRepository) ListProjectsForUserInWorkspace(ctx context.Context, workspaceID, userID string, isWorkspaceOwnerOrAdmin bool, lastSync *time.Time) ([]*domain.ProjectWithRole, error) {
	var result []*domain.ProjectWithRole
	for _, p := range m.projects {
		if p.WorkspaceID != workspaceID {
			continue
		}
		if lastSync != nil && !lastSync.IsZero() {
			if !p.UpdatedAt.After(*lastSync) {
				continue
			}
		} else if p.Status == domain.ProjectStatusDeleted {
			continue
		}

		pu, hasPU := m.projectUsers[p.ID+":"+userID]
		if isWorkspaceOwnerOrAdmin {
			role := domain.ProjectRoleOwner
			if hasPU {
				role = pu.Role
			}
			result = append(result, &domain.ProjectWithRole{
				ID:          p.ID,
				WorkspaceID: p.WorkspaceID,
				Name:        p.Name,
				Description: p.Description,
				Role:        role,
				Status:      p.Status,
				CreatedAt:   p.CreatedAt,
				UpdatedAt:   p.UpdatedAt,
			})
		} else if hasPU {
			result = append(result, &domain.ProjectWithRole{
				ID:          p.ID,
				WorkspaceID: p.WorkspaceID,
				Name:        p.Name,
				Description: p.Description,
				Role:        pu.Role,
				Status:      p.Status,
				CreatedAt:   p.CreatedAt,
				UpdatedAt:   p.UpdatedAt,
			})
		}
	}
	return result, nil
}

func (m *mockProjectRepository) ListWorkspaceProjects(ctx context.Context, workspaceID string) ([]*domain.Project, error) {
	var list []*domain.Project
	for _, p := range m.projects {
		if p.WorkspaceID == workspaceID && p.Status != domain.ProjectStatusDeleted {
			list = append(list, p)
		}
	}
	return list, nil
}

func (m *mockProjectRepository) ListUserProjectUsersInWorkspace(ctx context.Context, workspaceID, userID string) ([]*domain.ProjectUser, error) {
	var list []*domain.ProjectUser
	for _, pu := range m.projectUsers {
		if pu.UserID == userID {
			if p, ok := m.projects[pu.ProjectID]; ok && p.WorkspaceID == workspaceID && p.Status != domain.ProjectStatusDeleted {
				list = append(list, pu)
			}
		}
	}
	return list, nil
}

func (m *mockProjectRepository) ListProjectUsers(ctx context.Context, projectID string) ([]*domain.ProjectUser, error) {
	var list []*domain.ProjectUser
	for _, pu := range m.projectUsers {
		if pu.ProjectID == projectID {
			list = append(list, pu)
		}
	}
	return list, nil
}

func (m *mockProjectRepository) UpsertProjectUser(ctx context.Context, pu *domain.ProjectUser) error {
	m.projectUsers[pu.ProjectID+":"+pu.UserID] = pu
	return nil
}

func (m *mockProjectRepository) DeleteProjectUser(ctx context.Context, projectID, userID string) error {
	delete(m.projectUsers, projectID+":"+userID)
	return nil
}

func (m *mockProjectRepository) GetEnvironmentsByProject(ctx context.Context, projectID string) ([]*domain.Environment, error) {
	return []*domain.Environment{}, nil
}

func (m *mockProjectRepository) GetEnvironmentByID(ctx context.Context, id string) (*domain.Environment, error) {
	return &domain.Environment{ID: id}, nil
}

func (m *mockProjectRepository) UpsertEnvironment(ctx context.Context, env *domain.Environment) error {
	return nil
}

func (m *mockProjectRepository) DeleteEnvironment(ctx context.Context, projectID, id string) error {
	return nil
}

func (m *mockProjectRepository) SyncEnvironments(ctx context.Context, projectID string, envs []*domain.Environment) error {
	return nil
}

func (m *mockProjectRepository) GetFoldersByProject(ctx context.Context, projectID string) ([]*domain.Folder, error) {
	return []*domain.Folder{}, nil
}

func (m *mockProjectRepository) GetFolderByID(ctx context.Context, id string) (*domain.Folder, error) {
	return &domain.Folder{ID: id}, nil
}

func (m *mockProjectRepository) UpsertFolder(ctx context.Context, folder *domain.Folder) error {
	return nil
}

func (m *mockProjectRepository) DeleteFolder(ctx context.Context, projectID, id string) error {
	return nil
}

func (m *mockProjectRepository) SyncFolders(ctx context.Context, projectID string, folders []*domain.Folder) error {
	return nil
}

func (m *mockProjectRepository) GetRequestsByProject(ctx context.Context, projectID string) ([]*domain.Request, error) {

	return []*domain.Request{}, nil
}

func (m *mockProjectRepository) GetRequestByID(ctx context.Context, id string) (*domain.Request, error) {
	return &domain.Request{ID: id}, nil
}

func (m *mockProjectRepository) UpsertRequest(ctx context.Context, req *domain.Request) error {
	return nil
}

func (m *mockProjectRepository) DeleteRequest(ctx context.Context, projectID, id string) error {
	return nil
}

func (m *mockProjectRepository) SyncRequests(ctx context.Context, projectID string, requests []*domain.Request) error {
	return nil
}

func (m *mockProjectRepository) GetTestSuitesByProject(ctx context.Context, projectID string) ([]*domain.TestSuite, error) {
	return []*domain.TestSuite{}, nil
}

func (m *mockProjectRepository) GetTestSuiteByID(ctx context.Context, id string) (*domain.TestSuite, error) {
	return &domain.TestSuite{ID: id}, nil
}

func (m *mockProjectRepository) UpsertTestSuite(ctx context.Context, suite *domain.TestSuite) error {
	return nil
}

func (m *mockProjectRepository) DeleteTestSuite(ctx context.Context, projectID, id string) error {
	return nil
}

func (m *mockProjectRepository) SyncTestSuites(ctx context.Context, projectID string, suites []*domain.TestSuite) error {
	return nil
}



func TestProjectService_PullProjects_SuccessOwner(t *testing.T) {
	wsRepo := newMockWorkspaceRepository()
	projectRepo := newMockProjectRepository()
	projSvc := service.NewProjectService(projectRepo, wsRepo)

	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{
		ID:     "ws-1",
		Name:   "Workspace 1",
		Status: domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		ID:          "wm-1",
		WorkspaceID: "ws-1",
		UserID:      "usr-owner",
		Role:        domain.WorkspaceRoleOwner,
		Status:      domain.WorkspaceStatusActive,
	})

	_ = projectRepo.CreateProject(context.Background(), &domain.Project{
		ID:          "p-1",
		WorkspaceID: "ws-1",
		Name:        "Payment API",
		Description: "Payment Gateway",
		Status:      domain.ProjectStatusActive,
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	})

	projects, err := projSvc.PullProjects(context.Background(), "ws-1", "usr-owner", nil)
	if err != nil {
		t.Fatalf("expected PullProjects to succeed: %v", err)
	}

	if len(projects) != 1 {
		t.Fatalf("expected 1 project, got %d", len(projects))
	}
	if projects[0].Name != "Payment API" {
		t.Errorf("expected project name 'Payment API', got '%s'", projects[0].Name)
	}
	if projects[0].Role != domain.ProjectRoleOwner {
		t.Errorf("expected role 'owner', got '%s'", projects[0].Role)
	}

	// Test with lastSync in the future -> returns 0
	future := time.Now().UTC().Add(1 * time.Hour)
	deltaProjects, err := projSvc.PullProjects(context.Background(), "ws-1", "usr-owner", &future)
	if err != nil || len(deltaProjects) != 0 {
		t.Errorf("expected 0 delta projects with future timestamp, got %d (err: %v)", len(deltaProjects), err)
	}
}

func TestProjectService_PullProjects_Unauthorized(t *testing.T) {
	wsRepo := newMockWorkspaceRepository()
	projectRepo := newMockProjectRepository()
	projSvc := service.NewProjectService(projectRepo, wsRepo)

	_, err := projSvc.PullProjects(context.Background(), "ws-nonexistent", "usr-1", nil)
	if !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("expected ErrUnauthorized, got %v", err)
	}
}

func TestProjectService_CreateProject_SuccessOwnerOrAdmin(t *testing.T) {
	wsRepo := newMockWorkspaceRepository()
	projectRepo := newMockProjectRepository()
	projSvc := service.NewProjectService(projectRepo, wsRepo)

	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{
		ID:     "ws-1",
		Name:   "Workspace 1",
		Status: domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		ID:          "wm-1",
		WorkspaceID: "ws-1",
		UserID:      "usr-owner",
		Role:        domain.WorkspaceRoleOwner,
		Status:      domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		ID:          "wm-2",
		WorkspaceID: "ws-1",
		UserID:      "usr-admin",
		Role:        domain.WorkspaceRoleAdmin,
		Status:      domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		ID:          "wm-3",
		WorkspaceID: "ws-1",
		UserID:      "usr-member",
		Role:        domain.WorkspaceRoleMember,
		Status:      domain.WorkspaceStatusActive,
	})

	// Owner can create
	project, err := projSvc.CreateProject(context.Background(), "ws-1", "usr-owner", "Billing Service", "Billing API")
	if err != nil {
		t.Fatalf("expected CreateProject by owner to succeed: %v", err)
	}
	if project.Name != "Billing Service" {
		t.Errorf("expected name 'Billing Service', got '%s'", project.Name)
	}

	// Admin can create
	projectAdmin, err := projSvc.CreateProject(context.Background(), "ws-1", "usr-admin", "Admin Service", "Admin API")
	if err != nil {
		t.Fatalf("expected CreateProject by admin to succeed: %v", err)
	}
	if projectAdmin.Name != "Admin Service" {
		t.Errorf("expected name 'Admin Service', got '%s'", projectAdmin.Name)
	}

	// Member cannot create
	_, err = projSvc.CreateProject(context.Background(), "ws-1", "usr-member", "Forbidden Service", "Member")
	if err == nil {
		t.Fatal("expected CreateProject by member to fail with forbidden error")
	}
}

func TestProjectService_CreateProject_InactiveWorkspace(t *testing.T) {
	wsRepo := newMockWorkspaceRepository()
	projectRepo := newMockProjectRepository()
	projSvc := service.NewProjectService(projectRepo, wsRepo)

	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{
		ID:     "ws-inactive",
		Name:   "Inactive Workspace",
		Status: domain.WorkspaceStatusInactive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		ID:          "wm-inact-1",
		WorkspaceID: "ws-inactive",
		UserID:      "usr-owner",
		Role:        domain.WorkspaceRoleOwner,
		Status:      domain.WorkspaceStatusActive,
	})

	// Create project in inactive workspace should fail
	_, err := projSvc.CreateProject(context.Background(), "ws-inactive", "usr-owner", "Inactive Project", "Desc")
	if err == nil {
		t.Fatal("expected CreateProject in inactive workspace to fail, got nil error")
	}

	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{
		ID:     "ws-expired",
		Name:   "Expired Workspace",
		Status: domain.WorkspaceStatusExpired,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		ID:          "wm-exp-1",
		WorkspaceID: "ws-expired",
		UserID:      "usr-owner",
		Role:        domain.WorkspaceRoleOwner,
		Status:      domain.WorkspaceStatusActive,
	})

	// Create project in expired workspace should fail
	_, err = projSvc.CreateProject(context.Background(), "ws-expired", "usr-owner", "Expired Project", "Desc")
	if err == nil {
		t.Fatal("expected CreateProject in expired workspace to fail, got nil error")
	}
}

func TestProjectService_UpdateProject_RBAC(t *testing.T) {
	wsRepo := newMockWorkspaceRepository()
	projectRepo := newMockProjectRepository()
	projSvc := service.NewProjectService(projectRepo, wsRepo)

	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{
		ID:     "ws-1",
		Name:   "Workspace 1",
		Status: domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		ID:          "wm-1",
		WorkspaceID: "ws-1",
		UserID:      "usr-owner",
		Role:        domain.WorkspaceRoleOwner,
		Status:      domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		ID:          "wm-2",
		WorkspaceID: "ws-1",
		UserID:      "usr-member1",
		Role:        domain.WorkspaceRoleMember,
		Status:      domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		ID:          "wm-3",
		WorkspaceID: "ws-1",
		UserID:      "usr-member2",
		Role:        domain.WorkspaceRoleMember,
		Status:      domain.WorkspaceStatusActive,
	})

	_ = projectRepo.CreateProject(context.Background(), &domain.Project{
		ID:          "p-1",
		WorkspaceID: "ws-1",
		Name:        "Old Project Name",
		Description: "Old Desc",
		Status:      domain.ProjectStatusActive,
	})

	// Member1 is project admin
	_ = projectRepo.CreateProjectUser(context.Background(), &domain.ProjectUser{
		ID:        "pu-1",
		ProjectID: "p-1",
		UserID:    "usr-member1",
		Role:      domain.ProjectRoleAdmin,
	})

	// 1. Workspace Owner updates project -> allowed
	updated, err := projSvc.UpdateProject(context.Background(), "p-1", "usr-owner", "Updated by Owner", "New Desc")
	if err != nil {
		t.Fatalf("expected update by workspace owner to succeed: %v", err)
	}
	if updated.Name != "Updated by Owner" {
		t.Errorf("expected name 'Updated by Owner', got '%s'", updated.Name)
	}

	// 2. Project Admin updates project -> allowed
	updated, err = projSvc.UpdateProject(context.Background(), "p-1", "usr-member1", "Updated by Project Admin", "Admin Desc")
	if err != nil {
		t.Fatalf("expected update by project admin to succeed: %v", err)
	}
	if updated.Name != "Updated by Project Admin" {
		t.Errorf("expected name 'Updated by Project Admin', got '%s'", updated.Name)
	}

	// 3. Regular member without project admin role -> forbidden
	_, err = projSvc.UpdateProject(context.Background(), "p-1", "usr-member2", "Hacked Name", "Hacked")
	if err == nil {
		t.Fatal("expected update by regular member to fail with forbidden error")
	}

	// 4. Invalid Inputs
	_, err = projSvc.UpdateProject(context.Background(), "", "usr-owner", "Name", "Desc")
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}

	// 5. Project Not Found
	_, err = projSvc.UpdateProject(context.Background(), "p-missing", "usr-owner", "Name", "Desc")
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}

	// 6. CreateProject Invalid Inputs
	_, err = projSvc.CreateProject(context.Background(), "", "usr-owner", "Name", "Desc")
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput on create, got %v", err)
	}
	_, err = projSvc.CreateProject(context.Background(), "ws-1", "", "Name", "Desc")
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput on create, got %v", err)
	}
	_, err = projSvc.CreateProject(context.Background(), "ws-1", "usr-owner", "", "Desc")
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput on create, got %v", err)
	}

	// 7. PullProjects Invalid Inputs & Not Member
	_, err = projSvc.PullProjects(context.Background(), "", "usr-owner", nil)
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput on pull, got %v", err)
	}
	_, err = projSvc.PullProjects(context.Background(), "ws-1", "", nil)
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput on pull, got %v", err)
	}
	// 8. CreateProject by Non-member
	_, err = projSvc.CreateProject(context.Background(), "ws-1", "usr-non-member", "Name", "Desc")
	if !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("expected ErrUnauthorized on non-member create, got %v", err)
	}

	// 9. PullProjects by regular member with assigned projects
	_ = projectRepo.CreateProjectUser(context.Background(), &domain.ProjectUser{
		ID:        "pu-member1-p1",
		ProjectID: "p-1",
		UserID:    "usr-member1",
		Role:      domain.ProjectRoleAdmin,
	})
	projs, err := projSvc.PullProjects(context.Background(), "ws-1", "usr-member1", nil)
	if err != nil || len(projs) != 1 {
		t.Errorf("expected 1 project for member1, got: %v (count: %d)", err, len(projs))
	}
}

func TestProjectService_ProjectAccess_RBAC(t *testing.T) {
	ctx := context.Background()
	wsRepo := newMockWorkspaceRepository()
	projectRepo := newMockProjectRepository()
	projSvc := service.NewProjectService(projectRepo, wsRepo)

	// Setup workspace
	_ = wsRepo.CreateWorkspace(ctx, &domain.Workspace{
		ID:     "ws-rbac",
		Name:   "RBAC Workspace",
		Status: domain.WorkspaceStatusActive,
	})

	// Users: Owner, Admin, Member, OtherAdmin
	_ = wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{
		ID: "wm-owner", WorkspaceID: "ws-rbac", UserID: "usr-owner", Role: domain.WorkspaceRoleOwner, Status: domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{
		ID: "wm-admin", WorkspaceID: "ws-rbac", UserID: "usr-admin", Role: domain.WorkspaceRoleAdmin, Status: domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{
		ID: "wm-admin2", WorkspaceID: "ws-rbac", UserID: "usr-admin2", Role: domain.WorkspaceRoleAdmin, Status: domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{
		ID: "wm-member", WorkspaceID: "ws-rbac", UserID: "usr-member", Role: domain.WorkspaceRoleMember, Status: domain.WorkspaceStatusActive,
	})

	// Projects: P1, P2
	_ = projectRepo.CreateProject(ctx, &domain.Project{ID: "p-1", WorkspaceID: "ws-rbac", Name: "Project 1", Status: domain.ProjectStatusActive})
	_ = projectRepo.CreateProject(ctx, &domain.Project{ID: "p-2", WorkspaceID: "ws-rbac", Name: "Project 2", Status: domain.ProjectStatusActive})

	// Give Admin project-level 'admin' on P1, but 'member' on P2
	_ = projectRepo.CreateProjectUser(ctx, &domain.ProjectUser{ID: "pu-a-1", ProjectID: "p-1", UserID: "usr-admin", Role: domain.ProjectRoleAdmin})
	_ = projectRepo.CreateProjectUser(ctx, &domain.ProjectUser{ID: "pu-a-2", ProjectID: "p-2", UserID: "usr-admin", Role: domain.ProjectRoleMember})

	// 1. Owner can inspect Member project access
	res, err := projSvc.GetUserProjectAccess(ctx, "ws-rbac", "usr-owner", "usr-member")
	if err != nil {
		t.Fatalf("expected Owner GetUserProjectAccess to succeed: %v", err)
	}
	if !res.CanManage {
		t.Errorf("expected Owner to have CanManage = true")
	}
	if len(res.Projects) != 2 {
		t.Fatalf("expected 2 projects, got %d", len(res.Projects))
	}
	for _, p := range res.Projects {
		if !p.CanManage {
			t.Errorf("expected Owner CanManage on project %s to be true", p.ProjectID)
		}
	}

	// 2. Admin inspects Member project access
	resAdmin, err := projSvc.GetUserProjectAccess(ctx, "ws-rbac", "usr-admin", "usr-member")
	if err != nil {
		t.Fatalf("expected Admin GetUserProjectAccess to succeed: %v", err)
	}
	if !resAdmin.CanManage {
		t.Errorf("expected Admin to have CanManage = true for Member")
	}
	for _, p := range resAdmin.Projects {
		if p.ProjectID == "p-1" && !p.CanManage {
			t.Errorf("expected Admin to manage p-1 (has project admin role)")
		}
		if p.ProjectID == "p-2" && p.CanManage {
			t.Errorf("expected Admin NOT to manage p-2 (only has project member role)")
		}
	}

	// 3. Admin inspects Owner or other Admin -> CanManage should be false
	resAdminOnOwner, err := projSvc.GetUserProjectAccess(ctx, "ws-rbac", "usr-admin", "usr-owner")
	if err != nil || resAdminOnOwner.CanManage {
		t.Errorf("expected Admin Cannot manage Owner")
	}
	resAdminOnAdmin2, err := projSvc.GetUserProjectAccess(ctx, "ws-rbac", "usr-admin", "usr-admin2")
	if err != nil || resAdminOnAdmin2.CanManage {
		t.Errorf("expected Admin Cannot manage another Admin")
	}

	// 4. Owner sets Member access on P1 and P2
	updated, err := projSvc.SetUserProjectAccess(ctx, "ws-rbac", "usr-owner", "usr-member", []domain.ProjectAccessAssignment{
		{ProjectID: "p-1", HasAccess: true, Role: domain.ProjectRoleAdmin},
		{ProjectID: "p-2", HasAccess: true, Role: domain.ProjectRoleReadOnly},
	})
	if err != nil {
		t.Fatalf("expected Owner SetUserProjectAccess to succeed: %v", err)
	}
	if len(updated) != 2 {
		t.Fatalf("expected 2 projects, got %d", len(updated))
	}

	// 5. Admin tries to modify P2 (where Admin is only 'member', not 'admin') -> should fail 403
	_, err = projSvc.SetUserProjectAccess(ctx, "ws-rbac", "usr-admin", "usr-member", []domain.ProjectAccessAssignment{
		{ProjectID: "p-2", HasAccess: false},
	})
	if err == nil {
		t.Errorf("expected error when Admin tries to modify project where they are not project admin")
	}

	// 6. Admin modifies P1 (where Admin IS project admin) -> should succeed
	updatedByAdmin, err := projSvc.SetUserProjectAccess(ctx, "ws-rbac", "usr-admin", "usr-member", []domain.ProjectAccessAssignment{
		{ProjectID: "p-1", HasAccess: true, Role: domain.ProjectRoleMember},
	})
	if err != nil {
		t.Fatalf("expected Admin SetUserProjectAccess on P1 to succeed: %v", err)
	}
	var p1Access *domain.MemberProjectAccess
	for _, p := range updatedByAdmin {
		if p.ProjectID == "p-1" {
			p1Access = p
			break
		}
	}
	if p1Access == nil || p1Access.Role != domain.ProjectRoleMember {
		t.Errorf("expected P1 role updated to member by Admin")
	}

	// 7. Regular Member tries to set access -> should fail
	_, err = projSvc.SetUserProjectAccess(ctx, "ws-rbac", "usr-member", "usr-admin", []domain.ProjectAccessAssignment{
		{ProjectID: "p-1", HasAccess: false},
	})
	if err == nil {
		t.Errorf("expected Member SetUserProjectAccess to fail")
	}
}

func TestProjectService_GetAndSetProjectMembers_RBAC(t *testing.T) {
	ctx := context.Background()
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	projectRepo := newMockProjectRepository()

	projSvc := service.NewProjectService(projectRepo, wsRepo)

	// Setup users
	_ = userRepo.Create(ctx, &platformdomain.User{ID: "usr-o", Name: "Owner", Email: "owner@test.com"})
	_ = userRepo.Create(ctx, &platformdomain.User{ID: "usr-a", Name: "Admin", Email: "admin@test.com"})
	_ = userRepo.Create(ctx, &platformdomain.User{ID: "usr-m", Name: "Member", Email: "member@test.com"})

	// Setup workspace & members
	_ = wsRepo.CreateWorkspace(ctx, &domain.Workspace{ID: "ws-p1", Name: "WS 1", Status: domain.WorkspaceStatusActive})
	_ = wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{ID: "wu-o", WorkspaceID: "ws-p1", UserID: "usr-o", Role: domain.WorkspaceRoleOwner, Status: domain.WorkspaceStatusActive})
	_ = wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{ID: "wu-a", WorkspaceID: "ws-p1", UserID: "usr-a", Role: domain.WorkspaceRoleAdmin, Status: domain.WorkspaceStatusActive})
	_ = wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{ID: "wu-m", WorkspaceID: "ws-p1", UserID: "usr-m", Role: domain.WorkspaceRoleMember, Status: domain.WorkspaceStatusActive})

	// Setup project
	_ = projectRepo.CreateProject(ctx, &domain.Project{ID: "proj-1", WorkspaceID: "ws-p1", Name: "API Service", Status: domain.ProjectStatusActive})
	// Give Admin project-level admin
	_ = projectRepo.UpsertProjectUser(ctx, &domain.ProjectUser{ProjectID: "proj-1", UserID: "usr-a", Role: domain.ProjectRoleAdmin})

	// 1. Owner gets project members
	resOwner, err := projSvc.GetProjectMembers(ctx, "ws-p1", "proj-1", "usr-o")
	if err != nil {
		t.Fatalf("expected Owner GetProjectMembers to succeed: %v", err)
	}
	if !resOwner.CanManage {
		t.Errorf("expected Owner canManage to be true")
	}
	if len(resOwner.Members) != 3 {
		t.Fatalf("expected 3 members, got %d", len(resOwner.Members))
	}

	// 2. Admin gets project members
	resAdmin, err := projSvc.GetProjectMembers(ctx, "ws-p1", "proj-1", "usr-a")
	if err != nil {
		t.Fatalf("expected Admin GetProjectMembers to succeed: %v", err)
	}
	if !resAdmin.CanManage {
		t.Errorf("expected Admin (who is project admin) canManage to be true")
	}

	// 3. Admin assigns project role to Member
	updated, err := projSvc.SetProjectMembers(ctx, "ws-p1", "proj-1", "usr-a", []domain.ProjectMemberAssignment{
		{UserID: "usr-m", HasAccess: true, Role: domain.ProjectRoleMember},
	})
	if err != nil {
		t.Fatalf("expected Admin SetProjectMembers to succeed: %v", err)
	}
	var memberItem *domain.ProjectMemberDetail
	for _, m := range updated {
		if m.UserID == "usr-m" {
			memberItem = m
			break
		}
	}
	if memberItem == nil || !memberItem.HasAccess || memberItem.ProjectRole != domain.ProjectRoleMember {
		t.Errorf("expected member to have access and role member")
	}

	// 4. Regular member gets project members -> canManage is false
	resMember, err := projSvc.GetProjectMembers(ctx, "ws-p1", "proj-1", "usr-m")
	if err != nil {
		t.Fatalf("expected Member GetProjectMembers to succeed: %v", err)
	}
	if resMember.CanManage {
		t.Errorf("expected Member canManage to be false")
	}

	// 5. Regular member tries to modify project members -> 403
	_, err = projSvc.SetProjectMembers(ctx, "ws-p1", "proj-1", "usr-m", []domain.ProjectMemberAssignment{
		{UserID: "usr-m", HasAccess: false},
	})
	if err == nil {
		t.Errorf("expected regular member SetProjectMembers to fail with forbidden")
	}
}
