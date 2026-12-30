package handler

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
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

type AdminHandler struct {
	adminService ports.AdminService
	validate     *validator.Validate
}

func NewAdminHandler(adminService ports.AdminService, validate *validator.Validate) *AdminHandler {
	return &AdminHandler{
		adminService: adminService,
		validate:     validate,
	}
}

const (
	adminAccessCookieName  = "koda_admin_access"
	adminRefreshCookieName = "koda_admin_refresh"
	adminCSRFCookieName    = "koda_admin_csrf"
	adminRefreshMaxAgeSec  = 2 * 24 * 60 * 60
)

func isSecureAdminRequest(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

func generateAdminCSRFToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	return hex.EncodeToString(b)
}

func setAdminAuthCookies(w http.ResponseWriter, r *http.Request, res *domain.AdminLoginResponse) {
	if res == nil {
		return
	}
	secure := isSecureAdminRequest(r)
	accessMaxAge := int(res.ExpiresIn)
	if accessMaxAge <= 0 {
		accessMaxAge = 3600
	}

	http.SetCookie(w, &http.Cookie{
		Name:     adminAccessCookieName,
		Value:    res.AccessToken,
		Path:     "/",
		MaxAge:   accessMaxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     adminRefreshCookieName,
		Value:    res.RefreshToken,
		Path:     "/",
		MaxAge:   adminRefreshMaxAgeSec,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	})
	if csrfToken := generateAdminCSRFToken(); csrfToken != "" {
		http.SetCookie(w, &http.Cookie{
			Name:     adminCSRFCookieName,
			Value:    csrfToken,
			Path:     "/",
			MaxAge:   adminRefreshMaxAgeSec,
			HttpOnly: false,
			Secure:   secure,
			SameSite: http.SameSiteLaxMode,
		})
	}
}

func clearAdminAuthCookies(w http.ResponseWriter, r *http.Request) {
	secure := isSecureAdminRequest(r)
	for _, name := range []string{adminAccessCookieName, adminRefreshCookieName, adminCSRFCookieName} {
		http.SetCookie(w, &http.Cookie{
			Name:     name,
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: name != adminCSRFCookieName,
			Secure:   secure,
			SameSite: http.SameSiteLaxMode,
		})
	}
}

func setNoStoreHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
}

func isCookieAuthTransport(r *http.Request) bool {
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Auth-Transport")), "cookie")
}

func sanitizeAdminLoginResponse(r *http.Request, res *domain.AdminLoginResponse, forceStrip bool) *domain.AdminLoginResponse {
	if res == nil {
		return nil
	}
	if !forceStrip && !isCookieAuthTransport(r) {
		return res
	}
	sanitized := *res
	sanitized.AccessToken = ""
	sanitized.RefreshToken = ""
	return &sanitized
}

func (h *AdminHandler) Login(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	var req domain.AdminLoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	res, err := h.adminService.Login(r.Context(), req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	setAdminAuthCookies(w, r, res)
	ResponseOK(w, r, "Admin login successful", sanitizeAdminLoginResponse(r, res, false))
}

func validateAdminCookieCSRF(r *http.Request) bool {
	csrfCookie, err := r.Cookie(adminCSRFCookieName)
	csrfHeader := strings.TrimSpace(r.Header.Get("X-CSRF-Token"))
	if err != nil || strings.TrimSpace(csrfCookie.Value) == "" || csrfHeader == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(strings.TrimSpace(csrfCookie.Value)), []byte(csrfHeader)) == 1
}

func (h *AdminHandler) RefreshToken(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	var req domain.AdminRefreshTokenRequest
	usedCookie := false
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if strings.TrimSpace(req.RefreshToken) == "" {
		if c, err := r.Cookie(adminRefreshCookieName); err == nil && strings.TrimSpace(c.Value) != "" {
			if !validateAdminCookieCSRF(r) {
				ResponseError(w, r, utils.NewAppError(http.StatusForbidden, "invalid or missing CSRF token"))
				return
			}
			req.RefreshToken = c.Value
			usedCookie = true
		}
	}

	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	res, err := h.adminService.RefreshToken(r.Context(), req)
	if err != nil {
		clearAdminAuthCookies(w, r)
		ResponseError(w, r, err)
		return
	}

	setAdminAuthCookies(w, r, res)
	ResponseOK(w, r, "Admin token refreshed successfully", sanitizeAdminLoginResponse(r, res, usedCookie))
}

func (h *AdminHandler) Logout(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	var req domain.AdminRefreshTokenRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if strings.TrimSpace(req.RefreshToken) == "" {
		if c, err := r.Cookie(adminRefreshCookieName); err == nil && strings.TrimSpace(c.Value) != "" {
			if !validateAdminCookieCSRF(r) {
				ResponseError(w, r, utils.NewAppError(http.StatusForbidden, "invalid or missing CSRF token"))
				return
			}
			req.RefreshToken = c.Value
		}
	}

	_ = h.adminService.Logout(r.Context(), req.RefreshToken)
	clearAdminAuthCookies(w, r)
	ResponseOK(w, r, "Admin logout successful", nil)
}

func (h *AdminHandler) GetMe(w http.ResponseWriter, r *http.Request) {
	payload, ok := domain.GetAuthPayload(r.Context())
	if !ok || payload == nil {
		ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "unauthorized"))
		return
	}

	admin, err := h.adminService.GetProfile(r.Context(), payload.UserID)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Admin profile retrieved successfully", admin)
}

func (h *AdminHandler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	payload, ok := domain.GetAuthPayload(r.Context())
	if !ok || payload == nil {
		ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "unauthorized"))
		return
	}

	var req domain.AdminUpdateProfileRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	admin, err := h.adminService.UpdateProfile(r.Context(), payload.UserID, req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Admin profile updated successfully", admin)
}

func (h *AdminHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	payload, ok := domain.GetAuthPayload(r.Context())
	if !ok || payload == nil {
		ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "unauthorized"))
		return
	}

	var req domain.AdminChangePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	if err := h.adminService.ChangePassword(r.Context(), payload.UserID, req); err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Admin password updated successfully", nil)
}

func (h *AdminHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))

	res, err := h.adminService.ListUsers(r.Context(), domain.AdminUserListFilter{
		Page:   page,
		Limit:  limit,
		Search: q.Get("search"),
		Plan:   q.Get("plan"),
		Status: q.Get("status"),
	})
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Users retrieved successfully", res)
}

func (h *AdminHandler) ListInvoices(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))

	var userIDs []string
	for _, raw := range q["user_id"] {
		for _, part := range strings.Split(raw, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				userIDs = append(userIDs, trimmed)
			}
		}
	}
	for _, raw := range q["user_ids"] {
		for _, part := range strings.Split(raw, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				userIDs = append(userIDs, trimmed)
			}
		}
	}

	res, err := h.adminService.ListInvoices(r.Context(), domain.AdminInvoiceListFilter{
		Page:    page,
		Limit:   limit,
		Search:  q.Get("search"),
		Status:  q.Get("status"),
		Type:    q.Get("type"),
		Product: q.Get("product"),
		UserIDs: userIDs,
	})
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Invoices retrieved successfully", res)
}

func (h *AdminHandler) ConfirmInvoice(w http.ResponseWriter, r *http.Request) {
	payload, ok := domain.GetAuthPayload(r.Context())
	if !ok {
		ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "unauthorized", domain.ErrUnauthorized))
		return
	}
	invoiceID := chi.URLParam(r, "id")
	if invoiceID == "" {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invoice id is required", domain.ErrInvalidInput))
		return
	}

	var req domain.AdminConfirmInvoiceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}
	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	res, err := h.adminService.ConfirmInvoiceManually(r.Context(), payload.UserID, invoiceID, req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Invoice manually confirmed", res)
}

func (h *AdminHandler) GetUserDetail(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "id")
	if userID == "" {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "user id is required", domain.ErrInvalidInput))
		return
	}

	res, err := h.adminService.GetUserDetail(r.Context(), userID)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "User detail retrieved successfully", res)
}

func (h *AdminHandler) GrantUserPro(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "id")
	if userID == "" {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "user id is required", domain.ErrInvalidInput))
		return
	}

	var req domain.AdminGrantProRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	res, err := h.adminService.GrantUserPro(r.Context(), userID, req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Pro subscription updated successfully", res)
}

func (h *AdminHandler) BanUser(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "id")
	if userID == "" {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "user id is required", domain.ErrInvalidInput))
		return
	}

	var req domain.AdminBanUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	res, err := h.adminService.BanUser(r.Context(), userID, req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "User banned successfully", res)
}

func (h *AdminHandler) UnbanUser(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "id")
	if userID == "" {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "user id is required", domain.ErrInvalidInput))
		return
	}

	res, err := h.adminService.UnbanUser(r.Context(), userID)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "User unbanned successfully", res)
}

func (h *AdminHandler) GetDashboard(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	res, err := h.adminService.GetDashboard(r.Context(), q.Get("start_date"), q.Get("end_date"), q.Get("product"))
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Admin dashboard retrieved successfully", res)
}

// RecordVisit handles POST /analytics/visit (public web visitor heartbeat)
func (h *AdminHandler) RecordVisit(w http.ResponseWriter, r *http.Request) {
	var req domain.RecordVisitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	if err := h.adminService.RecordVisit(r.Context(), req, r.UserAgent()); err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Visit recorded", nil)
}

func (h *AdminHandler) ListPlans(w http.ResponseWriter, r *http.Request) {
	plans, err := h.adminService.ListPlans(r.Context())
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Plans retrieved successfully", plans)
}

func (h *AdminHandler) CreatePlan(w http.ResponseWriter, r *http.Request) {
	var req domain.AdminCreatePlanRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	plan, err := h.adminService.CreatePlan(r.Context(), req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseCreated(w, r, "Plan created successfully", plan)
}

func (h *AdminHandler) UpdatePlan(w http.ResponseWriter, r *http.Request) {
	planID := chi.URLParam(r, "id")
	if planID == "" {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "plan id is required", domain.ErrInvalidInput))
		return
	}

	var req domain.AdminUpdatePlanRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	plan, err := h.adminService.UpdatePlan(r.Context(), planID, req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Plan updated successfully", plan)
}

func (h *AdminHandler) UpdatePlanStatus(w http.ResponseWriter, r *http.Request) {
	planID := chi.URLParam(r, "id")
	if planID == "" {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "plan id is required", domain.ErrInvalidInput))
		return
	}

	var req domain.AdminUpdatePlanStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	plan, err := h.adminService.UpdatePlanStatus(r.Context(), planID, req.IsActive)
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Plan status updated successfully", plan)
}

func (h *AdminHandler) CreatePlanPricing(w http.ResponseWriter, r *http.Request) {
	planID := chi.URLParam(r, "id")
	if planID == "" {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "plan id is required", domain.ErrInvalidInput))
		return
	}

	var req domain.AdminCreatePlanPricingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	pricing, err := h.adminService.CreatePlanPricing(r.Context(), planID, req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseCreated(w, r, "Plan pricing created successfully", pricing)
}

func (h *AdminHandler) UpdatePlanPricing(w http.ResponseWriter, r *http.Request) {
	planID := chi.URLParam(r, "id")
	pricingID := chi.URLParam(r, "pricingId")
	if planID == "" || pricingID == "" {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "plan id and pricing id are required", domain.ErrInvalidInput))
		return
	}

	var req domain.AdminUpdatePlanPricingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	pricing, err := h.adminService.UpdatePlanPricing(r.Context(), planID, pricingID, req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Plan pricing updated successfully", pricing)
}

func (h *AdminHandler) UpdatePlanPricingStatus(w http.ResponseWriter, r *http.Request) {
	planID := chi.URLParam(r, "id")
	pricingID := chi.URLParam(r, "pricingId")
	if planID == "" || pricingID == "" {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "plan id and pricing id are required", domain.ErrInvalidInput))
		return
	}

	var req domain.AdminUpdatePlanStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	pricing, err := h.adminService.UpdatePlanPricingStatus(r.Context(), planID, pricingID, req.IsActive)
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Plan pricing status updated successfully", pricing)
}

func (h *AdminHandler) DeletePlanPricing(w http.ResponseWriter, r *http.Request) {
	planID := chi.URLParam(r, "id")
	pricingID := chi.URLParam(r, "pricingId")
	if planID == "" || pricingID == "" {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "plan id and pricing id are required", domain.ErrInvalidInput))
		return
	}

	if err := h.adminService.DeletePlanPricing(r.Context(), planID, pricingID); err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Plan pricing deleted successfully", nil)
}
