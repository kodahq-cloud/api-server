package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/domain"
	"github.com/kodahq-cloud/api-server/internal/ports"
	"github.com/kodahq-cloud/api-server/internal/service"

	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"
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
	_ = userRepo.Create(ctx, &domain.User{ID: "usr-owner", Email: "owner@test.com", Name: "Owner", Plan: domain.SubscriptionPlanPro, SubscriptionEndAt: &end})
	_ = wsRepo.CreateWorkspace(ctx, &domain.Workspace{ID: "ws-1", Type: domain.WorkspaceTypePro, Status: domain.WorkspaceStatusActive, SubscriptionEndAt: &end})
	_ = wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{ID: "wm-1", WorkspaceID: "ws-1", UserID: "usr-owner", Role: domain.WorkspaceRoleOwner, Status: domain.WorkspaceStatusActive})
	_ = projectRepo.CreateProject(ctx, &domain.Project{ID: "proj-1", WorkspaceID: "ws-1", Name: "P", Status: domain.ProjectStatusActive})

	_, err := svc.SendMessage(ctx, "proj-1", "usr-owner", "Owner", "cipher", nil)
	if !errors.Is(err, domain.ErrUserSubscriptionExpired) {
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
	_ = userRepo.Create(ctx, &domain.User{ID: "usr-owner", Email: "owner@test.com", Name: "Owner", Plan: domain.SubscriptionPlanPro, SubscriptionEndAt: &end})
	_ = wsRepo.CreateWorkspace(ctx, &domain.Workspace{ID: "ws-1", Name: "Old", Type: domain.WorkspaceTypePro, Status: domain.WorkspaceStatusActive, SubscriptionEndAt: &end})
	_ = wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{ID: "wm-1", WorkspaceID: "ws-1", UserID: "usr-owner", Role: domain.WorkspaceRoleOwner, Status: domain.WorkspaceStatusActive})

	if _, err := svc.UpdateWorkspace(ctx, "ws-1", "usr-owner", "New"); !errors.Is(err, domain.ErrUserSubscriptionExpired) {
		t.Fatalf("expected ErrUserSubscriptionExpired, got %v", err)
	}
	ws, _ := wsRepo.GetWorkspaceByID(ctx, "ws-1")
	if ws.Name != "Old" {
		t.Fatalf("workspace name must not change when expired, got %q", ws.Name)
	}
}

func TestInvoiceService_Payment_PublishesSubscriptionChanged(t *testing.T) {
	ctx := context.Background()
	userRepo := newMockUserRepository()
	wsRepo := newMockWorkspaceRepository()
	invRepo := newMockInvoiceRepository()
	bus := &recordingEventBus{}
	svc := service.NewInvoiceService(invRepo, wsRepo, userRepo, bus)

	now := time.Now().UTC()
	end := now.Add(-48 * time.Hour)
	_ = wsRepo.CreateWorkspace(ctx, &domain.Workspace{ID: "ws-1", Type: domain.WorkspaceTypePro, Seats: 3, Status: domain.WorkspaceStatusActive, SubscriptionEndAt: &end})
	pStart := now
	pEnd := now.AddDate(0, 1, 0)
	_ = userRepo.Create(ctx, &domain.User{ID: "usr-1", Email: "u@example.com", Name: "U", Plan: domain.SubscriptionPlanPro, SubscriptionEndAt: &end})
	_ = wsRepo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{ID: "wu-1", WorkspaceID: "ws-1", UserID: "usr-1", Role: domain.WorkspaceRoleOwner, Status: domain.WorkspaceStatusActive, DEKEncrypted: "dek"})
	ws1 := "ws-1"
	_ = invRepo.CreateInvoice(ctx, &domain.Invoice{
		ID: "inv-1", UserID: "usr-1", WorkspaceID: &ws1, Type: domain.InvoiceTypeRenewal, Seats: 1,
		PeriodStart: &pStart, PeriodEnd: &pEnd, Status: domain.InvoiceStatusPending, CreatedAt: now, UpdatedAt: now,
	})

	if _, err := svc.PayInvoiceByCallback(ctx, "inv-1", "BC"); err != nil {
		t.Fatalf("PayInvoiceByCallback failed: %v", err)
	}
	if len(bus.events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(bus.events))
	}
	ev := bus.events[0]
	if ev.GetType() != pb.EventType_EVENT_TYPE_SUBSCRIPTION_CHANGED || ev.GetWorkspaceId() != "ws-1" {
		t.Fatalf("unexpected event: %+v", ev)
	}
	u, _ := userRepo.FindByID(ctx, "usr-1")
	if u.IsSubscriptionExpired() {
		t.Fatal("user subscription must not be expired after renewal payment")
	}
}
