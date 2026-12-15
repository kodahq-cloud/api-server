package grpc

import (
	"context"
	"errors"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	platformdomain "github.com/kodahq-cloud/api-server/internal/platform/domain"
	platformgrpc "github.com/kodahq-cloud/api-server/internal/platform/grpc"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"

	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"
	"github.com/rs/zerolog/log"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ChatHandler struct {
	pb.UnimplementedChatServiceServer
	chatService ports.ChatService
	eventBus    ports.EventBus
}

func NewChatHandler(chatService ports.ChatService, eventBus ports.EventBus) *ChatHandler {
	return &ChatHandler{
		chatService: chatService,
		eventBus:    eventBus,
	}
}

func domainChatMessageToPB(m *domain.ChatMessage) *pb.ChatMessage {
	if m == nil {
		return nil
	}

	mentions := make([]*pb.ChatMention, len(m.Mentions))
	for i, men := range m.Mentions {
		mentions[i] = &pb.ChatMention{
			Id:         men.ID,
			Type:       string(men.Type),
			TargetId:   men.TargetID,
			TargetName: men.TargetName,
			Display:    men.Display,
		}
	}

	return &pb.ChatMessage{
		Id:               m.ID,
		ProjectId:        m.ProjectID,
		SenderId:         m.SenderID,
		SenderName:       m.SenderName,
		EncryptedContent: m.EncryptedContent,
		Mentions:         mentions,
		CreatedAt:        m.CreatedAt.Format(time.RFC3339Nano),
	}
}

func (h *ChatHandler) SendMessage(ctx context.Context, req *pb.SendMessageRequest) (*pb.SendMessageResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	mentions := make([]*domain.ChatMention, len(req.GetMentions()))
	for i, m := range req.GetMentions() {
		mentions[i] = &domain.ChatMention{
			ID:         m.GetId(),
			Type:       domain.ChatMentionType(m.GetType()),
			TargetID:   m.GetTargetId(),
			TargetName: m.GetTargetName(),
			Display:    m.GetDisplay(),
		}
	}

	msg, err := h.chatService.SendMessage(ctx, req.GetProjectId(), payload.UserID, "", req.GetEncryptedContent(), mentions)
	if err != nil {
		if errors.Is(err, domain.ErrUnauthorized) {
			return nil, status.Errorf(codes.PermissionDenied, "unauthorized to send message to this project")
		}
		if errors.Is(err, domain.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "project not found")
		}
		if errors.Is(err, domain.ErrInvalidInput) {
			return nil, status.Errorf(codes.InvalidArgument, "invalid input")
		}
		return nil, platformgrpc.ToStatusError(err)
	}

	return &pb.SendMessageResponse{
		Message: domainChatMessageToPB(msg),
	}, nil
}

func (h *ChatHandler) GetMessages(ctx context.Context, req *pb.GetMessagesRequest) (*pb.GetMessagesResponse, error) {
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	messages, nextCursor, hasMore, err := h.chatService.GetMessages(ctx, req.GetProjectId(), payload.UserID, req.GetCursor(), int(req.GetLimit()))
	if err != nil {
		if errors.Is(err, domain.ErrUnauthorized) {
			return nil, status.Errorf(codes.PermissionDenied, "unauthorized to view messages for this project")
		}
		if errors.Is(err, domain.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "project not found")
		}
		return nil, status.Errorf(codes.Internal, "%v", err)
	}

	pbMsgs := make([]*pb.ChatMessage, len(messages))
	for i, m := range messages {
		pbMsgs[i] = domainChatMessageToPB(m)
	}

	return &pb.GetMessagesResponse{
		Messages:   pbMsgs,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

func (h *ChatHandler) StreamChatMessages(req *pb.StreamChatRequest, stream pb.ChatService_StreamChatMessagesServer) error {
	ctx := stream.Context()
	payload, ok := platformdomain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	projectID := req.GetProjectId()
	if projectID == "" {
		return status.Errorf(codes.InvalidArgument, "project_id is required")
	}

	if h.chatService != nil {
		if _, _, _, err := h.chatService.GetMessages(ctx, projectID, payload.UserID, "", 1); err != nil {
			if errors.Is(err, domain.ErrUnauthorized) {
				return status.Errorf(codes.PermissionDenied, "unauthorized to stream messages for this project")
			}
			if errors.Is(err, domain.ErrNotFound) {
				return status.Errorf(codes.NotFound, "project not found")
			}
			return status.Errorf(codes.Internal, "failed to verify project access")
		}
	}

	if h.eventBus == nil {
		return status.Errorf(codes.Unavailable, "event bus is not available")
	}

	msgChan, cleanup, err := h.eventBus.SubscribeChatMessages(ctx, projectID)
	if err != nil {
		log.Error().Err(err).Str("project_id", projectID).Msg("Failed to subscribe to chat messages")
		return status.Errorf(codes.Internal, "failed to subscribe to chat stream: %v", err)
	}
	defer cleanup()

	log.Info().Str("user_id", payload.UserID).Str("project_id", projectID).Msg("gRPC Live Chat Stream started")

	for {
		select {
		case <-ctx.Done():
			log.Info().Str("user_id", payload.UserID).Str("project_id", projectID).Msg("gRPC Live Chat Stream client disconnected")
			return ctx.Err()
		case msg, ok := <-msgChan:
			if !ok {
				return nil
			}

			if err := stream.Send(msg); err != nil {
				log.Warn().Err(err).Str("user_id", payload.UserID).Msg("Failed to send chat message over gRPC stream")
				return err
			}
		}
	}
}
