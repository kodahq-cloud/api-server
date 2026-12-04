package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/security"
	"github.com/kodahq-cloud/api-server/internal/service"
)

func TestWorkspaceService_SeatLimitAndExpiry(t *testing.T) {
	ctx := context.Background()
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()

	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	// Create owner and target users
	owner := &domain.User{ID: "usr-owner", Email: "owner@test.com", EmailVerified: true}
	user1 := &domain.User{ID: "usr-1", Email: "u1@test.com", EmailVerified: true}
	user2 := &domain.User{ID: "usr-2", Email: "u2@test.com", EmailVerified: true}
	_ = userRepo.Create(ctx, owner)
	_ = userRepo.Create(ctx, user1)
	_ = userRepo.Create(ctx, user2)

	// Create a free workspace with seats = 2
	now := time.Now().UTC()
	ws := &domain.Workspace{
		ID:        "ws-free",
		Name:      "Free WS",
		Type:      domain.WorkspaceTypeFree,
		Seats:     2,
		Status:    domain.WorkspaceStatusActive,
		CreatedAt: now,
		UpdatedAt: now,
	}
	_ = wsRepo.CreateWorkspace(ctx, ws)
	// Owner takes 1 seat
	_ = wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{
		ID:          "wu-owner",
		WorkspaceID: "ws-free",
		UserID:      "usr-owner",
		Role:        domain.WorkspaceRoleOwner,
		Status:      domain.WorkspaceStatusActive,
	})

	// Add 1st member -> active seats = 2 (Allowed)
	_, err := wsSvc.AddWorkspaceUser(ctx, "ws-free", "usr-owner", "usr-1", domain.WorkspaceRoleMember, "enc-dek-1")
	if err != nil {
		t.Fatalf("expected adding 2nd member to succeed within 2 seats, got %v", err)
	}

	// Add 2nd member -> active seats would become 3 (Exceeds limit of 2 -> Should error ErrSeatsLimitReached)
	_, err = wsSvc.AddWorkspaceUser(ctx, "ws-free", "usr-owner", "usr-2", domain.WorkspaceRoleMember, "enc-dek-2")
	if !errors.Is(err, domain.ErrSeatsLimitReached) {
		t.Fatalf("expected ErrSeatsLimitReached when adding beyond seats limit, got %v", err)
	}

	// Test Expired workspace
	past := now.AddDate(0, -1, 0)
	pastEnd := now.AddDate(0, 0, -1)
	expiredWS := &domain.Workspace{
		ID:                 "ws-expired",
		Name:               "Expired WS",
		Type:               domain.WorkspaceTypePro,
		Seats:              10,
		CurrentPeriodStart: &past,
		SubscriptionEndAt:  &pastEnd,
		Status:             domain.WorkspaceStatusActive,
		CreatedAt:          past,
		UpdatedAt:          past,
	}
	_ = wsRepo.CreateWorkspace(ctx, expiredWS)
	_ = wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{
		ID:          "wu-exp-owner",
		WorkspaceID: "ws-expired",
		UserID:      "usr-owner",
		Role:        domain.WorkspaceRoleOwner,
		Status:      domain.WorkspaceStatusActive,
	})

	_, err = wsSvc.AddWorkspaceUser(ctx, "ws-expired", "usr-owner", "usr-1", domain.WorkspaceRoleMember, "enc-dek-1")
	if !errors.Is(err, domain.ErrWorkspaceExpired) {
		t.Fatalf("expected ErrWorkspaceExpired on expired workspace, got %v", err)
	}
}

func TestAuthService_RegistrationWorkspaceFreeSeatsConfig(t *testing.T) {
	ctx := context.Background()
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	cacheStore := newMockCacheStore()
	emailSender := &mockEmailSender{sentOTPs: make(map[string]string)}

	cfg := &config.Config{
		TokenSymmetricKey:  "12345678901234567890123456789012",
		FreeWorkspaceSeats: 4,
	}
	pasetoMaker, _ := security.NewPasetoMaker(cfg)

	authSvc := service.NewAuthService(userRepo, newMockSessionRepository(), wsRepo, pasetoMaker, cacheStore, emailSender, cfg)

	resp, err := authSvc.Register(ctx, domain.RegisterRequest{
		Email:    "newuser@example.com",
		Password: "Password123!",
		Name:     "New User",
	})
	if err != nil {
		t.Fatalf("expected register to succeed, got %v", err)
	}

	// Find the created workspace for new user
	workspaces, err := wsRepo.ListUserWorkspaces(ctx, resp.ID, nil)
	if err != nil || len(workspaces) == 0 {
		t.Fatalf("expected default workspace to be created on register")
	}

	ws := workspaces[0].Workspace
	if ws.Type != domain.WorkspaceTypeFree {
		t.Errorf("expected workspace type free, got %s", ws.Type)
	}
	if ws.Seats != 4 {
		t.Errorf("expected seats to be 4 from config, got %d", ws.Seats)
	}
	if ws.SubscriptionEndAt != nil {
		t.Errorf("expected subscription_end_at to be nil for free workspace, got %v", ws.SubscriptionEndAt)
	}
}
