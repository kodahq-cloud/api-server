package service_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/service"
	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type wbMockProjectRepo struct {
	*mockProjectRepository
	callOrder        []string
	syncEnvBatches   []int
	syncFldBatches   []int
	syncReqBatches   []int
	syncReqErr       error
	deleteReqCalled  bool
}

func (m *wbMockProjectRepo) SyncEnvironments(ctx context.Context, projectID string, envs []*domain.Environment) error {
	m.callOrder = append(m.callOrder, fmt.Sprintf("envs:%d", len(envs)))
	m.syncEnvBatches = append(m.syncEnvBatches, len(envs))
	return nil
}

func (m *wbMockProjectRepo) SyncFolders(ctx context.Context, projectID string, folders []*domain.Folder) error {
	m.callOrder = append(m.callOrder, fmt.Sprintf("folders:%d", len(folders)))
	m.syncFldBatches = append(m.syncFldBatches, len(folders))
	return nil
}

func (m *wbMockProjectRepo) SyncRequests(ctx context.Context, projectID string, requests []*domain.Request) error {
	if m.syncReqErr != nil {
		return m.syncReqErr
	}
	m.callOrder = append(m.callOrder, fmt.Sprintf("requests:%d", len(requests)))
	m.syncReqBatches = append(m.syncReqBatches, len(requests))
	return nil
}

func (m *wbMockProjectRepo) DeleteRequest(ctx context.Context, projectID, requestID string) error {
	m.callOrder = append(m.callOrder, "delete_req:"+requestID)
	m.deleteReqCalled = true
	return nil
}

type wbMockActivityRepo struct {
	insertedBatches []int
	onInsert        func()
}

func (m *wbMockActivityRepo) InsertProjectActivities(ctx context.Context, activities []*domain.ProjectActivity) error {
	if m.onInsert != nil {
		m.onInsert()
	}
	m.insertedBatches = append(m.insertedBatches, len(activities))
	return nil
}

func (m *wbMockActivityRepo) ListProjectActivities(ctx context.Context, projectID string, cutoff time.Time, after *domain.ActivityCursor, limit int) ([]*domain.ProjectActivity, error) {
	return nil, nil
}

func (m *wbMockActivityRepo) PurgeExpiredProjectActivities(ctx context.Context, workspaceID string, batchSize int) (int64, error) {
	return 0, nil
}

type wbMockEventBus struct {
	events []*pb.WorkspaceEvent
}

func (m *wbMockEventBus) PublishWorkspaceEvent(ctx context.Context, workspaceID string, event *pb.WorkspaceEvent) error {
	m.events = append(m.events, event)
	return nil
}

func (m *wbMockEventBus) SubscribeWorkspaceEvents(ctx context.Context, workspaceIDs []string) (<-chan *pb.WorkspaceEvent, func(), error) {
	ch := make(chan *pb.WorkspaceEvent)
	return ch, func() { close(ch) }, nil
}

func (m *wbMockEventBus) PublishChatMessage(ctx context.Context, projectID string, msg *pb.ChatMessage) error {
	return nil
}

func (m *wbMockEventBus) SubscribeChatMessages(ctx context.Context, projectID string) (<-chan *pb.ChatMessage, func(), error) {
	ch := make(chan *pb.ChatMessage)
	return ch, func() { close(ch) }, nil
}

func TestWriteBehindBuffer_BatchesUpTo500PreservesOrderAndPublishesAfterFlush(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	projRepo := &wbMockProjectRepo{mockProjectRepository: newMockProjectRepository()}
	actRepo := &wbMockActivityRepo{}
	actRepo.onInsert = func() {
		projRepo.callOrder = append(projRepo.callOrder, "activities")
	}
	bus := &wbMockEventBus{}

	wb := service.NewWriteBehindBuffer(rdb, projRepo, actRepo, bus)
	ctx := context.Background()

	// Enqueue out of dependency order: request first, then folder, then env, then activity
	reqs := make([]*domain.Request, 750)
	for i := 0; i < 750; i++ {
		reqs[i] = &domain.Request{ID: uuid.NewString(), Name: "Req", Type: "rest"}
	}
	if err := wb.EnqueueRequests(ctx, "proj-1", "ws-1", "usr-1", reqs); err != nil {
		t.Fatalf("EnqueueRequests failed: %v", err)
	}
	if err := wb.EnqueueFolders(ctx, "proj-1", "ws-1", "usr-1", []*domain.Folder{{ID: uuid.NewString(), Name: "Fld"}}); err != nil {
		t.Fatalf("EnqueueFolders failed: %v", err)
	}
	if err := wb.EnqueueEnvironments(ctx, "proj-1", "ws-1", "usr-1", []*domain.Environment{{ID: uuid.NewString(), Name: "Env"}}); err != nil {
		t.Fatalf("EnqueueEnvironments failed: %v", err)
	}
	if err := wb.EnqueueActivities(ctx, "proj-1", "ws-1", "usr-1", []*domain.ProjectActivity{{ID: uuid.NewString(), ProjectID: "proj-1", WorkspaceID: "ws-1"}}); err != nil {
		t.Fatalf("EnqueueActivities failed: %v", err)
	}

	// Events must NOT be published before flush
	if len(bus.events) != 0 {
		t.Fatalf("expected 0 events before flush, got %d", len(bus.events))
	}

	if err := wb.Flush(ctx); err != nil {
		t.Fatalf("Flush failed: %v", err)
	}

	// First 500 items are all requests -> SyncRequests(500); second batch of 253 items -> env(1), folder(1), requests(250), activity(1)
	if len(projRepo.syncReqBatches) != 2 || projRepo.syncReqBatches[0] != 500 || projRepo.syncReqBatches[1] != 250 {
		t.Fatalf("expected request batches [500, 250], got %v", projRepo.syncReqBatches)
	}
	if len(projRepo.syncFldBatches) != 1 || projRepo.syncFldBatches[0] != 1 {
		t.Fatalf("expected folder batches [1], got %v", projRepo.syncFldBatches)
	}
	if len(projRepo.syncEnvBatches) != 1 || projRepo.syncEnvBatches[0] != 1 {
		t.Fatalf("expected env batches [1], got %v", projRepo.syncEnvBatches)
	}
	if len(actRepo.insertedBatches) != 1 || actRepo.insertedBatches[0] != 1 {
		t.Fatalf("expected activity batches [1], got %v", actRepo.insertedBatches)
	}

	// In the second batch (which has env + folder + requests + activity), dependency order must be envs -> folders -> requests -> activities
	expectedTail := []string{"requests:500", "envs:1", "folders:1", "requests:250", "activities"}
	if len(projRepo.callOrder) != len(expectedTail) {
		t.Fatalf("expected callOrder %v, got %v", expectedTail, projRepo.callOrder)
	}
	for i := range expectedTail {
		if projRepo.callOrder[i] != expectedTail[i] {
			t.Fatalf("callOrder[%d] = %s, want %s (full: %v)", i, projRepo.callOrder[i], expectedTail[i], projRepo.callOrder)
		}
	}

	// Events published after flush
	if len(bus.events) != 2 {
		t.Fatalf("expected 2 published events (env + activity), got %d", len(bus.events))
	}
}

func TestWriteBehindBuffer_RequeuesOnDBError(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	projRepo := &wbMockProjectRepo{
		mockProjectRepository: newMockProjectRepository(),
		syncReqErr:            errors.New("db temporarily unavailable"),
	}
	wb := service.NewWriteBehindBuffer(rdb, projRepo, &wbMockActivityRepo{}, nil)
	ctx := context.Background()

	_ = wb.EnqueueRequests(ctx, "proj-1", "ws-1", "usr-1", []*domain.Request{
		{ID: uuid.NewString(), Name: "Req 1", Type: "rest"},
	})

	if err := wb.Flush(ctx); err == nil {
		t.Fatal("expected error from Flush when DB fails")
	}

	// Clear DB error and flush again -> item must still be in Redis and succeed now
	projRepo.syncReqErr = nil
	if err := wb.Flush(ctx); err != nil {
		t.Fatalf("retry Flush failed: %v", err)
	}
	if len(projRepo.syncReqBatches) != 1 || projRepo.syncReqBatches[0] != 1 {
		t.Fatalf("expected requeued request to be flushed on retry, got %v", projRepo.syncReqBatches)
	}
}

func TestProjectService_DeleteFlushesWriteBehindBeforeDelete(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	projRepo := &wbMockProjectRepo{mockProjectRepository: newMockProjectRepository()}
	wsRepo := newMockWorkspaceRepository()
	wsID := uuid.NewString()
	projID := uuid.NewString()
	userID := uuid.NewString()
	reqID := uuid.NewString()

	_ = wsRepo.CreateWorkspace(context.Background(), &domain.Workspace{ID: wsID, Name: "WS", Type: "pro", Status: domain.WorkspaceStatusActive})
	_ = wsRepo.CreateWorkspaceUser(context.Background(), &domain.WorkspaceUser{ID: uuid.NewString(), WorkspaceID: wsID, UserID: userID, Role: domain.WorkspaceRoleOwner, Status: domain.WorkspaceStatusActive})
	_ = projRepo.CreateProject(context.Background(), &domain.Project{ID: projID, WorkspaceID: wsID, Name: "Proj", Status: domain.ProjectStatusActive})

	wb := service.NewWriteBehindBuffer(rdb, projRepo, &wbMockActivityRepo{}, nil)
	svc := service.NewProjectService(projRepo, wsRepo)
	svc.(interface{ SetWriteBehind(service.WriteBehindQueue) }).SetWriteBehind(wb)

	ctx := context.Background()
	if _, err := svc.UpsertRequest(ctx, projID, userID, &domain.Request{ID: reqID, Name: "R1", Type: "rest"}); err != nil {
		t.Fatalf("UpsertRequest failed: %v", err)
	}
	if len(projRepo.syncReqBatches) != 0 {
		t.Fatalf("expected UpsertRequest to buffer in Redis instead of writing immediately to DB")
	}

	if err := svc.DeleteRequest(ctx, projID, reqID, userID); err != nil {
		t.Fatalf("DeleteRequest failed: %v", err)
	}

	expected := []string{"requests:1", "delete_req:" + reqID}
	if len(projRepo.callOrder) != 2 || projRepo.callOrder[0] != expected[0] || projRepo.callOrder[1] != expected[1] {
		t.Fatalf("expected flush before delete %v, got %v", expected, projRepo.callOrder)
	}
}
