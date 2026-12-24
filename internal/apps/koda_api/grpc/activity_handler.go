package grpc

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	platformdomain "github.com/kodahq-cloud/api-server/internal/platform/domain"
	platformgrpc "github.com/kodahq-cloud/api-server/internal/platform/grpc"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"
)

// activityStatusError maps activity service errors to gRPC status codes.
func activityStatusError(err error) error {
	switch {
	case errors.Is(err, domain.ErrWorkspaceExpired),
		errors.Is(err, platformdomain.ErrUserSubscriptionExpired),
		errors.Is(err, platformdomain.ErrProSubscriptionRequired):
		return platformgrpc.ToStatusError(err)
	case errors.Is(err, domain.ErrInvalidInput):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrUnauthorized):
		return status.Error(codes.PermissionDenied, "unauthorized access to this project")
	case errors.Is(err, domain.ErrNotFound), errors.Is(err, domain.ErrWorkspaceNotFound):
		return status.Error(codes.NotFound, "project not found")
	default:
		return platformgrpc.ToStatusError(err)
	}
}

func pbActivityToDomain(a *pb.ProjectActivity) *domain.ProjectActivity {
	if a == nil {
		return nil
	}
	occurredAt, _ := time.Parse(time.RFC3339Nano, a.GetOccurredAt())
	return &domain.ProjectActivity{
		ID:         a.GetId(),
		EntityType: domain.ActivityEntityType(a.GetEntityType()),
		EntityID:   a.GetEntityId(),
		Action:     domain.ActivityAction(a.GetAction()),
		EntityName: a.GetEntityName(),
		Details:    a.GetDetails(),
		OccurredAt: occurredAt,
	}
}

func domainActivityToPB(a *domain.ProjectActivity) *pb.ProjectActivity {
	return &pb.ProjectActivity{
		Id:          a.ID,
		ProjectId:   a.ProjectID,
		WorkspaceId: a.WorkspaceID,
		EntityType:  string(a.EntityType),
		EntityId:    a.EntityID,
		Action:      string(a.Action),
		EntityName:  a.EntityName,
		Details:     a.Details,
		ActorId:     a.ActorID,
		ActorName:   a.ActorName,
		OccurredAt:  a.OccurredAt.UTC().Format(time.RFC3339Nano),
		CreatedAt:   a.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
}

func (h *ProjectHandler) PushProjectActivities(ctx context.Context, req *pb.PushProjectActivitiesRequest) (*pb.PushProjectActivitiesResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	activities := make([]*domain.ProjectActivity, 0, len(req.GetActivities()))
	for _, pa := range req.GetActivities() {
		if a := pbActivityToDomain(pa); a != nil {
			activities = append(activities, a)
		}
	}

	accepted, workspaceID, err := h.activityService.PushProjectActivities(ctx, req.GetProjectId(), payload.UserID, activities)
	if err != nil {
		return nil, activityStatusError(err)
	}

	if h.eventBus != nil && workspaceID != "" && len(accepted) > 0 && !isWriteBehindActive(h.activityService) {
		// The event only carries the project ID: it reaches every workspace member, but entries are pulled with an access check.
		eventPayload, _ := json.Marshal(map[string]string{"project_id": req.GetProjectId()})
		eventID, err := uuid.NewV7()
		if err != nil {
			eventID = uuid.Must(uuid.NewRandom())
		}
		_ = h.eventBus.PublishWorkspaceEvent(ctx, workspaceID, &pb.WorkspaceEvent{
			EventId:     eventID.String(),
			Type:        pb.EventType_EVENT_TYPE_PROJECT_ACTIVITY,
			WorkspaceId: workspaceID,
			UserId:      payload.UserID,
			PayloadJson: string(eventPayload),
			Timestamp:   time.Now().UTC().Unix(),
		})
	}

	return &pb.PushProjectActivitiesResponse{AcceptedIds: accepted}, nil
}

func (h *ProjectHandler) PullProjectActivities(ctx context.Context, req *pb.PullProjectActivitiesRequest) (*pb.PullProjectActivitiesResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	page, err := h.activityService.PullProjectActivities(ctx, req.GetProjectId(), payload.UserID, req.GetCursor(), int(req.GetLimit()))
	if err != nil {
		return nil, activityStatusError(err)
	}

	out := make([]*pb.ProjectActivity, 0, len(page.Activities))
	for _, a := range page.Activities {
		out = append(out, domainActivityToPB(a))
	}
	return &pb.PullProjectActivitiesResponse{
		Activities: out,
		NextCursor: page.NextCursor,
		HasMore:    page.HasMore,
	}, nil
}
