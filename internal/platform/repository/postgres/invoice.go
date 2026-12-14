package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

	"github.com/google/uuid"
	sq "github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"
)

type invoiceRepository struct {
	db      *sqlx.DB
	builder sq.StatementBuilderType
}

func NewInvoiceRepository(db *sqlx.DB) ports.InvoiceRepository {
	return &invoiceRepository{
		db:      db,
		builder: sq.StatementBuilder.PlaceholderFormat(sq.Dollar),
	}
}

func (r *invoiceRepository) CreateInvoice(ctx context.Context, inv *domain.Invoice) error {
	if inv.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		inv.ID = id.String()
	}

	if inv.Status == "" {
		inv.Status = domain.InvoiceStatusPending
	}
	if inv.Type == "" {
		inv.Type = domain.InvoiceTypeSubscription
	}
	if strings.TrimSpace(inv.Product) == "" {
		inv.Product = "koda-api"
	}

	query, args, err := r.builder.
		Insert("invoices").
		Columns("id", "user_id", "workspace_id", "plan_id", "product", "type", "seats", "price", "total_amount", "period_start", "period_end", "status", "payment_method", "voucher_id", "voucher_code", "discount_amount", "paid_at", "created_at", "updated_at").
		Values(inv.ID, inv.UserID, inv.WorkspaceID, inv.PlanID, inv.Product, inv.Type, inv.Seats, inv.Price, inv.TotalAmount, inv.PeriodStart, inv.PeriodEnd, inv.Status, inv.PaymentMethod, inv.VoucherID, inv.VoucherCode, inv.DiscountAmount, inv.PaidAt, inv.CreatedAt, inv.UpdatedAt).
		ToSql()

	if err != nil {
		return fmt.Errorf("failed to build insert invoice query: %w", err)
	}

	_, err = r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to insert invoice: %w", err)
	}

	return nil
}

func (r *invoiceRepository) GetInvoiceByID(ctx context.Context, id string) (*domain.Invoice, error) {
	query, args, err := r.builder.
		Select("id", "COALESCE(user_id::text, '') as user_id", "workspace_id", "COALESCE(plan_id, '') as plan_id", "COALESCE(product, 'koda-api') as product", "type", "seats", "price", "total_amount", "period_start", "period_end", "status", "payment_method", "voucher_id", "COALESCE(voucher_code, '') as voucher_code", "COALESCE(discount_amount, 0) as discount_amount", "paid_at", "created_at", "updated_at").
		From("invoices").
		Where(sq.Eq{"id": id}).
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build select invoice query: %w", err)
	}

	var inv domain.Invoice
	if err := r.db.GetContext(ctx, &inv, query, args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrInvoiceNotFound
		}
		return nil, fmt.Errorf("failed to get invoice by id: %w", err)
	}

	return &inv, nil
}

func (r *invoiceRepository) ListWorkspaceInvoices(ctx context.Context, filter ports.ListInvoicesFilter) (*ports.ListInvoicesResult, error) {
	page := filter.Page
	if page < 1 {
		page = 1
	}
	limit := filter.Limit
	if limit < 1 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}

	countBuilder := r.builder.Select("COUNT(*)").From("invoices")
	selectBuilder := r.builder.
		Select("id", "COALESCE(user_id::text, '') as user_id", "workspace_id", "COALESCE(plan_id, '') as plan_id", "COALESCE(product, 'koda-api') as product", "type", "seats", "price", "total_amount", "period_start", "period_end", "status", "payment_method", "voucher_id", "COALESCE(voucher_code, '') as voucher_code", "COALESCE(discount_amount, 0) as discount_amount", "paid_at", "created_at", "updated_at").
		From("invoices")

	if filter.UserID != "" {
		countBuilder = countBuilder.Where(sq.Eq{"user_id": filter.UserID})
		selectBuilder = selectBuilder.Where(sq.Eq{"user_id": filter.UserID})
	} else if filter.WorkspaceID != "" {
		countBuilder = countBuilder.Where(sq.Eq{"workspace_id": filter.WorkspaceID})
		selectBuilder = selectBuilder.Where(sq.Eq{"workspace_id": filter.WorkspaceID})
	}

	var cleanStatuses []string
	for _, s := range filter.Statuses {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			cleanStatuses = append(cleanStatuses, trimmed)
		}
	}

	if len(cleanStatuses) > 0 {
		countBuilder = countBuilder.Where(sq.Eq{"status": cleanStatuses})
		selectBuilder = selectBuilder.Where(sq.Eq{"status": cleanStatuses})
	} else if filter.Status != "" {
		countBuilder = countBuilder.Where(sq.Eq{"status": filter.Status})
		selectBuilder = selectBuilder.Where(sq.Eq{"status": filter.Status})
	}

	if filter.Search != "" {
		searchPattern := "%" + filter.Search + "%"
		searchPred := sq.Or{
			sq.ILike{"id": searchPattern},
			sq.ILike{"type": searchPattern},
			sq.ILike{"payment_method": searchPattern},
		}
		countBuilder = countBuilder.Where(searchPred)
		selectBuilder = selectBuilder.Where(searchPred)
	}

	countQuery, countArgs, err := countBuilder.ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build count invoices query: %w", err)
	}

	var total int
	if err := r.db.GetContext(ctx, &total, countQuery, countArgs...); err != nil {
		return nil, fmt.Errorf("failed to count invoices: %w", err)
	}

	offset := (page - 1) * limit
	selectQuery, selectArgs, err := selectBuilder.
		OrderBy("created_at DESC").
		Limit(uint64(limit)).
		Offset(uint64(offset)).
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build list invoices query: %w", err)
	}

	var invoices []*domain.Invoice
	if err := r.db.SelectContext(ctx, &invoices, selectQuery, selectArgs...); err != nil {
		return nil, fmt.Errorf("failed to query workspace invoices: %w", err)
	}

	if invoices == nil {
		invoices = []*domain.Invoice{}
	}

	totalPages := 0
	if total > 0 {
		totalPages = (total + limit - 1) / limit
	}

	return &ports.ListInvoicesResult{
		Invoices:   invoices,
		Total:      total,
		Page:       page,
		Limit:      limit,
		TotalPages: totalPages,
	}, nil
}

func (r *invoiceRepository) UpdateInvoice(ctx context.Context, inv *domain.Invoice) error {
	query, args, err := r.builder.
		Update("invoices").
		Set("status", inv.Status).
		Set("payment_method", inv.PaymentMethod).
		Set("paid_at", inv.PaidAt).
		Set("updated_at", inv.UpdatedAt).
		Where(sq.Eq{"id": inv.ID}).
		ToSql()

	if err != nil {
		return fmt.Errorf("failed to build update invoice query: %w", err)
	}

	_, err = r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to update invoice: %w", err)
	}

	return nil
}

// ClaimInvoicePaid atomically transitions an invoice to paid. Only one concurrent
// caller can win; the rest get claimed=false.
func (r *invoiceRepository) ClaimInvoicePaid(ctx context.Context, inv *domain.Invoice) (bool, error) {
	query, args, err := r.builder.
		Update("invoices").
		Set("status", domain.InvoiceStatusPaid).
		Set("payment_method", inv.PaymentMethod).
		Set("paid_at", inv.PaidAt).
		Set("updated_at", inv.UpdatedAt).
		Where(sq.Eq{"id": inv.ID}).
		Where(sq.NotEq{"status": domain.InvoiceStatusPaid}).
		ToSql()
	if err != nil {
		return false, fmt.Errorf("failed to build claim invoice query: %w", err)
	}

	res, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return false, fmt.Errorf("failed to claim invoice: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("failed to read claim result: %w", err)
	}
	return n > 0, nil
}

type planDB struct {
	ID                     string  `db:"id"`
	Name                   string  `db:"name"`
	Type                   string  `db:"type"`
	OriginalPricePerSeat   float64 `db:"original_price_per_seat"`
	DiscountedPricePerSeat float64 `db:"discounted_price_per_seat"`
	DiscountPercentage     float64 `db:"discount_percentage"`
	MinSeats               int     `db:"min_seats"`
	MaxSeats               int     `db:"max_seats"`
	IncludedSeats          int     `db:"included_seats"`
	Currency               string  `db:"currency"`
	BillingPeriod          string  `db:"billing_period"`
	Features               string  `db:"features"`
	IsActive               bool    `db:"is_active"`
	SortOrder              int     `db:"sort_order"`
}

func (p *planDB) toDomain() *domain.PlanPricing {
	var features []string
	if len(p.Features) > 0 {
		_ = json.Unmarshal([]byte(p.Features), &features)
	}
	if features == nil {
		features = []string{}
	}
	return &domain.PlanPricing{
		ID:                     p.ID,
		Name:                   p.Name,
		Type:                   p.Type,
		OriginalPricePerSeat:   p.OriginalPricePerSeat,
		DiscountedPricePerSeat: p.DiscountedPricePerSeat,
		DiscountPercentage:     p.DiscountPercentage,
		MinSeats:               p.MinSeats,
		MaxSeats:               p.MaxSeats,
		IncludedSeats:          p.IncludedSeats,
		Currency:               p.Currency,
		BillingPeriod:          p.BillingPeriod,
		Features:               features,
	}
}

func (r *invoiceRepository) GetPlans(ctx context.Context) ([]*domain.PlanPricing, error) {
	query, args, err := r.builder.
		Select("id", "name", "type", "original_price_per_seat", "discounted_price_per_seat", "discount_percentage", "min_seats", "max_seats", "included_seats", "currency", "billing_period", "features", "is_active", "sort_order").
		From("plans").
		Where(sq.Eq{"is_active": true}).
		OrderBy("sort_order ASC").
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build get plans query: %w", err)
	}

	var rows []planDB
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, fmt.Errorf("failed to query plans from database: %w", err)
	}

	var plans []*domain.PlanPricing
	for _, row := range rows {
		plans = append(plans, row.toDomain())
	}
	return plans, nil
}

func (r *invoiceRepository) GetPlanByType(ctx context.Context, planType string) (*domain.PlanPricing, error) {
	query, args, err := r.builder.
		Select("id", "name", "type", "original_price_per_seat", "discounted_price_per_seat", "discount_percentage", "min_seats", "max_seats", "included_seats", "currency", "billing_period", "features", "is_active", "sort_order").
		From("plans").
		Where(sq.Eq{"type": planType, "is_active": true}).
		OrderBy("sort_order ASC").
		Limit(1).
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build get plan by type query: %w", err)
	}

	var row planDB
	if err := r.db.GetContext(ctx, &row, query, args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get plan by type from database: %w", err)
	}

	return row.toDomain(), nil
}
