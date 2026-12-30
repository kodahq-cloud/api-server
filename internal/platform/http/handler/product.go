package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
)

type ProductHandler struct {
	productService ports.ProductService
	validate       *validator.Validate
}

func NewProductHandler(productService ports.ProductService, validate *validator.Validate) *ProductHandler {
	return &ProductHandler{
		productService: productService,
		validate:       validate,
	}
}

// ListPublicProducts handles GET /products (returns only non-hidden, non-inactive products).
func (h *ProductHandler) ListPublicProducts(w http.ResponseWriter, r *http.Request) {
	items, err := h.productService.ListPublicProducts(r.Context())
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Products retrieved successfully", items)
}

// AdminListProducts handles GET /admin/products (returns paginated response when page/limit/search/status query params are provided).
func (h *ProductHandler) AdminListProducts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	pageRaw := q.Get("page")
	limitRaw := q.Get("limit")
	search := q.Get("search")
	status := q.Get("status")
	if pageRaw != "" || limitRaw != "" || search != "" || status != "" {
		page, _ := strconv.Atoi(pageRaw)
		limit, _ := strconv.Atoi(limitRaw)
		res, err := h.productService.ListAdminProductsPaginated(r.Context(), domain.ProductListFilter{
			Page:   page,
			Limit:  limit,
			Search: search,
			Status: status,
		})
		if err != nil {
			ResponseError(w, r, err)
			return
		}
		ResponseOK(w, r, "Products retrieved successfully", res)
		return
	}

	items, err := h.productService.ListAdminProducts(r.Context())
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Products retrieved successfully", items)
}

// AdminGetProduct handles GET /admin/products/{code}.
func (h *ProductHandler) AdminGetProduct(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	item, err := h.productService.GetProduct(r.Context(), code)
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Product retrieved successfully", item)
}

// AdminCreateProduct handles POST /admin/products.
func (h *ProductHandler) AdminCreateProduct(w http.ResponseWriter, r *http.Request) {
	var req ports.CreateProductRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, domain.ErrInvalidInput)
		return
	}
	if h.validate != nil {
		if err := h.validate.Struct(req); err != nil {
			ResponseError(w, r, domain.ErrInvalidInput)
			return
		}
	}

	item, err := h.productService.CreateProduct(r.Context(), req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseCreated(w, r, "Product created successfully", item)
}

// AdminUpdateProduct handles PUT /admin/products/{code}.
func (h *ProductHandler) AdminUpdateProduct(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	var req ports.UpdateProductRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, domain.ErrInvalidInput)
		return
	}

	item, err := h.productService.UpdateProduct(r.Context(), code, req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Product updated successfully", item)
}

// AdminUpdateProductStatus handles PATCH /admin/products/{code}/status.
func (h *ProductHandler) AdminUpdateProductStatus(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	var req ports.UpdateProductStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, domain.ErrInvalidInput)
		return
	}

	item, err := h.productService.UpdateProductStatus(r.Context(), code, req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Product status updated successfully", item)
}

// AdminDeleteProduct handles DELETE /admin/products/{code}.
func (h *ProductHandler) AdminDeleteProduct(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	if err := h.productService.DeleteProduct(r.Context(), code); err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Product deleted successfully", nil)
}
