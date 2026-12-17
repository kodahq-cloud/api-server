package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type paymentMethodConfigRepository struct {
	db *sqlx.DB
}

func NewPaymentMethodConfigRepository(db *sqlx.DB) ports.PaymentMethodConfigRepository {
	return &paymentMethodConfigRepository{db: db}
}

func normalizePaymentMethodCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func normalizeGroupID(groupID *string) *string {
	if groupID == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*groupID)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func normalizeProvider(provider string) string {
	p := strings.ToLower(strings.TrimSpace(provider))
	if p == "" {
		return "duitku"
	}
	return p
}

func (r *paymentMethodConfigRepository) ListPaymentMethodConfigs(ctx context.Context) ([]domain.PaymentMethodConfig, error) {
	query := `
		SELECT code, provider, name, is_enabled, min_amount, sort_order, group_id, created_at, updated_at
		FROM payment_method_configs
		ORDER BY sort_order ASC, code ASC
	`
	var configs []domain.PaymentMethodConfig
	if err := r.db.SelectContext(ctx, &configs, query); err != nil {
		return nil, err
	}
	return configs, nil
}

func (r *paymentMethodConfigRepository) UpsertPaymentMethodConfig(ctx context.Context, cfg *domain.PaymentMethodConfig) error {
	if cfg == nil {
		return domain.ErrInvalidInput
	}
	cfg.Code = normalizePaymentMethodCode(cfg.Code)
	if cfg.Code == "" {
		return domain.ErrInvalidInput
	}
	if cfg.MinAmount < 0 {
		cfg.MinAmount = 0
	}
	cfg.GroupID = normalizeGroupID(cfg.GroupID)
	cfg.Provider = normalizeProvider(cfg.Provider)

	query := `
		INSERT INTO payment_method_configs (code, provider, name, is_enabled, min_amount, sort_order, group_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (code) DO UPDATE SET
			provider = EXCLUDED.provider,
			name = EXCLUDED.name,
			is_enabled = EXCLUDED.is_enabled,
			min_amount = EXCLUDED.min_amount,
			sort_order = EXCLUDED.sort_order,
			group_id = EXCLUDED.group_id,
			updated_at = CURRENT_TIMESTAMP
		RETURNING created_at, updated_at
	`
	return r.db.QueryRowxContext(ctx, query, cfg.Code, cfg.Provider, strings.TrimSpace(cfg.Name), cfg.IsEnabled, cfg.MinAmount, cfg.SortOrder, cfg.GroupID).
		Scan(&cfg.CreatedAt, &cfg.UpdatedAt)
}

func (r *paymentMethodConfigRepository) DeletePaymentMethodConfig(ctx context.Context, code string) error {
	normalized := normalizePaymentMethodCode(code)
	if normalized == "" {
		return domain.ErrInvalidInput
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM payment_method_configs WHERE code = $1`, normalized)
	return err
}

func (r *paymentMethodConfigRepository) ListPaymentGroups(ctx context.Context) ([]domain.PaymentGroup, error) {
	query := `
		SELECT id, name, sort_order, created_at, updated_at
		FROM payment_groups
		ORDER BY sort_order ASC, name ASC
	`
	var groups []domain.PaymentGroup
	if err := r.db.SelectContext(ctx, &groups, query); err != nil {
		return nil, err
	}
	return groups, nil
}

func (r *paymentMethodConfigRepository) GetPaymentGroupByID(ctx context.Context, id string) (*domain.PaymentGroup, error) {
	query := `
		SELECT id, name, sort_order, created_at, updated_at
		FROM payment_groups
		WHERE id = $1
	`
	var group domain.PaymentGroup
	if err := r.db.GetContext(ctx, &group, query, strings.TrimSpace(id)); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &group, nil
}

func (r *paymentMethodConfigRepository) CreatePaymentGroup(ctx context.Context, group *domain.PaymentGroup) error {
	if group == nil {
		return domain.ErrInvalidInput
	}
	group.Name = strings.TrimSpace(group.Name)
	if group.Name == "" {
		return domain.ErrInvalidInput
	}
	if strings.TrimSpace(group.ID) == "" {
		group.ID = uuid.NewString()
	}

	query := `
		INSERT INTO payment_groups (id, name, sort_order)
		VALUES ($1, $2, $3)
		RETURNING created_at, updated_at
	`
	return r.db.QueryRowxContext(ctx, query, group.ID, group.Name, group.SortOrder).
		Scan(&group.CreatedAt, &group.UpdatedAt)
}

func (r *paymentMethodConfigRepository) UpdatePaymentGroup(ctx context.Context, group *domain.PaymentGroup) error {
	if group == nil || strings.TrimSpace(group.ID) == "" {
		return domain.ErrInvalidInput
	}
	group.Name = strings.TrimSpace(group.Name)
	if group.Name == "" {
		return domain.ErrInvalidInput
	}

	query := `
		UPDATE payment_groups
		SET name = $2, sort_order = $3, updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
		RETURNING created_at, updated_at
	`
	err := r.db.QueryRowxContext(ctx, query, strings.TrimSpace(group.ID), group.Name, group.SortOrder).
		Scan(&group.CreatedAt, &group.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	}
	return err
}

func (r *paymentMethodConfigRepository) DeletePaymentGroup(ctx context.Context, id string) error {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return domain.ErrInvalidInput
	}
	res, err := r.db.ExecContext(ctx, `DELETE FROM payment_groups WHERE id = $1`, trimmed)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err == nil && rows == 0 {
		return domain.ErrNotFound
	}
	return err
}

func (r *paymentMethodConfigRepository) ReorderPaymentGroups(ctx context.Context, groupIDs []string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for i, rawID := range groupIDs {
		id := strings.TrimSpace(rawID)
		if id == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE payment_groups SET sort_order = $2, updated_at = CURRENT_TIMESTAMP WHERE id = $1`, id, i+1); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (r *paymentMethodConfigRepository) SetGroupMinAmount(ctx context.Context, groupID string, minAmount int64) error {
	trimmed := strings.TrimSpace(groupID)
	if trimmed == "" || minAmount < 0 {
		return domain.ErrInvalidInput
	}
	_, err := r.db.ExecContext(ctx, `
		UPDATE payment_method_configs
		SET min_amount = $2, updated_at = CURRENT_TIMESTAMP
		WHERE group_id = $1
	`, trimmed, minAmount)
	return err
}
