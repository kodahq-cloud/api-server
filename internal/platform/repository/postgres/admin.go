package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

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
		SELECT
			a.id, a.name, a.email, a.password, a.role, a.role_id,
			COALESCE(r.name, a.role) AS role_name,
			COALESCE(r.permissions, '[]'::jsonb) AS permissions,
			a.is_active, a.last_login_at, a.created_at, a.updated_at
		FROM admins a
		LEFT JOIN admin_roles r ON r.id = a.role_id
		WHERE LOWER(a.email) = LOWER($1)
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
		SELECT
			a.id, a.name, a.email, a.password, a.role, a.role_id,
			COALESCE(r.name, a.role) AS role_name,
			COALESCE(r.permissions, '[]'::jsonb) AS permissions,
			a.is_active, a.last_login_at, a.created_at, a.updated_at
		FROM admins a
		LEFT JOIN admin_roles r ON r.id = a.role_id
		WHERE a.id = $1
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
	query := `
		UPDATE admins
		SET name = $2, email = $3, updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
	`
	res, err := r.db.ExecContext(ctx, query, id, strings.TrimSpace(name), strings.TrimSpace(email))
	if err != nil {
		return nil, err
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return nil, domain.ErrNotFound
	}
	return r.GetAdminByID(ctx, id)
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
	hasActiveProExpr := `(
		LOWER(users.plan) = 'pro'
		OR EXISTS (
			SELECT 1 FROM user_subscriptions us
			WHERE us.user_id = users.id
			  AND LOWER(us.plan) = 'pro'
			  AND (us.subscription_end_at IS NULL OR us.subscription_end_at > CURRENT_TIMESTAMP)
		)
	)`
	planSelect := fmt.Sprintf("CASE WHEN %s THEN 'pro' ELSE 'free' END AS plan", hasActiveProExpr)

	countBuilder := r.builder.Select("COUNT(*)").From("users")
	dataBuilder := r.builder.
		Select("id", "name", "email", "email_verified", "status", "banned_until", "COALESCE(ban_reason, '') as ban_reason", planSelect, "current_period_start", "subscription_end_at", "created_at", "updated_at").
		From("users")

	if filter.Plan != "" {
		switch strings.ToLower(strings.TrimSpace(filter.Plan)) {
		case "pro":
			cond := sq.Expr(hasActiveProExpr)
			countBuilder = countBuilder.Where(cond)
			dataBuilder = dataBuilder.Where(cond)
		case "free":
			cond := sq.Expr("NOT " + hasActiveProExpr)
			countBuilder = countBuilder.Where(cond)
			dataBuilder = dataBuilder.Where(cond)
		default:
			countBuilder = countBuilder.Where(sq.Eq{"plan": strings.ToLower(strings.TrimSpace(filter.Plan))})
			dataBuilder = dataBuilder.Where(sq.Eq{"plan": strings.ToLower(strings.TrimSpace(filter.Plan))})
		}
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
		SELECT id, name, email, email_verified, status, banned_until, COALESCE(ban_reason, '') as ban_reason, plan, current_period_start, subscription_end_at, created_at, updated_at
		FROM users
		WHERE id = $1
	`
	if err := r.db.GetContext(ctx, &user, userQuery, userID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}

	var workspaceCount int64
	wsCountQuery := `
		SELECT COUNT(*)
		FROM api.workspaces w
		INNER JOIN api.workspace_users wu ON wu.workspace_id = w.id
		WHERE wu.user_id = $1 AND w.deleted_at IS NULL
	`
	if err := r.db.GetContext(ctx, &workspaceCount, wsCountQuery, userID); err != nil {
		return nil, err
	}

	var invoices []domain.Invoice
	invQuery := `
		SELECT id, COALESCE(user_id::text, '') AS user_id, COALESCE(workspace_id::text, '') AS workspace_id, COALESCE(plan_id, '') AS plan_id, COALESCE(plan_pricing_id, '') AS plan_pricing_id, COALESCE(billing_period, '') AS billing_period, COALESCE(product, 'api') AS product, COALESCE(products, '["api"]'::jsonb) AS products, type, seats, price, total_amount, period_start, period_end, status, COALESCE(payment_method, '') AS payment_method, COALESCE(note, '') AS note, paid_at, created_at, updated_at
		FROM invoices
		WHERE user_id = $1
		   OR workspace_id IN (SELECT workspace_id FROM api.workspace_users WHERE user_id = $1)
		ORDER BY created_at DESC
		LIMIT 50
	`
	if err := r.db.SelectContext(ctx, &invoices, invQuery, userID); err != nil {
		return nil, err
	}

	var subs []domain.UserSubscription
	subQuery := `
		SELECT id, user_id, product, plan, current_period_start, subscription_end_at, created_at, updated_at
		FROM user_subscriptions
		WHERE user_id = $1
		ORDER BY product ASC
	`
	if err := r.db.SelectContext(ctx, &subs, subQuery, userID); err != nil {
		subs = []domain.UserSubscription{}
	}

	return &domain.AdminUserDetailResponse{
		User:           user,
		Subscriptions:  subs,
		WorkspaceCount: workspaceCount,
		Workspaces:     []any{},
		Invoices:       invoices,
	}, nil
}

func (r *adminRepository) BanUser(ctx context.Context, userID string, bannedUntil *time.Time, reason string) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE users
		SET status = $2, banned_until = $3, ban_reason = $4, updated_at = $5
		WHERE id = $1
	`, userID, domain.UserStatusBanned, bannedUntil, reason, time.Now().UTC())
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *adminRepository) UnbanUser(ctx context.Context, userID string) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE users
		SET status = $2, banned_until = NULL, ban_reason = '', updated_at = $3
		WHERE id = $1
	`, userID, domain.UserStatusActive, time.Now().UTC())
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *adminRepository) GrantUserPro(ctx context.Context, userID string, days int, note string, products []string) error {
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

	targetProducts := domain.NormalizeProducts(products, domain.ProductAPI)
	now := time.Now().UTC()
	duration := time.Duration(days) * 24 * time.Hour

	invType := domain.InvoiceTypeSubscription
	invPeriodStart := now
	invPeriodEnd := now.Add(duration)

	for _, prod := range targetProducts {
		var sub struct {
			Plan               string     `db:"plan"`
			CurrentPeriodStart *time.Time `db:"current_period_start"`
			SubscriptionEndAt  *time.Time `db:"subscription_end_at"`
		}
		subErr := tx.GetContext(
			ctx,
			&sub,
			`SELECT COALESCE(plan, 'free') AS plan, current_period_start, subscription_end_at
			 FROM user_subscriptions WHERE user_id = $1 AND product = $2 FOR UPDATE`,
			userID,
			prod,
		)
		if subErr != nil && !errors.Is(subErr, sql.ErrNoRows) {
			return subErr
		}

		// Fallback to legacy users table columns for "api" if no user_subscriptions row yet.
		if errors.Is(subErr, sql.ErrNoRows) && prod == domain.ProductAPI {
			sub.Plan = current.Plan
			sub.CurrentPeriodStart = current.CurrentPeriodStart
			sub.SubscriptionEndAt = current.SubscriptionEndAt
		}

		periodStart := now
		periodEnd := now.Add(duration)
		currentPeriodStart := &now

		if sub.Plan == string(domain.SubscriptionPlanPro) && sub.SubscriptionEndAt != nil && sub.SubscriptionEndAt.After(now) {
			invType = domain.InvoiceTypeRenewal
			periodStart = *sub.SubscriptionEndAt
			periodEnd = periodStart.Add(duration)
			if sub.CurrentPeriodStart != nil {
				currentPeriodStart = sub.CurrentPeriodStart
			}
		}

		subID, err := uuid.NewV7()
		if err != nil {
			subID = uuid.Must(uuid.NewRandom())
		}
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO user_subscriptions (id, user_id, product, plan, current_period_start, subscription_end_at, created_at, updated_at)
			 VALUES ($1, $2, $3, 'pro', $4, $5, $6, $6)
			 ON CONFLICT (user_id, product) DO UPDATE SET
				plan = 'pro',
				current_period_start = EXCLUDED.current_period_start,
				subscription_end_at = EXCLUDED.subscription_end_at,
				updated_at = EXCLUDED.updated_at`,
			subID.String(),
			userID,
			prod,
			currentPeriodStart,
			periodEnd,
			now,
		); err != nil {
			return err
		}

		if prod == domain.ProductAPI {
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
		}

		if periodEnd.After(invPeriodEnd) {
			invPeriodStart = periodStart
			invPeriodEnd = periodEnd
		}
	}

	invID, err := uuid.NewV7()
	if err != nil {
		invID = uuid.Must(uuid.NewRandom())
	}

	productsJSON := domain.ProductList(targetProducts)
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO invoices (id, user_id, plan_id, product, products, type, seats, price, total_amount, period_start, period_end, status, payment_method, note, paid_at, created_at, updated_at)
		 VALUES ($1, $2, 'pro', $3, $4, $5, 1, 0, 0, $6, $7, 'paid', 'admin_manual', $8, $9, $9, $9)`,
		invID.String(),
		userID,
		targetProducts[0],
		productsJSON,
		string(invType),
		invPeriodStart,
		invPeriodEnd,
		strings.TrimSpace(note),
		now,
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (r *adminRepository) GetDashboardSummary(ctx context.Context, product string) (*domain.DashboardSummary, error) {
	var summary domain.DashboardSummary
	if strings.TrimSpace(product) == "" {
		query := `
			SELECT
				(SELECT COUNT(*) FROM users) AS total_users,
				(SELECT COUNT(*) FROM users WHERE plan = 'pro' AND (subscription_end_at IS NULL OR subscription_end_at > NOW())) AS pro_users,
				(SELECT COUNT(*) FROM users WHERE plan != 'pro' OR (subscription_end_at IS NOT NULL AND subscription_end_at <= NOW())) AS free_users,
				(SELECT COUNT(*) FROM api.workspaces WHERE deleted_at IS NULL) AS total_workspaces,
				(SELECT COUNT(DISTINCT session_id) FROM web_visitor_sessions WHERE last_seen_at >= NOW() - INTERVAL '5 minutes') AS online_visitors,
				(SELECT COUNT(*) FROM web_visitor_sessions WHERE visit_date = (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date) AS today_visitors,
				(SELECT COUNT(DISTINCT client_id) FROM desktop_active_sessions WHERE last_seen_at >= NOW() - INTERVAL '5 minutes') AS online_desktop,
				(SELECT COUNT(*) FROM desktop_active_sessions WHERE visit_date = (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date) AS today_desktop,
				(SELECT COALESCE(SUM(download_count), 0) FROM app_release_downloads) AS total_downloads
		`
		if err := r.db.GetContext(ctx, &summary, query); err != nil {
			return nil, err
		}
		return &summary, nil
	}

	normalized := domain.NormalizeProduct(product)
	productID := domain.ResolveReleaseProductID(normalized)
	query := `
		SELECT
			(SELECT COUNT(*) FROM users) AS total_users,
			(SELECT COUNT(*) FROM user_subscriptions WHERE product = $1 AND plan = 'pro' AND (subscription_end_at IS NULL OR subscription_end_at > NOW())) AS pro_users,
			GREATEST(0, (SELECT COUNT(*) FROM users) - (SELECT COUNT(*) FROM user_subscriptions WHERE product = $1 AND plan = 'pro' AND (subscription_end_at IS NULL OR subscription_end_at > NOW()))) AS free_users,
			(SELECT COUNT(*) FROM api.workspaces WHERE deleted_at IS NULL) AS total_workspaces,
			(SELECT COUNT(DISTINCT session_id) FROM web_visitor_sessions WHERE last_seen_at >= NOW() - INTERVAL '5 minutes') AS online_visitors,
			(SELECT COUNT(*) FROM web_visitor_sessions WHERE visit_date = (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date) AS today_visitors,
			(SELECT COUNT(DISTINCT client_id) FROM desktop_active_sessions WHERE last_seen_at >= NOW() - INTERVAL '5 minutes') AS online_desktop,
			(SELECT COUNT(*) FROM desktop_active_sessions WHERE visit_date = (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date) AS today_desktop,
			(SELECT COALESCE(SUM(d.download_count), 0) FROM app_release_downloads d JOIN app_releases r ON r.id = d.release_id WHERE r.product_id = $2) AS total_downloads
	`
	if err := r.db.GetContext(ctx, &summary, query, normalized, productID); err != nil {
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

func (r *adminRepository) GetDailyInvoiceMetrics(ctx context.Context, invoiceType, product string, start, end time.Time) ([]domain.DashboardDailyPoint, error) {
	var points []domain.DashboardDailyPoint
	if strings.TrimSpace(product) == "" {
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
		if err := r.db.SelectContext(ctx, &points, query, invoiceType, start, end); err != nil {
			return nil, err
		}
		return points, nil
	}

	prodJSON := fmt.Sprintf("[%q]", domain.NormalizeProduct(product))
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
		  AND COALESCE(products, jsonb_build_array(CASE WHEN LOWER(COALESCE(product, '')) IN ('db', 'koda-db', 'koda_db') THEN 'db' ELSE 'api' END)) @> $4::jsonb
		GROUP BY DATE(COALESCE(paid_at, created_at) AT TIME ZONE 'UTC')
		ORDER BY DATE(COALESCE(paid_at, created_at) AT TIME ZONE 'UTC') ASC
	`
	if err := r.db.SelectContext(ctx, &points, query, invoiceType, start, end, prodJSON); err != nil {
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
	_, err := r.db.ExecContext(ctx, query, newUUID(), sessionID, path, userAgent)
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

func (r *adminRepository) GetDailyDesktopActive(ctx context.Context, start, end time.Time) ([]domain.DashboardDailyPoint, error) {
	query := `
		SELECT TO_CHAR(visit_date, 'YYYY-MM-DD') AS date, COUNT(*) AS count
		FROM desktop_active_sessions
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

func (r *adminRepository) GetDailyDownloads(ctx context.Context, product string, start, end time.Time) ([]domain.DashboardDailyPoint, error) {
	var points []domain.DashboardDailyPoint
	if strings.TrimSpace(product) == "" {
		query := `
			SELECT TO_CHAR(DATE(created_at AT TIME ZONE 'UTC'), 'YYYY-MM-DD') AS date, COUNT(*) AS count
			FROM app_release_download_events
			WHERE created_at >= $1 AND created_at < $2
			GROUP BY DATE(created_at AT TIME ZONE 'UTC')
			ORDER BY DATE(created_at AT TIME ZONE 'UTC') ASC
		`
		if err := r.db.SelectContext(ctx, &points, query, start, end); err != nil {
			return nil, err
		}
		return points, nil
	}

	normalized := domain.NormalizeProduct(product)
	productID := domain.ResolveReleaseProductID(normalized)
	query := `
		SELECT TO_CHAR(DATE(e.created_at AT TIME ZONE 'UTC'), 'YYYY-MM-DD') AS date, COUNT(*) AS count
		FROM app_release_download_events e
		JOIN app_release_downloads d ON d.id = e.download_id
		JOIN app_releases r ON r.id = d.release_id
		WHERE e.created_at >= $1 AND e.created_at < $2
		  AND r.product_id = $3
		GROUP BY DATE(e.created_at AT TIME ZONE 'UTC')
		ORDER BY DATE(e.created_at AT TIME ZONE 'UTC') ASC
	`
	if err := r.db.SelectContext(ctx, &points, query, start, end, productID); err != nil {
		return nil, err
	}
	return points, nil
}

type adminPlanRow struct {
	ID            string         `db:"id"`
	ProductID     sql.NullString `db:"product_id"`
	Name          string         `db:"name"`
	Type          string         `db:"type"`
	MinSeats      int            `db:"min_seats"`
	MaxSeats      int            `db:"max_seats"`
	IncludedSeats int            `db:"included_seats"`
	Features      string         `db:"features"`
	IsActive      bool           `db:"is_active"`
	SortOrder     int            `db:"sort_order"`
	CreatedAt     time.Time      `db:"created_at"`
	UpdatedAt     time.Time      `db:"updated_at"`
}

type adminPlanPricingRow struct {
	ID                     string    `db:"id"`
	PlanID                 string    `db:"plan_id"`
	BillingPeriod          string    `db:"billing_period"`
	DurationDays           int       `db:"duration_days"`
	OriginalPricePerSeat   float64   `db:"original_price_per_seat"`
	DiscountedPricePerSeat float64   `db:"discounted_price_per_seat"`
	DiscountPercentage     float64   `db:"discount_percentage"`
	Currency               string    `db:"currency"`
	IsActive               bool      `db:"is_active"`
	SortOrder              int       `db:"sort_order"`
	CreatedAt              time.Time `db:"created_at"`
	UpdatedAt              time.Time `db:"updated_at"`
}

func (p *adminPlanRow) toDomain(pricings []domain.AdminPlanPricing) domain.AdminPlan {
	var features []string
	if len(p.Features) > 0 {
		_ = json.Unmarshal([]byte(p.Features), &features)
	}
	if features == nil {
		features = []string{}
	}
	if pricings == nil {
		pricings = []domain.AdminPlanPricing{}
	}
	var productID *string
	if p.ProductID.Valid && strings.TrimSpace(p.ProductID.String) != "" {
		v := strings.TrimSpace(p.ProductID.String)
		productID = &v
	}
	return domain.AdminPlan{
		ID:            p.ID,
		ProductID:     productID,
		Name:          p.Name,
		Type:          p.Type,
		MinSeats:      p.MinSeats,
		MaxSeats:      p.MaxSeats,
		IncludedSeats: p.IncludedSeats,
		Features:      features,
		IsActive:      p.IsActive,
		SortOrder:     p.SortOrder,
		CreatedAt:     p.CreatedAt,
		UpdatedAt:     p.UpdatedAt,
		Pricings:      pricings,
	}
}

func (pp *adminPlanPricingRow) toDomain() domain.AdminPlanPricing {
	return domain.AdminPlanPricing{
		ID:                     pp.ID,
		PlanID:                 pp.PlanID,
		BillingPeriod:          pp.BillingPeriod,
		DurationDays:           pp.DurationDays,
		OriginalPricePerSeat:   pp.OriginalPricePerSeat,
		DiscountedPricePerSeat: pp.DiscountedPricePerSeat,
		DiscountPercentage:     pp.DiscountPercentage,
		Currency:               pp.Currency,
		IsActive:               pp.IsActive,
		SortOrder:              pp.SortOrder,
		CreatedAt:              pp.CreatedAt,
		UpdatedAt:              pp.UpdatedAt,
	}
}

func (r *adminRepository) ListPlans(ctx context.Context) ([]domain.AdminPlan, error) {
	query := `
		SELECT id, product_id, name, type, min_seats, max_seats, included_seats,
		       features, is_active, sort_order, created_at, updated_at
		FROM plans
		ORDER BY product_id ASC NULLS LAST, sort_order ASC, created_at ASC
	`
	var rows []adminPlanRow
	if err := r.db.SelectContext(ctx, &rows, query); err != nil {
		return nil, err
	}

	pricingQuery := `
		SELECT id, plan_id, billing_period, duration_days,
		       original_price_per_seat, discounted_price_per_seat,
		       discount_percentage, currency, is_active, sort_order,
		       created_at, updated_at
		FROM plan_pricings
		ORDER BY sort_order ASC, created_at ASC
	`
	var pricingRows []adminPlanPricingRow
	if err := r.db.SelectContext(ctx, &pricingRows, pricingQuery); err != nil {
		return nil, err
	}

	pricingsByPlan := make(map[string][]domain.AdminPlanPricing)
	for i := range pricingRows {
		pr := pricingRows[i].toDomain()
		pricingsByPlan[pr.PlanID] = append(pricingsByPlan[pr.PlanID], pr)
	}

	plans := make([]domain.AdminPlan, 0, len(rows))
	for i := range rows {
		plans = append(plans, rows[i].toDomain(pricingsByPlan[rows[i].ID]))
	}
	return plans, nil
}

func (r *adminRepository) GetPlanByID(ctx context.Context, id string) (*domain.AdminPlan, error) {
	query := `
		SELECT id, product_id, name, type, min_seats, max_seats, included_seats,
		       features, is_active, sort_order, created_at, updated_at
		FROM plans
		WHERE id = $1
	`
	var row adminPlanRow
	if err := r.db.GetContext(ctx, &row, query, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}

	pricingQuery := `
		SELECT id, plan_id, billing_period, duration_days,
		       original_price_per_seat, discounted_price_per_seat,
		       discount_percentage, currency, is_active, sort_order,
		       created_at, updated_at
		FROM plan_pricings
		WHERE plan_id = $1
		ORDER BY sort_order ASC, created_at ASC
	`
	var pricingRows []adminPlanPricingRow
	if err := r.db.SelectContext(ctx, &pricingRows, pricingQuery, id); err != nil {
		return nil, err
	}

	pricings := make([]domain.AdminPlanPricing, 0, len(pricingRows))
	for i := range pricingRows {
		pricings = append(pricings, pricingRows[i].toDomain())
	}

	plan := row.toDomain(pricings)
	return &plan, nil
}

func (r *adminRepository) CreatePlan(ctx context.Context, plan domain.AdminPlan) (*domain.AdminPlan, error) {
	features := plan.Features
	if features == nil {
		features = []string{}
	}
	featuresJSON, err := json.Marshal(features)
	if err != nil {
		return nil, err
	}

	var productID sql.NullString
	if plan.ProductID != nil && strings.TrimSpace(*plan.ProductID) != "" {
		productID = sql.NullString{String: strings.TrimSpace(*plan.ProductID), Valid: true}
	}

	query := `
		INSERT INTO plans (
			id, product_id, name, type, min_seats, max_seats, included_seats,
			features, is_active, sort_order
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9, $10
		)
		RETURNING id, product_id, name, type, min_seats, max_seats, included_seats,
		          features, is_active, sort_order, created_at, updated_at
	`
	var row adminPlanRow
	err = r.db.GetContext(
		ctx,
		&row,
		query,
		plan.ID,
		productID,
		plan.Name,
		plan.Type,
		plan.MinSeats,
		plan.MaxSeats,
		plan.IncludedSeats,
		string(featuresJSON),
		plan.IsActive,
		plan.SortOrder,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.ErrConflict
		}
		return nil, err
	}
	created := row.toDomain(nil)
	return &created, nil
}

func (r *adminRepository) UpdatePlan(ctx context.Context, plan domain.AdminPlan) (*domain.AdminPlan, error) {
	features := plan.Features
	if features == nil {
		features = []string{}
	}
	featuresJSON, err := json.Marshal(features)
	if err != nil {
		return nil, err
	}

	var productID sql.NullString
	if plan.ProductID != nil && strings.TrimSpace(*plan.ProductID) != "" {
		productID = sql.NullString{String: strings.TrimSpace(*plan.ProductID), Valid: true}
	}

	query := `
		UPDATE plans
		SET product_id = $2,
		    name = $3,
		    type = $4,
		    min_seats = $5,
		    max_seats = $6,
		    included_seats = $7,
		    features = $8::jsonb,
		    is_active = $9,
		    sort_order = $10,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
		RETURNING id, product_id, name, type, min_seats, max_seats, included_seats,
		          features, is_active, sort_order, created_at, updated_at
	`
	var row adminPlanRow
	err = r.db.GetContext(
		ctx,
		&row,
		query,
		plan.ID,
		productID,
		plan.Name,
		plan.Type,
		plan.MinSeats,
		plan.MaxSeats,
		plan.IncludedSeats,
		string(featuresJSON),
		plan.IsActive,
		plan.SortOrder,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		if isUniqueViolation(err) {
			return nil, domain.ErrConflict
		}
		return nil, err
	}
	return r.GetPlanByID(ctx, row.ID)
}

func (r *adminRepository) UpdatePlanStatus(ctx context.Context, id string, isActive bool) (*domain.AdminPlan, error) {
	query := `
		UPDATE plans
		SET is_active = $2,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
		RETURNING id
	`
	var updatedID string
	if err := r.db.GetContext(ctx, &updatedID, query, id, isActive); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return r.GetPlanByID(ctx, updatedID)
}

func (r *adminRepository) GetPlanPricingByID(ctx context.Context, id string) (*domain.AdminPlanPricing, error) {
	query := `
		SELECT id, plan_id, billing_period, duration_days,
		       original_price_per_seat, discounted_price_per_seat,
		       discount_percentage, currency, is_active, sort_order,
		       created_at, updated_at
		FROM plan_pricings
		WHERE id = $1
	`
	var row adminPlanPricingRow
	if err := r.db.GetContext(ctx, &row, query, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	pr := row.toDomain()
	return &pr, nil
}

func (r *adminRepository) CreatePlanPricing(ctx context.Context, pricing domain.AdminPlanPricing) (*domain.AdminPlanPricing, error) {
	query := `
		INSERT INTO plan_pricings (
			id, plan_id, billing_period, duration_days,
			original_price_per_seat, discounted_price_per_seat,
			discount_percentage, currency, is_active, sort_order
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10
		)
		RETURNING id, plan_id, billing_period, duration_days,
		          original_price_per_seat, discounted_price_per_seat,
		          discount_percentage, currency, is_active, sort_order,
		          created_at, updated_at
	`
	var row adminPlanPricingRow
	err := r.db.GetContext(
		ctx,
		&row,
		query,
		pricing.ID,
		pricing.PlanID,
		pricing.BillingPeriod,
		pricing.DurationDays,
		pricing.OriginalPricePerSeat,
		pricing.DiscountedPricePerSeat,
		pricing.DiscountPercentage,
		pricing.Currency,
		pricing.IsActive,
		pricing.SortOrder,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.ErrConflict
		}
		return nil, err
	}
	created := row.toDomain()
	return &created, nil
}

func (r *adminRepository) UpdatePlanPricing(ctx context.Context, pricing domain.AdminPlanPricing) (*domain.AdminPlanPricing, error) {
	query := `
		UPDATE plan_pricings
		SET billing_period = $3,
		    duration_days = $4,
		    original_price_per_seat = $5,
		    discounted_price_per_seat = $6,
		    discount_percentage = $7,
		    currency = $8,
		    is_active = $9,
		    sort_order = $10,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $1 AND plan_id = $2
		RETURNING id, plan_id, billing_period, duration_days,
		          original_price_per_seat, discounted_price_per_seat,
		          discount_percentage, currency, is_active, sort_order,
		          created_at, updated_at
	`
	var row adminPlanPricingRow
	err := r.db.GetContext(
		ctx,
		&row,
		query,
		pricing.ID,
		pricing.PlanID,
		pricing.BillingPeriod,
		pricing.DurationDays,
		pricing.OriginalPricePerSeat,
		pricing.DiscountedPricePerSeat,
		pricing.DiscountPercentage,
		pricing.Currency,
		pricing.IsActive,
		pricing.SortOrder,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		if isUniqueViolation(err) {
			return nil, domain.ErrConflict
		}
		return nil, err
	}
	updated := row.toDomain()
	return &updated, nil
}

func (r *adminRepository) UpdatePlanPricingStatus(ctx context.Context, planID, pricingID string, isActive bool) (*domain.AdminPlanPricing, error) {
	query := `
		UPDATE plan_pricings
		SET is_active = $3,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $1 AND plan_id = $2
		RETURNING id, plan_id, billing_period, duration_days,
		          original_price_per_seat, discounted_price_per_seat,
		          discount_percentage, currency, is_active, sort_order,
		          created_at, updated_at
	`
	var row adminPlanPricingRow
	if err := r.db.GetContext(ctx, &row, query, pricingID, planID, isActive); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	updated := row.toDomain()
	return &updated, nil
}

func (r *adminRepository) DeletePlanPricing(ctx context.Context, planID, pricingID string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM plan_pricings WHERE id = $1 AND plan_id = $2`, pricingID, planID)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err == nil && affected == 0 {
		return domain.ErrNotFound
	}
	return err
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "23505") || strings.Contains(strings.ToLower(msg), "duplicate key")
}

func (r *adminRepository) ListInvoices(ctx context.Context, filter domain.AdminInvoiceListFilter) ([]domain.AdminInvoiceSummary, int64, error) {
	where := sq.And{}
	if len(filter.UserIDs) > 0 {
		where = append(where, sq.Eq{"i.user_id": filter.UserIDs})
	}
	if s := strings.TrimSpace(filter.Status); s != "" {
		where = append(where, sq.Eq{"i.status": s})
	}
	if t := strings.TrimSpace(filter.Type); t != "" {
		where = append(where, sq.Eq{"i.type": t})
	}
	if p := strings.TrimSpace(filter.Product); p != "" && !strings.EqualFold(p, "all") {
		prodJSON := fmt.Sprintf("[%q]", domain.NormalizeProduct(p))
		where = append(where, sq.Expr("COALESCE(i.products, jsonb_build_array(CASE WHEN LOWER(COALESCE(i.product, '')) IN ('db', 'koda-db', 'koda_db') THEN 'db' ELSE 'api' END)) @> ?::jsonb", prodJSON))
	}
	if search := strings.TrimSpace(filter.Search); search != "" {
		pattern := "%" + search + "%"
		where = append(where, sq.Or{
			sq.ILike{"u.name": pattern},
			sq.ILike{"u.email": pattern},
			sq.ILike{"i.id::text": pattern},
			sq.ILike{"i.product": pattern},
			sq.ILike{"i.payment_method": pattern},
			sq.ILike{"i.voucher_code": pattern},
			sq.ILike{"i.note": pattern},
		})
	}

	countBuilder := r.builder.
		Select("COUNT(*)").
		From("invoices i").
		LeftJoin("users u ON u.id = i.user_id").
		Where(where)

	countSQL, countArgs, err := countBuilder.ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("failed to build admin invoice count query: %w", err)
	}
	var total int64
	if err := r.db.GetContext(ctx, &total, countSQL, countArgs...); err != nil {
		return nil, 0, fmt.Errorf("failed to count admin invoices: %w", err)
	}

	offset := uint64((filter.Page - 1) * filter.Limit)
	listBuilder := r.builder.
		Select(
			"i.id",
			"COALESCE(i.user_id::text, '') AS user_id",
			"COALESCE(u.name, '') AS user_name",
			"COALESCE(u.email, '') AS user_email",
			"COALESCE(i.workspace_id::text, '') AS workspace_id",
			"COALESCE(w.name, '') AS workspace_name",
			"COALESCE(i.plan_id, '') AS plan_id",
			"COALESCE(i.plan_pricing_id, '') AS plan_pricing_id",
			"COALESCE(i.billing_period, '') AS billing_period",
			"COALESCE(i.product, 'api') AS product",
			"COALESCE(i.products, jsonb_build_array(COALESCE(NULLIF(i.product, ''), 'api'))) AS products",
			"i.type",
			"i.seats",
			"i.price",
			"i.total_amount",
			"COALESCE(i.voucher_code, '') AS voucher_code",
			"COALESCE(i.discount_amount, 0) AS discount_amount",
			"i.period_start",
			"i.period_end",
			"i.status",
			"COALESCE(i.payment_method, '') AS payment_method",
			"COALESCE(i.note, '') AS note",
			"i.paid_at",
			"i.created_at",
			"i.updated_at",
		).
		From("invoices i").
		LeftJoin("users u ON u.id = i.user_id").
		LeftJoin("api.workspaces w ON w.id = i.workspace_id").
		Where(where).
		OrderBy("i.created_at DESC").
		Limit(uint64(filter.Limit)).
		Offset(offset)

	listSQL, listArgs, err := listBuilder.ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("failed to build admin invoice list query: %w", err)
	}
	var invoices []domain.AdminInvoiceSummary
	if err := r.db.SelectContext(ctx, &invoices, listSQL, listArgs...); err != nil {
		return nil, 0, fmt.Errorf("failed to list admin invoices: %w", err)
	}
	return invoices, total, nil
}

func (r *adminRepository) GetInvoiceByIDForAdmin(ctx context.Context, invoiceID string) (*domain.AdminInvoiceSummary, error) {
	query, args, err := r.builder.
		Select(
			"i.id",
			"COALESCE(i.user_id::text, '') AS user_id",
			"COALESCE(u.name, '') AS user_name",
			"COALESCE(u.email, '') AS user_email",
			"COALESCE(i.workspace_id::text, '') AS workspace_id",
			"COALESCE(w.name, '') AS workspace_name",
			"COALESCE(i.plan_id, '') AS plan_id",
			"COALESCE(i.plan_pricing_id, '') AS plan_pricing_id",
			"COALESCE(i.billing_period, '') AS billing_period",
			"COALESCE(i.product, 'api') AS product",
			"COALESCE(i.products, jsonb_build_array(COALESCE(NULLIF(i.product, ''), 'api'))) AS products",
			"i.type",
			"i.seats",
			"i.price",
			"i.total_amount",
			"COALESCE(i.voucher_code, '') AS voucher_code",
			"COALESCE(i.discount_amount, 0) AS discount_amount",
			"i.period_start",
			"i.period_end",
			"i.status",
			"COALESCE(i.payment_method, '') AS payment_method",
			"COALESCE(i.note, '') AS note",
			"i.paid_at",
			"i.created_at",
			"i.updated_at",
		).
		From("invoices i").
		LeftJoin("users u ON u.id = i.user_id").
		LeftJoin("api.workspaces w ON w.id = i.workspace_id").
		Where(sq.Eq{"i.id": invoiceID}).
		ToSql()
	if err != nil {
		return nil, err
	}
	var inv domain.AdminInvoiceSummary
	if err := r.db.GetContext(ctx, &inv, query, args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &inv, nil
}

func (r *adminRepository) UpdateInvoiceNote(ctx context.Context, invoiceID, note string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE invoices SET note = $2, updated_at = $3 WHERE id = $1`, invoiceID, note, time.Now().UTC())
	return err
}
