package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
)

type voucherRepository struct {
	db      *sqlx.DB
	builder sq.StatementBuilderType
}

func NewVoucherRepository(db *sqlx.DB) ports.VoucherRepository {
	return &voucherRepository{
		db:      db,
		builder: sq.StatementBuilder.PlaceholderFormat(sq.Dollar),
	}
}

func (r *voucherRepository) Create(ctx context.Context, voucher *domain.Voucher) error {
	if voucher.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		voucher.ID = id.String()
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	query, args, err := r.builder.
		Insert("vouchers").
		Columns("id", "code", "description", "discount_type", "discount_value", "trial_days", "max_used_per_user", "quota", "used_count", "start_date", "end_date", "is_active", "created_at", "updated_at").
		Values(voucher.ID, voucher.Code, voucher.Description, voucher.DiscountType, voucher.DiscountValue, voucher.TrialDays, voucher.MaxUsedPerUser, voucher.Quota, voucher.UsedCount, voucher.StartDate, voucher.EndDate, voucher.IsActive, voucher.CreatedAt, voucher.UpdatedAt).
		ToSql()
	if err != nil {
		return fmt.Errorf("failed to build insert voucher query: %w", err)
	}

	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "unique") {
			return domain.ErrConflict
		}
		return fmt.Errorf("failed to insert voucher: %w", err)
	}

	if err := r.replaceRelations(ctx, tx, voucher.ID, voucher.PlanIDs, voucher.ProductCodes, voucher.PricingIDs, voucher.UserIDs); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit voucher transaction: %w", err)
	}
	return nil
}

func (r *voucherRepository) Update(ctx context.Context, voucher *domain.Voucher) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	query, args, err := r.builder.
		Update("vouchers").
		Set("code", voucher.Code).
		Set("description", voucher.Description).
		Set("discount_type", voucher.DiscountType).
		Set("discount_value", voucher.DiscountValue).
		Set("trial_days", voucher.TrialDays).
		Set("max_used_per_user", voucher.MaxUsedPerUser).
		Set("quota", voucher.Quota).
		Set("start_date", voucher.StartDate).
		Set("end_date", voucher.EndDate).
		Set("is_active", voucher.IsActive).
		Set("updated_at", voucher.UpdatedAt).
		Where(sq.Eq{"id": voucher.ID}).
		ToSql()
	if err != nil {
		return fmt.Errorf("failed to build update voucher query: %w", err)
	}

	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "unique") {
			return domain.ErrConflict
		}
		return fmt.Errorf("failed to update voucher: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return domain.ErrNotFound
	}

	if err := r.replaceRelations(ctx, tx, voucher.ID, voucher.PlanIDs, voucher.ProductCodes, voucher.PricingIDs, voucher.UserIDs); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit voucher update: %w", err)
	}
	return nil
}

func (r *voucherRepository) replaceRelations(ctx context.Context, tx *sqlx.Tx, voucherID string, planIDs, productCodes, pricingIDs, userIDs []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM voucher_plans WHERE voucher_id = $1`, voucherID); err != nil {
		return fmt.Errorf("failed to clear voucher plans: %w", err)
	}
	for _, pid := range uniqueNonEmpty(planIDs) {
		if _, err := tx.ExecContext(ctx, `INSERT INTO voucher_plans (voucher_id, plan_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, voucherID, pid); err != nil {
			return fmt.Errorf("failed to insert voucher plan: %w", err)
		}
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM voucher_products WHERE voucher_id = $1`, voucherID); err != nil {
		return fmt.Errorf("failed to clear voucher products: %w", err)
	}
	for _, pcode := range uniqueNonEmpty(productCodes) {
		norm := strings.ToLower(strings.TrimSpace(pcode))
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO voucher_products (voucher_id, product_id)
			SELECT $1, id FROM products
			WHERE slug = $2 OR aliases ? $2 OR id::text = $2
			LIMIT 1
			ON CONFLICT DO NOTHING
		`, voucherID, norm); err != nil {
			return fmt.Errorf("failed to insert voucher product: %w", err)
		}
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM voucher_pricings WHERE voucher_id = $1`, voucherID); err != nil {
		return fmt.Errorf("failed to clear voucher pricings: %w", err)
	}
	for _, prid := range uniqueNonEmpty(pricingIDs) {
		if _, err := tx.ExecContext(ctx, `INSERT INTO voucher_pricings (voucher_id, plan_pricing_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, voucherID, prid); err != nil {
			return fmt.Errorf("failed to insert voucher pricing: %w", err)
		}
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM voucher_users WHERE voucher_id = $1`, voucherID); err != nil {
		return fmt.Errorf("failed to clear voucher users: %w", err)
	}
	for _, uid := range uniqueNonEmpty(userIDs) {
		if _, err := tx.ExecContext(ctx, `INSERT INTO voucher_users (voucher_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, voucherID, uid); err != nil {
			return fmt.Errorf("failed to insert voucher user: %w", err)
		}
	}
	return nil
}

func (r *voucherRepository) Delete(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM vouchers WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("failed to delete voucher: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *voucherRepository) GetByID(ctx context.Context, id string) (*domain.Voucher, error) {
	var v domain.Voucher
	err := r.db.GetContext(ctx, &v, `
		SELECT id, code, description, discount_type, discount_value, trial_days, max_used_per_user, quota, used_count, start_date, end_date, is_active, created_at, updated_at
		FROM vouchers WHERE id = $1
	`, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get voucher by id: %w", err)
	}
	if err := r.hydrateRelations(ctx, r.db, &v); err != nil {
		return nil, err
	}
	redemptions, err := r.loadRedemptions(ctx, r.db, v.ID)
	if err != nil {
		return nil, err
	}
	v.Redemptions = redemptions
	return &v, nil
}

func (r *voucherRepository) loadRedemptions(ctx context.Context, q sqlx.QueryerContext, voucherID string) ([]domain.VoucherRedemptionSummary, error) {
	var redemptions []domain.VoucherRedemptionSummary
	if err := sqlx.SelectContext(ctx, q, &redemptions, `
		SELECT
			vr.id,
			vr.user_id,
			COALESCE(u.name, '') AS user_name,
			COALESCE(u.email, '') AS user_email,
			vr.invoice_id,
			COALESCE(i.product, 'api') AS product,
			COALESCE(i.plan_id, '') AS plan_id,
			COALESCE(p.name, i.plan_id, '') AS plan_name,
			COALESCE(i.discount_amount, 0) AS discount_amount,
			COALESCE(i.total_amount, 0) AS total_amount,
			COALESCE(i.status, '') AS invoice_status,
			vr.created_at
		FROM voucher_redemptions vr
		LEFT JOIN users u ON u.id = vr.user_id
		LEFT JOIN invoices i ON i.id = vr.invoice_id
		LEFT JOIN plans p ON p.id = i.plan_id
		WHERE vr.voucher_id = $1
		ORDER BY vr.created_at DESC
	`, voucherID); err != nil {
		return nil, fmt.Errorf("failed to load voucher redemptions: %w", err)
	}
	if redemptions == nil {
		redemptions = []domain.VoucherRedemptionSummary{}
	}
	return redemptions, nil
}

func (r *voucherRepository) GetByCode(ctx context.Context, code string) (*domain.Voucher, error) {
	var v domain.Voucher
	err := r.db.GetContext(ctx, &v, `
		SELECT id, code, description, discount_type, discount_value, trial_days, max_used_per_user, quota, used_count, start_date, end_date, is_active, created_at, updated_at
		FROM vouchers WHERE UPPER(code) = UPPER($1)
	`, strings.TrimSpace(code))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get voucher by code: %w", err)
	}
	if err := r.hydrateRelations(ctx, r.db, &v); err != nil {
		return nil, err
	}
	return &v, nil
}

func (r *voucherRepository) List(ctx context.Context, filter domain.VoucherListFilter) ([]domain.Voucher, int64, error) {
	page := filter.Page
	if page < 1 {
		page = 1
	}
	limit := filter.Limit
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	countBuilder := r.builder.Select("COUNT(*)").From("vouchers")
	selectBuilder := r.builder.
		Select("id", "code", "description", "discount_type", "discount_value", "trial_days", "max_used_per_user", "quota", "used_count", "start_date", "end_date", "is_active", "created_at", "updated_at").
		From("vouchers")

	if search := strings.TrimSpace(filter.Search); search != "" {
		pattern := "%" + search + "%"
		pred := sq.Or{
			sq.ILike{"code": pattern},
			sq.ILike{"description": pattern},
		}
		countBuilder = countBuilder.Where(pred)
		selectBuilder = selectBuilder.Where(pred)
	}

	if filter.IsActive != nil {
		countBuilder = countBuilder.Where(sq.Eq{"is_active": *filter.IsActive})
		selectBuilder = selectBuilder.Where(sq.Eq{"is_active": *filter.IsActive})
	}

	if len(filter.ProductIDs) > 0 {
		placeholders := sq.Placeholders(len(filter.ProductIDs))
		expr := fmt.Sprintf(`(
			EXISTS (SELECT 1 FROM voucher_products vp WHERE vp.voucher_id = vouchers.id AND vp.product_id IN (%s))
			OR EXISTS (
				SELECT 1 FROM voucher_pricings vp
				JOIN plan_pricings pp ON pp.id = vp.plan_pricing_id
				JOIN plans p ON p.id = pp.plan_id
				WHERE vp.voucher_id = vouchers.id AND p.product_id IN (%s)
			)
			OR EXISTS (
				SELECT 1 FROM voucher_plans vp
				JOIN plans p ON p.id = vp.plan_id
				WHERE vp.voucher_id = vouchers.id AND p.product_id IN (%s)
			)
			OR (
				NOT EXISTS (SELECT 1 FROM voucher_products vp WHERE vp.voucher_id = vouchers.id)
				AND NOT EXISTS (SELECT 1 FROM voucher_pricings vp WHERE vp.voucher_id = vouchers.id)
				AND NOT EXISTS (SELECT 1 FROM voucher_plans vp WHERE vp.voucher_id = vouchers.id)
			)
		)`, placeholders, placeholders, placeholders)
		args := make([]any, 0, len(filter.ProductIDs)*3)
		for range 3 {
			for _, id := range filter.ProductIDs {
				args = append(args, id)
			}
		}
		pred := sq.Expr(expr, args...)
		countBuilder = countBuilder.Where(pred)
		selectBuilder = selectBuilder.Where(pred)
	}

	countSQL, countArgs, err := countBuilder.ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("failed to build voucher count query: %w", err)
	}
	var total int64
	if err := r.db.GetContext(ctx, &total, countSQL, countArgs...); err != nil {
		return nil, 0, fmt.Errorf("failed to count vouchers: %w", err)
	}

	offset := (page - 1) * limit
	selectSQL, selectArgs, err := selectBuilder.
		OrderBy("created_at DESC").
		Limit(uint64(limit)).
		Offset(uint64(offset)).
		ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("failed to build voucher list query: %w", err)
	}

	var list []domain.Voucher
	if err := r.db.SelectContext(ctx, &list, selectSQL, selectArgs...); err != nil {
		return nil, 0, fmt.Errorf("failed to list vouchers: %w", err)
	}
	if list == nil {
		list = []domain.Voucher{}
	}

	for i := range list {
		if err := r.hydrateRelations(ctx, r.db, &list[i]); err != nil {
			return nil, 0, err
		}
	}

	return list, total, nil
}

func (r *voucherRepository) CountUserRedemptions(ctx context.Context, voucherID, userID string) (int, error) {
	var count int
	if err := r.db.GetContext(ctx, &count, `
		SELECT COUNT(*) FROM voucher_redemptions
		WHERE voucher_id = $1 AND user_id = $2
	`, voucherID, userID); err != nil {
		return 0, fmt.Errorf("failed to count voucher redemptions: %w", err)
	}
	return count, nil
}

func (r *voucherRepository) ReserveVoucher(ctx context.Context, code, planID, planPricingID, productCode, userID, invoiceID string) (*domain.Voucher, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var v domain.Voucher
	err = tx.GetContext(ctx, &v, `
		SELECT id, code, description, discount_type, discount_value, trial_days, max_used_per_user, quota, used_count, start_date, end_date, is_active, created_at, updated_at
		FROM vouchers
		WHERE UPPER(code) = UPPER($1)
		FOR UPDATE
	`, strings.TrimSpace(code))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, &domain.VoucherError{Message: "Voucher code not found"}
		}
		return nil, fmt.Errorf("failed to lock voucher: %w", err)
	}

	if !v.IsActive {
		return nil, &domain.VoucherError{Message: "Voucher is inactive"}
	}

	now := time.Now()
	if now.Before(v.StartDate) {
		return nil, &domain.VoucherError{Message: "Voucher is not yet active"}
	}
	if now.After(v.EndDate) {
		return nil, &domain.VoucherError{Message: "Voucher has expired"}
	}

	if v.Quota > 0 && v.UsedCount >= v.Quota {
		return nil, &domain.VoucherError{Message: "Voucher quota has been reached"}
	}

	if v.MaxUsedPerUser > 0 {
		var userCount int
		if err := tx.GetContext(ctx, &userCount, `
			SELECT COUNT(*) FROM voucher_redemptions
			WHERE voucher_id = $1 AND user_id = $2
		`, v.ID, userID); err != nil {
			return nil, fmt.Errorf("failed to count user voucher redemptions: %w", err)
		}
		if userCount >= v.MaxUsedPerUser {
			return nil, &domain.VoucherError{Message: "You have reached the maximum usage limit for this voucher"}
		}
	}

	if err := r.hydrateRelations(ctx, tx, &v); err != nil {
		return nil, err
	}

	if v.DiscountType == domain.VoucherDiscountTypeFreeTrial && len(v.ProductCodes) > 0 {
		allowed := false
		for _, pcode := range v.ProductCodes {
			if strings.EqualFold(pcode, productCode) || (productCode == "" && strings.EqualFold(pcode, "all")) {
				allowed = true
				break
			}
		}
		if !allowed {
			return nil, &domain.VoucherError{Message: "Voucher is not valid for the selected product"}
		}
	} else if v.DiscountType != domain.VoucherDiscountTypeFreeTrial && len(v.PricingIDs) > 0 {
		allowed := false
		for _, prid := range v.PricingIDs {
			if prid == planPricingID {
				allowed = true
				break
			}
		}
		if !allowed {
			return nil, &domain.VoucherError{Message: "Voucher is not valid for the selected pricing"}
		}
	} else if len(v.PlanIDs) > 0 {
		allowed := false
		for _, pid := range v.PlanIDs {
			if pid == planID {
				allowed = true
				break
			}
		}
		if !allowed {
			return nil, &domain.VoucherError{Message: "Voucher is not valid for the selected plan"}
		}
	}

	if len(v.UserIDs) > 0 {
		allowed := false
		for _, uid := range v.UserIDs {
			if uid == userID {
				allowed = true
				break
			}
		}
		if !allowed {
			return nil, &domain.VoucherError{Message: "Voucher is not eligible for your account"}
		}
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE vouchers
		SET used_count = used_count + 1, updated_at = $2
		WHERE id = $1
	`, v.ID, now); err != nil {
		return nil, fmt.Errorf("failed to increment voucher used_count: %w", err)
	}
	v.UsedCount++

	redemptionID, err := uuid.NewV7()
	if err != nil {
		redemptionID = uuid.Must(uuid.NewRandom())
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO voucher_redemptions (id, voucher_id, user_id, invoice_id, created_at)
		VALUES ($1, $2, $3, $4, $5)
	`, redemptionID.String(), v.ID, userID, invoiceID, now); err != nil {
		return nil, fmt.Errorf("failed to insert voucher redemption: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit voucher reservation: %w", err)
	}
	return &v, nil
}

func (r *voucherRepository) ReleaseVoucherReservation(ctx context.Context, invoiceID string) error {
	if strings.TrimSpace(invoiceID) == "" {
		return nil
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var voucherID string
	err = tx.GetContext(ctx, &voucherID, `
		DELETE FROM voucher_redemptions
		WHERE invoice_id = $1
		RETURNING voucher_id
	`, invoiceID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("failed to delete voucher redemption: %w", err)
	}

	var currentUsed int
	if err := tx.GetContext(ctx, &currentUsed, `
		SELECT used_count FROM vouchers WHERE id = $1 FOR UPDATE
	`, voucherID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return tx.Commit()
		}
		return fmt.Errorf("failed to lock voucher for release: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE vouchers
		SET used_count = GREATEST(used_count - 1, 0), updated_at = $2
		WHERE id = $1
	`, voucherID, time.Now()); err != nil {
		return fmt.Errorf("failed to decrement voucher used_count: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit voucher release: %w", err)
	}
	return nil
}

func (r *voucherRepository) hydrateRelations(ctx context.Context, q sqlx.QueryerContext, v *domain.Voucher) error {
	var plans []domain.VoucherPlanSummary
	if err := sqlx.SelectContext(ctx, q, &plans, `
		SELECT p.id, COALESCE(pr.slug, '') AS product, p.name, p.type
		FROM voucher_plans vp
		JOIN plans p ON p.id = vp.plan_id
		LEFT JOIN products pr ON pr.id = p.product_id
		WHERE vp.voucher_id = $1
		ORDER BY p.sort_order ASC
	`, v.ID); err != nil {
		return fmt.Errorf("failed to load voucher plans: %w", err)
	}
	v.Plans = plans
	v.PlanIDs = make([]string, 0, len(plans))
	for _, p := range plans {
		v.PlanIDs = append(v.PlanIDs, p.ID)
	}

	var products []domain.VoucherProductSummary
	if err := sqlx.SelectContext(ctx, q, &products, `
		SELECT pr.slug AS code, pr.name
		FROM voucher_products vp
		JOIN products pr ON pr.id = vp.product_id
		WHERE vp.voucher_id = $1
		ORDER BY pr.sort_order ASC, pr.name ASC
	`, v.ID); err != nil {
		return fmt.Errorf("failed to load voucher products: %w", err)
	}
	v.Products = products
	v.ProductCodes = make([]string, 0, len(products))
	for _, p := range products {
		v.ProductCodes = append(v.ProductCodes, p.Code)
	}

	var pricings []domain.VoucherPricingSummary
	if err := sqlx.SelectContext(ctx, q, &pricings, `
		SELECT
			pp.id,
			pp.plan_id,
			p.name AS plan_name,
			COALESCE(pr.slug, '') AS product,
			pp.billing_period,
			pp.duration_days,
			pp.discounted_price_per_seat,
			pp.currency
		FROM voucher_pricings vp
		JOIN plan_pricings pp ON pp.id = vp.plan_pricing_id
		JOIN plans p ON p.id = pp.plan_id
		LEFT JOIN products pr ON pr.id = p.product_id
		WHERE vp.voucher_id = $1
		ORDER BY p.sort_order ASC, pp.sort_order ASC
	`, v.ID); err != nil {
		return fmt.Errorf("failed to load voucher pricings: %w", err)
	}
	v.Pricings = pricings
	v.PricingIDs = make([]string, 0, len(pricings))
	for _, pr := range pricings {
		v.PricingIDs = append(v.PricingIDs, pr.ID)
	}

	var users []domain.VoucherUserSummary
	if err := sqlx.SelectContext(ctx, q, &users, `
		SELECT u.id, u.name, u.email
		FROM voucher_users vu
		JOIN users u ON u.id = vu.user_id
		WHERE vu.voucher_id = $1
		ORDER BY u.name ASC
	`, v.ID); err != nil {
		return fmt.Errorf("failed to load voucher users: %w", err)
	}
	v.Users = users
	v.UserIDs = make([]string, 0, len(users))
	for _, u := range users {
		v.UserIDs = append(v.UserIDs, u.ID)
	}
	return nil
}

func uniqueNonEmpty(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}
