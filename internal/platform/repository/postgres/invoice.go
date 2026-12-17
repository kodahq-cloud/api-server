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
	inv.Products = domain.ProductList(domain.NormalizeProducts(inv.Products, inv.Product))
	inv.Product = inv.Products[0]

	query, args, err := r.builder.
		Insert("invoices").
		Columns("id", "user_id", "workspace_id", "plan_id", "plan_pricing_id", "billing_period", "product", "products", "type", "seats", "price", "total_amount", "period_start", "period_end", "status", "payment_method", "voucher_id", "voucher_code", "discount_amount", "paid_at", "created_at", "updated_at").
		Values(inv.ID, inv.UserID, inv.WorkspaceID, inv.PlanID, inv.PlanPricingID, inv.BillingPeriod, inv.Product, inv.Products, inv.Type, inv.Seats, inv.Price, inv.TotalAmount, inv.PeriodStart, inv.PeriodEnd, inv.Status, inv.PaymentMethod, inv.VoucherID, inv.VoucherCode, inv.DiscountAmount, inv.PaidAt, inv.CreatedAt, inv.UpdatedAt).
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
		Select("id", "COALESCE(user_id::text, '') as user_id", "workspace_id", "COALESCE(plan_id, '') as plan_id", "COALESCE(plan_pricing_id, '') as plan_pricing_id", "COALESCE(billing_period, '') as billing_period", "COALESCE(product, 'api') as product", "COALESCE(products, jsonb_build_array(COALESCE(NULLIF(product, ''), 'api'))) as products", "type", "seats", "price", "total_amount", "period_start", "period_end", "status", "payment_method", "voucher_id", "COALESCE(voucher_code, '') as voucher_code", "COALESCE(discount_amount, 0) as discount_amount", "paid_at", "created_at", "updated_at").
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
		Select("id", "COALESCE(user_id::text, '') as user_id", "workspace_id", "COALESCE(plan_id, '') as plan_id", "COALESCE(plan_pricing_id, '') as plan_pricing_id", "COALESCE(billing_period, '') as billing_period", "COALESCE(product, 'api') as product", "COALESCE(products, jsonb_build_array(COALESCE(NULLIF(product, ''), 'api'))) as products", "type", "seats", "price", "total_amount", "period_start", "period_end", "status", "payment_method", "voucher_id", "COALESCE(voucher_code, '') as voucher_code", "COALESCE(discount_amount, 0) as discount_amount", "paid_at", "created_at", "updated_at").
		From("invoices")

	if filter.UserID != "" {
		countBuilder = countBuilder.Where(sq.Eq{"user_id": filter.UserID})
		selectBuilder = selectBuilder.Where(sq.Eq{"user_id": filter.UserID})
	} else if filter.WorkspaceID != "" {
		countBuilder = countBuilder.Where(sq.Eq{"workspace_id": filter.WorkspaceID})
		selectBuilder = selectBuilder.Where(sq.Eq{"workspace_id": filter.WorkspaceID})
	}

	if p := strings.TrimSpace(filter.Product); p != "" && !strings.EqualFold(p, "all") {
		prodJSON := fmt.Sprintf("[%q]", domain.NormalizeProduct(p))
		prodPred := sq.Expr("COALESCE(products, jsonb_build_array(CASE WHEN LOWER(COALESCE(product, '')) IN ('db', 'koda-db', 'koda_db') THEN 'db' ELSE 'api' END)) @> ?::jsonb", prodJSON)
		countBuilder = countBuilder.Where(prodPred)
		selectBuilder = selectBuilder.Where(prodPred)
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
	ID            string             `db:"id"`
	Product       string             `db:"product"`
	Products      domain.ProductList `db:"products"`
	Name          string             `db:"name"`
	Type          string `db:"type"`
	MinSeats      int    `db:"min_seats"`
	MaxSeats      int    `db:"max_seats"`
	IncludedSeats int    `db:"included_seats"`
	Features      string `db:"features"`
	IsActive      bool   `db:"is_active"`
	SortOrder     int    `db:"sort_order"`
}

type planPricingDB struct {
	ID                     string  `db:"id"`
	PlanID                 string  `db:"plan_id"`
	BillingPeriod          string  `db:"billing_period"`
	DurationDays           int     `db:"duration_days"`
	OriginalPricePerSeat   float64 `db:"original_price_per_seat"`
	DiscountedPricePerSeat float64 `db:"discounted_price_per_seat"`
	DiscountPercentage     float64 `db:"discount_percentage"`
	Currency               string  `db:"currency"`
	IsActive               bool    `db:"is_active"`
	SortOrder              int     `db:"sort_order"`
}

func (p *planDB) toDomain(pricings []domain.PlanPricing) *domain.Plan {
	var features []string
	if len(p.Features) > 0 {
		_ = json.Unmarshal([]byte(p.Features), &features)
	}
	if features == nil {
		features = []string{}
	}
	if pricings == nil {
		pricings = []domain.PlanPricing{}
	}
	products := domain.NormalizeProducts(p.Products, p.Product)
	return &domain.Plan{
		ID:            p.ID,
		Product:       products[0],
		Products:      products,
		Name:          p.Name,
		Type:          p.Type,
		MinSeats:      p.MinSeats,
		MaxSeats:      p.MaxSeats,
		IncludedSeats: p.IncludedSeats,
		Features:      features,
		Pricings:      pricings,
	}
}

func (pp *planPricingDB) toDomain() domain.PlanPricing {
	return domain.PlanPricing{
		ID:                     pp.ID,
		PlanID:                 pp.PlanID,
		BillingPeriod:          pp.BillingPeriod,
		DurationDays:           pp.DurationDays,
		OriginalPricePerSeat:   pp.OriginalPricePerSeat,
		DiscountedPricePerSeat: pp.DiscountedPricePerSeat,
		DiscountPercentage:     pp.DiscountPercentage,
		Currency:               pp.Currency,
	}
}

func (r *invoiceRepository) GetPlans(ctx context.Context) ([]*domain.Plan, error) {
	query, args, err := r.builder.
		Select("id", "COALESCE(product, 'api') as product", "COALESCE(products, jsonb_build_array(COALESCE(NULLIF(product, ''), 'api'))) as products", "name", "type", "min_seats", "max_seats", "included_seats", "features", "is_active", "sort_order").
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

	pricingQuery, pricingArgs, err := r.builder.
		Select("id", "plan_id", "billing_period", "duration_days", "original_price_per_seat", "discounted_price_per_seat", "discount_percentage", "currency", "is_active", "sort_order").
		From("plan_pricings").
		Where(sq.Eq{"is_active": true}).
		OrderBy("sort_order ASC").
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build get plan pricings query: %w", err)
	}

	var pricingRows []planPricingDB
	if err := r.db.SelectContext(ctx, &pricingRows, pricingQuery, pricingArgs...); err != nil {
		return nil, fmt.Errorf("failed to query plan pricings from database: %w", err)
	}

	pricingsByPlan := make(map[string][]domain.PlanPricing)
	for _, pr := range pricingRows {
		pricingsByPlan[pr.PlanID] = append(pricingsByPlan[pr.PlanID], pr.toDomain())
	}

	var plans []*domain.Plan
	for _, row := range rows {
		plans = append(plans, row.toDomain(pricingsByPlan[row.ID]))
	}
	return plans, nil
}

func (r *invoiceRepository) GetPlanByType(ctx context.Context, planType string) (*domain.Plan, error) {
	query, args, err := r.builder.
		Select("id", "COALESCE(product, 'api') as product", "COALESCE(products, jsonb_build_array(COALESCE(NULLIF(product, ''), 'api'))) as products", "name", "type", "min_seats", "max_seats", "included_seats", "features", "is_active", "sort_order").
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

	pricingQuery, pricingArgs, err := r.builder.
		Select("id", "plan_id", "billing_period", "duration_days", "original_price_per_seat", "discounted_price_per_seat", "discount_percentage", "currency", "is_active", "sort_order").
		From("plan_pricings").
		Where(sq.Eq{"plan_id": row.ID, "is_active": true}).
		OrderBy("sort_order ASC").
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build get plan pricings query: %w", err)
	}

	var pricingRows []planPricingDB
	if err := r.db.SelectContext(ctx, &pricingRows, pricingQuery, pricingArgs...); err != nil {
		return nil, fmt.Errorf("failed to query plan pricings from database: %w", err)
	}

	pricings := make([]domain.PlanPricing, 0, len(pricingRows))
	for _, pr := range pricingRows {
		pricings = append(pricings, pr.toDomain())
	}

	return row.toDomain(pricings), nil
}
