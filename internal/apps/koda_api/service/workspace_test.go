package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	platformdomain "github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/security"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/service"
)

func TestWorkspaceService_CreateWorkspace_Success(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	pubPEM, privPEM, _ := security.GenerateRSAKeyPair()

	_ = userRepo.Create(context.Background(), &platformdomain.User{
		ID:        "usr-10",
		Name:      "Alice",
		Email:     "alice@example.com",
		PublicKey: pubPEM,
		Plan:      platformdomain.SubscriptionPlanPro,
	})

	ws, err := wsSvc.CreateWorkspace(context.Background(), "usr-10", "Alice's Workspace", 5)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	if ws.Name == "" {
		t.Error("expected non-empty workspace name")
	}
	if ws.Status != domain.WorkspaceStatusActive {
		t.Errorf("expected workspace status 'active', got '%s'", ws.Status)
	}

	// Verify member owner
	member, err := wsRepo.GetWorkspaceUser(context.Background(), ws.ID, "usr-10")
	if err != nil {
		t.Fatalf("expected workspace user owner to exist: %v", err)
	}
	if member.Role != domain.WorkspaceRoleOwner {
		t.Errorf("expected role 'owner', got '%s'", member.Role)
	}

	// Verify DEK decryption and workspace name decryption
	dekBytes, err := security.DecryptWithPrivateKey(member.DEKEncrypted, privPEM)
	if err != nil {
		t.Fatalf("failed to decrypt DEK: %v", err)
	}
	decryptedName, err := security.DecryptAES(ws.Name, string(dekBytes))
	if err != nil || decryptedName != "Alice's Workspace" {
		t.Errorf("expected decrypted name 'Alice's Workspace', got '%s' (err: %v)", decryptedName, err)
	}
	if member.DEKEncrypted == "" {
		t.Error("expected non-empty encrypted DEK")
	}
}

func TestWorkspaceService_CreateWorkspace_MaxFreeWorkspaceExceeded(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	_ = userRepo.Create(context.Background(), &platformdomain.User{
		ID:        "usr-free-1",
		Email:     "free@example.com",
		Name:      "Free User",
		PublicKey: "",
		Plan:      platformdomain.SubscriptionPlanPro,
	})

	// 1. Create first Free workspace (seats = 2) -> Should succeed
	ws1, err := wsSvc.CreateWorkspace(context.Background(), "usr-free-1", "Free WS 1", 2)
	if err != nil {
		t.Fatalf("expected first free workspace to succeed, got: %v", err)
	}
	if ws1.Type != domain.WorkspaceTypePro {
		t.Fatalf("expected workspace type pro, got: %s", ws1.Type)
	}

	// 2. Second workspace -> Should succeed (no limit)
	if _, err = wsSvc.CreateWorkspace(context.Background(), "usr-free-1", "Free WS 2", 2); err != nil {
		t.Fatalf("expected second workspace to succeed, got: %v", err)
	}

	// 3. Third workspace via CreateWorkspaceWithDEK -> Should succeed
	if _, err = wsSvc.CreateWorkspaceWithDEK(context.Background(), "usr-free-1", "Free WS 3", "", 2); err != nil {
		t.Fatalf("expected third workspace via CreateWorkspaceWithDEK to succeed, got: %v", err)
	}

	// 4. Create Pro workspace (seats = 5) -> Should succeed
	wsPro, err := wsSvc.CreateWorkspace(context.Background(), "usr-free-1", "Pro WS", 5)
	if err != nil {
		t.Fatalf("expected pro workspace creation to succeed even if user has free workspace, got: %v", err)
	}
	if wsPro.Type != domain.WorkspaceTypePro {
		t.Fatalf("expected workspace type pro, got: %s", wsPro.Type)
	}
}

func TestWorkspaceService_CreateWorkspace_InvalidInput(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	_, err := wsSvc.CreateWorkspace(context.Background(), "", "Workspace", 5)
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}

	_, err = wsSvc.CreateWorkspace(context.Background(), "usr-1", "", 5)
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}
}

func TestWorkspaceService_CreateWorkspace_UserNotFound(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	_, err := wsSvc.CreateWorkspace(context.Background(), "non-existent", "Workspace", 5)
	if !errors.Is(err, domain.ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound, got %v", err)
	}
}

func TestWorkspaceService_GetWorkspaceByID_Success(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{
		ID:     "ws-100",
		Name:   "Dev Team Workspace",
		Status: domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		ID:          "wm-1",
		WorkspaceID: "ws-100",
		UserID:      "usr-1",
		Role:        domain.WorkspaceRoleOwner,
		Status:      domain.WorkspaceStatusActive,
	})

	ws, err := wsSvc.GetWorkspaceByID(context.Background(), "ws-100", "usr-1")
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if ws.Name != "Dev Team Workspace" {
		t.Errorf("expected workspace name 'Dev Team Workspace', got '%s'", ws.Name)
	}
}

func TestWorkspaceService_GetWorkspaceByID_UnauthorizedIfNotMember(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{
		ID:     "ws-100",
		Name:   "Secret Workspace",
		Status: domain.WorkspaceStatusActive,
	})

	_, err := wsSvc.GetWorkspaceByID(context.Background(), "ws-100", "intruder-user")
	if !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("expected ErrUnauthorized, got: %v", err)
	}
}

func TestWorkspaceService_ListUserWorkspaces(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{
		ID:     "ws-1",
		Name:   "Workspace 1",
		Status: domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{
		ID:     "ws-2",
		Name:   "Workspace 2",
		Status: domain.WorkspaceStatusActive,
	})

	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		WorkspaceID:  "ws-1",
		UserID:       "usr-55",
		Role:         domain.WorkspaceRoleOwner,
		DEKEncrypted: "dek-1",
		Status:       domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		WorkspaceID:  "ws-2",
		UserID:       "usr-55",
		Role:         domain.WorkspaceRoleMember,
		DEKEncrypted: "dek-2",
		Status:       domain.WorkspaceStatusActive,
	})

	list, err := wsSvc.ListUserWorkspaces(context.Background(), "usr-55", nil)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	if len(list) != 2 {
		t.Fatalf("expected 2 workspaces, got %d", len(list))
	}

	// Test with future lastSync -> should return 0
	future := time.Now().UTC().Add(1 * time.Hour)
	deltaList, err := wsSvc.ListUserWorkspaces(context.Background(), "usr-55", &future)
	if err != nil || len(deltaList) != 0 {
		t.Errorf("expected 0 delta workspaces with future timestamp, got %d (err: %v)", len(deltaList), err)
	}
}

func TestWorkspaceService_AddWorkspaceUser_Success(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	_ = userRepo.Create(context.Background(), &platformdomain.User{ID: "owner-1", Name: "Owner", Email: "owner@example.com", Plan: platformdomain.SubscriptionPlanPro})
	_ = userRepo.Create(context.Background(), &platformdomain.User{ID: "member-2", Name: "Member", Email: "member@example.com", Plan: platformdomain.SubscriptionPlanPro})

	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{
		ID:     "ws-alpha",
		Name:   "Alpha Workspace",
		Seats:  5,
		Status: domain.WorkspaceStatusActive,
	})

	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		WorkspaceID: "ws-alpha",
		UserID:      "owner-1",
		Role:        domain.WorkspaceRoleOwner,
		Status:      domain.WorkspaceStatusActive,
	})

	member, err := wsSvc.AddWorkspaceUser(
		context.Background(),
		"ws-alpha",
		"owner-1",
		"member-2",
		domain.WorkspaceRoleMember,
		"encrypted-dek-for-member-2",
	)

	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	if member.UserID != "member-2" || member.Role != domain.WorkspaceRoleMember {
		t.Errorf("unexpected member result: %+v", member)
	}
}

func TestWorkspaceService_AddWorkspaceUser_ForbiddenIfNotAdminOrOwner(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	_ = userRepo.Create(context.Background(), &platformdomain.User{ID: "regular-1", Name: "Regular", Email: "regular@example.com"})
	_ = userRepo.Create(context.Background(), &platformdomain.User{ID: "target-2", Name: "Target", Email: "target@example.com"})

	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{
		ID:     "ws-beta",
		Name:   "Beta Workspace",
		Seats:  5,
		Status: domain.WorkspaceStatusActive,
	})

	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		WorkspaceID: "ws-beta",
		UserID:      "regular-1",
		Role:        domain.WorkspaceRoleMember, // Not owner or admin
		Status:      domain.WorkspaceStatusActive,
	})

	_, err := wsSvc.AddWorkspaceUser(
		context.Background(),
		"ws-beta",
		"regular-1",
		"target-2",
		domain.WorkspaceRoleMember,
		"encrypted-dek",
	)

	if err == nil {
		t.Error("expected error when regular member tries to add members")
	}
}

func TestWorkspaceService_AddWorkspaceUser_Errors(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	// Empty input
	_, err := wsSvc.AddWorkspaceUser(context.Background(), "", "", "", domain.WorkspaceRoleMember, "")
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}

	_ = userRepo.Create(context.Background(), &platformdomain.User{ID: "adm-1", Name: "Admin", Email: "adm@example.com", Plan: platformdomain.SubscriptionPlanPro})
	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{ID: "ws-gamma", Name: "Gamma", Seats: 5, Status: domain.WorkspaceStatusActive})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		WorkspaceID: "ws-gamma",
		UserID:      "adm-1",
		Role:        domain.WorkspaceRoleAdmin,
		Status:      domain.WorkspaceStatusActive,
	})

	// Target user not found
	_, err = wsSvc.AddWorkspaceUser(context.Background(), "ws-gamma", "adm-1", "non-existent-user", domain.WorkspaceRoleMember, "dek")
	if !errors.Is(err, domain.ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound for missing target user, got %v", err)
	}
}

func TestWorkspaceService_GetWorkspaceByID_NotFound(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		WorkspaceID: "ws-missing-entity",
		UserID:      "usr-valid",
		Role:        domain.WorkspaceRoleOwner,
		Status:      domain.WorkspaceStatusActive,
	})

	_, err := wsSvc.GetWorkspaceByID(context.Background(), "ws-missing-entity", "usr-valid")
	if !errors.Is(err, domain.ErrWorkspaceNotFound) {
		t.Errorf("expected ErrWorkspaceNotFound, got %v", err)
	}
}

func TestWorkspaceService_CreateWorkspace_WithoutPublicKey(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	_ = userRepo.Create(context.Background(), &platformdomain.User{
		ID:        "usr-nokey",
		Name:      "NoKey",
		Email:     "nokey2@example.com",
		PublicKey: "", // empty
		Plan:      platformdomain.SubscriptionPlanPro,
	})

	ws, err := wsSvc.CreateWorkspace(context.Background(), "usr-nokey", "NoKey's Workspace", 5)
	if err != nil {
		t.Fatalf("expected create workspace without public key to succeed: %v", err)
	}
	if ws.Name == "" {
		t.Error("expected non-empty workspace name")
	}
}

func TestWorkspaceService_UpdateWorkspace_Success(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	_ = userRepo.Create(context.Background(), &platformdomain.User{ID: "usr-owner", Name: "Owner", Email: "owner@example.com", Plan: platformdomain.SubscriptionPlanPro})
	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{
		ID:     "ws-update-1",
		Name:   "Old Name",
		Status: domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		ID:          "wm-update-1",
		WorkspaceID: "ws-update-1",
		UserID:      "usr-owner",
		Role:        domain.WorkspaceRoleOwner,
		Status:      domain.WorkspaceStatusActive,
	})

	updated, err := wsSvc.UpdateWorkspace(context.Background(), "ws-update-1", "usr-owner", "New Beautiful Name")
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if updated.Name != "New Beautiful Name" {
		t.Errorf("expected 'New Beautiful Name', got '%s'", updated.Name)
	}
}

func TestWorkspaceService_UpdateWorkspace_ForbiddenIfNotAdmin(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{
		ID:     "ws-update-2",
		Name:   "Old Name",
		Status: domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		WorkspaceID: "ws-update-2",
		UserID:      "usr-regular",
		Role:        domain.WorkspaceRoleMember,
		Status:      domain.WorkspaceStatusActive,
	})

	_, err := wsSvc.UpdateWorkspace(context.Background(), "ws-update-2", "usr-regular", "Hacked Name")
	if err == nil {
		t.Error("expected error for non-admin update, got nil")
	}
}

func TestWorkspaceService_UpdateWorkspace_InvalidInput(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	_, err := wsSvc.UpdateWorkspace(context.Background(), "", "usr-1", "Name")
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got: %v", err)
	}

	_, err = wsSvc.UpdateWorkspace(context.Background(), "ws-1", "usr-1", "")
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got: %v", err)
	}

	// Not Member on nonexistent workspace
	_, err = wsSvc.UpdateWorkspace(context.Background(), "ws-nonexistent", "usr-1", "Name")
	if !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("expected ErrUnauthorized, got: %v", err)
	}
}

func TestWorkspaceService_ListUserWorkspaces_EdgeCases(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	_, err := wsSvc.ListUserWorkspaces(context.Background(), "", nil)
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput on empty userID, got: %v", err)
	}
}

func TestWorkspaceService_CreateWorkspaceWithDEK(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	_ = userRepo.Create(context.Background(), &platformdomain.User{
		ID:    "usr-dek-1",
		Name:  "Bob",
		Email: "bob@example.com",
		Plan:  platformdomain.SubscriptionPlanPro,
	})

	ws, err := wsSvc.CreateWorkspaceWithDEK(context.Background(), "usr-dek-1", "Bob Workspace", "client-encrypted-dek", 5)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if ws.Name != "Bob Workspace" {
		t.Errorf("expected name 'Bob Workspace', got '%s'", ws.Name)
	}

	mem, err := wsRepo.GetWorkspaceUser(context.Background(), ws.ID, "usr-dek-1")
	if err != nil {
		t.Fatalf("expected member to exist: %v", err)
	}
	if mem.DEKEncrypted != "client-encrypted-dek" {
		t.Errorf("expected DEK 'client-encrypted-dek', got '%s'", mem.DEKEncrypted)
	}

	// Invalid inputs
	_, err = wsSvc.CreateWorkspaceWithDEK(context.Background(), "", "Bob Workspace", "dek", 5)
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got: %v", err)
	}
	_, err = wsSvc.CreateWorkspaceWithDEK(context.Background(), "usr-dek-1", "", "dek", 5)
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got: %v", err)
	}
	_, err = wsSvc.CreateWorkspaceWithDEK(context.Background(), "usr-nonexistent", "Name", "dek", 5)
	if !errors.Is(err, domain.ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound, got: %v", err)
	}

	// Empty DEK with user having public key
	wsWithAutoDEK, err := wsSvc.CreateWorkspaceWithDEK(context.Background(), "usr-dek-1", "Auto DEK WS", "", 5)
	if err != nil || wsWithAutoDEK == nil {
		t.Errorf("expected CreateWorkspaceWithDEK with empty DEK to succeed: %v", err)
	}

	// Empty DEK with user having no public key
	_ = userRepo.Create(context.Background(), &platformdomain.User{ID: "usr-dek-nokey", Name: "NoKey", Email: "nokey@example.com", Plan: platformdomain.SubscriptionPlanPro})
	wsNoKeyAutoDEK, err := wsSvc.CreateWorkspaceWithDEK(context.Background(), "usr-dek-nokey", "NoKey Auto DEK WS", "", 5)
	if err != nil || wsNoKeyAutoDEK == nil {
		t.Errorf("expected CreateWorkspaceWithDEK with empty DEK and no key to succeed: %v", err)
	}
}

func TestWorkspaceService_DeleteWorkspace(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	hashedPassword, _ := security.HashPassword("secret123")
	_ = userRepo.Create(context.Background(), &platformdomain.User{
		ID:       "usr-owner",
		Name:     "Owner",
		Email:    "owner@example.com",
		Password: hashedPassword,
		Plan:     platformdomain.SubscriptionPlanPro,
	})
	_ = userRepo.Create(context.Background(), &platformdomain.User{
		ID:       "usr-member",
		Name:     "Member",
		Email:    "member@example.com",
		Password: hashedPassword,
	})

	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{
		ID:     "ws-del-1",
		Name:   "To Delete",
		Status: domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		WorkspaceID: "ws-del-1",
		UserID:      "usr-owner",
		Role:        domain.WorkspaceRoleOwner,
		Status:      domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		WorkspaceID: "ws-del-1",
		UserID:      "usr-member",
		Role:        domain.WorkspaceRoleMember,
		Status:      domain.WorkspaceStatusActive,
	})

	// Member cannot delete
	err := wsSvc.DeleteWorkspace(context.Background(), "ws-del-1", "usr-member", "secret123")
	if err == nil {
		t.Error("expected error for non-owner delete, got nil")
	}

	// Invalid password
	err = wsSvc.DeleteWorkspace(context.Background(), "ws-del-1", "usr-owner", "wrongpassword")
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Errorf("expected ErrInvalidCredentials for wrong password, got: %v", err)
	}

	// Cannot delete last remaining workspace
	err = wsSvc.DeleteWorkspace(context.Background(), "ws-del-1", "usr-owner", "secret123")
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput when deleting last remaining workspace, got: %v", err)
	}

	// Add a second workspace so deletion is allowed
	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{
		ID:     "ws-del-2",
		Name:   "Second Workspace",
		Status: domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		WorkspaceID: "ws-del-2",
		UserID:      "usr-owner",
		Role:        domain.WorkspaceRoleOwner,
		Status:      domain.WorkspaceStatusActive,
	})

	// Owner can delete with valid password when > 1 workspace exists
	err = wsSvc.DeleteWorkspace(context.Background(), "ws-del-1", "usr-owner", "secret123")
	if err != nil {
		t.Fatalf("expected successful delete by owner, got: %v", err)
	}

	deletedWS, _ := wsRepo.GetWorkspaceByID(context.Background(), "ws-del-1")
	if deletedWS.Status != domain.WorkspaceStatusDeleted {
		t.Errorf("expected status 'deleted', got '%s'", deletedWS.Status)
	}
	if deletedWS.DeletedAt == nil {
		t.Errorf("expected deleted_at timestamp to be set")
	}

	// Trashed workspace appears in ListTrashedWorkspaces and can be restored
	trashed, err := wsSvc.ListTrashedWorkspaces(context.Background(), "usr-owner")
	if err != nil || len(trashed) != 1 || trashed[0].ID != "ws-del-1" {
		t.Fatalf("expected 1 trashed workspace ws-del-1, got len=%d err=%v", len(trashed), err)
	}
	restored, err := wsSvc.RestoreWorkspace(context.Background(), "ws-del-1", "usr-owner")
	if err != nil || restored.Status != domain.WorkspaceStatusActive || restored.DeletedAt != nil {
		t.Fatalf("expected ws-del-1 restored to active, got status=%v deletedAt=%v err=%v", restored.Status, restored.DeletedAt, err)
	}

	// Invalid input
	if err := wsSvc.DeleteWorkspace(context.Background(), "", "usr-owner", "secret123"); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput on empty wsID, got: %v", err)
	}
	if err := wsSvc.DeleteWorkspace(context.Background(), "ws-del-1", "", "secret123"); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput on empty userID, got: %v", err)
	}
}

func TestWorkspaceService_LeaveWorkspace(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	hashedPassword, _ := security.HashPassword("secret123")
	_ = userRepo.Create(context.Background(), &platformdomain.User{
		ID:       "usr-owner",
		Name:     "Owner",
		Email:    "owner@example.com",
		Password: hashedPassword,
		Plan:     platformdomain.SubscriptionPlanPro,
	})
	_ = userRepo.Create(context.Background(), &platformdomain.User{
		ID:       "usr-member",
		Name:     "Member",
		Email:    "member@example.com",
		Password: hashedPassword,
	})

	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{
		ID:     "ws-leave-1",
		Name:   "To Leave",
		Status: domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		ID:          "wu-owner-1",
		WorkspaceID: "ws-leave-1",
		UserID:      "usr-owner",
		Role:        domain.WorkspaceRoleOwner,
		Status:      domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		ID:          "wu-mem-1",
		WorkspaceID: "ws-leave-1",
		UserID:      "usr-member",
		Role:        domain.WorkspaceRoleMember,
		Status:      domain.WorkspaceStatusActive,
	})

	// Owner cannot leave (must delete)
	err := wsSvc.LeaveWorkspace(context.Background(), "ws-leave-1", "usr-owner", "secret123")
	if err == nil {
		t.Error("expected error for owner leave, got nil")
	}

	// Member wrong password
	err = wsSvc.LeaveWorkspace(context.Background(), "ws-leave-1", "usr-member", "wrongpassword")
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Errorf("expected ErrInvalidCredentials for wrong password, got: %v", err)
	}

	// Member can leave with correct password
	err = wsSvc.LeaveWorkspace(context.Background(), "ws-leave-1", "usr-member", "secret123")
	if err != nil {
		t.Fatalf("expected successful leave by member, got: %v", err)
	}

	_, err = wsRepo.GetWorkspaceUser(context.Background(), "ws-leave-1", "usr-member")
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected member to be removed from workspace_users, got: %v", err)
	}

	// Invalid input
	if err := wsSvc.LeaveWorkspace(context.Background(), "", "usr-member", "secret123"); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput on empty wsID, got: %v", err)
	}
	if err := wsSvc.LeaveWorkspace(context.Background(), "ws-leave-1", "", "secret123"); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput on empty userID, got: %v", err)
	}
	if err := wsSvc.LeaveWorkspace(context.Background(), "ws-nonexistent", "usr-member", "secret123"); err == nil {
		t.Error("expected error for non-existent workspace leave")
	}
	if err := wsSvc.DeleteWorkspace(context.Background(), "ws-nonexistent", "usr-owner", "secret123"); err == nil {
		t.Error("expected error for non-existent workspace delete")
	}
}

func TestWorkspaceService_DowngradeAndRemoveUser(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	_ = userRepo.Create(context.Background(), &platformdomain.User{ID: "usr-owner", Name: "Owner"})
	_ = userRepo.Create(context.Background(), &platformdomain.User{ID: "usr-m1", Name: "Member 1"})
	_ = userRepo.Create(context.Background(), &platformdomain.User{ID: "usr-m2", Name: "Member 2"})

	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{
		ID:     "ws-pro-1",
		Name:   "Pro WS",
		Type:   domain.WorkspaceTypePro,
		Seats:  5,
		Status: domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		ID: "wu-own", WorkspaceID: "ws-pro-1", UserID: "usr-owner", Role: domain.WorkspaceRoleOwner, Status: domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		ID: "wu-m1", WorkspaceID: "ws-pro-1", UserID: "usr-m1", Role: domain.WorkspaceRoleMember, Status: domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		ID: "wu-m2", WorkspaceID: "ws-pro-1", UserID: "usr-m2", Role: domain.WorkspaceRoleMember, Status: domain.WorkspaceStatusActive,
	})

	// Total 3 active members (owner + 2 members). Downgrade should fail until active <= 2
	_, err := wsSvc.DowngradeWorkspace(context.Background(), "ws-pro-1", "usr-owner")
	if err == nil {
		t.Error("expected downgrade to fail when active members > 2")
	}

	// Owner cannot be removed
	err = wsSvc.RemoveWorkspaceUser(context.Background(), "ws-pro-1", "usr-owner", "usr-owner")
	if err == nil {
		t.Error("expected error when trying to remove workspace owner")
	}

	// Remove member 2
	err = wsSvc.RemoveWorkspaceUser(context.Background(), "ws-pro-1", "usr-owner", "usr-m2")
	if err != nil {
		t.Fatalf("expected successful member removal, got: %v", err)
	}

	// Now 2 members remain. Downgrade should succeed
	ws, err := wsSvc.DowngradeWorkspace(context.Background(), "ws-pro-1", "usr-owner")
	if err != nil {
		t.Fatalf("expected successful downgrade, got: %v", err)
	}
	if ws.Type != domain.WorkspaceTypeFree || ws.Seats != 2 {
		t.Errorf("expected Free type and 2 seats, got %s and %d", ws.Type, ws.Seats)
	}
}

func TestWorkspaceService_HardDeleteExpired(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	oldTime := time.Now().UTC().AddDate(0, 0, -35)
	recentTime := time.Now().UTC().AddDate(0, 0, -10)

	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{
		ID:        "ws-old",
		Status:    domain.WorkspaceStatusDeleted,
		DeletedAt: &oldTime,
	})
	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{
		ID:        "ws-recent",
		Status:    domain.WorkspaceStatusDeleted,
		DeletedAt: &recentTime,
	})

	count, err := wsSvc.HardDeleteExpiredWorkspaces(context.Background())
	if err != nil {
		t.Fatalf("expected no error from HardDeleteExpiredWorkspaces, got: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 workspace hard deleted, got %d", count)
	}

	if _, err := wsRepo.GetWorkspaceByID(context.Background(), "ws-old"); !errors.Is(err, domain.ErrNotFound) {
		t.Error("expected old workspace to be purged")
	}
	if _, err := wsRepo.GetWorkspaceByID(context.Background(), "ws-recent"); err != nil {
		t.Error("expected recent deleted workspace to still exist in db")
	}
}

func TestWorkspaceService_GetTeams(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{
		ID:     "ws-teams-1",
		Name:   "Teams WS",
		Status: domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		ID:          "wu-owner",
		WorkspaceID: "ws-teams-1",
		UserID:      "usr-owner",
		Role:        domain.WorkspaceRoleOwner,
		Status:      domain.WorkspaceStatusActive,
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		ID:          "wu-member",
		WorkspaceID: "ws-teams-1",
		UserID:      "usr-member",
		Role:        domain.WorkspaceRoleMember,
		Status:      domain.WorkspaceStatusActive,
	})

	// Success
	teamsResp, err := wsSvc.GetTeams(context.Background(), "ws-teams-1", "usr-owner")
	if err != nil {
		t.Fatalf("expected GetTeams to succeed, got %v", err)
	}
	if len(teamsResp.Members) != 2 {
		t.Fatalf("expected 2 team members, got %d", len(teamsResp.Members))
	}
	if teamsResp.SeatsLimit != 0 {
		t.Errorf("expected unlimited seats limit (0), got %d", teamsResp.SeatsLimit)
	}
	if teamsResp.SeatsUsed != 2 {
		t.Errorf("expected 2 used seats, got %d", teamsResp.SeatsUsed)
	}

	// Verify owner gets projects = ["*"]
	var ownerFound bool
	for _, m := range teamsResp.Members {
		if m.Role == domain.WorkspaceRoleOwner {
			ownerFound = true
			if len(m.Projects) != 1 || m.Projects[0] != "*" {
				t.Errorf("expected owner to have projects ['*'], got %v", m.Projects)
			}
		}
	}
	if !ownerFound {
		t.Errorf("expected to find owner in teams list")
	}

	// Unauthorized if not a member
	_, err = wsSvc.GetTeams(context.Background(), "ws-teams-1", "usr-stranger")
	if !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("expected ErrUnauthorized for non-member, got %v", err)
	}

	// Invalid input
	_, err = wsSvc.GetTeams(context.Background(), "", "usr-owner")
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput for empty workspace ID, got %v", err)
	}
	_, err = wsSvc.GetTeams(context.Background(), "ws-teams-1", "")
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput for empty user ID, got %v", err)
	}
}

func TestWorkspaceService_InvitationExpiry_And_Resend_Revoke(t *testing.T) {
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	wsSvc := service.NewWorkspaceService(wsRepo, userRepo)

	_ = userRepo.Create(context.Background(), &platformdomain.User{
		ID:        "usr-owner",
		Name:      "Owner",
		Email:     "owner@example.com",
		Status:    platformdomain.UserStatusActive,
		Plan:      platformdomain.SubscriptionPlanPro,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	})
	_ = userRepo.Create(context.Background(), &platformdomain.User{
		ID:        "usr-invitee",
		Name:      "Invitee",
		Email:     "invitee@example.com",
		Status:    platformdomain.UserStatusActive,
		Plan:      platformdomain.SubscriptionPlanPro,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	})

	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{
		ID:        "ws-inv-1",
		Name:      "Test Workspace",
		Type:      domain.WorkspaceTypePro,
		Seats:     5,
		Status:    domain.WorkspaceStatusActive,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{
		ID:          "wu-owner",
		WorkspaceID: "ws-inv-1",
		UserID:      "usr-owner",
		Role:        domain.WorkspaceRoleOwner,
		Status:      domain.WorkspaceStatusActive,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	})

	// 1. Invite user
	member, err := wsSvc.InviteMemberByEmail(
		context.Background(),
		"ws-inv-1",
		"usr-owner",
		"Invitee",
		"invitee@example.com",
		domain.WorkspaceRoleMember,
		[]string{"p-1"},
		"dek_enc",
		"inv_key",
	)
	if err != nil {
		t.Fatalf("expected invite to succeed, got %v", err)
	}

	// 2. Accept within 48h -> should succeed if valid
	// Let's first simulate expired (> 48h)
	expiredTime := time.Now().UTC().Add(-50 * time.Hour)
	wuExpired, _ := wsRepo.GetWorkspaceUser(context.Background(), "ws-inv-1", "usr-invitee")
	wuExpired.UpdatedAt = expiredTime
	_ = wsRepo.UpdateWorkspaceUser(context.Background(), wuExpired)

	_, err = wsSvc.AcceptInvitation(context.Background(), member.ID, "usr-invitee", "dek_enc")
	if !errors.Is(err, domain.ErrInvitationExpired) {
		t.Errorf("expected ErrInvitationExpired for invite older than 48h, got: %v", err)
	}

	// 3. Resend invitation by Owner -> refreshes timestamp
	expiresAtUnix, err := wsSvc.ResendInvitation(context.Background(), "ws-inv-1", "usr-owner", "usr-invitee")
	if err != nil {
		t.Fatalf("expected ResendInvitation to succeed, got: %v", err)
	}
	if expiresAtUnix <= time.Now().Unix() {
		t.Errorf("expected future expiration timestamp, got: %d", expiresAtUnix)
	}

	// 4. Now AcceptInvitation should succeed
	acceptedWs, err := wsSvc.AcceptInvitation(context.Background(), member.ID, "usr-invitee", "dek_enc")
	if err != nil {
		t.Fatalf("expected AcceptInvitation to succeed after resend, got: %v", err)
	}
	if acceptedWs.ID != "ws-inv-1" {
		t.Errorf("expected workspace ID ws-inv-1, got %s", acceptedWs.ID)
	}

	// 5. Test RevokeInvitation on another pending invite
	_ = userRepo.Create(context.Background(), &platformdomain.User{
		ID:        "usr-revokee",
		Name:      "Revokee",
		Email:     "revokee@example.com",
		Status:    platformdomain.UserStatusActive,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	})
	revMember, err := wsSvc.InviteMemberByEmail(
		context.Background(),
		"ws-inv-1",
		"usr-owner",
		"Revokee",
		"revokee@example.com",
		domain.WorkspaceRoleMember,
		nil,
		"dek_enc",
		"inv_key",
	)
	if err != nil {
		t.Fatalf("expected invite for revokee to succeed, got %v", err)
	}

	err = wsSvc.RevokeInvitation(context.Background(), "ws-inv-1", "usr-owner", "usr-revokee")
	if err != nil {
		t.Fatalf("expected RevokeInvitation to succeed, got: %v", err)
	}

	// Verify revokee is no longer found in workspace
	_, err = wsRepo.GetWorkspaceUser(context.Background(), "ws-inv-1", "usr-revokee")
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected ErrNotFound after revoke, got %v (member: %v)", err, revMember)
	}
}
