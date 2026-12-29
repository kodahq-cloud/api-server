package ports

import (
	"context"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
)

type WorkspaceRepository interface {
	CreateWorkspace(ctx context.Context, ws *domain.Workspace) error
	GetWorkspaceByID(ctx context.Context, id string) (*domain.Workspace, error)
	UpdateWorkspace(ctx context.Context, ws *domain.Workspace) error
	CreateWorkspaceUser(ctx context.Context, member *domain.WorkspaceUser) error
	UpdateWorkspaceUser(ctx context.Context, member *domain.WorkspaceUser) error
	DeleteWorkspaceUser(ctx context.Context, id string) error
	GetWorkspaceUser(ctx context.Context, workspaceID, userID string) (*domain.WorkspaceUser, error)
	GetWorkspaceUserByID(ctx context.Context, id string) (*domain.WorkspaceUser, error)
	ListUserWorkspaces(ctx context.Context, userID string, lastSync *time.Time) ([]*domain.WorkspaceWithUser, error)
	GetWorkspaceTeams(ctx context.Context, workspaceID string) ([]*domain.TeamMember, error)
	GetActiveWorkspaceUserCount(ctx context.Context, workspaceID string) (int, error)
	GetPendingInvitations(ctx context.Context, userID string) ([]*domain.WorkspaceInvitation, error)
	HardDeleteExpiredWorkspaces(ctx context.Context, cutoff time.Time) (int64, error)
	CountUserActiveWorkspaces(ctx context.Context, userID string) (int, error)
	ListTrashedWorkspaces(ctx context.Context, userID string, cutoff time.Time) ([]*domain.WorkspaceWithUser, error)
	GetUserResourceAccess(ctx context.Context, workspaceID, targetUserID, resourceType string) ([]*domain.ResourceAccessItem, error)
	SetUserResourceAccess(ctx context.Context, workspaceID, targetUserID string, items []*domain.ResourceAccessItem) error
}

type WorkspaceService interface {
	CreateWorkspace(ctx context.Context, userID, name string, seats int) (*domain.Workspace, error)
	CreateWorkspaceWithDEK(ctx context.Context, userID, name, dekEncrypted string, seats int, isDefault ...bool) (*domain.Workspace, error)
	GetWorkspaceByID(ctx context.Context, workspaceID, userID string) (*domain.Workspace, error)
	UpdateWorkspace(ctx context.Context, workspaceID, userID, name string) (*domain.Workspace, error)
	DeleteWorkspace(ctx context.Context, workspaceID, userID, password string) error
	LeaveWorkspace(ctx context.Context, workspaceID, userID, password string) error
	DowngradeWorkspace(ctx context.Context, workspaceID, userID string) (*domain.Workspace, error)
	UpgradeWorkspace(ctx context.Context, workspaceID, userID string, seats int) (*domain.Workspace, error)
	RemoveWorkspaceUser(ctx context.Context, workspaceID, currentUserID, targetUserID string) error
	ListUserWorkspaces(ctx context.Context, userID string, lastSync *time.Time) ([]*domain.WorkspaceWithUser, error)
	AddWorkspaceUser(ctx context.Context, workspaceID, currentUserID, targetUserID string, role domain.WorkspaceRole, dekEncrypted string) (*domain.WorkspaceUser, error)
	InviteMemberByEmail(ctx context.Context, workspaceID, currentUserID, name, email string, role domain.WorkspaceRole, projects []string, dekEncrypted, inviteKey string) (*domain.TeamMember, error)
	ResendInvitation(ctx context.Context, workspaceID, currentUserID, targetUserID string) (int64, error)
	RevokeInvitation(ctx context.Context, workspaceID, currentUserID, targetUserID string) error
	ListUserInvitations(ctx context.Context, userID string) ([]*domain.WorkspaceInvitation, error)
	AcceptInvitation(ctx context.Context, invitationID, userID, dekEncrypted string) (*domain.Workspace, error)
	RejectInvitation(ctx context.Context, invitationID, userID string) error
	GetTeams(ctx context.Context, workspaceID, userID string) (*domain.WorkspaceTeamsResponse, error)
	HardDeleteExpiredWorkspaces(ctx context.Context) (int64, error)
	ListTrashedWorkspaces(ctx context.Context, userID string) ([]*domain.WorkspaceWithUser, error)
	RestoreWorkspace(ctx context.Context, workspaceID, userID string) (*domain.WorkspaceWithUser, error)
	GetUserResourceAccess(ctx context.Context, workspaceID, currentUserID, targetUserID, resourceType string) (*domain.UserResourceAccessResult, error)
	SetUserResourceAccess(ctx context.Context, workspaceID, currentUserID, targetUserID string, items []*domain.ResourceAccessItem) ([]*domain.ResourceAccessItem, error)
}
