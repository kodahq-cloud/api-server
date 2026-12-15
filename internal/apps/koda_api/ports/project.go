package ports

import (
	"context"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
)

type ProjectRepository interface {
	CreateProject(ctx context.Context, project *domain.Project) error
	GetProjectByID(ctx context.Context, id string) (*domain.Project, error)
	UpdateProject(ctx context.Context, project *domain.Project) error
	DeleteProject(ctx context.Context, id string) error
	CreateProjectUser(ctx context.Context, pu *domain.ProjectUser) error
	GetProjectUser(ctx context.Context, projectID, userID string) (*domain.ProjectUser, error)
	ListProjectsForUserInWorkspace(ctx context.Context, workspaceID, userID string, isWorkspaceOwnerOrAdmin bool, lastSync *time.Time) ([]*domain.ProjectWithRole, error)
	ListWorkspaceProjects(ctx context.Context, workspaceID string) ([]*domain.Project, error)
	ListUserProjectUsersInWorkspace(ctx context.Context, workspaceID, userID string) ([]*domain.ProjectUser, error)
	ListProjectUsers(ctx context.Context, projectID string) ([]*domain.ProjectUser, error)
	UpsertProjectUser(ctx context.Context, pu *domain.ProjectUser) error
	DeleteProjectUser(ctx context.Context, projectID, userID string) error
	GetEnvironmentsByProject(ctx context.Context, projectID string) ([]*domain.Environment, error)
	GetEnvironmentByID(ctx context.Context, id string) (*domain.Environment, error)
	UpsertEnvironment(ctx context.Context, env *domain.Environment) error
	DeleteEnvironment(ctx context.Context, projectID, id string) error
	SyncEnvironments(ctx context.Context, projectID string, envs []*domain.Environment) error
	GetFoldersByProject(ctx context.Context, projectID string) ([]*domain.Folder, error)
	GetFolderByID(ctx context.Context, id string) (*domain.Folder, error)
	UpsertFolder(ctx context.Context, folder *domain.Folder) error
	DeleteFolder(ctx context.Context, projectID, id string) error
	SyncFolders(ctx context.Context, projectID string, folders []*domain.Folder) error
	GetRequestsByProject(ctx context.Context, projectID string) ([]*domain.Request, error)
	GetRequestByID(ctx context.Context, id string) (*domain.Request, error)
	UpsertRequest(ctx context.Context, req *domain.Request) error
	DeleteRequest(ctx context.Context, projectID, id string) error
	SyncRequests(ctx context.Context, projectID string, requests []*domain.Request) error
	GetTestSuitesByProject(ctx context.Context, projectID string) ([]*domain.TestSuite, error)
	GetTestSuiteByID(ctx context.Context, id string) (*domain.TestSuite, error)
	UpsertTestSuite(ctx context.Context, suite *domain.TestSuite) error
	DeleteTestSuite(ctx context.Context, projectID, id string) error
	SyncTestSuites(ctx context.Context, projectID string, suites []*domain.TestSuite) error
}

type ProjectService interface {
	PullProjects(ctx context.Context, workspaceID, userID string, lastSync *time.Time) ([]*domain.ProjectWithRole, error)
	CreateProject(ctx context.Context, workspaceID, userID, name, description string) (*domain.Project, error)
	UpdateProject(ctx context.Context, projectID, userID, name, description string) (*domain.Project, error)
	DeleteProject(ctx context.Context, projectID, userID string) error
	GetUserProjectAccess(ctx context.Context, workspaceID, currentUserID, targetUserID string) (*domain.UserProjectAccessResult, error)
	SetUserProjectAccess(ctx context.Context, workspaceID, currentUserID, targetUserID string, assignments []domain.ProjectAccessAssignment) ([]*domain.MemberProjectAccess, error)
	GetProjectMembers(ctx context.Context, workspaceID, projectID, currentUserID string) (*domain.ProjectMembersResult, error)
	SetProjectMembers(ctx context.Context, workspaceID, projectID, currentUserID string, assignments []domain.ProjectMemberAssignment) ([]*domain.ProjectMemberDetail, error)
	GetProjectWorkspaceID(ctx context.Context, projectID, userID string) (string, error)
	PullEnvironments(ctx context.Context, projectID, userID string) ([]*domain.Environment, error)
	UpsertEnvironment(ctx context.Context, projectID, userID string, env *domain.Environment) (*domain.Environment, error)
	DeleteEnvironment(ctx context.Context, projectID, envID, userID string) error
	SyncEnvironments(ctx context.Context, projectID, userID string, envs []*domain.Environment) ([]*domain.Environment, error)
	PullFolders(ctx context.Context, projectID, userID string) ([]*domain.Folder, error)
	UpsertFolder(ctx context.Context, projectID, userID string, folder *domain.Folder) (*domain.Folder, error)
	DeleteFolder(ctx context.Context, projectID, folderID, userID string) error
	SyncFolders(ctx context.Context, projectID, userID string, folders []*domain.Folder) ([]*domain.Folder, error)
	PullRequests(ctx context.Context, projectID, userID string) ([]*domain.Request, error)
	UpsertRequest(ctx context.Context, projectID, userID string, req *domain.Request) (*domain.Request, error)
	DeleteRequest(ctx context.Context, projectID, requestID, userID string) error
	SyncRequests(ctx context.Context, projectID, userID string, requests []*domain.Request) ([]*domain.Request, error)
	PullTestSuites(ctx context.Context, projectID, userID string) ([]*domain.TestSuite, error)
	UpsertTestSuite(ctx context.Context, projectID, userID string, suite *domain.TestSuite) (*domain.TestSuite, error)
	DeleteTestSuite(ctx context.Context, projectID, testSuiteID, userID string) error
	SyncTestSuites(ctx context.Context, projectID, userID string, suites []*domain.TestSuite) ([]*domain.TestSuite, error)
}



