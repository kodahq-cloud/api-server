package service_test

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/service"

	"github.com/google/uuid"
)

type mockUserRepository struct {
	usersByID    map[string]*domain.User
	usersByEmail map[string]*domain.User
}

func newMockUserRepository() *mockUserRepository {
	return &mockUserRepository{
		usersByID:    make(map[string]*domain.User),
		usersByEmail: make(map[string]*domain.User),
	}
}

func (m *mockUserRepository) Create(ctx context.Context, user *domain.User) error {
	if _, exists := m.usersByEmail[user.Email]; exists {
		return domain.ErrUserAlreadyExists
	}
	m.usersByEmail[user.Email] = user
	m.usersByID[user.ID] = user
	return nil
}

func (m *mockUserRepository) Update(ctx context.Context, user *domain.User) error {
	m.usersByEmail[user.Email] = user
	m.usersByID[user.ID] = user
	return nil
}

func (m *mockUserRepository) FindByID(ctx context.Context, id string) (*domain.User, error) {
	u, ok := m.usersByID[id]
	if !ok {
		return nil, domain.ErrUserNotFound
	}
	return u, nil
}

func (m *mockUserRepository) FindByEmail(ctx context.Context, email string) (*domain.User, error) {
	u, ok := m.usersByEmail[email]
	if !ok {
		return nil, domain.ErrUserNotFound
	}
	return u, nil
}

func (m *mockUserRepository) List(ctx context.Context, limit, offset int) ([]*domain.User, error) {
	result := make([]*domain.User, 0, len(m.usersByID))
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
		return nil, domain.ErrNotFound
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
		return nil, domain.ErrNotFound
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
	return nil, domain.ErrNotFound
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

type mockEmailSender struct {
	sentOTPs map[string]string
}

func newMockEmailSender() *mockEmailSender {
	return &mockEmailSender{
		sentOTPs: make(map[string]string),
	}
}

func (m *mockEmailSender) SendOTPEmail(toEmail, otpCode string) error {
	m.sentOTPs[toEmail] = otpCode
	return nil
}

func (m *mockEmailSender) SendBanNotificationEmail(toEmail, userName, reason string, bannedUntil *time.Time) error {
	return nil
}

type mockCacheStore struct {
	otps      map[string]string
	cooldowns map[string]time.Time
	attempts  map[string]int
	lockouts  map[string]time.Time
	refreshTokens map[string]string
}

func newMockCacheStore() *mockCacheStore {
	return &mockCacheStore{
		otps:          make(map[string]string),
		cooldowns:     make(map[string]time.Time),
		attempts:      make(map[string]int),
		lockouts:      make(map[string]time.Time),
		refreshTokens: make(map[string]string),
	}
}

func (m *mockCacheStore) SetOTP(ctx context.Context, email, encryptedOTP string, expiration time.Duration) error {
	m.otps[email] = encryptedOTP
	return nil
}

func (m *mockCacheStore) GetOTP(ctx context.Context, email string) (string, error) {
	return m.otps[email], nil
}

func (m *mockCacheStore) DeleteOTP(ctx context.Context, email string) error {
	delete(m.otps, email)
	return nil
}

func (m *mockCacheStore) SetOTPCooldown(ctx context.Context, email string, expiration time.Duration) error {
	m.cooldowns[email] = time.Now().Add(expiration)
	return nil
}

func (m *mockCacheStore) GetOTPCooldown(ctx context.Context, email string) (time.Duration, error) {
	until, ok := m.cooldowns[email]
	if !ok || time.Now().After(until) {
		return 0, nil
	}
	return time.Until(until), nil
}

func (m *mockCacheStore) IncrementFailedLoginAttempts(ctx context.Context, email string, window time.Duration) (int, error) {
	m.attempts[email]++
	return m.attempts[email], nil
}

func (m *mockCacheStore) ResetFailedLoginAttempts(ctx context.Context, email string) error {
	delete(m.attempts, email)
	return nil
}

func (m *mockCacheStore) SetLoginLockout(ctx context.Context, email string, unlockAt time.Time, expiration time.Duration) error {
	m.lockouts[email] = unlockAt
	return nil
}

func (m *mockCacheStore) GetLoginLockout(ctx context.Context, email string) (*time.Time, error) {
	unlockAt, ok := m.lockouts[email]
	if !ok || time.Now().After(unlockAt) {
		return nil, nil
	}
	return &unlockAt, nil
}

func (m *mockCacheStore) SetRefreshToken(ctx context.Context, tokenID, userID string, expiration time.Duration) error {
	m.refreshTokens[tokenID] = userID
	return nil
}

func (m *mockCacheStore) GetRefreshToken(ctx context.Context, tokenID string) (string, error) {
	return m.refreshTokens[tokenID], nil
}

func (m *mockCacheStore) DeleteRefreshToken(ctx context.Context, tokenID string) error {
	delete(m.refreshTokens, tokenID)
	return nil
}

func testConfig() *config.Config {
	return &config.Config{
		TokenSymmetricKey:    "12345678901234567890123456789012",
		TokenDuration:        24 * time.Hour,
		RefreshTokenDuration: 48 * time.Hour,
		OTPEncryptionKey:     "12345678901234567890123456789012",
		OTPExpiration:        10 * time.Minute,
		OTPCooldown:          3 * time.Minute,
		MaxLoginAttempts:     3,
		LoginLockoutDuration: 5 * time.Minute,
	}
}

func TestUserService_GetUserByID_Success(t *testing.T) {
	repo := newMockUserRepository()
	svc := service.NewUserService(repo)

	_ = repo.Create(context.Background(), &domain.User{
		ID:    "usr-1",
		Name:  "Test User",
		Email: "test@example.com",
	})

	resp, err := svc.GetUserByID(context.Background(), "usr-1")
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	if resp.ID != "usr-1" || resp.Name != "Test User" {
		t.Errorf("unexpected user response: %+v", resp)
	}
}

func TestUserService_GetUserByID_NotFound(t *testing.T) {
	repo := newMockUserRepository()
	svc := service.NewUserService(repo)

	_, err := svc.GetUserByID(context.Background(), "non-existent")
	if !errors.Is(err, domain.ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound, got: %v", err)
	}
}

func TestUserService_ListUsers(t *testing.T) {
	repo := newMockUserRepository()
	svc := service.NewUserService(repo)

	_ = repo.Create(context.Background(), &domain.User{ID: "1", Name: "User 1", Email: "u1@example.com"})
	_ = repo.Create(context.Background(), &domain.User{ID: "2", Name: "User 2", Email: "u2@example.com"})

	resp, err := svc.ListUsers(context.Background(), 1, 10)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	if len(resp) != 2 {
		t.Fatalf("expected 2 users, got %d", len(resp))
	}

	// Test boundary default fallback (page < 1 and limit > 100)
	respDefault, err := svc.ListUsers(context.Background(), -1, 500)
	if err != nil {
		t.Fatalf("expected default pagination to succeed: %v", err)
	}
	if len(respDefault) != 2 {
		t.Fatalf("expected 2 users with default pagination, got %d", len(respDefault))
	}
}

func TestUserService_GetUserByID_InvalidInput(t *testing.T) {
	repo := newMockUserRepository()
	svc := service.NewUserService(repo)

	_, err := svc.GetUserByID(context.Background(), "   ")
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}
}

type errUserRepository struct {
	mockUserRepository
}

func (e *errUserRepository) FindByID(ctx context.Context, id string) (*domain.User, error) {
	return nil, errors.New("db connection failure")
}

func (e *errUserRepository) List(ctx context.Context, limit, offset int) ([]*domain.User, error) {
	return nil, errors.New("db list failure")
}

func TestUserService_DatabaseErrors(t *testing.T) {
	svc := service.NewUserService(&errUserRepository{})
	_, err := svc.GetUserByID(context.Background(), "usr-1")
	if err == nil {
		t.Error("expected error from FindByID")
	}

	_, err = svc.ListUsers(context.Background(), 1, 10)
	if err == nil {
		t.Error("expected error from ListUsers")
	}
}

type mockSessionRepository struct {
	sessionsByID map[string]*domain.UserSession
}

func newMockSessionRepository() *mockSessionRepository {
	return &mockSessionRepository{
		sessionsByID: make(map[string]*domain.UserSession),
	}
}

func (m *mockSessionRepository) Create(ctx context.Context, session *domain.UserSession) error {
	if session.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		session.ID = id.String()
	}
	m.sessionsByID[session.ID] = session
	return nil
}

func (m *mockSessionRepository) ListByUserID(ctx context.Context, userID string) ([]*domain.UserSession, error) {
	var res []*domain.UserSession
	for _, s := range m.sessionsByID {
		if s.UserID == userID {
			res = append(res, s)
		}
	}
	sort.Slice(res, func(i, j int) bool {
		return res[i].LastActiveAt.After(res[j].LastActiveAt)
	})
	return res, nil
}

func (m *mockSessionRepository) FindByID(ctx context.Context, id string) (*domain.UserSession, error) {
	s, ok := m.sessionsByID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return s, nil
}

func (m *mockSessionRepository) FindByTokenID(ctx context.Context, tokenID string) (*domain.UserSession, error) {
	for _, s := range m.sessionsByID {
		if s.TokenID == tokenID {
			return s, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (m *mockSessionRepository) UpdateLastActive(ctx context.Context, tokenID string) error {
	for _, s := range m.sessionsByID {
		if s.TokenID == tokenID {
			s.LastActiveAt = time.Now().UTC()
			return nil
		}
	}
	return nil
}

func (m *mockSessionRepository) UpdateTokenID(ctx context.Context, oldTokenID, newTokenID string) error {
	for _, s := range m.sessionsByID {
		if s.TokenID == oldTokenID {
			s.TokenID = newTokenID
			s.LastActiveAt = time.Now().UTC()
			return nil
		}
	}
	return nil
}

func (m *mockSessionRepository) DeleteByID(ctx context.Context, id, userID string) (*domain.UserSession, error) {
	s, ok := m.sessionsByID[id]
	if !ok || s.UserID != userID {
		return nil, domain.ErrNotFound
	}
	delete(m.sessionsByID, id)
	return s, nil
}

func (m *mockSessionRepository) DeleteByTokenID(ctx context.Context, tokenID string) error {
	for id, s := range m.sessionsByID {
		if s.TokenID == tokenID {
			delete(m.sessionsByID, id)
			return nil
		}
	}
	return nil
}

func (m *mockSessionRepository) DeleteAllExcept(ctx context.Context, userID, currentTokenID string) ([]*domain.UserSession, error) {
	var deleted []*domain.UserSession
	for id, s := range m.sessionsByID {
		if s.UserID == userID && s.TokenID != currentTokenID {
			deleted = append(deleted, s)
			delete(m.sessionsByID, id)
		}
	}
	return deleted, nil
}

func (m *mockSessionRepository) EnforceMaxSessions(ctx context.Context, userID string, maxSessions int) ([]*domain.UserSession, error) {
	var userSessions []*domain.UserSession
	for _, s := range m.sessionsByID {
		if s.UserID == userID {
			userSessions = append(userSessions, s)
		}
	}
	sort.Slice(userSessions, func(i, j int) bool {
		return userSessions[i].LastActiveAt.After(userSessions[j].LastActiveAt)
	})
	if len(userSessions) <= maxSessions {
		return nil, nil
	}
	evicted := userSessions[maxSessions:]
	for _, ev := range evicted {
		delete(m.sessionsByID, ev.ID)
	}
	return evicted, nil
}
