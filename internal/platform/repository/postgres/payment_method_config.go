package postgres

import (
	"context"
	"strings"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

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

func (r *paymentMethodConfigRepository) ListPaymentMethodConfigs(ctx context.Context) ([]domain.PaymentMethodConfig, error) {
	query := `
		SELECT code, name, is_enabled, min_amount, sort_order, created_at, updated_at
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

	query := `
		INSERT INTO payment_method_configs (code, name, is_enabled, min_amount, sort_order)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (code) DO UPDATE SET
			name = EXCLUDED.name,
			is_enabled = EXCLUDED.is_enabled,
			min_amount = EXCLUDED.min_amount,
			sort_order = EXCLUDED.sort_order,
			updated_at = CURRENT_TIMESTAMP
		RETURNING created_at, updated_at
	`
	return r.db.QueryRowxContext(ctx, query, cfg.Code, strings.TrimSpace(cfg.Name), cfg.IsEnabled, cfg.MinAmount, cfg.SortOrder).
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
