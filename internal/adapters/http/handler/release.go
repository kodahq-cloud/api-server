package handler

import (
	"net/http"

	"github.com/kodahq-cloud/api-server/internal/domain"
	"github.com/kodahq-cloud/api-server/internal/ports"

	"github.com/go-chi/chi/v5"
)

type ReleaseHandler struct {
	releaseService ports.ReleaseService
}

func NewReleaseHandler(releaseService ports.ReleaseService) *ReleaseHandler {
	return &ReleaseHandler{
		releaseService: releaseService,
	}
}

// GetLatestRelease handles GET /releases/latest
func (h *ReleaseHandler) GetLatestRelease(w http.ResponseWriter, r *http.Request) {
	release, err := h.releaseService.GetLatestRelease(r.Context())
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

	release, err := h.releaseService.GetReleaseByVersion(r.Context(), version)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Release retrieved successfully", release)
}

// ListReleases handles GET /releases
func (h *ReleaseHandler) ListReleases(w http.ResponseWriter, r *http.Request) {
	platformQuery := r.URL.Query().Get("platform")
	var platformPtr *domain.ReleasePlatform
	if platformQuery != "" {
		p := domain.ReleasePlatform(platformQuery)
		platformPtr = &p
	}

	releases, err := h.releaseService.ListReleases(r.Context(), platformPtr)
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
