package http

import (
	"net/http"

	customMiddleware "github.com/kodahq-cloud/api-server/internal/platform/http/middleware"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

	"github.com/go-chi/chi/v5"
)

// Deps are the dependencies of the Koda Term product module.
// Auth, billing, invoices, and vouchers live in platform; add Koda Term
// HTTP handlers here when ready so the module stays self-contained.
type Deps struct {
	TokenMaker       ports.TokenMaker
	SessionValidator ports.SessionValidator
}

// RegisterRoutes mounts the Koda Term product routes on r (/v1/koda-term).
func RegisterRoutes(r chi.Router, d Deps) {
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"module":"koda-term","status":"OK"}`))
	})

	// Protected Koda Term endpoints requiring a global platform PASETO token.
	r.Group(func(r chi.Router) {
		r.Use(customMiddleware.AuthMiddleware(d.TokenMaker, d.SessionValidator))
		// Mount Koda Term product endpoints here.
	})
}
