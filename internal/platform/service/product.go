package service

import (
	"context"
	"strings"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
)

type productService struct {
	repo ports.ProductRepository
}

func NewProductService(repo ports.ProductRepository) ports.ProductService {
	svc := &productService{repo: repo}
	// Warm the in-memory normalization registry on startup (best-effort; DB may not yet be migrated in tests).
	_ = svc.RefreshRegistry(context.Background())
	return svc
}

func (s *productService) RefreshRegistry(ctx context.Context) error {
	if s.repo == nil {
		return nil
	}
	items, err := s.repo.ListProducts(ctx, false)
	if err != nil {
		return err
	}
	domain.SetRegisteredProducts(items)
	return nil
}

func (s *productService) ListPublicProducts(ctx context.Context) ([]domain.Product, error) {
	items, err := s.repo.ListProducts(ctx, true)
	if err != nil {
		return nil, err
	}
	return items, nil
}

func (s *productService) ListAdminProducts(ctx context.Context) ([]domain.Product, error) {
	items, err := s.repo.ListProducts(ctx, false)
	if err != nil {
		return nil, err
	}
	domain.SetRegisteredProducts(items)
	return items, nil
}

func (s *productService) ListAdminProductsPaginated(ctx context.Context, filter domain.ProductListFilter) (*domain.ProductListResponse, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.Limit < 1 {
		filter.Limit = 20
	}
	if filter.Limit > 100 {
		filter.Limit = 100
	}
	filter.Search = strings.TrimSpace(filter.Search)
	filter.Status = strings.ToLower(strings.TrimSpace(filter.Status))

	items, total, stats, err := s.repo.ListProductsPaginated(ctx, filter)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []domain.Product{}
	}

	totalPages := 0
	if total > 0 {
		totalPages = (total + filter.Limit - 1) / filter.Limit
	}

	return &domain.ProductListResponse{
		Items:      items,
		Total:      total,
		Page:       filter.Page,
		Limit:      filter.Limit,
		TotalPages: totalPages,
		Stats:      stats,
	}, nil
}

func (s *productService) GetProduct(ctx context.Context, code string) (*domain.Product, error) {
	code = domain.NormalizeProductCode(code)
	if code == "" {
		return nil, domain.ErrInvalidInput
	}
	return s.repo.GetProductByCode(ctx, code)
}

func (s *productService) CreateProduct(ctx context.Context, req ports.CreateProductRequest) (*domain.Product, error) {
	code := domain.NormalizeProductCode(req.Code)
	slug := domain.NormalizeProductCode(req.Slug)
	name := strings.TrimSpace(req.Name)
	if code == "" || slug == "" || name == "" {
		return nil, domain.ErrInvalidInput
	}

	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status == "" {
		status = domain.ProductStatusActive
	}
	if !domain.IsValidProductStatus(status) {
		return nil, domain.ErrInvalidInput
	}

	path := domain.NormalizeProductPath(req.Path)
	if path == "" {
		path = "/" + slug
	}

	isHidden := false
	if req.IsHidden != nil {
		isHidden = *req.IsHidden
	}

	product := &domain.Product{
		Code:        code,
		Slug:        slug,
		Name:        name,
		Description: strings.TrimSpace(req.Description),
		Path:        path,
		Status:      status,
		IsHidden:    isHidden,
		Aliases:     domain.ProductAliases(code, slug, req.Aliases),
		SortOrder:   req.SortOrder,
	}

	if err := s.repo.CreateProduct(ctx, product); err != nil {
		return nil, err
	}
	_ = s.RefreshRegistry(ctx)
	return product, nil
}

func (s *productService) UpdateProduct(ctx context.Context, code string, req ports.UpdateProductRequest) (*domain.Product, error) {
	existing, err := s.GetProduct(ctx, code)
	if err != nil {
		return nil, err
	}

	if req.Slug != nil {
		slug := domain.NormalizeProductCode(*req.Slug)
		if slug == "" {
			return nil, domain.ErrInvalidInput
		}
		existing.Slug = slug
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			return nil, domain.ErrInvalidInput
		}
		existing.Name = name
	}
	if req.Description != nil {
		existing.Description = strings.TrimSpace(*req.Description)
	}
	if req.Path != nil {
		existing.Path = domain.NormalizeProductPath(*req.Path)
	}
	if req.Status != nil {
		status := strings.ToLower(strings.TrimSpace(*req.Status))
		if !domain.IsValidProductStatus(status) {
			return nil, domain.ErrInvalidInput
		}
		existing.Status = status
	}
	if req.IsHidden != nil {
		existing.IsHidden = *req.IsHidden
	}
	if req.Aliases != nil {
		existing.Aliases = domain.ProductAliases(existing.Code, existing.Slug, *req.Aliases)
	} else {
		existing.Aliases = domain.ProductAliases(existing.Code, existing.Slug, existing.Aliases)
	}
	if req.SortOrder != nil {
		existing.SortOrder = *req.SortOrder
	}

	if err := s.repo.UpdateProduct(ctx, existing); err != nil {
		return nil, err
	}
	_ = s.RefreshRegistry(ctx)
	return existing, nil
}

func (s *productService) UpdateProductStatus(ctx context.Context, code string, req ports.UpdateProductStatusRequest) (*domain.Product, error) {
	return s.UpdateProduct(ctx, code, ports.UpdateProductRequest{
		Status:   req.Status,
		IsHidden: req.IsHidden,
	})
}

func (s *productService) DeleteProduct(ctx context.Context, code string) error {
	code = domain.NormalizeProductCode(code)
	if code == "" {
		return domain.ErrInvalidInput
	}
	if err := s.repo.DeleteProduct(ctx, code); err != nil {
		return err
	}
	_ = s.RefreshRegistry(ctx)
	return nil
}
