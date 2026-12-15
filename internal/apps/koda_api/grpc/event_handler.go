package grpc

import (

	platformdomain "github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"

	"github.com/rs/zerolog/log"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"
)

type EventHandler struct {
	pb.UnimplementedEventServiceServer
	eventBus         ports.EventBus
	workspaceService ports.WorkspaceService
}

func NewEventHandler(eventBus ports.EventBus, workspaceService ports.WorkspaceService) *EventHandler {
	return &EventHandler{
		eventBus:         eventBus,
		workspaceService: workspaceService,
	}
}

func (h *EventHandler) StreamEvents(req *pb.StreamEventsRequest, stream pb.EventService_StreamEventsServer) error {
	ctx := stream.Context()
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	wsIDs := req.GetWorkspaceIds()
	workspaces, err := h.workspaceService.ListUserWorkspaces(ctx, payload.UserID, nil)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to verify workspace access")
	}

	allowedWorkspaces := make(map[string]struct{}, len(workspaces))
	for _, ws := range workspaces {
		allowedWorkspaces[ws.ID] = struct{}{}
	}

	if len(wsIDs) == 0 {
		for _, ws := range workspaces {
			wsIDs = append(wsIDs, ws.ID)
		}
	} else {
		for _, requestedID := range wsIDs {
			if _, ok := allowedWorkspaces[requestedID]; !ok {
				return status.Errorf(codes.PermissionDenied, "unauthorized to stream events for workspace %s", requestedID)
			}
		}
	}

	if len(wsIDs) == 0 {
		// No workspaces to listen to yet, just wait until context closes
		<-ctx.Done()
		return ctx.Err()
	}

	if h.eventBus == nil {
		return status.Errorf(codes.Unavailable, "event bus is not available")
	}

	eventChan, cleanup, err := h.eventBus.SubscribeWorkspaceEvents(ctx, wsIDs)
	if err != nil {
		log.Error().Err(err).Strs("workspaces", wsIDs).Msg("Failed to subscribe to workspace events")
		return status.Errorf(codes.Internal, "failed to subscribe to workspace events: %v", err)
	}
	defer cleanup()

	log.Info().Str("user_id", payload.UserID).Strs("workspaces", wsIDs).Msg("gRPC Live Event Stream started")

	for {
		select {
		case <-ctx.Done():
			log.Info().Str("user_id", payload.UserID).Msg("gRPC Live Event Stream client disconnected")
			return ctx.Err()
		case event, ok := <-eventChan:
			if !ok {
				return nil
			}

			if err := stream.Send(event); err != nil {
				log.Warn().Err(err).Str("user_id", payload.UserID).Msg("Failed to send event over gRPC stream")
				return err
			}
		}
	}
}
