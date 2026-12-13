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

type ProjectHandler struct {
	projectService ports.ProjectService
}

func NewProjectHandler(projectService ports.ProjectService) *ProjectHandler {
	return &ProjectHandler{
		projectService: projectService,
	}
}

// PullProjects downloads all projects in a workspace accessible by the user
func (h *ProjectHandler) PullProjects(w http.ResponseWriter, r *http.Request) {
	payload, ok := platformdomain.GetAuthPayload(r.Context())
	if !ok || payload == nil || payload.UserID == "" {
		platformhandler.ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "Unauthorized access", domain.ErrUnauthorized))
		return
	}

	workspaceID := r.URL.Query().Get("workspace_id")
	if workspaceID == "" {
		platformhandler.ResponseError(w, r, domain.ErrInvalidInput)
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

	projects, err := h.projectService.PullProjects(r.Context(), workspaceID, payload.UserID, lastSync)
	if err != nil {
		log.Error().Err(err).Str("workspace_id", workspaceID).Str("user_id", payload.UserID).Msg("Failed to pull projects")
		platformhandler.ResponseError(w, r, err)
		return
	}

	platformhandler.ResponseOK(w, r, "Projects retrieved successfully", projects)
}

type CreateProjectRequest struct {
	WorkspaceID string `json:"workspace_id" validate:"required"`
	Name        string `json:"name" validate:"required"`
	Description string `json:"description"`
}

// CreateProject handles project creation by workspace owner or admin
func (h *ProjectHandler) CreateProject(w http.ResponseWriter, r *http.Request) {
	payload, ok := platformdomain.GetAuthPayload(r.Context())
	if !ok || payload == nil || payload.UserID == "" {
		platformhandler.ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "Unauthorized access", domain.ErrUnauthorized))
		return
	}

	var req CreateProjectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		platformhandler.ResponseError(w, r, domain.ErrInvalidInput)
		return
	}

	project, err := h.projectService.CreateProject(r.Context(), req.WorkspaceID, payload.UserID, req.Name, req.Description)
	if err != nil {
		log.Error().Err(err).Str("workspace_id", req.WorkspaceID).Msg("Failed to create project")
		platformhandler.ResponseError(w, r, err)
		return
	}

	platformhandler.ResponseCreated(w, r, "Project created successfully", project)
}

type UpdateProjectRequest struct {
	Name        string `json:"name" validate:"required"`
	Description string `json:"description"`
}

// UpdateProject handles project update by workspace owner or project admin
func (h *ProjectHandler) UpdateProject(w http.ResponseWriter, r *http.Request) {
	payload, ok := platformdomain.GetAuthPayload(r.Context())
	if !ok || payload == nil || payload.UserID == "" {
		platformhandler.ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "Unauthorized access", domain.ErrUnauthorized))
		return
	}

	projectID := chi.URLParam(r, "id")
	if projectID == "" {
		platformhandler.ResponseError(w, r, domain.ErrInvalidInput)
		return
	}

	var req UpdateProjectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		platformhandler.ResponseError(w, r, domain.ErrInvalidInput)
		return
	}

	project, err := h.projectService.UpdateProject(r.Context(), projectID, payload.UserID, req.Name, req.Description)
	if err != nil {
		log.Error().Err(err).Str("project_id", projectID).Msg("Failed to update project")
		platformhandler.ResponseError(w, r, err)
		return
	}

	platformhandler.ResponseOK(w, r, "Project updated successfully", project)
}
