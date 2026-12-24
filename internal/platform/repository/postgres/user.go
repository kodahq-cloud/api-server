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

type userRepository struct {
	db      *sqlx.DB
	builder sq.StatementBuilderType
}

func NewUserRepository(db *sqlx.DB) ports.UserRepository {
	return &userRepository{
		db:      db,
		builder: sq.StatementBuilder.PlaceholderFormat(sq.Dollar),
	}
}

func (r *userRepository) Create(ctx context.Context, u *domain.User) error {
	if u.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		u.ID = id.String()
	}
	if u.Status == "" {
		u.Status = domain.UserStatusActive
	}
	if u.Timezone == "" {
		u.Timezone = "UTC"
	}
	if u.Language == "" {
		u.Language = "en"
	}
	if u.Theme == "" {
		u.Theme = "system"
	}
	if u.Plan == "" {
		u.Plan = domain.SubscriptionPlanFree
	}

	query, args, err := r.builder.
		Insert("users").
		Columns("id", "name", "email", "email_verified", "password", "public_key", "encrypted_private_key", "status", "timezone", "language", "theme", "plan", "current_period_start", "subscription_end_at", "created_at", "updated_at").
		Values(u.ID, u.Name, u.Email, u.EmailVerified, u.Password, u.PublicKey, u.EncryptedPrivateKey, u.Status, u.Timezone, u.Language, u.Theme, u.Plan, u.CurrentPeriodStart, u.SubscriptionEndAt, u.CreatedAt, u.UpdatedAt).
		ToSql()

	if err != nil {
		return fmt.Errorf("failed to build insert user query: %w", err)
	}

	_, err = r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to insert user: %w", err)
	}

	return nil
}

func (r *userRepository) Update(ctx context.Context, u *domain.User) error {
	builder := r.builder.
		Update("users").
		Set("name", u.Name).
		Set("email", u.Email).
		Set("email_verified", u.EmailVerified).
		Set("password", u.Password).
		Set("public_key", u.PublicKey).
		Set("encrypted_private_key", u.EncryptedPrivateKey).
		Set("updated_at", u.UpdatedAt)

	if u.Status != "" {
		builder = builder.Set("status", u.Status)
	}
	if u.Timezone != "" {
		builder = builder.Set("timezone", u.Timezone)
	}
	if u.Language != "" {
		builder = builder.Set("language", u.Language)
	}
	if u.Theme != "" {
		builder = builder.Set("theme", u.Theme)
	}
	if u.Plan != "" {
		builder = builder.Set("plan", u.Plan)
	}
	builder = builder.
		Set("current_period_start", u.CurrentPeriodStart).
		Set("subscription_end_at", u.SubscriptionEndAt).
		Set("banned_until", u.BannedUntil).
		Set("ban_reason", u.BanReason)

	query, args, err := builder.
		Where(sq.Eq{"id": u.ID}).
		ToSql()

	if err != nil {
		return fmt.Errorf("failed to build update user query: %w", err)
	}

	_, err = r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to update user: %w", err)
	}

	return nil
}

func (r *userRepository) FindByID(ctx context.Context, id string) (*domain.User, error) {
	query, args, err := r.builder.
		Select("id", "name", "email", "email_verified", "password", "public_key", "encrypted_private_key", "status", "banned_until", "COALESCE(ban_reason, '') as ban_reason", "COALESCE(timezone, 'UTC') as timezone", "COALESCE(language, 'en') as language", "COALESCE(theme, 'system') as theme", "COALESCE(plan, 'free') as plan", "current_period_start", "subscription_end_at", "created_at", "updated_at").
		From("users").
		Where(sq.Eq{"id": id}).
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build select user by id query: %w", err)
	}

	var user domain.User
	if err := r.db.GetContext(ctx, &user, query, args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, fmt.Errorf("failed to get user by id: %w", err)
	}

	r.enrichUserSubscriptions(ctx, &user)
	return &user, nil
}

func (r *userRepository) FindByEmail(ctx context.Context, email string) (*domain.User, error) {
	query, args, err := r.builder.
		Select("id", "name", "email", "email_verified", "password", "public_key", "encrypted_private_key", "status", "banned_until", "COALESCE(ban_reason, '') as ban_reason", "COALESCE(timezone, 'UTC') as timezone", "COALESCE(language, 'en') as language", "COALESCE(theme, 'system') as theme", "COALESCE(plan, 'free') as plan", "current_period_start", "subscription_end_at", "created_at", "updated_at").
		From("users").
		Where(sq.Eq{"email": email}).
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build select user by email query: %w", err)
	}

	var user domain.User
	if err := r.db.GetContext(ctx, &user, query, args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, fmt.Errorf("failed to get user by email: %w", err)
	}

	r.enrichUserSubscriptions(ctx, &user)
	return &user, nil
}

func (r *userRepository) List(ctx context.Context, limit, offset int) ([]*domain.User, error) {
	query, args, err := r.builder.
		Select("id", "name", "email", "email_verified", "password", "public_key", "encrypted_private_key", "status", "banned_until", "COALESCE(ban_reason, '') as ban_reason", "COALESCE(timezone, 'UTC') as timezone", "COALESCE(language, 'en') as language", "COALESCE(theme, 'system') as theme", "COALESCE(plan, 'free') as plan", "current_period_start", "subscription_end_at", "created_at", "updated_at").
		From("users").
		OrderBy("created_at DESC").
		Limit(uint64(limit)).
		Offset(uint64(offset)).
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build list users query: %w", err)
	}

	var users []*domain.User
	if err := r.db.SelectContext(ctx, &users, query, args...); err != nil {
		return nil, fmt.Errorf("failed to list users: %w", err)
	}

	return users, nil
}

func (r *userRepository) UpsertSubscription(ctx context.Context, sub *domain.UserSubscription) error {
	if sub == nil || sub.UserID == "" || sub.Product == "" {
		return domain.ErrInvalidInput
	}
	if sub.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		sub.ID = id.String()
	}
	now := time.Now().UTC()
	if sub.CreatedAt.IsZero() {
		sub.CreatedAt = now
	}
	sub.UpdatedAt = now
	if sub.Plan == "" {
		sub.Plan = domain.SubscriptionPlanFree
	}

	_, err := r.db.ExecContext(ctx, `
		INSERT INTO user_subscriptions (id, user_id, product, plan, current_period_start, subscription_end_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (user_id, product) DO UPDATE SET
			plan = EXCLUDED.plan,
			current_period_start = EXCLUDED.current_period_start,
			subscription_end_at = EXCLUDED.subscription_end_at,
			updated_at = EXCLUDED.updated_at
	`, sub.ID, sub.UserID, domain.NormalizeProduct(sub.Product), sub.Plan, sub.CurrentPeriodStart, sub.SubscriptionEndAt, sub.CreatedAt, sub.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to upsert user subscription: %w", err)
	}
	return nil
}

func (r *userRepository) ListSubscriptions(ctx context.Context, userID string) ([]domain.UserSubscription, error) {
	var subs []domain.UserSubscription
	err := r.db.SelectContext(ctx, &subs, `
		SELECT id, user_id, product, plan, current_period_start, subscription_end_at, created_at, updated_at
		FROM user_subscriptions
		WHERE user_id = $1
	`, userID)
	if err != nil {
		return nil, err
	}
	return subs, nil
}

func (r *userRepository) enrichUserSubscriptions(ctx context.Context, u *domain.User) {
	if u == nil || u.ID == "" {
		return
	}
	subs, err := r.ListSubscriptions(ctx, u.ID)
	if err != nil {
		return
	}
	u.Subscriptions = make(map[string]*domain.ProductSubscription, len(subs))
	for _, s := range subs {
		product := domain.NormalizeProduct(s.Product)
		plan := s.Plan
		if plan == "" {
			plan = domain.SubscriptionPlanFree
		}
		u.Subscriptions[product] = &domain.ProductSubscription{
			Plan:               plan,
			CurrentPeriodStart: s.CurrentPeriodStart,
			SubscriptionEndAt:  s.SubscriptionEndAt,
		}
		switch product {
		case domain.ProductDB:
			u.DBPlan = s.Plan
			u.DBCurrentPeriodStart = s.CurrentPeriodStart
			u.DBSubscriptionEndAt = s.SubscriptionEndAt
		case domain.ProductAPI:
			u.Plan = s.Plan
			u.CurrentPeriodStart = s.CurrentPeriodStart
			u.SubscriptionEndAt = s.SubscriptionEndAt
		}
	}
}
