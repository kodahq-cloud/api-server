package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type userIdentityRepository struct {
	db      *sqlx.DB
	builder sq.StatementBuilderType
}

// NewUserIdentityRepository creates a Postgres repository for user_identities.
func NewUserIdentityRepository(db *sqlx.DB) ports.UserIdentityRepository {
	return &userIdentityRepository{
		db:      db,
		builder: sq.StatementBuilder.PlaceholderFormat(sq.Dollar),
	}
}

func (r *userIdentityRepository) Create(ctx context.Context, identity *domain.OAuthIdentity) error {
	if identity.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		identity.ID = id.String()
	}

	query, args, err := r.builder.
		Insert("user_identities").
		Columns("id", "user_id", "provider", "provider_user_id", "provider_email", "provider_username", "created_at").
		Values(identity.ID, identity.UserID, identity.Provider, identity.ProviderUserID, identity.ProviderEmail, identity.ProviderUsername, identity.CreatedAt).
		ToSql()
	if err != nil {
		return fmt.Errorf("failed to build insert user_identity query: %w", err)
	}

	if _, err := r.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("failed to insert user_identity: %w", err)
	}
	return nil
}

func (r *userIdentityRepository) FindByProvider(ctx context.Context, provider, providerUserID string) (*domain.OAuthIdentity, error) {
	query, args, err := r.builder.
		Select("id", "user_id", "provider", "provider_user_id", "provider_email", "provider_username", "created_at").
		From("user_identities").
		Where(sq.Eq{"provider": provider, "provider_user_id": providerUserID}).
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build find user_identity query: %w", err)
	}

	var identity domain.OAuthIdentity
	if err := r.db.GetContext(ctx, &identity, query, args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to find user_identity: %w", err)
	}
	return &identity, nil
}

func (r *userIdentityRepository) ListByUserID(ctx context.Context, userID string) ([]*domain.OAuthIdentity, error) {
	query, args, err := r.builder.
		Select("id", "user_id", "provider", "provider_user_id", "provider_email", "provider_username", "created_at").
		From("user_identities").
		Where(sq.Eq{"user_id": userID}).
		OrderBy("created_at ASC").
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build list user_identities query: %w", err)
	}

	var identities []*domain.OAuthIdentity
	if err := r.db.SelectContext(ctx, &identities, query, args...); err != nil {
		return nil, fmt.Errorf("failed to list user_identities: %w", err)
	}
	return identities, nil
}

func (r *userIdentityRepository) DeleteByUserAndProvider(ctx context.Context, userID, provider string) error {
	query, args, err := r.builder.
		Delete("user_identities").
		Where(sq.Eq{"user_id": userID, "provider": provider}).
		ToSql()
	if err != nil {
		return fmt.Errorf("failed to build delete user_identity query: %w", err)
	}

	if _, err := r.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("failed to delete user_identity: %w", err)
	}
	return nil
}
