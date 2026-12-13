package ports

import (
	"context"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
)

// SessionRepository defines secondary port for user_sessions database storage
type SessionRepository interface {
	Create(ctx context.Context, session *domain.UserSession) error
	ListByUserID(ctx context.Context, userID string) ([]*domain.UserSession, error)
	FindByID(ctx context.Context, id string) (*domain.UserSession, error)
	FindByTokenID(ctx context.Context, tokenID string) (*domain.UserSession, error)
	UpdateLastActive(ctx context.Context, tokenID string) error
	UpdateTokenID(ctx context.Context, oldTokenID, newTokenID string) error
	DeleteByID(ctx context.Context, id, userID string) (*domain.UserSession, error)
	DeleteByTokenID(ctx context.Context, tokenID string) error
	DeleteAllExcept(ctx context.Context, userID, currentTokenID string) ([]*domain.UserSession, error)
	EnforceMaxSessions(ctx context.Context, userID string, maxSessions int) ([]*domain.UserSession, error)
}
