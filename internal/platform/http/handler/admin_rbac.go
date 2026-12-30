package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/pkg/utils"
)

// RequirePermission enforces live database-backed RBAC permissions on every admin request.
// It checks both admin active status and role permissions from DB so revocations take effect immediately.
func (h *AdminHandler) RequirePermission(permission string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			payload, ok := domain.GetAuthPayload(r.Context())
			if !ok || payload == nil || strings.TrimSpace(payload.UserID) == "" {
				ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "unauthorized"))
				return
			}

			isActive, perms, err := h.adminService.ResolveAdminAccess(r.Context(), payload.UserID)
			if err != nil {
				ResponseError(w, r, utils.NewAppError(http.StatusInternalServerError, "failed to verify admin permissions", err))
				return
			}
			if !isActive {
				ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "admin account is deactivated"))
				return
			}
			if !domain.HasPermission(perms, permission) {
				ResponseError(w, r, utils.NewAppError(http.StatusForbidden, "insufficient permissions for this resource"))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func (h *AdminHandler) ListAdminRoles(w http.ResponseWriter, r *http.Request) {
	roles, err := h.adminService.ListAdminRoles(r.Context())
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Admin roles retrieved successfully", roles)
}

func (h *AdminHandler) ListAvailablePermissions(w http.ResponseWriter, r *http.Request) {
	ResponseOK(w, r, "Permissions retrieved successfully", domain.AllAdminPermissions)
}

func (h *AdminHandler) CreateAdminRole(w http.ResponseWriter, r *http.Request) {
	payload, ok := domain.GetAuthPayload(r.Context())
	if !ok || payload == nil {
		ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "unauthorized"))
		return
	}

	var req domain.AdminRoleCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid request body", err))
		return
	}
	if err := h.validate.Struct(req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	created, err := h.adminService.CreateAdminRole(r.Context(), payload.UserID, req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Admin role created successfully", created)
}

func (h *AdminHandler) UpdateAdminRole(w http.ResponseWriter, r *http.Request) {
	payload, ok := domain.GetAuthPayload(r.Context())
	if !ok || payload == nil {
		ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "unauthorized"))
		return
	}

	roleID := chi.URLParam(r, "id")
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid request body", err))
		return
	}

	var req domain.AdminRoleUpdateRequest
	if data, err := json.Marshal(raw); err == nil {
		if err := json.Unmarshal(data, &req); err != nil {
			ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid request body", err))
			return
		}
	}
	if _, hasPerms := raw["permissions"]; hasPerms {
		req.HasPerms = true
	}

	if err := h.validate.Struct(req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	updated, err := h.adminService.UpdateAdminRole(r.Context(), payload.UserID, roleID, req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Admin role updated successfully", updated)
}

func (h *AdminHandler) DeleteAdminRole(w http.ResponseWriter, r *http.Request) {
	roleID := chi.URLParam(r, "id")
	if err := h.adminService.DeleteAdminRole(r.Context(), roleID); err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Admin role deleted successfully", map[string]bool{"deleted": true})
}

func (h *AdminHandler) ListAdmins(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	search := q.Get("search")
	roleID := q.Get("role_id")

	var isActive *bool
	if raw := q.Get("is_active"); raw != "" {
		if parsed, err := strconv.ParseBool(raw); err == nil {
			isActive = &parsed
		}
	}

	res, err := h.adminService.ListAdmins(r.Context(), domain.AdminListFilter{
		Page:     page,
		Limit:    limit,
		Search:   search,
		RoleID:   roleID,
		IsActive: isActive,
	})
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Administrators retrieved successfully", res)
}

func (h *AdminHandler) CreateAdmin(w http.ResponseWriter, r *http.Request) {
	payload, ok := domain.GetAuthPayload(r.Context())
	if !ok || payload == nil {
		ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "unauthorized"))
		return
	}

	var req domain.AdminCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid request body", err))
		return
	}
	if err := h.validate.Struct(req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	created, err := h.adminService.CreateAdmin(r.Context(), payload.UserID, req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Administrator created successfully", created)
}

func (h *AdminHandler) UpdateAdmin(w http.ResponseWriter, r *http.Request) {
	payload, ok := domain.GetAuthPayload(r.Context())
	if !ok || payload == nil {
		ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "unauthorized"))
		return
	}

	targetID := chi.URLParam(r, "id")
	var req domain.AdminUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid request body", err))
		return
	}
	if err := h.validate.Struct(req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	updated, err := h.adminService.UpdateAdmin(r.Context(), payload.UserID, targetID, req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Administrator updated successfully", updated)
}

func (h *AdminHandler) DeleteAdmin(w http.ResponseWriter, r *http.Request) {
	payload, ok := domain.GetAuthPayload(r.Context())
	if !ok || payload == nil {
		ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "unauthorized"))
		return
	}

	targetID := chi.URLParam(r, "id")
	if err := h.adminService.DeleteAdmin(r.Context(), payload.UserID, targetID); err != nil {
		ResponseError(w, r, err)
		return
	}
	ResponseOK(w, r, "Administrator deleted successfully", map[string]bool{"deleted": true})
}
