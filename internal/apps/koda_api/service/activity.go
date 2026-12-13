package service

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	platformdomain "github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"
	platformports "github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

type activityService struct {
	activityRepo  ports.ActivityRepository
	projectRepo   ports.ProjectRepository
	workspaceRepo ports.WorkspaceRepository
	userRepo      platformports.UserRepository
	writeBehind   WriteBehindQueue
}

func NewActivityService(
	activityRepo ports.ActivityRepository,
	projectRepo ports.ProjectRepository,
	workspaceRepo ports.WorkspaceRepository,
	userRepo platformports.UserRepository,
) ports.ActivityService {
	return &activityService{
		activityRepo:  activityRepo,
		projectRepo:   projectRepo,
		workspaceRepo: workspaceRepo,
		userRepo:      userRepo,
	}
}

// SetWriteBehind attaches a Redis write-behind queue for batching activity inserts.
func (s *activityService) SetWriteBehind(wb WriteBehindQueue) {
	s.writeBehind = wb
}

// IsWriteBehindEnabled reports whether activity inserts are buffered via Redis write-behind.
func (s *activityService) IsWriteBehindEnabled() bool {
	return s.writeBehind != nil
}

// loadAccessibleProject verifies the user may access the project and returns the project with its workspace.
func (s *activityService) loadAccessibleProject(ctx context.Context, projectID, userID string) (*domain.Project, *domain.Workspace, error) {
	project, err := s.projectRepo.GetProjectByID(ctx, projectID)
	if err != nil {
		return nil, nil, utils.NewAppError(http.StatusNotFound, "project not found", domain.ErrNotFound)
	}

	member, err := s.workspaceRepo.GetWorkspaceUser(ctx, project.WorkspaceID, userID)
	if err != nil || member.Status == domain.WorkspaceStatusDeleted {
		return nil, nil, domain.ErrUnauthorized
	}
	if member.Role != domain.WorkspaceRoleOwner && member.Role != domain.WorkspaceRoleAdmin {
		pu, err := s.projectRepo.GetProjectUser(ctx, projectID, userID)
		if err != nil || pu == nil {
			return nil, nil, domain.ErrUnauthorized
		}
	}

	ws, err := s.workspaceRepo.GetWorkspaceByID(ctx, project.WorkspaceID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, nil, domain.ErrWorkspaceNotFound
		}
		return nil, nil, utils.NewAppError(http.StatusInternalServerError, "failed to get workspace", err)
	}
	return project, ws, nil
}

func (s *activityService) PushProjectActivities(ctx context.Context, projectID, userID string, activities []*domain.ProjectActivity) ([]string, string, error) {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)
	if projectID == "" || userID == "" || len(activities) == 0 || len(activities) > domain.MaxActivitiesPerPush {
		return nil, "", domain.ErrInvalidInput
	}

	_, ws, err := s.loadAccessibleProject(ctx, projectID, userID)
	if err != nil {
		return nil, "", err
	}

	var u *platformdomain.User
	if s.userRepo != nil {
		u, err = s.userRepo.FindByID(ctx, userID)
		if err != nil {
			if errors.Is(err, domain.ErrUserNotFound) {
				return nil, "", domain.ErrUserNotFound
			}
			return nil, "", utils.NewAppError(http.StatusInternalServerError, "failed to verify user", err)
		}
		if err := u.EnsureProActive(); err != nil {
			return nil, "", err
		}
	} else if err := ws.EnsureWritable(); err != nil {
		return nil, "", err
	}

	actorName := ""
	if u != nil {
		actorName = strings.TrimSpace(u.Name)
		if actorName == "" {
			actorName = u.Email
		}
	}
	if actorName == "" {
		actorName = "Unknown"
	}

	now := time.Now().UTC()
	cutoff := now.Add(-domain.ActivityRetention(ws.Type))

	accepted := make([]string, 0, len(activities))
	toStore := make([]*domain.ProjectActivity, 0, len(activities))
	seen := make(map[string]struct{}, len(activities))

	for _, a := range activities {
		if a == nil {
			continue
		}
		if _, err := uuid.Parse(a.ID); err != nil {
			return nil, "", utils.NewAppError(http.StatusBadRequest, "invalid activity id", domain.ErrInvalidInput)
		}
		if !a.EntityType.Valid() || !a.Action.Valid() {
			return nil, "", utils.NewAppError(http.StatusBadRequest, "invalid activity entity type or action", domain.ErrInvalidInput)
		}
		if len(a.Details) > domain.MaxActivityDetailsBytes || len(a.EntityName) > domain.MaxActivityNameBytes {
			return nil, "", utils.NewAppError(http.StatusBadRequest, "activity entry is too large", domain.ErrInvalidInput)
		}

		if _, dup := seen[a.ID]; dup {
			continue
		}
		seen[a.ID] = struct{}{}

		occurredAt := a.OccurredAt.UTC()
		if occurredAt.IsZero() || occurredAt.After(now) {
			occurredAt = now
		}
		if occurredAt.Before(cutoff) {
			// Already outside the retention window: acknowledge so the client stops retrying, but do not store it.
			log.Debug().Str("activity_id", a.ID).Str("project_id", projectID).Msg("Dropping activity older than the retention window")
			accepted = append(accepted, a.ID)
			continue
		}

		entityID := ""
		if _, err := uuid.Parse(a.EntityID); err == nil {
			entityID = a.EntityID
		}

		toStore = append(toStore, &domain.ProjectActivity{
			ID:          a.ID,
			WorkspaceID: ws.ID,
			ProjectID:   projectID,
			EntityType:  a.EntityType,
			EntityID:    entityID,
			Action:      a.Action,
			EntityName:  a.EntityName,
			Details:     a.Details,
			ActorID:     userID,
			ActorName:   actorName,
			OccurredAt:  occurredAt,
		})
		accepted = append(accepted, a.ID)
	}

	if s.writeBehind != nil && len(toStore) > 0 {
		if err := s.writeBehind.EnqueueActivities(ctx, projectID, ws.ID, userID, toStore); err == nil {
			return accepted, ws.ID, nil
		} else {
			log.Warn().Err(err).Str("project_id", projectID).Msg("Write-behind activity enqueue failed, falling back to direct DB insert")
		}
	}

	if err := s.activityRepo.InsertProjectActivities(ctx, toStore); err != nil {
		log.Error().Err(err).Str("project_id", projectID).Msg("Failed to store project activities")
		return nil, "", utils.NewAppError(http.StatusInternalServerError, "failed to store activities", err)
	}
	return accepted, ws.ID, nil
}

func (s *activityService) PullProjectActivities(ctx context.Context, projectID, userID, cursor string, limit int) (*domain.ActivityPage, error) {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)
	if projectID == "" || userID == "" {
		return nil, domain.ErrInvalidInput
	}
	if limit <= 0 {
		limit = domain.DefaultActivityPageLimit
	}
	if limit > domain.MaxActivityPageLimit {
		limit = domain.MaxActivityPageLimit
	}

	after, err := DecodeActivityCursor(cursor)
	if err != nil {
		return nil, utils.NewAppError(http.StatusBadRequest, "invalid cursor", domain.ErrInvalidInput)
	}

	_, ws, err := s.loadAccessibleProject(ctx, projectID, userID)
	if err != nil {
		return nil, err
	}
	cutoff := time.Now().UTC().Add(-domain.ActivityRetention(ws.Type))

	rows, err := s.activityRepo.ListProjectActivities(ctx, projectID, cutoff, after, limit+1)
	if err != nil {
		log.Error().Err(err).Str("project_id", projectID).Msg("Failed to list project activities")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to retrieve activities", err)
	}

	page := &domain.ActivityPage{Activities: rows}
	if len(rows) > limit {
		page.Activities = rows[:limit]
		page.HasMore = true
	}
	if n := len(page.Activities); n > 0 {
		last := page.Activities[n-1]
		page.NextCursor = EncodeActivityCursor(domain.ActivityCursor{CreatedAt: last.CreatedAt, ID: last.ID})
	} else {
		page.NextCursor = cursor
	}
	return page, nil
}

func (s *activityService) PurgeExpiredActivities(ctx context.Context) (int64, error) {
	return s.activityRepo.PurgeExpiredProjectActivities(ctx, "", 1000)
}

func (s *activityService) PurgeWorkspaceActivities(ctx context.Context, workspaceID string) (int64, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	if workspaceID == "" {
		return 0, domain.ErrInvalidInput
	}
	return s.activityRepo.PurgeExpiredProjectActivities(ctx, workspaceID, 1000)
}

// EncodeActivityCursor turns a (created_at, id) position into an opaque cursor string.
func EncodeActivityCursor(c domain.ActivityCursor) string {
	raw := c.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + c.ID
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// DecodeActivityCursor parses a cursor produced by EncodeActivityCursor. An empty cursor means "from the start".
func DecodeActivityCursor(cursor string) (*domain.ActivityCursor, error) {
	cursor = strings.TrimSpace(cursor)
	if cursor == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return nil, err
	}
	parts := strings.SplitN(string(raw), "|", 2)
	if len(parts) != 2 {
		return nil, errors.New("malformed cursor")
	}
	createdAt, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return nil, err
	}
	if _, err := uuid.Parse(parts[1]); err != nil {
		return nil, err
	}
	return &domain.ActivityCursor{CreatedAt: createdAt, ID: parts[1]}, nil
}

// StartActivityCleaner purges expired activity history once at startup and then daily at 02:00 UTC.
func StartActivityCleaner(ctx context.Context, svc ports.ActivityService) {
	run := func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		deleted, err := svc.PurgeExpiredActivities(cleanupCtx)
		if err != nil {
			log.Error().Err(err).Msg("Error during project activity history purge")
		} else if deleted > 0 {
			log.Info().Int64("count", deleted).Msg("Purged expired project activity history")
		}
	}

	go func() {
		log.Info().Msg("Activity history cleaner background worker initialized")
		run()
		for {
			now := time.Now().UTC()
			nextRun := time.Date(now.Year(), now.Month(), now.Day(), 2, 0, 0, 0, time.UTC)
			if !nextRun.After(now) {
				nextRun = nextRun.Add(24 * time.Hour)
			}
			select {
			case <-ctx.Done():
				log.Info().Msg("Activity history cleaner stopped")
				return
			case <-time.After(nextRun.Sub(now)):
				run()
			}
		}
	}()
}
