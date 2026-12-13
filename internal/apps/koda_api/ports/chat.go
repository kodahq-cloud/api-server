package ports

import (
	"context"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
)

type ChatRepository interface {
	CreateMessage(ctx context.Context, msg *domain.ChatMessage, mentions []*domain.ChatMention) error
	GetMessages(ctx context.Context, projectID, cursor string, limit int) ([]*domain.ChatMessage, string, bool, error)
}

type ChatService interface {
	SendMessage(ctx context.Context, projectID, userID, senderName, encryptedContent string, mentions []*domain.ChatMention) (*domain.ChatMessage, error)
	GetMessages(ctx context.Context, projectID, userID, cursor string, limit int) ([]*domain.ChatMessage, string, bool, error)
}
