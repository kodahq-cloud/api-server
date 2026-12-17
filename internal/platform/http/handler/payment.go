package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"

	"github.com/rs/zerolog/log"
)

type PaymentHandler struct {
	paymentService ports.PaymentService
	invoiceService ports.InvoiceService
}

func NewPaymentHandler(paymentService ports.PaymentService, invoiceService ports.InvoiceService) *PaymentHandler {
	return &PaymentHandler{
		paymentService: paymentService,
		invoiceService: invoiceService,
	}
}

// GetPaymentMethods handles GET /payment to retrieve available payment methods from Duitku
func (h *PaymentHandler) GetPaymentMethods(w http.ResponseWriter, r *http.Request) {
	var amount int64 = 10000

	amountStr := r.URL.Query().Get("amount")
	if amountStr != "" {
		if parsed, err := strconv.ParseInt(amountStr, 10, 64); err == nil && parsed > 0 {
			amount = parsed
		}
	}

	resp, err := h.paymentService.GetPaymentMethods(r.Context(), amount)
	if err != nil {
		log.Error().Err(err).Int64("amount", amount).Msg("Failed to retrieve payment methods")
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Payment methods retrieved successfully", resp)
}

// HandleDuitkuCallback handles POST webhook notifications from Duitku
func (h *PaymentHandler) HandleDuitkuCallback(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		log.Error().Err(err).Msg("Failed to parse Duitku callback form data")
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	merchantCode := r.FormValue("merchantCode")
	amount := r.FormValue("amount")
	orderID := r.FormValue("merchantOrderId")
	resultCode := r.FormValue("resultCode") // "00" = SUCCESS, "01" = FAILED
	signature := r.FormValue("signature")
	reference := r.FormValue("reference")
	paymentCode := r.FormValue("paymentCode")

	log.Info().
		Str("merchant_order_id", orderID).
		Str("reference", reference).
		Str("amount", amount).
		Str("result_code", resultCode).
		Str("payment_code", paymentCode).
		Msg("Received Duitku payment callback")

	// 1. Verify Signature
	if !h.paymentService.VerifyCallbackSignature(merchantCode, amount, orderID, signature) {
		log.Warn().
			Str("merchant_order_id", orderID).
			Str("signature", signature).
			Msg("Invalid Duitku callback signature")
		http.Error(w, "Bad Signature", http.StatusUnauthorized)
		return
	}

	// 2. Process Successful Payment
	if resultCode == "00" {
		if h.invoiceService != nil {
			type callbackAmountVerifier interface {
				PayInvoiceByCallbackWithAmount(ctx context.Context, invoiceID, paymentMethod string, paidAmount float64) (*domain.Invoice, error)
			}

			var err error
			if verifier, ok := h.invoiceService.(callbackAmountVerifier); ok {
				parsedAmount, parseErr := strconv.ParseFloat(strings.TrimSpace(amount), 64)
				if parseErr != nil || parsedAmount < 0 {
					log.Warn().Str("merchant_order_id", orderID).Str("amount", amount).Msg("Invalid Duitku callback amount")
					http.Error(w, "Bad Amount", http.StatusBadRequest)
					return
				}
				_, err = verifier.PayInvoiceByCallbackWithAmount(r.Context(), orderID, paymentCode, parsedAmount)
			} else {
				_, err = h.invoiceService.PayInvoiceByCallback(r.Context(), orderID, paymentCode)
			}

			if err != nil {
				log.Error().Err(err).Str("merchant_order_id", orderID).Msg("Failed to apply callback invoice payment")
				// Non-200 so Duitku retries the callback
				http.Error(w, "Failed to process payment", http.StatusInternalServerError)
				return
			}
			log.Info().Str("merchant_order_id", orderID).Msg("Invoice successfully paid via Duitku callback")
		}
	} else {
		log.Warn().Str("merchant_order_id", orderID).Str("result_code", resultCode).Msg("Duitku transaction failed or cancelled")
	}

	// 3. Return HTTP 200 OK required by Duitku
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("OK"))
}

// ListPaymentMethodConfigs handles GET /payment/configs to list configured payment method rules
func (h *PaymentHandler) ListPaymentMethodConfigs(w http.ResponseWriter, r *http.Request) {
	configs, err := h.paymentService.ListPaymentMethodConfigs(r.Context())
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Payment method configs retrieved successfully", configs)
}

type upsertPaymentMethodConfigsBody struct {
	Code      string                       `json:"code"`
	Name      string                       `json:"name"`
	IsEnabled *bool                        `json:"is_enabled"`
	MinAmount int64                        `json:"min_amount"`
	SortOrder int                          `json:"sort_order"`
	Methods   []domain.PaymentMethodConfig `json:"methods"`
}

// UpsertPaymentMethodConfigs handles PUT /payment/configs for single or batch setup of payment methods
func (h *PaymentHandler) UpsertPaymentMethodConfigs(w http.ResponseWriter, r *http.Request) {
	var body upsertPaymentMethodConfigsBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid request body", err))
		return
	}

	items := body.Methods
	if len(items) == 0 && body.Code != "" {
		enabled := true
		if body.IsEnabled != nil {
			enabled = *body.IsEnabled
		}
		items = []domain.PaymentMethodConfig{
			{
				Code:      body.Code,
				Name:      body.Name,
				IsEnabled: enabled,
				MinAmount: body.MinAmount,
				SortOrder: body.SortOrder,
			},
		}
	}

	if len(items) == 0 {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "methods or code is required", domain.ErrInvalidInput))
		return
	}

	for i := range items {
		if err := h.paymentService.UpsertPaymentMethodConfig(r.Context(), &items[i]); err != nil {
			ResponseError(w, r, err)
			return
		}
	}

	ResponseOK(w, r, "Payment method configs saved successfully", items)
}

// DeletePaymentMethodConfig handles DELETE /payment/configs/{code}
func (h *PaymentHandler) DeletePaymentMethodConfig(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	if err := h.paymentService.DeletePaymentMethodConfig(r.Context(), code); err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Payment method config deleted successfully", nil)
}

// ListAdminPayments handles GET /admin/payments to list all Duitku payment methods with active status.
func (h *PaymentHandler) ListAdminPayments(w http.ResponseWriter, r *http.Request) {
	var amount int64 = 10000
	if amountStr := r.URL.Query().Get("amount"); amountStr != "" {
		if parsed, err := strconv.ParseInt(amountStr, 10, 64); err == nil && parsed > 0 {
			amount = parsed
		}
	}

	items, err := h.paymentService.ListAdminPaymentMethods(r.Context(), amount)
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Payment methods retrieved successfully", items)
}

// SetActivePayments handles PUT /admin/payments/active to activate only the provided payment method codes.
func (h *PaymentHandler) SetActivePayments(w http.ResponseWriter, r *http.Request) {
	var body domain.SetActivePaymentsRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	items, err := h.paymentService.SetActivePaymentMethods(r.Context(), body.Codes)
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Active payment methods updated successfully", items)
}

// SaveAdminPaymentConfigs handles PUT /admin/payments/configs to batch update payment method configs.
func (h *PaymentHandler) SaveAdminPaymentConfigs(w http.ResponseWriter, r *http.Request) {
	var body domain.SavePaymentMethodConfigsRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	items, err := h.paymentService.SaveAdminPaymentMethodConfigs(r.Context(), body.Methods)
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Payment method configs updated successfully", items)
}

// ListPaymentGroups handles GET /admin/payment-groups.
func (h *PaymentHandler) ListPaymentGroups(w http.ResponseWriter, r *http.Request) {
	groups, err := h.paymentService.ListPaymentGroups(r.Context())
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Payment groups retrieved successfully", groups)
}

// CreatePaymentGroup handles POST /admin/payment-groups.
func (h *PaymentHandler) CreatePaymentGroup(w http.ResponseWriter, r *http.Request) {
	var body domain.CreatePaymentGroupRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	group, err := h.paymentService.CreatePaymentGroup(r.Context(), body)
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseCreated(w, r, "Payment group created successfully", group)
}

// UpdatePaymentGroup handles PUT /admin/payment-groups/{id}.
func (h *PaymentHandler) UpdatePaymentGroup(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body domain.UpdatePaymentGroupRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	group, err := h.paymentService.UpdatePaymentGroup(r.Context(), id, body)
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Payment group updated successfully", group)
}

// DeletePaymentGroup handles DELETE /admin/payment-groups/{id}.
func (h *PaymentHandler) DeletePaymentGroup(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.paymentService.DeletePaymentGroup(r.Context(), id); err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Payment group deleted successfully", nil)
}

// ReorderPaymentGroups handles PUT /admin/payment-groups/reorder.
func (h *PaymentHandler) ReorderPaymentGroups(w http.ResponseWriter, r *http.Request) {
	var body domain.ReorderPaymentGroupsRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	groups, err := h.paymentService.ReorderPaymentGroups(r.Context(), body.GroupIDs)
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Payment groups reordered successfully", groups)
}

// SetGroupMinAmount handles PUT /admin/payment-groups/{id}/min-amount.
func (h *PaymentHandler) SetGroupMinAmount(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body domain.SetGroupMinAmountRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	if err := h.paymentService.SetGroupMinAmount(r.Context(), id, body.MinAmount); err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Group minimum payment updated successfully", nil)
}
