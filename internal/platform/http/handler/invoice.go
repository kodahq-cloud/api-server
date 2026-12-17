package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/rs/zerolog/log"
)

type InvoiceHandler struct {
	invoiceService ports.InvoiceService
	validator      *validator.Validate
}

func NewInvoiceHandler(invoiceService ports.InvoiceService, validate *validator.Validate) *InvoiceHandler {
	return &InvoiceHandler{
		invoiceService: invoiceService,
		validator:      validate,
	}
}

type CreateInvoiceHTTPRequest struct {
	Type          domain.InvoiceType `json:"type" validate:"required"`
	Product       string             `json:"product"`
	Products      []string           `json:"products"`
	Seats         int                `json:"seats" validate:"required,min=1"`
	Price         float64            `json:"price" validate:"required,gt=0"`
	PaymentMethod string             `json:"payment_method"`
}

// CreateInvoice handles creating a new invoice for a workspace
func (h *InvoiceHandler) CreateInvoice(w http.ResponseWriter, r *http.Request) {
	payload, ok := domain.GetAuthPayload(r.Context())
	if !ok || payload == nil || payload.UserID == "" {
		ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "Unauthorized access", domain.ErrUnauthorized))
		return
	}

	workspaceID := chi.URLParam(r, "id")
	if workspaceID == "" {
		ResponseError(w, r, domain.ErrInvalidInput)
		return
	}

	var req CreateInvoiceHTTPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, domain.ErrInvalidInput)
		return
	}

	if h.validator != nil {
		if err := h.validator.Struct(req); err != nil {
			ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), domain.ErrInvalidInput))
			return
		}
	}

	invoiceReq := ports.CreateInvoiceRequest{
		Type:          req.Type,
		Product:       req.Product,
		Products:      req.Products,
		Seats:         req.Seats,
		Price:         req.Price,
		PaymentMethod: req.PaymentMethod,
	}

	inv, err := h.invoiceService.CreateInvoice(r.Context(), workspaceID, payload.UserID, invoiceReq)
	if err != nil {
		log.Error().Err(err).Str("workspace_id", workspaceID).Str("user_id", payload.UserID).Msg("Failed to create invoice")
		ResponseError(w, r, err)
		return
	}

	ResponseCreated(w, r, "Invoice created successfully", inv)
}

// ListWorkspaceInvoices lists all invoices for a workspace
func (h *InvoiceHandler) ListWorkspaceInvoices(w http.ResponseWriter, r *http.Request) {
	payload, ok := domain.GetAuthPayload(r.Context())
	if !ok || payload == nil || payload.UserID == "" {
		ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "Unauthorized access", domain.ErrUnauthorized))
		return
	}

	workspaceID := chi.URLParam(r, "id")
	if workspaceID == "" {
		ResponseError(w, r, domain.ErrInvalidInput)
		return
	}

	page := 1
	if p, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && p > 0 {
		page = p
	}

	limit := 10
	if l, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && l > 0 {
		limit = l
	}

	status := r.URL.Query().Get("status")
	search := r.URL.Query().Get("search")
	var statuses []string
	if rawStatuses := r.URL.Query().Get("statuses"); rawStatuses != "" {
		for _, s := range strings.Split(rawStatuses, ",") {
			if trimmed := strings.TrimSpace(s); trimmed != "" {
				statuses = append(statuses, trimmed)
			}
		}
	}
	if len(statuses) == 0 {
		for _, s := range r.URL.Query()["statuses[]"] {
			if trimmed := strings.TrimSpace(s); trimmed != "" {
				statuses = append(statuses, trimmed)
			}
		}
	}

	filter := ports.ListInvoicesFilter{
		WorkspaceID: workspaceID,
		Status:      status,
		Statuses:    statuses,
		Search:      search,
		Product:     r.URL.Query().Get("product"),
		Page:        page,
		Limit:       limit,
	}

	result, err := h.invoiceService.ListWorkspaceInvoices(r.Context(), workspaceID, payload.UserID, filter)
	if err != nil {
		log.Error().Err(err).Str("workspace_id", workspaceID).Str("user_id", payload.UserID).Msg("Failed to list invoices")
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Invoices retrieved successfully", result)
}

// GetInvoiceByID returns a single invoice
func (h *InvoiceHandler) GetInvoiceByID(w http.ResponseWriter, r *http.Request) {
	payload, ok := domain.GetAuthPayload(r.Context())
	if !ok || payload == nil || payload.UserID == "" {
		ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "Unauthorized access", domain.ErrUnauthorized))
		return
	}

	invoiceID := chi.URLParam(r, "id")
	if invoiceID == "" {
		ResponseError(w, r, domain.ErrInvalidInput)
		return
	}

	inv, err := h.invoiceService.GetInvoiceByID(r.Context(), invoiceID, payload.UserID)
	if err != nil {
		log.Error().Err(err).Str("invoice_id", invoiceID).Str("user_id", payload.UserID).Msg("Failed to get invoice")
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Invoice retrieved successfully", inv)
}

type PayInvoiceHTTPRequest struct {
	PaymentMethod string `json:"payment_method"`
}

// PayInvoice marks an invoice as paid and updates the workspace
func (h *InvoiceHandler) PayInvoice(w http.ResponseWriter, r *http.Request) {
	payload, ok := domain.GetAuthPayload(r.Context())
	if !ok || payload == nil || payload.UserID == "" {
		ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "Unauthorized access", domain.ErrUnauthorized))
		return
	}

	invoiceID := chi.URLParam(r, "id")
	if invoiceID == "" {
		ResponseError(w, r, domain.ErrInvalidInput)
		return
	}

	var req PayInvoiceHTTPRequest
	_ = json.NewDecoder(r.Body).Decode(&req)

	inv, err := h.invoiceService.PayInvoice(r.Context(), invoiceID, payload.UserID, req.PaymentMethod)
	if err != nil {
		log.Error().Err(err).Str("invoice_id", invoiceID).Str("user_id", payload.UserID).Msg("Failed to pay invoice")
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Invoice paid successfully", inv)
}

// GetPlans lists active subscription pricing plans for public display.
func (h *InvoiceHandler) GetPlans(w http.ResponseWriter, r *http.Request) {
	plans, err := h.invoiceService.GetPlans(r.Context())
	if err != nil {
		log.Error().Err(err).Msg("Failed to get plans")
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Plans retrieved successfully", plans)
}
