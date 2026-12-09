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

	now := time.Now().UTC()
	future := now.Add(30 * 24 * time.Hour)
	pastEnd := now.Add(-24 * time.Hour)

	// Create active Pro owner, Free user, and expired Pro owner
	owner := &domain.User{ID: "usr-owner", Email: "owner@test.com", EmailVerified: true, Plan: domain.SubscriptionPlanPro, SubscriptionEndAt: &future}
	freeUser := &domain.User{ID: "usr-free", Email: "free@test.com", EmailVerified: true, Plan: domain.SubscriptionPlanFree}
	expiredOwner := &domain.User{ID: "usr-expired", Email: "exp@test.com", EmailVerified: true, Plan: domain.SubscriptionPlanPro, SubscriptionEndAt: &pastEnd}
	user1 := &domain.User{ID: "usr-1", Email: "u1@test.com", EmailVerified: true, Plan: domain.SubscriptionPlanPro, SubscriptionEndAt: &future}
	user2 := &domain.User{ID: "usr-2", Email: "u2@test.com", EmailVerified: true, Plan: domain.SubscriptionPlanPro, SubscriptionEndAt: &future}
	_ = userRepo.Create(ctx, owner)
	_ = userRepo.Create(ctx, freeUser)
	_ = userRepo.Create(ctx, expiredOwner)
	_ = userRepo.Create(ctx, user1)
	_ = userRepo.Create(ctx, user2)

	ws := &domain.Workspace{
		ID:        "ws-pro",
		Name:      "Pro WS",
		Type:      domain.WorkspaceTypePro,
		Seats:     1,
		Status:    domain.WorkspaceStatusActive,
		CreatedAt: now,
		UpdatedAt: now,
	}
	_ = wsRepo.CreateWorkspace(ctx, ws)
	_ = wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{
		ID:          "wu-owner",
		WorkspaceID: "ws-pro",
		UserID:      "usr-owner",
		Role:        domain.WorkspaceRoleOwner,
		Status:      domain.WorkspaceStatusActive,
	})

	// Active Pro owner can add unlimited members (no seat limit)
	if _, err := wsSvc.AddWorkspaceUser(ctx, "ws-pro", "usr-owner", "usr-1", domain.WorkspaceRoleMember, "enc-dek-1"); err != nil {
		t.Fatalf("expected adding member 1 to succeed, got %v", err)
	}
	if _, err := wsSvc.AddWorkspaceUser(ctx, "ws-pro", "usr-owner", "usr-2", domain.WorkspaceRoleMember, "enc-dek-2"); err != nil {
		t.Fatalf("expected adding member 2 to succeed with unlimited seats, got %v", err)
	}

	// Free user cannot create workspace on server
	if _, err := wsSvc.CreateWorkspace(ctx, "usr-free", "Blocked WS", 1); !errors.Is(err, domain.ErrProSubscriptionRequired) {
		t.Fatalf("expected ErrProSubscriptionRequired for free user, got %v", err)
	}

	// Expired Pro user is locked out
	_ = wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{
		ID:          "wu-exp-owner",
		WorkspaceID: "ws-pro",
		UserID:      "usr-expired",
		Role:        domain.WorkspaceRoleOwner,
		Status:      domain.WorkspaceStatusActive,
	})
	if _, err := wsSvc.AddWorkspaceUser(ctx, "ws-pro", "usr-expired", "usr-1", domain.WorkspaceRoleMember, "enc-dek-1"); !errors.Is(err, domain.ErrUserSubscriptionExpired) {
		t.Fatalf("expected ErrUserSubscriptionExpired for expired Pro user, got %v", err)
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
