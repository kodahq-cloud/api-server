package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"
)

type VoucherHandler struct {
	voucherService ports.VoucherService
	invoiceService ports.InvoiceService
	validate       *validator.Validate
}

func NewVoucherHandler(
	voucherService ports.VoucherService,
	invoiceService ports.InvoiceService,
	validate *validator.Validate,
) *VoucherHandler {
	return &VoucherHandler{
		voucherService: voucherService,
		invoiceService: invoiceService,
		validate:       validate,
	}
}

func (h *VoucherHandler) AdminListPlans(w http.ResponseWriter, r *http.Request) {
	plans, err := h.invoiceService.GetPlans(r.Context())
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Plans retrieved successfully", plans)
}

func (h *VoucherHandler) AdminListVouchers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	search := q.Get("search")

	var isActive *bool
	if raw := q.Get("is_active"); raw != "" {
		if parsed, err := strconv.ParseBool(raw); err == nil {
			isActive = &parsed
		}
	}

	var productIDs []string
	seen := make(map[string]struct{})
	addProductIDs := func(raw string) {
		for _, part := range strings.Split(raw, ",") {
			id := strings.TrimSpace(part)
			if id == "" {
				continue
			}
			if _, ok := seen[id]; !ok {
				seen[id] = struct{}{}
				productIDs = append(productIDs, id)
			}
		}
	}
	addProductIDs(q.Get("product_id"))
	addProductIDs(q.Get("product_ids"))

	res, err := h.voucherService.ListVouchers(r.Context(), domain.VoucherListFilter{
		Page:       page,
		Limit:      limit,
		Search:     search,
		IsActive:   isActive,
		ProductIDs: productIDs,
	})
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Vouchers retrieved successfully", res)
}

func (h *VoucherHandler) AdminGetVoucher(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	v, err := h.voucherService.GetVoucher(r.Context(), id)
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Voucher retrieved successfully", v)
}

func (h *VoucherHandler) AdminCreateVoucher(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateVoucherRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	v, err := h.voucherService.CreateVoucher(r.Context(), req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseCreated(w, r, "Voucher created successfully", v)
}

func (h *VoucherHandler) AdminUpdateVoucher(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req domain.UpdateVoucherRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	v, err := h.voucherService.UpdateVoucher(r.Context(), id, req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Voucher updated successfully", v)
}

func (h *VoucherHandler) AdminDeleteVoucher(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.voucherService.DeleteVoucher(r.Context(), id); err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Voucher deleted successfully", nil)
}
