package handler

import (
	"net/http"
	"strconv"

	"github.com/kodahq-cloud/api-server/internal/ports"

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
			_, err := h.invoiceService.PayInvoiceByCallback(r.Context(), orderID, paymentCode)
			if err != nil {
				log.Error().Err(err).Str("merchant_order_id", orderID).Msg("Failed to apply callback invoice payment")
			} else {
				log.Info().Str("merchant_order_id", orderID).Msg("Invoice successfully paid via Duitku callback")
			}
		}
	} else {
		log.Warn().Str("merchant_order_id", orderID).Str("result_code", resultCode).Msg("Duitku transaction failed or cancelled")
	}

	// 3. Return HTTP 200 OK required by Duitku
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("OK"))
}
