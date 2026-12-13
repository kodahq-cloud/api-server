package ports

import (
	"context"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
)

// ActivityRepository persists project activity history.
type ActivityRepository interface {
	// InsertProjectActivities stores entries; entries whose ID already exists are ignored (idempotent pushes).
	InsertProjectActivities(ctx context.Context, activities []*domain.ProjectActivity) error
	// ListProjectActivities returns entries with occurred_at >= cutoff ordered by (created_at, id), after the cursor when given.
	ListProjectActivities(ctx context.Context, projectID string, cutoff time.Time, after *domain.ActivityCursor, limit int) ([]*domain.ProjectActivity, error)
	// PurgeExpiredProjectActivities deletes entries older than the retention of their workspace type.
	// An empty workspaceID purges every workspace. It returns the number of deleted rows.
	PurgeExpiredProjectActivities(ctx context.Context, workspaceID string, batchSize int) (int64, error)
}

// ActivityService implements pushing and pulling of project activity history.
type ActivityService interface {
	// PushProjectActivities stores client-created entries. It returns the IDs the client can mark as synced
	// and the workspace ID of the project.
	PushProjectActivities(ctx context.Context, projectID, userID string, activities []*domain.ProjectActivity) (acceptedIDs []string, workspaceID string, err error)
	PullProjectActivities(ctx context.Context, projectID, userID, cursor string, limit int) (*domain.ActivityPage, error)
	// PurgeExpiredActivities deletes history older than the retention window in every workspace.
	PurgeExpiredActivities(ctx context.Context) (int64, error)
	// PurgeWorkspaceActivities deletes history older than the retention window in a single workspace.
	PurgeWorkspaceActivities(ctx context.Context, workspaceID string) (int64, error)
}
