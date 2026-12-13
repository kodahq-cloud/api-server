package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	platformdomain "github.com/kodahq-cloud/api-server/internal/platform/domain"
	platformhandler "github.com/kodahq-cloud/api-server/internal/platform/http/handler"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog/log"
)

type WorkspaceHandler struct {
	workspaceService ports.WorkspaceService
}

func NewWorkspaceHandler(workspaceService ports.WorkspaceService) *WorkspaceHandler {
	return &WorkspaceHandler{
		workspaceService: workspaceService,
	}
}

// PullWorkspaces downloads all workspaces registered for the authenticated user
func (h *WorkspaceHandler) PullWorkspaces(w http.ResponseWriter, r *http.Request) {
	payload, ok := platformdomain.GetAuthPayload(r.Context())
	if !ok || payload == nil || payload.UserID == "" {
		platformhandler.ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "Unauthorized access", domain.ErrUnauthorized))
		return
	}

	var lastSync *time.Time
	if lastSyncStr := r.URL.Query().Get("last_sync"); lastSyncStr != "" {
		if t, err := time.Parse(time.RFC3339, lastSyncStr); err == nil {
			lastSync = &t
		} else if t, err := time.Parse(time.RFC3339Nano, lastSyncStr); err == nil {
			lastSync = &t
		}
	}

	workspaces, err := h.workspaceService.ListUserWorkspaces(r.Context(), payload.UserID, lastSync)
	if err != nil {
		log.Error().Err(err).Str("user_id", payload.UserID).Msg("Failed to list user workspaces")
		platformhandler.ResponseError(w, r, err)
		return
	}

	platformhandler.ResponseOK(w, r, "Workspaces retrieved successfully", workspaces)
}

type UpdateWorkspaceRequest struct {
	Name string `json:"name" validate:"required"`
}

// UpdateWorkspace updates a workspace's name
func (h *WorkspaceHandler) UpdateWorkspace(w http.ResponseWriter, r *http.Request) {
	payload, ok := platformdomain.GetAuthPayload(r.Context())
	if !ok || payload == nil || payload.UserID == "" {
		platformhandler.ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "Unauthorized access", domain.ErrUnauthorized))
		return
	}

	wsID := chi.URLParam(r, "id")
	if wsID == "" {
		platformhandler.ResponseError(w, r, domain.ErrInvalidInput)
		return
	}

	var req UpdateWorkspaceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		platformhandler.ResponseError(w, r, domain.ErrInvalidInput)
		return
	}

	ws, err := h.workspaceService.UpdateWorkspace(r.Context(), wsID, payload.UserID, req.Name)
	if err != nil {
		log.Error().Err(err).Str("workspace_id", wsID).Msg("Failed to update workspace")
		platformhandler.ResponseError(w, r, err)
		return
	}

	platformhandler.ResponseOK(w, r, "Workspace updated successfully", ws)
}

type CreateWorkspaceRequest struct {
	Name         string `json:"name" validate:"required"`
	DEKEncrypted string `json:"dek_encrypted"`
	Seats        int    `json:"seats"`
}

// CreateWorkspace creates a new workspace
func (h *WorkspaceHandler) CreateWorkspace(w http.ResponseWriter, r *http.Request) {
	payload, ok := platformdomain.GetAuthPayload(r.Context())
	if !ok || payload == nil || payload.UserID == "" {
		platformhandler.ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "Unauthorized access", domain.ErrUnauthorized))
		return
	}

	var req CreateWorkspaceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		platformhandler.ResponseError(w, r, domain.ErrInvalidInput)
		return
	}

	ws, err := h.workspaceService.CreateWorkspaceWithDEK(r.Context(), payload.UserID, req.Name, req.DEKEncrypted, req.Seats)
	if err != nil {
		log.Error().Err(err).Str("user_id", payload.UserID).Msg("Failed to create workspace")
		platformhandler.ResponseError(w, r, err)
		return
	}

	platformhandler.ResponseCreated(w, r, "Workspace created successfully", ws)
}

// DeleteWorkspace deletes a workspace
func (h *WorkspaceHandler) DeleteWorkspace(w http.ResponseWriter, r *http.Request) {
	payload, ok := platformdomain.GetAuthPayload(r.Context())
	if !ok || payload == nil || payload.UserID == "" {
		platformhandler.ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "Unauthorized access", domain.ErrUnauthorized))
		return
	}

	wsID := chi.URLParam(r, "id")
	if wsID == "" {
		platformhandler.ResponseError(w, r, domain.ErrInvalidInput)
		return
	}

	var req struct {
		Password string `json:"password"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	if err := h.workspaceService.DeleteWorkspace(r.Context(), wsID, payload.UserID, req.Password); err != nil {
		log.Error().Err(err).Str("workspace_id", wsID).Msg("Failed to delete workspace")
		platformhandler.ResponseError(w, r, err)
		return
	}

	platformhandler.ResponseOK(w, r, "Workspace deleted successfully", nil)
}

// LeaveWorkspace leaves a workspace
func (h *WorkspaceHandler) LeaveWorkspace(w http.ResponseWriter, r *http.Request) {
	payload, ok := platformdomain.GetAuthPayload(r.Context())
	if !ok || payload == nil || payload.UserID == "" {
		platformhandler.ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "Unauthorized access", domain.ErrUnauthorized))
		return
	}

	wsID := chi.URLParam(r, "id")
	if wsID == "" {
		platformhandler.ResponseError(w, r, domain.ErrInvalidInput)
		return
	}

	var req struct {
		Password string `json:"password"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	if err := h.workspaceService.LeaveWorkspace(r.Context(), wsID, payload.UserID, req.Password); err != nil {
		log.Error().Err(err).Str("workspace_id", wsID).Msg("Failed to leave workspace")
		platformhandler.ResponseError(w, r, err)
		return
	}

	platformhandler.ResponseOK(w, r, "Left workspace successfully", nil)
}

// GetTeams retrieves team members of a workspace
func (h *WorkspaceHandler) GetTeams(w http.ResponseWriter, r *http.Request) {
	payload, ok := platformdomain.GetAuthPayload(r.Context())
	if !ok || payload == nil || payload.UserID == "" {
		platformhandler.ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "Unauthorized access", domain.ErrUnauthorized))
		return
	}

	wsID := chi.URLParam(r, "id")
	if wsID == "" {
		wsID = r.URL.Query().Get("workspace_id")
	}
	if wsID == "" {
		platformhandler.ResponseError(w, r, domain.ErrInvalidInput)
		return
	}

	teams, err := h.workspaceService.GetTeams(r.Context(), wsID, payload.UserID)
	if err != nil {
		log.Error().Err(err).Str("workspace_id", wsID).Str("user_id", payload.UserID).Msg("Failed to get workspace teams")
		platformhandler.ResponseError(w, r, err)
		return
	}

	platformhandler.ResponseOK(w, r, "Teams retrieved successfully", teams)
}

