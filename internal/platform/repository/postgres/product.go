package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
)

type productRepository struct {
	db *sqlx.DB
}

func NewProductRepository(db *sqlx.DB) ports.ProductRepository {
	return &productRepository{db: db}
}

func (r *productRepository) ListProducts(ctx context.Context, publicOnly bool) ([]domain.Product, error) {
	query := `
		SELECT id, slug AS code, slug, name, description, path, status, is_hidden, aliases, sort_order, created_at, updated_at
		FROM products
	`
	if publicOnly {
		query += ` WHERE is_hidden = FALSE AND status <> 'inactive' `
	}
	query += ` ORDER BY sort_order ASC, slug ASC `

	var items []domain.Product
	if err := r.db.SelectContext(ctx, &items, query); err != nil {
		return nil, fmt.Errorf("failed to list products: %w", err)
	}
	return items, nil
}

func (r *productRepository) ListProductsPaginated(ctx context.Context, filter domain.ProductListFilter) ([]domain.Product, int, domain.ProductStats, error) {
	var stats domain.ProductStats
	if err := r.db.GetContext(ctx, &stats, `
		SELECT
			COUNT(*) AS total,
			COUNT(*) FILTER (WHERE is_hidden = FALSE AND status <> 'inactive') AS visible,
			COUNT(*) FILTER (WHERE is_hidden = TRUE) AS hidden,
			COUNT(*) FILTER (WHERE status = 'inactive') AS inactive
		FROM products
	`); err != nil {
		return nil, 0, stats, fmt.Errorf("failed to compute product stats: %w", err)
	}

	whereParts := make([]string, 0, 2)
	args := make([]any, 0, 2)
	argIdx := 1

	switch filter.Status {
	case "", "all":
	case "hidden":
		whereParts = append(whereParts, "is_hidden = TRUE")
	case "visible":
		whereParts = append(whereParts, "is_hidden = FALSE AND status <> 'inactive'")
	default:
		whereParts = append(whereParts, fmt.Sprintf("status = $%d", argIdx))
		args = append(args, filter.Status)
		argIdx++
	}

	if filter.Search != "" {
		pattern := "%" + filter.Search + "%"
		whereParts = append(whereParts, fmt.Sprintf("(slug ILIKE $%d OR name ILIKE $%d OR path ILIKE $%d OR aliases::text ILIKE $%d)", argIdx, argIdx, argIdx, argIdx))
		args = append(args, pattern)
		argIdx++
	}

	whereClause := ""
	if len(whereParts) > 0 {
		whereClause = " WHERE " + strings.Join(whereParts, " AND ")
	}

	var total int
	countQuery := "SELECT COUNT(*) FROM products" + whereClause
	if err := r.db.GetContext(ctx, &total, countQuery, args...); err != nil {
		return nil, 0, stats, fmt.Errorf("failed to count products: %w", err)
	}

	offset := (filter.Page - 1) * filter.Limit
	queryArgs := append(append([]any{}, args...), filter.Limit, offset)
	listQuery := fmt.Sprintf(`
		SELECT id, slug AS code, slug, name, description, path, status, is_hidden, aliases, sort_order, created_at, updated_at
		FROM products%s
		ORDER BY sort_order ASC, slug ASC
		LIMIT $%d OFFSET $%d
	`, whereClause, argIdx, argIdx+1)

	var items []domain.Product
	if err := r.db.SelectContext(ctx, &items, listQuery, queryArgs...); err != nil {
		return nil, 0, stats, fmt.Errorf("failed to list paginated products: %w", err)
	}
	if items == nil {
		items = []domain.Product{}
	}

	return items, total, stats, nil
}

func (r *productRepository) GetProductByCode(ctx context.Context, code string) (*domain.Product, error) {
	var p domain.Product
	err := r.db.GetContext(ctx, &p, `
		SELECT id, slug AS code, slug, name, description, path, status, is_hidden, aliases, sort_order, created_at, updated_at
		FROM products
		WHERE slug = $1 OR aliases ? $1 OR id::text = $1
		LIMIT 1
	`, domain.NormalizeProductCode(code))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get product: %w", err)
	}
	return &p, nil
}

func (r *productRepository) CreateProduct(ctx context.Context, product *domain.Product) error {
	now := time.Now().UTC()
	if strings.TrimSpace(product.ID) == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		product.ID = id.String()
	}
	product.Code = domain.NormalizeProductCode(product.Code)
	product.Slug = domain.NormalizeProductCode(product.Slug)
	product.Path = domain.NormalizeProductPath(product.Path)
	product.Status = strings.ToLower(strings.TrimSpace(product.Status))
	product.Aliases = domain.ProductAliases(product.Code, product.Slug, product.Aliases)
	if product.CreatedAt.IsZero() {
		product.CreatedAt = now
	}
	product.UpdatedAt = now

	_, err := r.db.ExecContext(ctx, `
		INSERT INTO products (id, slug, name, description, path, status, is_hidden, aliases, sort_order, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`, product.ID, product.Slug, product.Name, product.Description, product.Path, product.Status, product.IsHidden, product.Aliases, product.SortOrder, product.CreatedAt, product.UpdatedAt)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate key") || strings.Contains(strings.ToLower(err.Error()), "unique constraint") {
			return domain.ErrConflict
		}
		return fmt.Errorf("failed to create product: %w", err)
	}
	return nil
}

func (r *productRepository) UpdateProduct(ctx context.Context, product *domain.Product) error {
	product.Code = domain.NormalizeProductCode(product.Code)
	product.Slug = domain.NormalizeProductCode(product.Slug)
	product.Path = domain.NormalizeProductPath(product.Path)
	product.Status = strings.ToLower(strings.TrimSpace(product.Status))
	product.Aliases = domain.ProductAliases(product.Code, product.Slug, product.Aliases)
	product.UpdatedAt = time.Now().UTC()

	res, err := r.db.ExecContext(ctx, `
		UPDATE products
		SET slug = $2,
		    name = $3,
		    description = $4,
		    path = $5,
		    status = $6,
		    is_hidden = $7,
		    aliases = $8,
		    sort_order = $9,
		    updated_at = $10
		WHERE slug = $1 OR aliases ? $1 OR id::text = $1
	`, product.Code, product.Slug, product.Name, product.Description, product.Path, product.Status, product.IsHidden, product.Aliases, product.SortOrder, product.UpdatedAt)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate key") || strings.Contains(strings.ToLower(err.Error()), "unique constraint") {
			return domain.ErrConflict
		}
		return fmt.Errorf("failed to update product: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *productRepository) DeleteProduct(ctx context.Context, code string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM products WHERE slug = $1 OR aliases ? $1 OR id::text = $1`, domain.NormalizeProductCode(code))
	if err != nil {
		return fmt.Errorf("failed to delete product: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return domain.ErrNotFound
	}
	return nil
}
