package service_test

import (
	"context"
	"errors"
	"testing"
	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	platformdomain "github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/service"

)

// recordingEventBus captures published workspace events.
type recordingEventBus struct {
	events []*pb.WorkspaceEvent
}

func (b *recordingEventBus) PublishWorkspaceEvent(ctx context.Context, workspaceID string, event *pb.WorkspaceEvent) error {
	b.events = append(b.events, event)
	return nil
}
func (b *recordingEventBus) SubscribeWorkspaceEvents(ctx context.Context, workspaceIDs []string) (<-chan *pb.WorkspaceEvent, func(), error) {
	return nil, func() {}, nil
}
func (b *recordingEventBus) PublishChatMessage(ctx context.Context, projectID string, msg *pb.ChatMessage) error {
	return nil
}
func (b *recordingEventBus) SubscribeChatMessages(ctx context.Context, projectID string) (<-chan *pb.ChatMessage, func(), error) {
	return nil, func() {}, nil
}

type stubChatRepo struct{ created int }

func (r *stubChatRepo) CreateMessage(ctx context.Context, msg *domain.ChatMessage, mentions []*domain.ChatMention) error {
	r.created++
	return nil
}
func (r *stubChatRepo) GetMessages(ctx context.Context, projectID, cursor string, limit int) ([]*domain.ChatMessage, string, bool, error) {
	return nil, "", false, nil
}

var _ ports.EventBus = (*recordingEventBus)(nil)

func TestChatService_SendMessage_BlockedWhenWorkspaceExpired(t *testing.T) {
	ctx := context.Background()
	wsRepo := newMockWorkspaceRepository()
	projectRepo := newMockProjectRepository()
	userRepo := newMockUserRepository()
	chatRepo := &stubChatRepo{}
	svc := service.NewChatService(chatRepo, projectRepo, wsRepo, userRepo, nil)

	end := time.Now().UTC().Add(-time.Hour)
	_ = userRepo.Create(ctx, &platformdomain.User{ID: "usr-owner", Email: "owner@test.com", Name: "Owner", Plan: platformdomain.SubscriptionPlanPro, SubscriptionEndAt: &end})
	_ = wsRepo.CreateWorkspace(ctx, &domain.Workspace{ID: "ws-1", Type: domain.WorkspaceTypePro, Status: domain.WorkspaceStatusActive, SubscriptionEndAt: &end})
	_ = wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{ID: "wm-1", WorkspaceID: "ws-1", UserID: "usr-owner", Role: domain.WorkspaceRoleOwner, Status: domain.WorkspaceStatusActive})
	_ = projectRepo.CreateProject(ctx, &domain.Project{ID: "proj-1", WorkspaceID: "ws-1", Name: "P", Status: domain.ProjectStatusActive})

	_, err := svc.SendMessage(ctx, "proj-1", "usr-owner", "Owner", "cipher", nil)
	if !errors.Is(err, platformdomain.ErrUserSubscriptionExpired) {
		t.Fatalf("expected ErrUserSubscriptionExpired, got %v", err)
	}
	if chatRepo.created != 0 {
		t.Fatalf("message must not be stored when expired, stored %d", chatRepo.created)
	}

	// Renewal makes chat writable again.
	u, _ := userRepo.FindByID(ctx, "usr-owner")
	future := time.Now().UTC().Add(24 * time.Hour)
	u.SubscriptionEndAt = &future
	_ = userRepo.Update(ctx, u)
	if _, err := svc.SendMessage(ctx, "proj-1", "usr-owner", "Owner", "cipher", nil); err != nil {
		t.Fatalf("expected chat to work after renewal, got %v", err)
	}
	if chatRepo.created != 1 {
		t.Fatalf("expected 1 stored message, got %d", chatRepo.created)
	}
}

func TestWorkspaceService_UpdateWorkspace_BlockedWhenExpired(t *testing.T) {
	ctx := context.Background()
	wsRepo := newMockWorkspaceRepository()
	userRepo := newMockUserRepository()
	svc := service.NewWorkspaceService(wsRepo, userRepo)

	end := time.Now().UTC().Add(-time.Hour)
	_ = userRepo.Create(ctx, &platformdomain.User{ID: "usr-owner", Email: "owner@test.com", Name: "Owner", Plan: platformdomain.SubscriptionPlanPro, SubscriptionEndAt: &end})
	_ = wsRepo.CreateWorkspace(ctx, &domain.Workspace{ID: "ws-1", Name: "Old", Type: domain.WorkspaceTypePro, Status: domain.WorkspaceStatusActive, SubscriptionEndAt: &end})
	_ = wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{ID: "wm-1", WorkspaceID: "ws-1", UserID: "usr-owner", Role: domain.WorkspaceRoleOwner, Status: domain.WorkspaceStatusActive})

	if _, err := svc.UpdateWorkspace(ctx, "ws-1", "usr-owner", "New"); !errors.Is(err, platformdomain.ErrUserSubscriptionExpired) {
		t.Fatalf("expected ErrUserSubscriptionExpired, got %v", err)
	}
	ws, _ := wsRepo.GetWorkspaceByID(ctx, "ws-1")
	if ws.Name != "Old" {
		t.Fatalf("workspace name must not change when expired, got %q", ws.Name)
	}
}

