package ports

import (
	"context"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
)

type CreateProductRequest struct {
	Code        string   `json:"code" validate:"required,min=2,max=32"`
	Slug        string   `json:"slug" validate:"required,min=2,max=64"`
	Name        string   `json:"name" validate:"required,min=1,max=100"`
	Description string   `json:"description"`
	Path        string   `json:"path"`
	Status      string   `json:"status"`
	IsHidden    *bool    `json:"is_hidden"`
	Aliases     []string `json:"aliases"`
	SortOrder   int      `json:"sort_order"`
}

type UpdateProductRequest struct {
	Slug        *string   `json:"slug"`
	Name        *string   `json:"name"`
	Description *string   `json:"description"`
	Path        *string   `json:"path"`
	Status      *string   `json:"status"`
	IsHidden    *bool     `json:"is_hidden"`
	Aliases     *[]string `json:"aliases"`
	SortOrder   *int      `json:"sort_order"`
}

type UpdateProductStatusRequest struct {
	Status   *string `json:"status"`
	IsHidden *bool   `json:"is_hidden"`
}

type ProductRepository interface {
	ListProducts(ctx context.Context, publicOnly bool) ([]domain.Product, error)
	ListProductsPaginated(ctx context.Context, filter domain.ProductListFilter) ([]domain.Product, int, domain.ProductStats, error)
	GetProductByCode(ctx context.Context, code string) (*domain.Product, error)
	CreateProduct(ctx context.Context, product *domain.Product) error
	UpdateProduct(ctx context.Context, product *domain.Product) error
	DeleteProduct(ctx context.Context, code string) error
}

type ProductService interface {
	ListPublicProducts(ctx context.Context) ([]domain.Product, error)
	ListAdminProducts(ctx context.Context) ([]domain.Product, error)
	ListAdminProductsPaginated(ctx context.Context, filter domain.ProductListFilter) (*domain.ProductListResponse, error)
	GetProduct(ctx context.Context, code string) (*domain.Product, error)
	CreateProduct(ctx context.Context, req CreateProductRequest) (*domain.Product, error)
	UpdateProduct(ctx context.Context, code string, req UpdateProductRequest) (*domain.Product, error)
	UpdateProductStatus(ctx context.Context, code string, req UpdateProductStatusRequest) (*domain.Product, error)
	DeleteProduct(ctx context.Context, code string) error
	RefreshRegistry(ctx context.Context) error
}
