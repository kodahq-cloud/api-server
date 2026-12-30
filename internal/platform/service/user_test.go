package service_test

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/platform/service"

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
	otps                  map[string]string
	cooldowns             map[string]time.Time
	attempts              map[string]int
	lockouts              map[string]time.Time
	refreshTokens         map[string]string
	adminTokensValidAfter map[string]time.Time
}

func newMockCacheStore() *mockCacheStore {
	return &mockCacheStore{
		otps:                  make(map[string]string),
		cooldowns:             make(map[string]time.Time),
		attempts:              make(map[string]int),
		lockouts:              make(map[string]time.Time),
		refreshTokens:         make(map[string]string),
		adminTokensValidAfter: make(map[string]time.Time),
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

func (m *mockCacheStore) SetAdminTokensValidAfter(ctx context.Context, adminID string, validAfter time.Time, expiration time.Duration) error {
	m.adminTokensValidAfter[adminID] = validAfter
	return nil
}

func (m *mockCacheStore) GetAdminTokensValidAfter(ctx context.Context, adminID string) (*time.Time, error) {
	t, ok := m.adminTokensValidAfter[adminID]
	if !ok {
		return nil, nil
	}
	cp := t
	return &cp, nil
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
