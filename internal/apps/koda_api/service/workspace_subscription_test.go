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

func TestWorkspaceService_SeatLimitAndExpiry(t *testing.T) {
	ctx := context.Background()
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()

	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	now := time.Now().UTC()
	future := now.Add(30 * 24 * time.Hour)
	pastEnd := now.Add(-24 * time.Hour)

	// Create active Pro owner, Free user, and expired Pro owner
	owner := &platformdomain.User{ID: "usr-owner", Email: "owner@test.com", EmailVerified: true, Plan: platformdomain.SubscriptionPlanPro, SubscriptionEndAt: &future}
	freeUser := &platformdomain.User{ID: "usr-free", Email: "free@test.com", EmailVerified: true, Plan: platformdomain.SubscriptionPlanFree}
	expiredOwner := &platformdomain.User{ID: "usr-expired", Email: "exp@test.com", EmailVerified: true, Plan: platformdomain.SubscriptionPlanPro, SubscriptionEndAt: &pastEnd}
	user1 := &platformdomain.User{ID: "usr-1", Email: "u1@test.com", EmailVerified: true, Plan: platformdomain.SubscriptionPlanPro, SubscriptionEndAt: &future}
	user2 := &platformdomain.User{ID: "usr-2", Email: "u2@test.com", EmailVerified: true, Plan: platformdomain.SubscriptionPlanPro, SubscriptionEndAt: &future}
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
	if _, err := wsSvc.CreateWorkspace(ctx, "usr-free", "Blocked WS", 1); !errors.Is(err, platformdomain.ErrProSubscriptionRequired) {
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
	if _, err := wsSvc.AddWorkspaceUser(ctx, "ws-pro", "usr-expired", "usr-1", domain.WorkspaceRoleMember, "enc-dek-1"); !errors.Is(err, platformdomain.ErrUserSubscriptionExpired) {
		t.Fatalf("expected ErrUserSubscriptionExpired for expired Pro user, got %v", err)
	}
}

