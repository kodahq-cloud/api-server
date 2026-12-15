package http

import (
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/http/handler"
	customMiddleware "github.com/kodahq-cloud/api-server/internal/platform/http/middleware"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

	"github.com/go-chi/chi/v5"
)

// Deps are the handlers of the Koda API product module
// (workspace, project, request, folder, ...). Auth/billing live in platform.
type Deps struct {
	WorkspaceHandler *handler.WorkspaceHandler
	ProjectHandler   *handler.ProjectHandler
	TokenMaker       ports.TokenMaker
	SessionValidator ports.SessionValidator
}

// RegisterRoutes mounts the Koda API product routes on r.
func RegisterRoutes(r chi.Router, d Deps) {
	workspaceHandler, projectHandler := d.WorkspaceHandler, d.ProjectHandler

	r.Group(func(r chi.Router) {
		r.Use(customMiddleware.AuthMiddleware(d.TokenMaker, d.SessionValidator))
		r.Get("/workspaces/pull", workspaceHandler.PullWorkspaces)
		r.Post("/workspaces", workspaceHandler.CreateWorkspace)
		r.Put("/workspaces/{id}", workspaceHandler.UpdateWorkspace)
		r.Delete("/workspaces/{id}", workspaceHandler.DeleteWorkspace)
		r.Post("/workspaces/{id}/leave", workspaceHandler.LeaveWorkspace)
		r.Get("/workspaces/{id}/teams", workspaceHandler.GetTeams)
		r.Get("/teams", workspaceHandler.GetTeams)
		r.Get("/projects/pull", projectHandler.PullProjects)
		r.Post("/projects", projectHandler.CreateProject)
		r.Put("/projects/{id}", projectHandler.UpdateProject)
	})
}
