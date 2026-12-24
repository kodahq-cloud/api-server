package http

import (
	"net/http"
	"time"

	emailassets "github.com/kodahq-cloud/api-server/email"
	kodaapihttp "github.com/kodahq-cloud/api-server/internal/apps/koda_api/http"
	kodaapihandler "github.com/kodahq-cloud/api-server/internal/apps/koda_api/http/handler"
	kodadbhttp "github.com/kodahq-cloud/api-server/internal/apps/koda_db/http"
	kodatermhttp "github.com/kodahq-cloud/api-server/internal/apps/koda_term/http"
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
//   - koda_api:  Koda API product (workspaces, projects, ...)
//   - koda_db:   Koda DB product (scaffold)
//   - koda_term: Koda Term product (scaffold)
//
// Each module is mounted exclusively under /v1/<module>/.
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
	blogHandler *platformhandler.BlogHandler,
	productHandler *platformhandler.ProductHandler,
	tokenMaker ports.TokenMaker,
	sessionValidators ...ports.SessionValidator,
) *chi.Mux {
	r := chi.NewRouter()

	var sessionValidator ports.SessionValidator
	if len(sessionValidators) > 0 {
		sessionValidator = sessionValidators[0]
	}

	r.Use(customMiddleware.EnableCORS)
	r.Use(customMiddleware.RequestID)
	r.Use(customMiddleware.TrustedRealIP)
	r.Use(middleware.Recoverer)
	r.Use(customMiddleware.ZerologMiddleware)
	r.Use(customMiddleware.RateLimitByPath(
		20,
		time.Minute,
		"/v1/platform/auth/",
		"/v1/platform/admin/login",
		"/v1/platform/admin/refresh",
	))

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
		FeedbackHandler:  feedbackHandler,
		VoucherHandler:   voucherHandler,
		BlogHandler:      blogHandler,
		ProductHandler:   productHandler,
		TokenMaker:       tokenMaker,
		SessionValidator: sessionValidator,
	}
	apiDeps := kodaapihttp.Deps{
		WorkspaceHandler: workspaceHandler,
		ProjectHandler:   projectHandler,
		TokenMaker:       tokenMaker,
		SessionValidator: sessionValidator,
	}
	dbDeps := kodadbhttp.Deps{
		TokenMaker:       tokenMaker,
		SessionValidator: sessionValidator,
	}
	termDeps := kodatermhttp.Deps{
		TokenMaker:       tokenMaker,
		SessionValidator: sessionValidator,
	}

	// Versioned, per-module prefixes.
	r.Route("/v1/platform", func(r chi.Router) { platformhttp.RegisterRoutes(r, deps) })
	r.Route("/v1/koda-api", func(r chi.Router) { kodaapihttp.RegisterRoutes(r, apiDeps) })
	r.Route("/v1/koda-db", func(r chi.Router) { kodadbhttp.RegisterRoutes(r, dbDeps) })
	r.Route("/v1/koda-term", func(r chi.Router) { kodatermhttp.RegisterRoutes(r, termDeps) })

	return r
}
