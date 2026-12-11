package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/domain"
	"github.com/kodahq-cloud/api-server/internal/ports"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type adminRepository struct {
	db      *sqlx.DB
	builder sq.StatementBuilderType
}

func NewAdminRepository(db *sqlx.DB) ports.AdminRepository {
	return &adminRepository{
		db:      db,
		builder: sq.StatementBuilder.PlaceholderFormat(sq.Dollar),
	}
}

func (r *adminRepository) GetAdminByEmail(ctx context.Context, email string) (*domain.Admin, error) {
	var admin domain.Admin
	query := `
		SELECT id, name, email, password, role, is_active, last_login_at, created_at, updated_at
		FROM admins
		WHERE LOWER(email) = LOWER($1)
	`
	if err := r.db.GetContext(ctx, &admin, query, strings.TrimSpace(email)); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &admin, nil
}

func (r *adminRepository) GetAdminByID(ctx context.Context, id string) (*domain.Admin, error) {
	var admin domain.Admin
	query := `
		SELECT id, name, email, password, role, is_active, last_login_at, created_at, updated_at
		FROM admins
		WHERE id = $1
	`
	if err := r.db.GetContext(ctx, &admin, query, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &admin, nil
}

func (r *adminRepository) UpdateAdminLastLogin(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE admins SET last_login_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP WHERE id = $1`, id)
	return err
}

func (r *adminRepository) UpdateAdminProfile(ctx context.Context, id, name, email string) (*domain.Admin, error) {
	var admin domain.Admin
	query := `
		UPDATE admins
		SET name = $2, email = $3, updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
		RETURNING id, name, email, password, role, is_active, last_login_at, created_at, updated_at
	`
	if err := r.db.GetContext(ctx, &admin, query, id, strings.TrimSpace(name), strings.TrimSpace(email)); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &admin, nil
}

func (r *adminRepository) UpdateAdminPassword(ctx context.Context, id, hashedPassword string) error {
	res, err := r.db.ExecContext(ctx, `UPDATE admins SET password = $2, updated_at = CURRENT_TIMESTAMP WHERE id = $1`, id, hashedPassword)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err == nil && rows == 0 {
		return domain.ErrNotFound
	}
	return err
}

func (r *adminRepository) ListUsers(ctx context.Context, filter domain.AdminUserListFilter) ([]domain.AdminUserSummary, int64, error) {
	countBuilder := r.builder.Select("COUNT(*)").From("users")
	dataBuilder := r.builder.
		Select("id", "name", "email", "email_verified", "status", "plan", "current_period_start", "subscription_end_at", "created_at", "updated_at").
		From("users")

	if filter.Plan != "" {
		countBuilder = countBuilder.Where(sq.Eq{"plan": strings.ToLower(strings.TrimSpace(filter.Plan))})
		dataBuilder = dataBuilder.Where(sq.Eq{"plan": strings.ToLower(strings.TrimSpace(filter.Plan))})
	}
	if filter.Status != "" {
		countBuilder = countBuilder.Where(sq.Eq{"status": strings.ToLower(strings.TrimSpace(filter.Status))})
		dataBuilder = dataBuilder.Where(sq.Eq{"status": strings.ToLower(strings.TrimSpace(filter.Status))})
	}
	if search := strings.TrimSpace(filter.Search); search != "" {
		pattern := "%" + search + "%"
		cond := sq.Or{
			sq.ILike{"name": pattern},
			sq.ILike{"email": pattern},
		}
		countBuilder = countBuilder.Where(cond)
		dataBuilder = dataBuilder.Where(cond)
	}

	countSQL, countArgs, err := countBuilder.ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("failed to build admin count users query: %w", err)
	}
	var total int64
	if err := r.db.GetContext(ctx, &total, countSQL, countArgs...); err != nil {
		return nil, 0, err
	}

	offset := uint64((filter.Page - 1) * filter.Limit)
	dataSQL, dataArgs, err := dataBuilder.
		OrderBy("created_at DESC").
		Limit(uint64(filter.Limit)).
		Offset(offset).
		ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("failed to build admin list users query: %w", err)
	}

	var users []domain.AdminUserSummary
	if err := r.db.SelectContext(ctx, &users, dataSQL, dataArgs...); err != nil {
		return nil, 0, err
	}
	return users, total, nil
}

func (r *adminRepository) GetUserDetail(ctx context.Context, userID string) (*domain.AdminUserDetailResponse, error) {
	var user domain.AdminUserSummary
	userQuery := `
		SELECT id, name, email, email_verified, status, plan, current_period_start, subscription_end_at, created_at, updated_at
		FROM users
		WHERE id = $1
	`
	if err := r.db.GetContext(ctx, &user, userQuery, userID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}

	var workspaces []domain.Workspace
	wsQuery := `
		SELECT w.id, w.name, w.current_period_start, w.subscription_end_at, w.status, COALESCE(w.is_default, FALSE) AS is_default, w.created_at, w.updated_at, w.deleted_at
		FROM workspaces w
		INNER JOIN workspace_users wu ON wu.workspace_id = w.id
		WHERE wu.user_id = $1 AND w.deleted_at IS NULL
		ORDER BY w.is_default DESC, w.created_at DESC
	`
	if err := r.db.SelectContext(ctx, &workspaces, wsQuery, userID); err != nil {
		return nil, err
	}

	var invoices []domain.Invoice
	invQuery := `
		SELECT id, COALESCE(user_id::text, '') AS user_id, COALESCE(workspace_id::text, '') AS workspace_id, COALESCE(plan_id, '') AS plan_id, type, seats, price, total_amount, period_start, period_end, status, COALESCE(payment_method, '') AS payment_method, COALESCE(note, '') AS note, paid_at, created_at, updated_at
		FROM invoices
		WHERE user_id = $1
		   OR workspace_id IN (SELECT workspace_id FROM workspace_users WHERE user_id = $1)
		ORDER BY created_at DESC
		LIMIT 50
	`
	if err := r.db.SelectContext(ctx, &invoices, invQuery, userID); err != nil {
		return nil, err
	}

	return &domain.AdminUserDetailResponse{
		User:       user,
		Workspaces: workspaces,
		Invoices:   invoices,
	}, nil
}

func (r *adminRepository) GrantUserPro(ctx context.Context, userID string, days int, note string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var current struct {
		Plan               string     `db:"plan"`
		CurrentPeriodStart *time.Time `db:"current_period_start"`
		SubscriptionEndAt  *time.Time `db:"subscription_end_at"`
	}
	if err := tx.GetContext(ctx, &current, `SELECT COALESCE(plan, 'free') AS plan, current_period_start, subscription_end_at FROM users WHERE id = $1 FOR UPDATE`, userID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		return err
	}

	now := time.Now().UTC()
	duration := time.Duration(days) * 24 * time.Hour

	invType := domain.InvoiceTypeSubscription
	periodStart := now
	periodEnd := now.Add(duration)
	currentPeriodStart := &now

	if current.Plan == string(domain.SubscriptionPlanPro) && current.SubscriptionEndAt != nil && current.SubscriptionEndAt.After(now) {
		invType = domain.InvoiceTypeRenewal
		periodStart = *current.SubscriptionEndAt
		periodEnd = periodStart.Add(duration)
		if current.CurrentPeriodStart != nil {
			currentPeriodStart = current.CurrentPeriodStart
		}
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE users SET plan = 'pro', current_period_start = $2, subscription_end_at = $3, updated_at = $4 WHERE id = $1`,
		userID,
		currentPeriodStart,
		periodEnd,
		now,
	); err != nil {
		return err
	}

	invID, err := uuid.NewV7()
	if err != nil {
		invID = uuid.Must(uuid.NewRandom())
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO invoices (id, user_id, plan_id, type, seats, price, total_amount, period_start, period_end, status, payment_method, note, paid_at, created_at, updated_at)
		 VALUES ($1, $2, 'pro', $3, 1, 0, 0, $4, $5, 'paid', 'admin_manual', $6, $7, $7, $7)`,
		invID.String(),
		userID,
		string(invType),
		periodStart,
		periodEnd,
		strings.TrimSpace(note),
		now,
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (r *adminRepository) GetDashboardSummary(ctx context.Context) (*domain.DashboardSummary, error) {
	var summary domain.DashboardSummary
	query := `
		SELECT
			(SELECT COUNT(*) FROM users) AS total_users,
			(SELECT COUNT(*) FROM users WHERE plan = 'pro' AND (subscription_end_at IS NULL OR subscription_end_at > NOW())) AS pro_users,
			(SELECT COUNT(*) FROM users WHERE plan != 'pro' OR (subscription_end_at IS NOT NULL AND subscription_end_at <= NOW())) AS free_users,
			(SELECT COUNT(DISTINCT session_id) FROM web_visitor_sessions WHERE last_seen_at >= NOW() - INTERVAL '5 minutes') AS online_visitors,
			(SELECT COUNT(*) FROM web_visitor_sessions WHERE visit_date = (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date) AS today_visitors,
			(SELECT COALESCE(SUM(download_count), 0) FROM app_release_downloads) AS total_downloads
	`
	if err := r.db.GetContext(ctx, &summary, query); err != nil {
		return nil, err
	}
	return &summary, nil
}

func (r *adminRepository) GetDailyRegistrations(ctx context.Context, start, end time.Time) ([]domain.DashboardDailyPoint, error) {
	query := `
		SELECT TO_CHAR(DATE(created_at AT TIME ZONE 'UTC'), 'YYYY-MM-DD') AS date, COUNT(*) AS count
		FROM users
		WHERE created_at >= $1 AND created_at < $2
		GROUP BY DATE(created_at AT TIME ZONE 'UTC')
		ORDER BY DATE(created_at AT TIME ZONE 'UTC') ASC
	`
	var points []domain.DashboardDailyPoint
	if err := r.db.SelectContext(ctx, &points, query, start, end); err != nil {
		return nil, err
	}
	return points, nil
}

func (r *adminRepository) GetDailyInvoiceMetrics(ctx context.Context, invoiceType string, start, end time.Time) ([]domain.DashboardDailyPoint, error) {
	query := `
		SELECT
			TO_CHAR(DATE(COALESCE(paid_at, created_at) AT TIME ZONE 'UTC'), 'YYYY-MM-DD') AS date,
			COUNT(*) AS count,
			COALESCE(SUM(total_amount), 0) AS revenue
		FROM invoices
		WHERE status = 'paid'
		  AND type = $1
		  AND COALESCE(paid_at, created_at) >= $2
		  AND COALESCE(paid_at, created_at) < $3
		GROUP BY DATE(COALESCE(paid_at, created_at) AT TIME ZONE 'UTC')
		ORDER BY DATE(COALESCE(paid_at, created_at) AT TIME ZONE 'UTC') ASC
	`
	var points []domain.DashboardDailyPoint
	if err := r.db.SelectContext(ctx, &points, query, invoiceType, start, end); err != nil {
		return nil, err
	}
	return points, nil
}

func (r *adminRepository) RecordVisit(ctx context.Context, sessionID, path, userAgent string) error {
	query := `
		INSERT INTO web_visitor_sessions (id, session_id, visit_date, last_path, user_agent, first_seen_at, last_seen_at)
		VALUES ($1, $2, (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date, $3, $4, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		ON CONFLICT (session_id, visit_date)
		DO UPDATE SET
			last_path = EXCLUDED.last_path,
			user_agent = CASE WHEN EXCLUDED.user_agent != '' THEN EXCLUDED.user_agent ELSE web_visitor_sessions.user_agent END,
			last_seen_at = CURRENT_TIMESTAMP
	`
	_, err := r.db.ExecContext(ctx, query, uuid.NewString(), sessionID, path, userAgent)
	return err
}

func (r *adminRepository) GetDailyVisitors(ctx context.Context, start, end time.Time) ([]domain.DashboardDailyPoint, error) {
	query := `
		SELECT TO_CHAR(visit_date, 'YYYY-MM-DD') AS date, COUNT(*) AS count
		FROM web_visitor_sessions
		WHERE visit_date >= $1::date AND visit_date < $2::date
		GROUP BY visit_date
		ORDER BY visit_date ASC
	`
	var points []domain.DashboardDailyPoint
	if err := r.db.SelectContext(ctx, &points, query, start, end); err != nil {
		return nil, err
	}
	return points, nil
}

func (r *adminRepository) GetDailyDownloads(ctx context.Context, start, end time.Time) ([]domain.DashboardDailyPoint, error) {
	query := `
		SELECT TO_CHAR(DATE(created_at AT TIME ZONE 'UTC'), 'YYYY-MM-DD') AS date, COUNT(*) AS count
		FROM app_release_download_events
		WHERE created_at >= $1 AND created_at < $2
		GROUP BY DATE(created_at AT TIME ZONE 'UTC')
		ORDER BY DATE(created_at AT TIME ZONE 'UTC') ASC
	`
	var points []domain.DashboardDailyPoint
	if err := r.db.SelectContext(ctx, &points, query, start, end); err != nil {
		return nil, err
	}
	return points, nil
}
