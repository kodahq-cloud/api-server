package ports

import (
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
)

// TokenMaker defines the secondary/infrastructure port for generating & verifying PASETO tokens
type TokenMaker interface {
	CreateToken(userID string, duration time.Duration) (string, *domain.TokenPayload, error)
	CreateTokenWithID(tokenID, userID string, duration time.Duration) (string, *domain.TokenPayload, error)
	CreateTokenWithIDAndProduct(tokenID, userID, product string, duration time.Duration) (string, *domain.TokenPayload, error)
	CreateTokenWithRole(userID, role string, duration time.Duration) (string, *domain.TokenPayload, error)
	VerifyToken(token string) (*domain.TokenPayload, error)
}
