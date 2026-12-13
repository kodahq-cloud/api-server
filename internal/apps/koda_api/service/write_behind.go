package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"
	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"

	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog/log"
)

const (
	writeBehindQueueKey      = "koda-api:write_behind:queue"
	writeBehindFlushInterval = 4 * time.Second
	writeBehindMaxBatchSize  = 500
)

type writeBehindKind string

const (
	writeBehindKindEnv      writeBehindKind = "env"
	writeBehindKindFolder   writeBehindKind = "folder"
	writeBehindKindRequest  writeBehindKind = "request"
	writeBehindKindActivity writeBehindKind = "activity"
)

type writeBehindItem struct {
	Kind        writeBehindKind         `json:"kind"`
	ProjectID   string                  `json:"project_id"`
	WorkspaceID string                  `json:"workspace_id,omitempty"`
	UserID      string                  `json:"user_id,omitempty"`
	Environment *domain.Environment     `json:"environment,omitempty"`
	Folder      *domain.Folder          `json:"folder,omitempty"`
	Request     *domain.Request         `json:"request,omitempty"`
	Activity    *domain.ProjectActivity `json:"activity,omitempty"`
}

// WriteBehindQueue buffers high-frequency writes in Redis and flushes them
// to PostgreSQL in batches of up to 500 items every 4 seconds.
type WriteBehindQueue interface {
	EnqueueEnvironments(ctx context.Context, projectID, workspaceID, userID string, envs []*domain.Environment) error
	EnqueueFolders(ctx context.Context, projectID, workspaceID, userID string, folders []*domain.Folder) error
	EnqueueRequests(ctx context.Context, projectID, workspaceID, userID string, requests []*domain.Request) error
	EnqueueActivities(ctx context.Context, projectID, workspaceID, userID string, activities []*domain.ProjectActivity) error
	Flush(ctx context.Context) error
}

type WriteBehindBuffer struct {
	redisClient  *redis.Client
	projectRepo  ports.ProjectRepository
	activityRepo ports.ActivityRepository
	eventBus     ports.EventBus
	readCache    ProjectReadCache

	flushInterval time.Duration
	maxBatchSize  int

	flushMu   sync.Mutex
	triggerCh chan struct{}
	stopCh    chan struct{}
	doneCh    chan struct{}
	startOnce sync.Once
	stopOnce  sync.Once
}

// SetReadCache attaches a ProjectReadCache to invalidate after flushing a project's batch.
func (w *WriteBehindBuffer) SetReadCache(rc ProjectReadCache) {
	w.readCache = rc
}

// NewWriteBehindBuffer creates a Redis-backed write-behind buffer for batching database writes.
func NewWriteBehindBuffer(
	redisClient *redis.Client,
	projectRepo ports.ProjectRepository,
	activityRepo ports.ActivityRepository,
	eventBus ports.EventBus,
) *WriteBehindBuffer {
	return &WriteBehindBuffer{
		redisClient:   redisClient,
		projectRepo:   projectRepo,
		activityRepo:  activityRepo,
		eventBus:      eventBus,
		flushInterval: writeBehindFlushInterval,
		maxBatchSize:  writeBehindMaxBatchSize,
		triggerCh:     make(chan struct{}, 1),
		stopCh:        make(chan struct{}),
		doneCh:        make(chan struct{}),
	}
}

var popBatchLua = redis.NewScript(`
local key = KEYS[1]
local count = tonumber(ARGV[1])
local items = redis.call('LRANGE', key, 0, count - 1)
if #items > 0 then
	redis.call('LTRIM', key, #items, -1)
end
return items
`)

// Start launches the background flush worker (every 4s or when batch reaches 500).
func (w *WriteBehindBuffer) Start(ctx context.Context) {
	if w == nil || w.redisClient == nil {
		return
	}
	w.startOnce.Do(func() {
		go func() {
			defer close(w.doneCh)
			ticker := time.NewTicker(w.flushInterval)
			defer ticker.Stop()

			log.Info().
				Dur("flush_interval", w.flushInterval).
				Int("max_batch_size", w.maxBatchSize).
				Msg("Redis write-behind buffer worker started")

			for {
				select {
				case <-w.stopCh:
					return
				case <-ctx.Done():
					return
				case <-ticker.C:
					w.flushLoop(ctx)
				case <-w.triggerCh:
					w.flushLoop(ctx)
				}
			}
		}()
	})
}

// Stop signals the worker to stop and flushes all remaining buffered items to PostgreSQL.
func (w *WriteBehindBuffer) Stop(ctx context.Context) {
	if w == nil || w.redisClient == nil {
		return
	}
	w.stopOnce.Do(func() {
		close(w.stopCh)
	})
	select {
	case <-w.doneCh:
	case <-ctx.Done():
	}
	if err := w.Flush(ctx); err != nil {
		log.Error().Err(err).Msg("Failed to flush remaining write-behind items on shutdown")
	}
}

func (w *WriteBehindBuffer) flushLoop(ctx context.Context) {
	flushCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := w.Flush(flushCtx); err != nil {
		log.Error().Err(err).Msg("Write-behind buffer flush failed")
	}
}

func (w *WriteBehindBuffer) enqueue(ctx context.Context, items []writeBehindItem) error {
	if w == nil || w.redisClient == nil {
		return fmt.Errorf("redis write-behind buffer not initialized")
	}
	if len(items) == 0 {
		return nil
	}

	raw := make([]any, 0, len(items))
	for _, item := range items {
		b, err := json.Marshal(item)
		if err != nil {
			return fmt.Errorf("failed to marshal write-behind item: %w", err)
		}
		raw = append(raw, string(b))
	}

	newLen, err := w.redisClient.RPush(ctx, writeBehindQueueKey, raw...).Result()
	if err != nil {
		return fmt.Errorf("failed to enqueue write-behind items to redis: %w", err)
	}

	if int(newLen) >= w.maxBatchSize {
		select {
		case w.triggerCh <- struct{}{}:
		default:
		}
	}
	return nil
}

func (w *WriteBehindBuffer) EnqueueEnvironments(ctx context.Context, projectID, workspaceID, userID string, envs []*domain.Environment) error {
	items := make([]writeBehindItem, 0, len(envs))
	for _, env := range envs {
		if env == nil {
			continue
		}
		items = append(items, writeBehindItem{
			Kind:        writeBehindKindEnv,
			ProjectID:   projectID,
			WorkspaceID: workspaceID,
			UserID:      userID,
			Environment: env,
		})
	}
	return w.enqueue(ctx, items)
}

func (w *WriteBehindBuffer) EnqueueFolders(ctx context.Context, projectID, workspaceID, userID string, folders []*domain.Folder) error {
	items := make([]writeBehindItem, 0, len(folders))
	for _, f := range folders {
		if f == nil {
			continue
		}
		items = append(items, writeBehindItem{
			Kind:        writeBehindKindFolder,
			ProjectID:   projectID,
			WorkspaceID: workspaceID,
			UserID:      userID,
			Folder:      f,
		})
	}
	return w.enqueue(ctx, items)
}

func (w *WriteBehindBuffer) EnqueueRequests(ctx context.Context, projectID, workspaceID, userID string, requests []*domain.Request) error {
	items := make([]writeBehindItem, 0, len(requests))
	for _, r := range requests {
		if r == nil {
			continue
		}
		items = append(items, writeBehindItem{
			Kind:        writeBehindKindRequest,
			ProjectID:   projectID,
			WorkspaceID: workspaceID,
			UserID:      userID,
			Request:     r,
		})
	}
	return w.enqueue(ctx, items)
}

func (w *WriteBehindBuffer) EnqueueActivities(ctx context.Context, projectID, workspaceID, userID string, activities []*domain.ProjectActivity) error {
	items := make([]writeBehindItem, 0, len(activities))
	for _, a := range activities {
		if a == nil {
			continue
		}
		items = append(items, writeBehindItem{
			Kind:        writeBehindKindActivity,
			ProjectID:   projectID,
			WorkspaceID: workspaceID,
			UserID:      userID,
			Activity:    a,
		})
	}
	return w.enqueue(ctx, items)
}

// Flush drains the Redis write-behind queue in batches of up to maxBatchSize (500)
// and writes them to PostgreSQL in dependency order (environments -> folders -> requests -> activities).
func (w *WriteBehindBuffer) Flush(ctx context.Context) error {
	if w == nil || w.redisClient == nil {
		return nil
	}

	w.flushMu.Lock()
	defer w.flushMu.Unlock()

	for {
		res, err := popBatchLua.Run(ctx, w.redisClient, []string{writeBehindQueueKey}, w.maxBatchSize).StringSlice()
		if err != nil && err != redis.Nil {
			return fmt.Errorf("failed to pop write-behind batch from redis: %w", err)
		}
		if len(res) == 0 {
			return nil
		}

		if err := w.flushBatch(ctx, res); err != nil {
			// Re-queue failed raw items so no writes are lost on transient DB errors.
			requeue := make([]any, len(res))
			for i, s := range res {
				requeue[i] = s
			}
			_ = w.redisClient.RPush(context.Background(), writeBehindQueueKey, requeue...).Err()
			return err
		}

		if len(res) < w.maxBatchSize {
			return nil
		}
	}
}

type projectBatch struct {
	workspaceID string
	userID      string
	envs        []*domain.Environment
	folders     []*domain.Folder
	requests    []*domain.Request
	activities  []*domain.ProjectActivity
}

func (w *WriteBehindBuffer) flushBatch(ctx context.Context, rawItems []string) error {
	var projectOrder []string
	byProject := make(map[string]*projectBatch)

	getProj := func(projectID, workspaceID, userID string) *projectBatch {
		pb, ok := byProject[projectID]
		if !ok {
			pb = &projectBatch{workspaceID: workspaceID, userID: userID}
			byProject[projectID] = pb
			projectOrder = append(projectOrder, projectID)
		} else {
			if pb.workspaceID == "" {
				pb.workspaceID = workspaceID
			}
			if pb.userID == "" {
				pb.userID = userID
			}
		}
		return pb
	}

	for _, raw := range rawItems {
		var item writeBehindItem
		if err := json.Unmarshal([]byte(raw), &item); err != nil {
			log.Warn().Err(err).Msg("Skipping malformed write-behind item")
			continue
		}
		pb := getProj(item.ProjectID, item.WorkspaceID, item.UserID)
		switch item.Kind {
		case writeBehindKindEnv:
			if item.Environment != nil {
				pb.envs = append(pb.envs, item.Environment)
			}
		case writeBehindKindFolder:
			if item.Folder != nil {
				pb.folders = append(pb.folders, item.Folder)
			}
		case writeBehindKindRequest:
			if item.Request != nil {
				pb.requests = append(pb.requests, item.Request)
			}
		case writeBehindKindActivity:
			if item.Activity != nil {
				pb.activities = append(pb.activities, item.Activity)
			}
		}
	}

	const maxConcurrentProjects = 8
	if len(projectOrder) <= 1 {
		for _, projectID := range projectOrder {
			if err := w.flushProjectBatch(ctx, projectID, byProject[projectID]); err != nil {
				return err
			}
		}
	} else {
		sem := make(chan struct{}, maxConcurrentProjects)
		var wg sync.WaitGroup
		var errMu sync.Mutex
		var firstErr error

		for _, projectID := range projectOrder {
			pid := projectID
			batch := byProject[pid]
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				if err := w.flushProjectBatch(ctx, pid, batch); err != nil {
					errMu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					errMu.Unlock()
				}
			}()
		}
		wg.Wait()
		if firstErr != nil {
			return firstErr
		}
	}

	log.Info().Int("items", len(rawItems)).Int("projects", len(projectOrder)).Msg("Flushed write-behind batch to PostgreSQL")
	return nil
}

func (w *WriteBehindBuffer) flushProjectBatch(ctx context.Context, projectID string, batch *projectBatch) error {
	mutatedCollection := false

	// 1. Environments
	if len(batch.envs) > 0 && w.projectRepo != nil {
		if err := w.projectRepo.SyncEnvironments(ctx, projectID, batch.envs); err != nil {
			return fmt.Errorf("write-behind SyncEnvironments failed for project %s: %w", projectID, err)
		}
		mutatedCollection = true
		w.publishEnvEvent(ctx, projectID, batch)
	}

	// 2. Folders (must run before Requests so validFolderIDs resolves newly created folders)
	if len(batch.folders) > 0 && w.projectRepo != nil {
		if err := w.projectRepo.SyncFolders(ctx, projectID, batch.folders); err != nil {
			return fmt.Errorf("write-behind SyncFolders failed for project %s: %w", projectID, err)
		}
		mutatedCollection = true
	}

	// 3. Requests
	if len(batch.requests) > 0 && w.projectRepo != nil {
		if err := w.projectRepo.SyncRequests(ctx, projectID, batch.requests); err != nil {
			return fmt.Errorf("write-behind SyncRequests failed for project %s: %w", projectID, err)
		}
		mutatedCollection = true
	}

	if mutatedCollection && w.readCache != nil {
		w.readCache.InvalidateProject(ctx, projectID)
	}

	// 4. Activity History
	if len(batch.activities) > 0 && w.activityRepo != nil {
		if err := w.activityRepo.InsertProjectActivities(ctx, batch.activities); err != nil {
			return fmt.Errorf("write-behind InsertProjectActivities failed for project %s: %w", projectID, err)
		}
		w.publishActivityEvent(ctx, projectID, batch)
	}

	return nil
}

func (w *WriteBehindBuffer) publishEnvEvent(ctx context.Context, projectID string, batch *projectBatch) {
	if w.eventBus == nil || batch.workspaceID == "" {
		return
	}
	envJSON, _ := json.Marshal(batch.envs)
	_ = w.eventBus.PublishWorkspaceEvent(ctx, batch.workspaceID, &pb.WorkspaceEvent{
		EventId:     projectID,
		Type:        pb.EventType_EVENT_TYPE_ENVIRONMENT_UPSERTED,
		WorkspaceId: batch.workspaceID,
		UserId:      batch.userID,
		PayloadJson: string(envJSON),
		Timestamp:   time.Now().UTC().Unix(),
	})
}

func (w *WriteBehindBuffer) publishActivityEvent(ctx context.Context, projectID string, batch *projectBatch) {
	if w.eventBus == nil || batch.workspaceID == "" {
		return
	}
	eventPayload, _ := json.Marshal(map[string]string{"project_id": projectID})
	_ = w.eventBus.PublishWorkspaceEvent(ctx, batch.workspaceID, &pb.WorkspaceEvent{
		EventId:     projectID,
		Type:        pb.EventType_EVENT_TYPE_PROJECT_ACTIVITY,
		WorkspaceId: batch.workspaceID,
		UserId:      batch.userID,
		PayloadJson: string(eventPayload),
		Timestamp:   time.Now().UTC().Unix(),
	})
}
