package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

	"github.com/google/uuid"
	sq "github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"
)

type sessionRepository struct {
	db      *sqlx.DB
	builder sq.StatementBuilderType
}

func NewSessionRepository(db *sqlx.DB) ports.SessionRepository {
	return &sessionRepository{
		db:      db,
		builder: sq.StatementBuilder.PlaceholderFormat(sq.Dollar),
	}
}

func (r *sessionRepository) resolveProductID(ctx context.Context, raw string) (string, error) {
	if raw == "" {
		raw = domain.ProductFromContext(ctx)
	}
	if id := domain.ResolveReleaseProductID(raw); id != "" {
		return id, nil
	}
	code := domain.NormalizeProduct(raw)
	var id string
	if err := r.db.GetContext(ctx, &id, `SELECT id FROM products WHERE slug = $1 OR aliases ? $1 OR id::text = $1 LIMIT 1`, code); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("product not found in public.products for code %q", code)
		}
		return "", fmt.Errorf("failed to resolve product_id for %q: %w", code, err)
	}
	return id, nil
}

func (r *sessionRepository) Create(ctx context.Context, s *domain.UserSession) error {
	if s.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		s.ID = id.String()
	}
	now := time.Now().UTC()
	if s.CreatedAt.IsZero() {
		s.CreatedAt = now
	}
	if s.LastActiveAt.IsZero() {
		s.LastActiveAt = now
	}

	productID, err := r.resolveProductID(ctx, s.ProductID)
	if err != nil {
		return err
	}
	s.ProductID = productID

	query, args, err := r.builder.
		Insert("user_sessions").
		Columns("id", "user_id", "product_id", "token_id", "device_name", "ip_address", "user_agent", "created_at", "last_active_at", "expires_at").
		Values(s.ID, s.UserID, s.ProductID, s.TokenID, s.DeviceName, s.IPAddress, s.UserAgent, s.CreatedAt, s.LastActiveAt, s.ExpiresAt).
		ToSql()

	if err != nil {
		return fmt.Errorf("failed to build insert session query: %w", err)
	}

	_, err = r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to insert user session: %w", err)
	}

	return nil
}

func (r *sessionRepository) ListByUserID(ctx context.Context, userID string) ([]*domain.UserSession, error) {
	productID, err := r.resolveProductID(ctx, "")
	if err != nil {
		return nil, err
	}
	query, args, err := r.builder.
		Select("id", "user_id", "product_id", "token_id", "device_name", "ip_address", "user_agent", "created_at", "last_active_at", "expires_at").
		From("user_sessions").
		Where(sq.Eq{"user_id": userID, "product_id": productID}).
		Where(sq.Gt{"expires_at": time.Now().UTC()}).
		OrderBy("last_active_at DESC").
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build list sessions query: %w", err)
	}

	var sessions []*domain.UserSession
	if err := r.db.SelectContext(ctx, &sessions, query, args...); err != nil {
		return nil, fmt.Errorf("failed to list user sessions: %w", err)
	}

	return sessions, nil
}

func (r *sessionRepository) FindByID(ctx context.Context, id string) (*domain.UserSession, error) {
	query, args, err := r.builder.
		Select("id", "user_id", "product_id", "token_id", "device_name", "ip_address", "user_agent", "created_at", "last_active_at", "expires_at").
		From("user_sessions").
		Where(sq.Eq{"id": id}).
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build select session by id query: %w", err)
	}

	var session domain.UserSession
	if err := r.db.GetContext(ctx, &session, query, args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get session by id: %w", err)
	}

	return &session, nil
}

func (r *sessionRepository) FindByTokenID(ctx context.Context, tokenID string) (*domain.UserSession, error) {
	query, args, err := r.builder.
		Select("id", "user_id", "product_id", "token_id", "device_name", "ip_address", "user_agent", "created_at", "last_active_at", "expires_at").
		From("user_sessions").
		Where(sq.Eq{"token_id": tokenID}).
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build select session by token_id query: %w", err)
	}

	var session domain.UserSession
	if err := r.db.GetContext(ctx, &session, query, args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get session by token_id: %w", err)
	}

	return &session, nil
}

func (r *sessionRepository) UpdateLastActive(ctx context.Context, tokenID string) error {
	query, args, err := r.builder.
		Update("user_sessions").
		Set("last_active_at", time.Now().UTC()).
		Where(sq.Eq{"token_id": tokenID}).
		ToSql()

	if err != nil {
		return fmt.Errorf("failed to build update last_active query: %w", err)
	}

	_, err = r.db.ExecContext(ctx, query, args...)
	return err
}

func (r *sessionRepository) UpdateTokenID(ctx context.Context, oldTokenID, newTokenID string) error {
	query, args, err := r.builder.
		Update("user_sessions").
		Set("token_id", newTokenID).
		Set("last_active_at", time.Now().UTC()).
		Where(sq.Eq{"token_id": oldTokenID}).
		ToSql()

	if err != nil {
		return fmt.Errorf("failed to build update token_id query: %w", err)
	}

	_, err = r.db.ExecContext(ctx, query, args...)
	return err
}

func (r *sessionRepository) DeleteByID(ctx context.Context, id, userID string) (*domain.UserSession, error) {
	productID, err := r.resolveProductID(ctx, "")
	if err != nil {
		return nil, err
	}
	querySelect, argsSelect, err := r.builder.
		Select("id", "user_id", "product_id", "token_id", "device_name", "ip_address", "user_agent", "created_at", "last_active_at", "expires_at").
		From("user_sessions").
		Where(sq.Eq{"id": id, "user_id": userID, "product_id": productID}).
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build select session for delete query: %w", err)
	}

	var session domain.UserSession
	if err := r.db.GetContext(ctx, &session, querySelect, argsSelect...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get session before delete: %w", err)
	}

	queryDel, argsDel, err := r.builder.
		Delete("user_sessions").
		Where(sq.Eq{"id": id, "user_id": userID, "product_id": productID}).
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build delete session query: %w", err)
	}

	if _, err := r.db.ExecContext(ctx, queryDel, argsDel...); err != nil {
		return nil, fmt.Errorf("failed to delete session: %w", err)
	}

	return &session, nil
}

func (r *sessionRepository) DeleteByTokenID(ctx context.Context, tokenID string) error {
	query, args, err := r.builder.
		Delete("user_sessions").
		Where(sq.Eq{"token_id": tokenID}).
		ToSql()

	if err != nil {
		return fmt.Errorf("failed to build delete session by token query: %w", err)
	}

	_, err = r.db.ExecContext(ctx, query, args...)
	return err
}

func (r *sessionRepository) DeleteAllExcept(ctx context.Context, userID, currentTokenID string) ([]*domain.UserSession, error) {
	productID, err := r.resolveProductID(ctx, "")
	if err != nil {
		return nil, err
	}
	querySelect, argsSelect, err := r.builder.
		Select("id", "user_id", "product_id", "token_id", "device_name", "ip_address", "user_agent", "created_at", "last_active_at", "expires_at").
		From("user_sessions").
		Where(sq.Eq{"user_id": userID, "product_id": productID}).
		Where(sq.NotEq{"token_id": currentTokenID}).
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build select sessions to delete query: %w", err)
	}

	var sessions []*domain.UserSession
	if err := r.db.SelectContext(ctx, &sessions, querySelect, argsSelect...); err != nil {
		return nil, fmt.Errorf("failed to select sessions for deletion: %w", err)
	}

	if len(sessions) == 0 {
		return sessions, nil
	}

	queryDel, argsDel, err := r.builder.
		Delete("user_sessions").
		Where(sq.Eq{"user_id": userID, "product_id": productID}).
		Where(sq.NotEq{"token_id": currentTokenID}).
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build delete all other sessions query: %w", err)
	}

	if _, err := r.db.ExecContext(ctx, queryDel, argsDel...); err != nil {
		return nil, fmt.Errorf("failed to delete other sessions: %w", err)
	}

	return sessions, nil
}

func (r *sessionRepository) EnforceMaxSessions(ctx context.Context, userID string, maxSessions int) ([]*domain.UserSession, error) {
	productID, err := r.resolveProductID(ctx, "")
	if err != nil {
		return nil, err
	}
	// Find active sessions for this product ordered by last_active_at DESC
	querySelect, argsSelect, err := r.builder.
		Select("id", "user_id", "product_id", "token_id", "device_name", "ip_address", "user_agent", "created_at", "last_active_at", "expires_at").
		From("user_sessions").
		Where(sq.Eq{"user_id": userID, "product_id": productID}).
		OrderBy("last_active_at DESC").
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build select sessions query: %w", err)
	}

	var allSessions []*domain.UserSession
	if err := r.db.SelectContext(ctx, &allSessions, querySelect, argsSelect...); err != nil {
		return nil, fmt.Errorf("failed to query all sessions: %w", err)
	}

	if len(allSessions) <= maxSessions {
		return nil, nil
	}

	// Sessions from index `maxSessions` to end need to be evicted
	evictedSessions := allSessions[maxSessions:]
	var evictedIDs []string
	for _, s := range evictedSessions {
		evictedIDs = append(evictedIDs, s.ID)
	}

	queryDel, argsDel, err := r.builder.
		Delete("user_sessions").
		Where(sq.Eq{"id": evictedIDs}).
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build evict sessions query: %w", err)
	}

	if _, err := r.db.ExecContext(ctx, queryDel, argsDel...); err != nil {
		return nil, fmt.Errorf("failed to delete evicted sessions: %w", err)
	}

	return evictedSessions, nil
}
