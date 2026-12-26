package security

import (
	"fmt"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

	"github.com/google/uuid"
	"github.com/o1egl/paseto"
)

type PasetoMaker struct {
	paseto       *paseto.V2
	symmetricKey []byte
}

func NewPasetoMaker(cfg *config.Config) (ports.TokenMaker, error) {
	if len(cfg.TokenSymmetricKey) != 32 {
		return nil, fmt.Errorf("invalid key size: must be exactly 32 characters")
	}

	return &PasetoMaker{
		paseto:       paseto.NewV2(),
		symmetricKey: []byte(cfg.TokenSymmetricKey),
	}, nil
}

func (m *PasetoMaker) CreateToken(userID string, duration time.Duration) (string, *domain.TokenPayload, error) {
	tokenID, err := uuid.NewV7()
	if err != nil {
		return "", nil, fmt.Errorf("failed to generate token id: %w", err)
	}
	return m.CreateTokenWithID(tokenID.String(), userID, duration)
}

func (m *PasetoMaker) CreateTokenWithID(tokenID, userID string, duration time.Duration) (string, *domain.TokenPayload, error) {
	return m.createToken(tokenID, userID, "", domain.ProductAPI, duration)
}

func (m *PasetoMaker) CreateTokenWithIDAndProduct(tokenID, userID, product string, duration time.Duration) (string, *domain.TokenPayload, error) {
	return m.createToken(tokenID, userID, "", domain.NormalizeProduct(product), duration)
}

func (m *PasetoMaker) CreateTokenWithRole(userID, role string, duration time.Duration) (string, *domain.TokenPayload, error) {
	tokenID, err := uuid.NewV7()
	if err != nil {
		return "", nil, fmt.Errorf("failed to generate token id: %w", err)
	}
	return m.createToken(tokenID.String(), userID, role, "", duration)
}

func (m *PasetoMaker) createToken(tokenID, userID, role, product string, duration time.Duration) (string, *domain.TokenPayload, error) {
	now := time.Now().UTC()
	payload := &domain.TokenPayload{
		ID:        tokenID,
		UserID:    userID,
		Role:      role,
		Product:   product,
		IssuedAt:  now,
		ExpiredAt: now.Add(duration),
	}

	token, err := m.paseto.Encrypt(m.symmetricKey, payload, nil)
	if err != nil {
		return "", nil, fmt.Errorf("failed to encrypt paseto token: %w", err)
	}

	return token, payload, nil
}

func (m *PasetoMaker) VerifyToken(token string) (*domain.TokenPayload, error) {
	payload := &domain.TokenPayload{}

	err := m.paseto.Decrypt(token, m.symmetricKey, payload, nil)
	if err != nil {
		return nil, domain.ErrUnauthorized
	}

	if err := payload.Valid(); err != nil {
		return nil, err
	}

	return payload, nil
}
