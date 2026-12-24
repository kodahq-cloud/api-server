package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"

	sq "github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"
)

type activityRepository struct {
	db      *sqlx.DB
	builder sq.StatementBuilderType
}

func NewActivityRepository(db *sqlx.DB) ports.ActivityRepository {
	return &activityRepository{
		db:      db,
		builder: sq.StatementBuilder.PlaceholderFormat(sq.Dollar),
	}
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (r *activityRepository) InsertProjectActivities(ctx context.Context, activities []*domain.ProjectActivity) error {
	if len(activities) == 0 {
		return nil
	}

	insert := r.builder.
		Insert("api.project_activities").
		Columns("id", "workspace_id", "project_id", "entity_type", "entity_id", "action", "entity_name", "details", "actor_id", "actor_name", "occurred_at")
	for _, a := range activities {
		insert = insert.Values(
			a.ID, a.WorkspaceID, a.ProjectID, string(a.EntityType), nullIfEmpty(a.EntityID), string(a.Action),
			a.EntityName, a.Details, a.ActorID, a.ActorName, a.OccurredAt,
		)
	}
	query, args, err := insert.Suffix("ON CONFLICT (id) DO NOTHING").ToSql()
	if err != nil {
		return fmt.Errorf("failed to build insert project activities query: %w", err)
	}
	if _, err := r.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("failed to insert project activities: %w", err)
	}
	return nil
}

func (r *activityRepository) ListProjectActivities(ctx context.Context, projectID string, cutoff time.Time, after *domain.ActivityCursor, limit int) ([]*domain.ProjectActivity, error) {
	sel := r.builder.
		Select(
			"id", "workspace_id", "project_id", "entity_type",
			"COALESCE(entity_id::text, '') AS entity_id", "action",
			"COALESCE(entity_name, '') AS entity_name", "COALESCE(details, '') AS details",
			"actor_id", "actor_name", "occurred_at", "created_at",
		).
		From("api.project_activities").
		Where(sq.Eq{"project_id": projectID}).
		Where(sq.GtOrEq{"occurred_at": cutoff})
	if after != nil {
		sel = sel.Where("(created_at, id) > (?, ?::uuid)", after.CreatedAt, after.ID)
	}
	query, args, err := sel.OrderBy("created_at ASC", "id ASC").Limit(uint64(limit)).ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build list project activities query: %w", err)
	}

	var rows []*domain.ProjectActivity
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, fmt.Errorf("failed to list project activities: %w", err)
	}
	return rows, nil
}

func (r *activityRepository) PurgeExpiredProjectActivities(ctx context.Context, workspaceID string, batchSize int) (int64, error) {
	if batchSize <= 0 {
		batchSize = 1000
	}
	const query = `
		DELETE FROM api.project_activities WHERE id IN (
			SELECT pa.id
			FROM api.project_activities pa
			WHERE ($1::uuid IS NULL OR pa.workspace_id = $1::uuid)
			  AND pa.occurred_at < $2::timestamptz - ($3::double precision * interval '1 second')
			LIMIT $4
		)`

	now := time.Now().UTC()
	var total int64
	for {
		res, err := r.db.ExecContext(ctx, query,
			nullIfEmpty(workspaceID), now,
			domain.ActivityRetentionPro.Seconds(), batchSize)
		if err != nil {
			return total, fmt.Errorf("failed to purge expired project activities: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return total, fmt.Errorf("failed to read purged row count: %w", err)
		}
		total += n
		if n < int64(batchSize) {
			return total, nil
		}
		if err := ctx.Err(); err != nil {
			return total, err
		}
	}
}
