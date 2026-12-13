package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/repository/postgres"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
)

func TestUserRepository_All(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	defer db.Close()

	sqlxDB := sqlx.NewDb(db, "sqlmock")
	repo := postgres.NewUserRepository(sqlxDB)
	ctx := context.Background()
	now := time.Now().UTC()

	// 1. Create (Success & Error)
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO users (id,name,email,email_verified,password,public_key,encrypted_private_key,status,timezone,language,theme,plan,current_period_start,subscription_end_at,created_at,updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`)).
		WithArgs("usr-1", "John", "john@example.com", false, "pwd", "pub", "priv", domain.UserStatusActive, "UTC", "en", "system", domain.SubscriptionPlanFree, nil, nil, now, now).
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.Create(ctx, &domain.User{
		ID:                  "usr-1",
		Name:                "John",
		Email:               "john@example.com",
		EmailVerified:       false,
		Password:            "pwd",
		PublicKey:           "pub",
		EncryptedPrivateKey: "priv",
		Status:              domain.UserStatusActive,
		Timezone:            "UTC",
		Language:            "en",
		Theme:               "system",
		CreatedAt:           now,
		UpdatedAt:           now,
	})
	// Auto-generate ID branch
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO users`)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	_ = repo.Create(ctx, &domain.User{Name: "No ID"})

	// 2. Update (Success & Error)
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE users SET name = $1, email = $2, email_verified = $3, password = $4, public_key = $5, encrypted_private_key = $6, updated_at = $7, status = $8, timezone = $9, language = $10, theme = $11, current_period_start = $12, subscription_end_at = $13, banned_until = $14, ban_reason = $15 WHERE id = $16`)).
		WithArgs("John Updated", "john@example.com", true, "pwd", "pub", "priv", now, domain.UserStatusActive, "Asia/Jakarta", "id", "dark", nil, nil, nil, "", "usr-1").
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.Update(ctx, &domain.User{
		ID:                  "usr-1",
		Name:                "John Updated",
		Email:               "john@example.com",
		EmailVerified:       true,
		Password:            "pwd",
		PublicKey:           "pub",
		EncryptedPrivateKey: "priv",
		Status:              domain.UserStatusActive,
		Timezone:            "Asia/Jakarta",
		Language:            "id",
		Theme:               "dark",
		UpdatedAt:           now,
	})
	if err != nil {
		t.Errorf("Update failed: %v", err)
	}

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE users`)).
		WillReturnError(errors.New("db update error"))
	_ = repo.Update(ctx, &domain.User{ID: "usr-err"})

	// 3. FindByID (Found, Not Found, DB Error)
	rows := sqlmock.NewRows([]string{"id", "name", "email", "email_verified", "password", "public_key", "encrypted_private_key", "status", "banned_until", "ban_reason", "timezone", "language", "theme", "plan", "current_period_start", "subscription_end_at", "created_at", "updated_at"}).
		AddRow("usr-1", "John", "john@example.com", true, "pwd", "pub", "priv", domain.UserStatusActive, nil, "", "UTC", "en", "system", "free", nil, nil, now, now)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, email, email_verified, password, public_key, encrypted_private_key, status, banned_until, COALESCE(ban_reason, '') as ban_reason, COALESCE(timezone, 'UTC') as timezone, COALESCE(language, 'en') as language, COALESCE(theme, 'system') as theme, COALESCE(plan, 'free') as plan, current_period_start, subscription_end_at, created_at, updated_at FROM users WHERE id = $1`)).
		WithArgs("usr-1").
		WillReturnRows(rows)

	u, err := repo.FindByID(ctx, "usr-1")
	if err != nil || u == nil || u.Name != "John" {
		t.Errorf("FindByID failed: %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, email, email_verified, password, public_key, encrypted_private_key, status, banned_until, COALESCE(ban_reason, '') as ban_reason, COALESCE(timezone, 'UTC') as timezone, COALESCE(language, 'en') as language, COALESCE(theme, 'system') as theme, COALESCE(plan, 'free') as plan, current_period_start, subscription_end_at, created_at, updated_at FROM users WHERE id = $1`)).
		WithArgs("non-existent").
		WillReturnError(sql.ErrNoRows)

	_, err = repo.FindByID(ctx, "non-existent")
	if !errors.Is(err, domain.ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound, got %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, email, email_verified, password, public_key, encrypted_private_key, status, banned_until, COALESCE(ban_reason, '') as ban_reason, COALESCE(timezone, 'UTC') as timezone, COALESCE(language, 'en') as language, COALESCE(theme, 'system') as theme, COALESCE(plan, 'free') as plan, current_period_start, subscription_end_at, created_at, updated_at FROM users WHERE id = $1`)).
		WithArgs("error-id").
		WillReturnError(errors.New("conn lost"))
	_, _ = repo.FindByID(ctx, "error-id")

	// 4. FindByEmail (Found, Not Found, DB Error)
	rowsEmail := sqlmock.NewRows([]string{"id", "name", "email", "email_verified", "password", "public_key", "encrypted_private_key", "status", "banned_until", "ban_reason", "timezone", "language", "theme", "plan", "current_period_start", "subscription_end_at", "created_at", "updated_at"}).
		AddRow("usr-1", "John", "john@example.com", true, "pwd", "pub", "priv", domain.UserStatusActive, nil, "", "UTC", "en", "system", "free", nil, nil, now, now)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, email, email_verified, password, public_key, encrypted_private_key, status, banned_until, COALESCE(ban_reason, '') as ban_reason, COALESCE(timezone, 'UTC') as timezone, COALESCE(language, 'en') as language, COALESCE(theme, 'system') as theme, COALESCE(plan, 'free') as plan, current_period_start, subscription_end_at, created_at, updated_at FROM users WHERE email = $1`)).
		WithArgs("john@example.com").
		WillReturnRows(rowsEmail)

	u, err = repo.FindByEmail(ctx, "john@example.com")
	if err != nil || u == nil || u.Email != "john@example.com" {
		t.Errorf("FindByEmail failed: %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, email, email_verified, password, public_key, encrypted_private_key, status, banned_until, COALESCE(ban_reason, '') as ban_reason, COALESCE(timezone, 'UTC') as timezone, COALESCE(language, 'en') as language, COALESCE(theme, 'system') as theme, COALESCE(plan, 'free') as plan, current_period_start, subscription_end_at, created_at, updated_at FROM users WHERE email = $1`)).
		WithArgs("notfound@example.com").
		WillReturnError(sql.ErrNoRows)

	_, err = repo.FindByEmail(ctx, "notfound@example.com")
	if !errors.Is(err, domain.ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound, got %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, email, email_verified, password, public_key, encrypted_private_key, status, banned_until, COALESCE(ban_reason, '') as ban_reason, COALESCE(timezone, 'UTC') as timezone, COALESCE(language, 'en') as language, COALESCE(theme, 'system') as theme, COALESCE(plan, 'free') as plan, current_period_start, subscription_end_at, created_at, updated_at FROM users WHERE email = $1`)).
		WithArgs("err@example.com").
		WillReturnError(errors.New("query error"))
	_, _ = repo.FindByEmail(ctx, "err@example.com")

	// 5. List (Success & Error)
	rowsList := sqlmock.NewRows([]string{"id", "name", "email", "email_verified", "password", "public_key", "encrypted_private_key", "status", "banned_until", "ban_reason", "timezone", "language", "theme", "plan", "current_period_start", "subscription_end_at", "created_at", "updated_at"}).
		AddRow("usr-1", "John", "john@example.com", true, "pwd", "pub", "priv", domain.UserStatusActive, nil, "", "UTC", "en", "system", "free", nil, nil, now, now)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, email, email_verified, password, public_key, encrypted_private_key, status, banned_until, COALESCE(ban_reason, '') as ban_reason, COALESCE(timezone, 'UTC') as timezone, COALESCE(language, 'en') as language, COALESCE(theme, 'system') as theme, COALESCE(plan, 'free') as plan, current_period_start, subscription_end_at, created_at, updated_at FROM users ORDER BY created_at DESC LIMIT 10 OFFSET 0`)).
		WillReturnRows(rowsList)

	users, err := repo.List(ctx, 10, 0)
	if err != nil || len(users) != 1 {
		t.Errorf("List failed: %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, email, email_verified, password, public_key, encrypted_private_key, status, created_at, updated_at FROM users ORDER BY created_at DESC LIMIT 10 OFFSET 0`)).
		WillReturnError(errors.New("list error"))
	_, _ = repo.List(ctx, 10, 0)
}

