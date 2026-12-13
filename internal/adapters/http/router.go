package http

import (
	"net/http"

	emailassets "github.com/kodahq-cloud/api-server/email"
	kodaapihttp "github.com/kodahq-cloud/api-server/internal/apps/koda_api/http"
	kodaapihandler "github.com/kodahq-cloud/api-server/internal/apps/koda_api/http/handler"
	kodadbhttp "github.com/kodahq-cloud/api-server/internal/apps/koda_db/http"
	platformhttp "github.com/kodahq-cloud/api-server/internal/platform/http"
	platformhandler "github.com/kodahq-cloud/api-server/internal/platform/http/handler"
	customMiddleware "github.com/kodahq-cloud/api-server/internal/platform/http/middleware"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// NewRouter builds the REST router. Routes are grouped per module:
//
//   - platform: global services shared by every Koda product
//   - koda_api: Koda API product (workspaces, projects, ...)
//   - koda_db:  Koda DB product (scaffold)
//
// Each module is mounted under /v1/<module>/ and, for backward compatibility
// with already-released clients, platform and koda_api are also mounted at root.
func NewRouter(
	userHandler *platformhandler.UserHandler,
	authHandler *platformhandler.AuthHandler,
	workspaceHandler *kodaapihandler.WorkspaceHandler,
	projectHandler *kodaapihandler.ProjectHandler,
	invoiceHandler *platformhandler.InvoiceHandler,
	releaseHandler *platformhandler.ReleaseHandler,
	paymentHandler *platformhandler.PaymentHandler,
	adminHandler *platformhandler.AdminHandler,
	feedbackHandler *platformhandler.FeedbackHandler,
	voucherHandler *platformhandler.VoucherHandler,
	tokenMaker ports.TokenMaker,
) *chi.Mux {
	r := chi.NewRouter()

	r.Use(customMiddleware.EnableCORS)
	r.Use(customMiddleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(customMiddleware.ZerologMiddleware)

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"OK"}`))
	})

	r.Get("/assets/logo.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(emailassets.LogoPNG)
	})

	deps := platformhttp.Deps{
		UserHandler:     userHandler,
		AuthHandler:     authHandler,
		InvoiceHandler:  invoiceHandler,
		ReleaseHandler:  releaseHandler,
		PaymentHandler:  paymentHandler,
		AdminHandler:    adminHandler,
		FeedbackHandler: feedbackHandler,
		VoucherHandler:  voucherHandler,
		TokenMaker:      tokenMaker,
	}
	apiDeps := kodaapihttp.Deps{
		WorkspaceHandler: workspaceHandler,
		ProjectHandler:   projectHandler,
		TokenMaker:       tokenMaker,
	}
	dbDeps := kodadbhttp.Deps{
		TokenMaker: tokenMaker,
	}

	// Versioned, per-module prefixes.
	r.Route("/v1/platform", func(r chi.Router) { platformhttp.RegisterRoutes(r, deps) })
	r.Route("/v1/koda-api", func(r chi.Router) { kodaapihttp.RegisterRoutes(r, apiDeps) })
	r.Route("/v1/koda-db", func(r chi.Router) { kodadbhttp.RegisterRoutes(r, dbDeps) })

	// Legacy root aliases (kept until all clients migrate to /v1/*).
	platformhttp.RegisterRoutes(r, deps)
	kodaapihttp.RegisterRoutes(r, apiDeps)

	return r
}
