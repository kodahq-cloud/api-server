package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	platformdomain "github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"
	platformports "github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"

	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"
	"github.com/rs/zerolog/log"
)

type chatService struct {
	chatRepo      ports.ChatRepository
	projectRepo   ports.ProjectRepository
	workspaceRepo ports.WorkspaceRepository
	userRepo      platformports.UserRepository
	eventBus      ports.EventBus
}

func NewChatService(
	chatRepo ports.ChatRepository,
	projectRepo ports.ProjectRepository,
	workspaceRepo ports.WorkspaceRepository,
	userRepo platformports.UserRepository,
	eventBus ports.EventBus,
) ports.ChatService {
	return &chatService{
		chatRepo:      chatRepo,
		projectRepo:   projectRepo,
		workspaceRepo: workspaceRepo,
		userRepo:      userRepo,
		eventBus:      eventBus,
	}
}

func (s *chatService) verifyProjectAccess(ctx context.Context, projectID, userID string) (*domain.Project, error) {
	project, err := s.projectRepo.GetProjectByID(ctx, projectID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get project", err)
	}

	wsMember, err := s.workspaceRepo.GetWorkspaceUser(ctx, project.WorkspaceID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to check workspace membership", err)
	}

	if wsMember.Status == domain.WorkspaceStatusDeleted {
		return nil, domain.ErrUnauthorized
	}

	if wsMember.Role == domain.WorkspaceRoleOwner || wsMember.Role == domain.WorkspaceRoleAdmin {
		return project, nil
	}

	pu, err := s.projectRepo.GetProjectUser(ctx, projectID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to check project access", err)
	}

	if pu == nil {
		return nil, domain.ErrUnauthorized
	}

	return project, nil
}

func (s *chatService) SendMessage(
	ctx context.Context,
	projectID, userID, senderName, encryptedContent string,
	mentions []*domain.ChatMention,
) (*domain.ChatMessage, error) {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)
	encryptedContent = strings.TrimSpace(encryptedContent)

	if projectID == "" || userID == "" || encryptedContent == "" {
		return nil, domain.ErrInvalidInput
	}

	project, err := s.verifyProjectAccess(ctx, projectID, userID)
	if err != nil {
		return nil, err
	}

	var u *platformdomain.User
	if s.userRepo != nil {
		u, err = s.userRepo.FindByID(ctx, userID)
		if err != nil {
			if errors.Is(err, domain.ErrUserNotFound) {
				return nil, err
			}
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify user", err)
		}
		if err := u.EnsureProActive(); err != nil {
			return nil, err
		}
	} else {
		ws, err := s.workspaceRepo.GetWorkspaceByID(ctx, project.WorkspaceID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return nil, domain.ErrWorkspaceNotFound
			}
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get workspace", err)
		}
		if err := ws.EnsureWritable(); err != nil {
			return nil, err
		}
	}

	if senderName == "" && u != nil && u.Name != "" {
		senderName = u.Name
	}
	if senderName == "" {
		senderName = "User"
	}

	msg := &domain.ChatMessage{
		ProjectID:        projectID,
		SenderID:         userID,
		SenderName:       senderName,
		EncryptedContent: encryptedContent,
		CreatedAt:        time.Now().UTC(),
	}

	if err := s.chatRepo.CreateMessage(ctx, msg, mentions); err != nil {
		log.Error().Err(err).Str("project_id", projectID).Str("sender_id", userID).Msg("Failed to create chat message")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to save chat message", err)
	}

	if s.eventBus != nil {
		pbMentions := make([]*pb.ChatMention, len(mentions))
		for i, m := range mentions {
			pbMentions[i] = &pb.ChatMention{
				Id:         m.ID,
				Type:       string(m.Type),
				TargetId:   m.TargetID,
				TargetName: m.TargetName,
				Display:    m.Display,
			}
		}

		pbMsg := &pb.ChatMessage{
			Id:               msg.ID,
			ProjectId:        msg.ProjectID,
			SenderId:         msg.SenderID,
			SenderName:       msg.SenderName,
			EncryptedContent: msg.EncryptedContent,
			Mentions:         pbMentions,
			CreatedAt:        msg.CreatedAt.Format(time.RFC3339Nano),
		}

		if err := s.eventBus.PublishChatMessage(ctx, projectID, pbMsg); err != nil {
			log.Warn().Err(err).Str("project_id", projectID).Msg("Failed to publish chat message to event bus")
		}
	}

	return msg, nil
}

func (s *chatService) GetMessages(
	ctx context.Context,
	projectID, userID, cursor string,
	limit int,
) ([]*domain.ChatMessage, string, bool, error) {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)

	if projectID == "" || userID == "" {
		return nil, "", false, domain.ErrInvalidInput
	}

	_, err := s.verifyProjectAccess(ctx, projectID, userID)
	if err != nil {
		return nil, "", false, err
	}

	messages, nextCursor, hasMore, err := s.chatRepo.GetMessages(ctx, projectID, cursor, limit)
	if err != nil {
		log.Error().Err(err).Str("project_id", projectID).Msg("Failed to retrieve chat messages")
		return nil, "", false, utils.NewAppError(http.StatusInternalServerError, "failed to get chat messages", err)
	}

	return messages, nextCursor, hasMore, nil
}
