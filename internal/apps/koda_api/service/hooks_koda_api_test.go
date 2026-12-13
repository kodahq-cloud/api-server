package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/security"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/service"
	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"
)

func TestWorkspaceProvisioner_ProvisionNewUser(t *testing.T) {
	wsRepo := newMockWorkspaceRepository()
	cfg := &config.Config{OTPEncryptionKey: "12345678901234567890123456789012"}
	pubPEM, privPEM, err := security.GenerateRSAKeyPair()
	if err != nil {
		t.Fatalf("failed to generate rsa key pair: %v", err)
	}

	provisioner := service.NewWorkspaceProvisioner(wsRepo, cfg)
	if err := provisioner.ProvisionNewUser(context.Background(), "usr-1", "John Doe", pubPEM); err != nil {
		t.Fatalf("ProvisionNewUser failed: %v", err)
	}

	workspaces, err := wsRepo.ListUserWorkspaces(context.Background(), "usr-1", nil)
	if err != nil {
		t.Fatalf("failed to list user workspaces: %v", err)
	}
	if len(workspaces) != 1 {
		t.Fatalf("expected 1 default workspace, got %d", len(workspaces))
	}

	ws := workspaces[0]
	if ws.Role != domain.WorkspaceRoleOwner {
		t.Errorf("expected role %q, got %q", domain.WorkspaceRoleOwner, ws.Role)
	}
	if ws.Status != domain.WorkspaceStatusActive {
		t.Errorf("expected status %q, got %q", domain.WorkspaceStatusActive, ws.Status)
	}
	if ws.DEKEncrypted == "" {
		t.Fatal("expected non-empty encrypted DEK")
	}

	decryptedDEK, err := security.DecryptWithPrivateKey(ws.DEKEncrypted, privPEM)
	if err != nil {
		t.Fatalf("failed to decrypt DEK with RSA private key: %v", err)
	}
	decryptedWSName, err := security.DecryptAES(ws.Name, string(decryptedDEK))
	if err != nil {
		t.Fatalf("failed to decrypt workspace name with DEK: %v", err)
	}
	if decryptedWSName != "John's Workspace" {
		t.Errorf("expected \"John's Workspace\", got %q", decryptedWSName)
	}
}

func TestWorkspaceSubscriptionHook_OnSubscriptionChanged(t *testing.T) {
	ctx := context.Background()
	wsRepo := newMockWorkspaceRepository()
	bus := &recordingEventBus{}
	hook := service.NewWorkspaceSubscriptionHook(wsRepo, bus)

	now := time.Now().UTC()
	end := now.Add(30 * 24 * time.Hour)
	_ = wsRepo.CreateWorkspace(ctx, &domain.Workspace{ID: "ws-1", Type: domain.WorkspaceTypePro, Seats: 3, Status: domain.WorkspaceStatusActive})
	_ = wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{ID: "wu-1", WorkspaceID: "ws-1", UserID: "usr-1", Role: domain.WorkspaceRoleOwner, Status: domain.WorkspaceStatusActive, DEKEncrypted: "dek"})

	hook.OnSubscriptionChanged(ctx, "usr-1", "pro", &end)
	if len(bus.events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(bus.events))
	}
	if bus.events[0].GetType() != pb.EventType_EVENT_TYPE_SUBSCRIPTION_CHANGED || bus.events[0].GetWorkspaceId() != "ws-1" {
		t.Fatalf("unexpected event: %+v", bus.events[0])
	}
}
