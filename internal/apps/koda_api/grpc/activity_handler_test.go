package grpc

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	platformdomain "github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"
)

func TestActivityStatusError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		code codes.Code
	}{
		{"expired", domain.ErrWorkspaceExpired, codes.FailedPrecondition},
		{"invalid input", domain.ErrInvalidInput, codes.InvalidArgument},
		{"wrapped invalid input", fmt.Errorf("x: %w", domain.ErrInvalidInput), codes.InvalidArgument},
		{"unauthorized", domain.ErrUnauthorized, codes.PermissionDenied},
		{"not found", domain.ErrNotFound, codes.NotFound},
		{"workspace not found", domain.ErrWorkspaceNotFound, codes.NotFound},
		{"other", errors.New("boom"), codes.Internal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := status.Code(activityStatusError(tc.err)); got != tc.code {
				t.Fatalf("expected %v, got %v", tc.code, got)
			}
		})
	}
}

func TestPBActivityToDomain_IgnoresServerOwnedFields(t *testing.T) {
	at := time.Date(2026, 9, 1, 10, 0, 0, 123000000, time.UTC)
	got := pbActivityToDomain(&pb.ProjectActivity{
		Id: "a1", ProjectId: "spoofed", WorkspaceId: "spoofed", EntityType: "request", EntityId: "e1", Action: "updated",
		EntityName: "n", Details: "d", ActorId: "spoofed", ActorName: "spoofed", OccurredAt: at.Format(time.RFC3339Nano), CreatedAt: "2020-01-01T00:00:00Z",
	})
	if got.ProjectID != "" || got.WorkspaceID != "" || got.ActorID != "" || got.ActorName != "" || !got.CreatedAt.IsZero() {
		t.Fatalf("server-owned fields must not be taken from the client: %+v", got)
	}
	if got.ID != "a1" || got.EntityType != domain.ActivityEntityRequest || got.Action != domain.ActivityActionUpdated || !got.OccurredAt.Equal(at) {
		t.Fatalf("client fields were not mapped: %+v", got)
	}
	if pbActivityToDomain(nil) != nil {
		t.Fatal("nil input must map to nil")
	}
	if bad := pbActivityToDomain(&pb.ProjectActivity{OccurredAt: "garbage"}); !bad.OccurredAt.IsZero() {
		t.Fatal("an unparsable timestamp must map to the zero time so the service can default it")
	}
}

func TestDomainActivityToPB_RoundTrip(t *testing.T) {
	at := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	out := domainActivityToPB(&domain.ProjectActivity{
		ID: "a1", WorkspaceID: "ws-1", ProjectID: "proj-1", EntityType: domain.ActivityEntityFolder, EntityID: "e1",
		Action: domain.ActivityActionDeleted, EntityName: "n", Details: "d", ActorID: "u1", ActorName: "Olivia", OccurredAt: at, CreatedAt: at.Add(time.Second),
	})
	if out.GetId() != "a1" || out.GetWorkspaceId() != "ws-1" || out.GetEntityType() != "folder" || out.GetAction() != "deleted" || out.GetActorName() != "Olivia" {
		t.Fatalf("unexpected pb message: %+v", out)
	}
	if out.GetOccurredAt() != "2026-09-01T10:00:00Z" || out.GetCreatedAt() != "2026-09-01T10:00:01Z" {
		t.Fatalf("unexpected timestamps: %s / %s", out.GetOccurredAt(), out.GetCreatedAt())
	}
}

func TestProjectHandler_Activity_RequiresAuthentication(t *testing.T) {
	h := NewProjectHandler(nil, nil, nil)
	if _, err := h.PushProjectActivities(context.Background(), &pb.PushProjectActivitiesRequest{}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("push: expected Unauthenticated, got %v", err)
	}
	if _, err := h.PullProjectActivities(context.Background(), &pb.PullProjectActivitiesRequest{}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("pull: expected Unauthenticated, got %v", err)
	}
}

type fakeActivityService struct {
	pushAccepted []string
	pushWS       string
	pushErr      error
	pushedFor    string
	pushedUser   string
	purgedWS     []string
}

func (f *fakeActivityService) PushProjectActivities(ctx context.Context, projectID, userID string, acts []*domain.ProjectActivity) ([]string, string, error) {
	f.pushedFor, f.pushedUser = projectID, userID
	return f.pushAccepted, f.pushWS, f.pushErr
}
func (f *fakeActivityService) PullProjectActivities(ctx context.Context, projectID, userID, cursor string, limit int) (*domain.ActivityPage, error) {
	return &domain.ActivityPage{
		Activities: []*domain.ProjectActivity{{ID: "a1", ProjectID: projectID, ActorID: "u2", ActorName: "Bob"}},
		NextCursor: "next",
		HasMore:    true,
	}, nil
}
func (f *fakeActivityService) PurgeExpiredActivities(ctx context.Context) (int64, error) { return 0, nil }
func (f *fakeActivityService) PurgeWorkspaceActivities(ctx context.Context, workspaceID string) (int64, error) {
	f.purgedWS = append(f.purgedWS, workspaceID)
	return 3, nil
}

type captureBus struct {
	workspaceIDs []string
	events       []*pb.WorkspaceEvent
}

func (b *captureBus) PublishWorkspaceEvent(ctx context.Context, workspaceID string, e *pb.WorkspaceEvent) error {
	b.workspaceIDs = append(b.workspaceIDs, workspaceID)
	b.events = append(b.events, e)
	return nil
}
func (b *captureBus) SubscribeWorkspaceEvents(ctx context.Context, ids []string) (<-chan *pb.WorkspaceEvent, func(), error) {
	return nil, func() {}, nil
}
func (b *captureBus) PublishChatMessage(ctx context.Context, projectID string, m *pb.ChatMessage) error {
	return nil
}
func (b *captureBus) SubscribeChatMessages(ctx context.Context, projectID string) (<-chan *pb.ChatMessage, func(), error) {
	return nil, func() {}, nil
}

func authedCtx() context.Context {
	return context.WithValue(context.Background(), platformdomain.AuthorizationPayloadKey, &platformdomain.TokenPayload{UserID: "u1"})
}

func TestProjectHandler_Push_PublishesEventWithoutEntryContent(t *testing.T) {
	svc := &fakeActivityService{pushAccepted: []string{"a1"}, pushWS: "ws-1"}
	bus := &captureBus{}
	h := NewProjectHandler(nil, svc, bus)

	resp, err := h.PushProjectActivities(authedCtx(), &pb.PushProjectActivitiesRequest{
		ProjectId:  "proj-1",
		Activities: []*pb.ProjectActivity{{Id: "a1", EntityType: "request", Action: "updated", EntityName: "secret-name", Details: "secret-details"}},
	})
	if err != nil {
		t.Fatalf("push failed: %v", err)
	}
	if len(resp.GetAcceptedIds()) != 1 || resp.GetAcceptedIds()[0] != "a1" {
		t.Fatalf("unexpected accepted ids: %v", resp.GetAcceptedIds())
	}
	if svc.pushedFor != "proj-1" || svc.pushedUser != "u1" {
		t.Fatalf("service called with wrong scope: %q / %q", svc.pushedFor, svc.pushedUser)
	}
	if len(bus.events) != 1 || bus.workspaceIDs[0] != "ws-1" {
		t.Fatalf("expected one event on ws-1, got %v", bus.workspaceIDs)
	}
	ev := bus.events[0]
	if ev.GetType() != pb.EventType_EVENT_TYPE_PROJECT_ACTIVITY || ev.GetWorkspaceId() != "ws-1" || ev.GetUserId() != "u1" {
		t.Fatalf("unexpected event: %+v", ev)
	}
	if ev.GetPayloadJson() != `{"project_id":"proj-1"}` {
		t.Fatalf("the event may only carry the project id (it reaches all workspace members), got %s", ev.GetPayloadJson())
	}
}

func TestProjectHandler_Push_NoEventOnFailureOrNothingAccepted(t *testing.T) {
	bus := &captureBus{}

	failing := NewProjectHandler(nil, &fakeActivityService{pushErr: domain.ErrWorkspaceExpired}, bus)
	if _, err := failing.PushProjectActivities(authedCtx(), &pb.PushProjectActivitiesRequest{ProjectId: "proj-1"}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("expected FailedPrecondition for an expired workspace, got %v", err)
	}

	empty := NewProjectHandler(nil, &fakeActivityService{pushAccepted: nil, pushWS: "ws-1"}, bus)
	if _, err := empty.PushProjectActivities(authedCtx(), &pb.PushProjectActivitiesRequest{ProjectId: "proj-1"}); err != nil {
		t.Fatalf("push failed: %v", err)
	}
	if len(bus.events) != 0 {
		t.Fatalf("no event may be published, got %d", len(bus.events))
	}
}

func TestProjectHandler_Pull_MapsPage(t *testing.T) {
	h := NewProjectHandler(nil, &fakeActivityService{}, nil)
	resp, err := h.PullProjectActivities(authedCtx(), &pb.PullProjectActivitiesRequest{ProjectId: "proj-1", Limit: 5})
	if err != nil {
		t.Fatalf("pull failed: %v", err)
	}
	if len(resp.GetActivities()) != 1 || resp.GetActivities()[0].GetActorName() != "Bob" || resp.GetNextCursor() != "next" || !resp.GetHasMore() {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

type downgradingWorkspaceService struct {
	ports.WorkspaceService
	err error
}

func (d downgradingWorkspaceService) DowngradeWorkspace(ctx context.Context, workspaceID, userID string) (*domain.Workspace, error) {
	if d.err != nil {
		return nil, d.err
	}
	return &domain.Workspace{ID: workspaceID, Name: "WS", Type: domain.WorkspaceTypeFree, Status: domain.WorkspaceStatusActive}, nil
}

func TestWorkspaceHandler_Downgrade_PurgesActivityHistory(t *testing.T) {
	svc := &fakeActivityService{}
	h := NewWorkspaceHandler(downgradingWorkspaceService{}, nil, nil, svc)

	if _, err := h.DowngradeWorkspace(authedCtx(), &pb.DowngradeWorkspaceRequest{WorkspaceId: "ws-1"}); err != nil {
		t.Fatalf("downgrade failed: %v", err)
	}
	if len(svc.purgedWS) != 1 || svc.purgedWS[0] != "ws-1" {
		t.Fatalf("expected history of ws-1 to be purged to the Free window, got %v", svc.purgedWS)
	}
}

func TestWorkspaceHandler_Downgrade_DoesNotPurgeWhenDowngradeFails(t *testing.T) {
	svc := &fakeActivityService{}
	h := NewWorkspaceHandler(downgradingWorkspaceService{err: domain.ErrInvalidInput}, nil, nil, svc)

	if _, err := h.DowngradeWorkspace(authedCtx(), &pb.DowngradeWorkspaceRequest{WorkspaceId: "ws-1"}); err == nil {
		t.Fatal("expected the downgrade error")
	}
	if len(svc.purgedWS) != 0 {
		t.Fatalf("history must be kept when the downgrade fails, purged %v", svc.purgedWS)
	}
}
