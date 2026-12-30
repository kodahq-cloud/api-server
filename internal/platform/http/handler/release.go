package handler

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

	"github.com/go-chi/chi/v5"
)

type ReleaseHandler struct {
	releaseService ports.ReleaseService
	publishSecret  string
}

func NewReleaseHandler(releaseService ports.ReleaseService, cfg *config.Config) *ReleaseHandler {
	secret := ""
	if cfg != nil {
		secret = strings.TrimSpace(cfg.ReleasePublishSecret)
	}
	return &ReleaseHandler{
		releaseService: releaseService,
		publishSecret:  secret,
	}
}

// GetLatestRelease handles GET /releases/latest
func (h *ReleaseHandler) GetLatestRelease(w http.ResponseWriter, r *http.Request) {
	product := domain.NormalizeReleaseProduct(r.URL.Query().Get("product"))
	release, err := h.releaseService.GetLatestRelease(r.Context(), product)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Latest release retrieved successfully", release)
}

// GetReleaseByVersion handles GET /releases/version/{version}
func (h *ReleaseHandler) GetReleaseByVersion(w http.ResponseWriter, r *http.Request) {
	version := chi.URLParam(r, "version")
	if version == "" {
		http.Error(w, "Version parameter is required", http.StatusBadRequest)
		return
	}

	product := domain.NormalizeReleaseProduct(r.URL.Query().Get("product"))
	release, err := h.releaseService.GetReleaseByVersion(r.Context(), product, version)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Release retrieved successfully", release)
}

// ListReleases handles GET /releases
func (h *ReleaseHandler) ListReleases(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	product := domain.NormalizeReleaseProduct(q.Get("product"))
	platformQuery := q.Get("platform")
	var platformPtr *domain.ReleasePlatform
	if platformQuery != "" {
		p := domain.ReleasePlatform(platformQuery)
		platformPtr = &p
	}

	if q.Has("page") || q.Has("limit") {
		page := 1
		if rawPage := strings.TrimSpace(q.Get("page")); rawPage != "" {
			if parsed, err := strconv.Atoi(rawPage); err == nil && parsed > 0 {
				page = parsed
			}
		}

		limit := 10
		if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
			if parsed, err := strconv.Atoi(rawLimit); err == nil && parsed > 0 {
				limit = parsed
			}
		}

		paginated, err := h.releaseService.ListReleasesPaginated(r.Context(), product, platformPtr, page, limit)
		if err != nil {
			ResponseError(w, r, err)
			return
		}

		ResponseOK(w, r, "Releases retrieved successfully", paginated)
		return
	}

	releases, err := h.releaseService.ListReleases(r.Context(), product, platformPtr)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Releases retrieved successfully", releases)
}

// TrackDownload handles POST /releases/download/{id}/track
func (h *ReleaseHandler) TrackDownload(w http.ResponseWriter, r *http.Request) {
	downloadID := chi.URLParam(r, "id")
	if downloadID == "" {
		http.Error(w, "Download ID is required", http.StatusBadRequest)
		return
	}

	_ = h.releaseService.TrackDownload(r.Context(), downloadID)
	ResponseOK(w, r, "Download tracked successfully", nil)
}

// PublishRelease handles POST /releases/publish (for CI/CD release automation)
func (h *ReleaseHandler) PublishRelease(w http.ResponseWriter, r *http.Request) {
	if h.publishSecret == "" {
		ResponseError(w, r, domain.ErrUnauthorized)
		return
	}

	provided := strings.TrimSpace(r.Header.Get("X-Release-Secret"))
	if provided == "" {
		authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
		if strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
			provided = strings.TrimSpace(authHeader[7:])
		}
	}

	if len(provided) != len(h.publishSecret) ||
		subtle.ConstantTimeCompare([]byte(provided), []byte(h.publishSecret)) != 1 {
		ResponseError(w, r, domain.ErrUnauthorized)
		return
	}

	var req ports.PublishReleaseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON request body", http.StatusBadRequest)
		return
	}

	res, err := h.releaseService.PublishRelease(r.Context(), req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Release published successfully", res)
}

// AdminListReleases handles GET /admin/releases?status=pending|approved|rejected&product_ids=...&page=1&limit=20
func (h *ReleaseHandler) AdminListReleases(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	status := q.Get("status")

	pageRaw := q.Get("page")
	limitRaw := q.Get("limit")
	if pageRaw != "" || limitRaw != "" || q.Get("product_id") != "" || q.Get("product_ids") != "" {
		page, _ := strconv.Atoi(pageRaw)
		limit, _ := strconv.Atoi(limitRaw)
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

		res, err := h.releaseService.AdminListReleasesPaginated(r.Context(), status, productIDs, page, limit)
		if err != nil {
			ResponseError(w, r, err)
			return
		}

		ResponseOK(w, r, "Admin releases retrieved successfully", res)
		return
	}

	releases, err := h.releaseService.AdminListReleases(r.Context(), status)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Admin releases retrieved successfully", releases)
}

// AdminGetReleaseDetail handles GET /admin/releases/{id}
func (h *ReleaseHandler) AdminGetReleaseDetail(w http.ResponseWriter, r *http.Request) {
	idOrVersion := chi.URLParam(r, "id")
	if strings.TrimSpace(idOrVersion) == "" {
		http.Error(w, "Release ID or version is required", http.StatusBadRequest)
		return
	}

	release, err := h.releaseService.AdminGetReleaseDetail(r.Context(), idOrVersion)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Admin release detail retrieved successfully", release)
}

// AdminUpdateReleaseChangelog handles PATCH /admin/releases/{id}/changelog
func (h *ReleaseHandler) AdminUpdateReleaseChangelog(w http.ResponseWriter, r *http.Request) {
	idOrVersion := chi.URLParam(r, "id")
	if strings.TrimSpace(idOrVersion) == "" {
		http.Error(w, "Release ID or version is required", http.StatusBadRequest)
		return
	}

	var req ports.UpdateReleaseChangelogRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON request body", http.StatusBadRequest)
		return
	}

	res, err := h.releaseService.AdminUpdateReleaseChangelog(r.Context(), idOrVersion, req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Release changelog updated successfully", res)
}

// AdminApproveRelease handles POST /admin/releases/{id}/approve
func (h *ReleaseHandler) AdminApproveRelease(w http.ResponseWriter, r *http.Request) {
	idOrVersion := chi.URLParam(r, "id")
	if strings.TrimSpace(idOrVersion) == "" {
		http.Error(w, "Release ID or version is required", http.StatusBadRequest)
		return
	}

	var req ports.ReleaseReviewRequest
	if r.Body != nil && r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid JSON request body", http.StatusBadRequest)
			return
		}
	}

	var actorID, actorName string
	if payload, ok := domain.GetAuthPayload(r.Context()); ok && payload != nil {
		actorID = payload.UserID
		actorName = payload.Role
	}

	res, err := h.releaseService.AdminApproveRelease(r.Context(), idOrVersion, actorID, actorName, req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Release approved successfully", res)
}

// AdminRejectRelease handles POST /admin/releases/{id}/reject
func (h *ReleaseHandler) AdminRejectRelease(w http.ResponseWriter, r *http.Request) {
	idOrVersion := chi.URLParam(r, "id")
	if strings.TrimSpace(idOrVersion) == "" {
		http.Error(w, "Release ID or version is required", http.StatusBadRequest)
		return
	}

	var req ports.ReleaseReviewRequest
	if r.Body != nil && r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid JSON request body", http.StatusBadRequest)
			return
		}
	}

	var actorID, actorName string
	if payload, ok := domain.GetAuthPayload(r.Context()); ok && payload != nil {
		actorID = payload.UserID
		actorName = payload.Role
	}

	res, err := h.releaseService.AdminRejectRelease(r.Context(), idOrVersion, actorID, actorName, req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Release rejected successfully", res)
}

// AdminDeleteRelease handles DELETE /admin/releases/{id}
func (h *ReleaseHandler) AdminDeleteRelease(w http.ResponseWriter, r *http.Request) {
	idOrVersion := chi.URLParam(r, "id")
	if strings.TrimSpace(idOrVersion) == "" {
		http.Error(w, "Release ID or version is required", http.StatusBadRequest)
		return
	}

	if err := h.releaseService.AdminDeleteRelease(r.Context(), idOrVersion); err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Release deleted successfully", nil)
}
