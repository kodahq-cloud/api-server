package service_test

import (
	"context"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	platformdomain "github.com/kodahq-cloud/api-server/internal/platform/domain"
)

type mockUserRepository struct {
	usersByID    map[string]*platformdomain.User
	usersByEmail map[string]*platformdomain.User
}

func newMockUserRepository() *mockUserRepository {
	return &mockUserRepository{
		usersByID:    make(map[string]*platformdomain.User),
		usersByEmail: make(map[string]*platformdomain.User),
	}
}

func (m *mockUserRepository) Create(ctx context.Context, user *platformdomain.User) error {
	if _, exists := m.usersByEmail[user.Email]; exists {
		return platformdomain.ErrUserAlreadyExists
	}
	m.usersByEmail[user.Email] = user
	m.usersByID[user.ID] = user
	return nil
}

func (m *mockUserRepository) Update(ctx context.Context, user *platformdomain.User) error {
	m.usersByEmail[user.Email] = user
	m.usersByID[user.ID] = user
	return nil
}

func (m *mockUserRepository) FindByID(ctx context.Context, id string) (*platformdomain.User, error) {
	u, ok := m.usersByID[id]
	if !ok {
		return nil, platformdomain.ErrUserNotFound
	}
	return u, nil
}

func (m *mockUserRepository) FindByEmail(ctx context.Context, email string) (*platformdomain.User, error) {
	u, ok := m.usersByEmail[email]
	if !ok {
		return nil, platformdomain.ErrUserNotFound
	}
	return u, nil
}

func (m *mockUserRepository) List(ctx context.Context, limit, offset int) ([]*platformdomain.User, error) {
	result := make([]*platformdomain.User, 0, len(m.usersByID))
	for _, u := range m.usersByID {
		result = append(result, u)
	}
	return result, nil
}


type mockWorkspaceRepository struct {
	workspaces map[string]*domain.Workspace
	members    map[string]*domain.WorkspaceUser
}

func newMockWorkspaceRepository() *mockWorkspaceRepository {
	return &mockWorkspaceRepository{
		workspaces: make(map[string]*domain.Workspace),
		members:    make(map[string]*domain.WorkspaceUser),
	}
}

func (m *mockWorkspaceRepository) CreateWorkspace(ctx context.Context, ws *domain.Workspace) error {
	m.workspaces[ws.ID] = ws
	return nil
}

func (m *mockWorkspaceRepository) GetWorkspaceByID(ctx context.Context, id string) (*domain.Workspace, error) {
	ws, ok := m.workspaces[id]
	if !ok {
		return nil, platformdomain.ErrNotFound
	}
	return ws, nil
}

func (m *mockWorkspaceRepository) UpdateWorkspace(ctx context.Context, ws *domain.Workspace) error {
	m.workspaces[ws.ID] = ws
	return nil
}

func (m *mockWorkspaceRepository) CreateWorkspaceUser(ctx context.Context, member *domain.WorkspaceUser) error {
	key := member.WorkspaceID + ":" + member.UserID
	m.members[key] = member
	return nil
}

func (m *mockWorkspaceRepository) UpdateWorkspaceUser(ctx context.Context, member *domain.WorkspaceUser) error {
	key := member.WorkspaceID + ":" + member.UserID
	m.members[key] = member
	return nil
}

func (m *mockWorkspaceRepository) GetWorkspaceUser(ctx context.Context, workspaceID, userID string) (*domain.WorkspaceUser, error) {
	key := workspaceID + ":" + userID
	mem, ok := m.members[key]
	if !ok {
		return nil, platformdomain.ErrNotFound
	}
	return mem, nil
}

func (m *mockWorkspaceRepository) ListUserWorkspaces(ctx context.Context, userID string, lastSync *time.Time) ([]*domain.WorkspaceWithUser, error) {
	var list []*domain.WorkspaceWithUser
	for _, mem := range m.members {
		if mem.UserID == userID {
			ws := m.workspaces[mem.WorkspaceID]
			if ws != nil {
				if lastSync != nil && !lastSync.IsZero() {
					if !ws.UpdatedAt.After(*lastSync) && !mem.UpdatedAt.After(*lastSync) {
						continue
					}
				}
				list = append(list, &domain.WorkspaceWithUser{
					Workspace:    *ws,
					Role:         mem.Role,
					DEKEncrypted: mem.DEKEncrypted,
					MemberStatus: mem.Status,
				})
			}
		}
	}
	return list, nil
}

func (m *mockWorkspaceRepository) GetWorkspaceTeams(ctx context.Context, workspaceID string) ([]*domain.TeamMember, error) {
	var list []*domain.TeamMember
	for _, mem := range m.members {
		if mem.WorkspaceID == workspaceID && mem.Status != domain.WorkspaceStatusDeleted {
			projects := []string{}
			if mem.Role == domain.WorkspaceRoleOwner {
				projects = []string{"*"}
			}
			list = append(list, &domain.TeamMember{
				ID:       mem.ID,
				UserID:   mem.UserID,
				Name:     "User " + mem.UserID,
				Email:    mem.UserID + "@example.com",
				Role:     mem.Role,
				Status:   mem.Status,
				Projects: projects,
			})
		}
	}
	return list, nil
}

func (m *mockWorkspaceRepository) GetUserResourceAccess(ctx context.Context, workspaceID, targetUserID, resourceType string) ([]*domain.ResourceAccessItem, error) {
	return []*domain.ResourceAccessItem{}, nil
}

func (m *mockWorkspaceRepository) SetUserResourceAccess(ctx context.Context, workspaceID, targetUserID string, items []*domain.ResourceAccessItem) error {
	return nil
}

func (m *mockWorkspaceRepository) GetActiveWorkspaceUserCount(ctx context.Context, workspaceID string) (int, error) {
	count := 0
	for _, mem := range m.members {
		if mem.WorkspaceID == workspaceID && mem.Status == domain.WorkspaceStatusActive {
			count++
		}
	}
	return count, nil
}

func (m *mockWorkspaceRepository) DeleteWorkspaceUser(ctx context.Context, id string) error {
	for k, mem := range m.members {
		if mem.ID == id {
			delete(m.members, k)
			return nil
		}
	}
	return nil
}

func (m *mockWorkspaceRepository) GetWorkspaceUserByID(ctx context.Context, id string) (*domain.WorkspaceUser, error) {
	for _, mem := range m.members {
		if mem.ID == id {
			return mem, nil
		}
	}
	return nil, platformdomain.ErrNotFound
}

func (m *mockWorkspaceRepository) GetPendingInvitations(ctx context.Context, userID string) ([]*domain.WorkspaceInvitation, error) {
	var list []*domain.WorkspaceInvitation
	for _, mem := range m.members {
		if mem.UserID == userID && mem.Status == domain.WorkspaceStatusPending {
			wsName := "Workspace"
			if ws, ok := m.workspaces[mem.WorkspaceID]; ok {
				wsName = ws.Name
			}
			list = append(list, &domain.WorkspaceInvitation{
				ID:            mem.ID,
				WorkspaceID:   mem.WorkspaceID,
				WorkspaceName: wsName,
				InviterName:   "Admin",
				Role:          mem.Role,
				DEKEncrypted:  mem.DEKEncrypted,
				InviteKey:     mem.InviteKey,
				CreatedAt:     mem.CreatedAt,
			})
		}
	}
	return list, nil
}

func (m *mockWorkspaceRepository) HardDeleteExpiredWorkspaces(ctx context.Context, cutoff time.Time) (int64, error) {
	var count int64
	for id, ws := range m.workspaces {
		if ws.Status == domain.WorkspaceStatusDeleted && ws.DeletedAt != nil && ws.DeletedAt.Before(cutoff) {
			delete(m.workspaces, id)
			count++
		}
	}
	return count, nil
}

func (m *mockWorkspaceRepository) CountUserActiveWorkspaces(ctx context.Context, userID string) (int, error) {
	count := 0
	for _, member := range m.members {
		if member.UserID == userID && member.Status == domain.WorkspaceStatusActive {
			if ws, ok := m.workspaces[member.WorkspaceID]; ok && ws.Status != domain.WorkspaceStatusDeleted && ws.DeletedAt == nil {
				count++
			}
		}
	}
	return count, nil
}

func (m *mockWorkspaceRepository) ListTrashedWorkspaces(ctx context.Context, userID string, cutoff time.Time) ([]*domain.WorkspaceWithUser, error) {
	var list []*domain.WorkspaceWithUser
	for _, member := range m.members {
		if member.UserID == userID && member.Role == domain.WorkspaceRoleOwner && member.Status == domain.WorkspaceStatusActive {
			if ws, ok := m.workspaces[member.WorkspaceID]; ok && ws.Status == domain.WorkspaceStatusDeleted && ws.DeletedAt != nil && !ws.DeletedAt.Before(cutoff) {
				list = append(list, &domain.WorkspaceWithUser{
					Workspace:    *ws,
					Role:         member.Role,
					DEKEncrypted: member.DEKEncrypted,
					MemberStatus: member.Status,
				})
			}
		}
	}
	return list, nil
}

