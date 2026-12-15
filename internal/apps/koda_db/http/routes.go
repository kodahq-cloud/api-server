package http

import (
	"net/http"

	customMiddleware "github.com/kodahq-cloud/api-server/internal/platform/http/middleware"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

	"github.com/go-chi/chi/v5"
)

// Deps are the dependencies of the Koda DB product module.
// Auth, billing, invoices, and vouchers live in platform; add Koda DB
// handlers (connections, saved queries, etc.) here when ready.
type Deps struct {
	TokenMaker       ports.TokenMaker
	SessionValidator ports.SessionValidator
}

// RegisterRoutes mounts the Koda DB product routes on r (/v1/koda-db).
func RegisterRoutes(r chi.Router, d Deps) {
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"module":"koda-db","status":"OK"}`))
	})

	// Protected Koda DB endpoints requiring a global platform PASETO token.
	r.Group(func(r chi.Router) {
		r.Use(customMiddleware.AuthMiddleware(d.TokenMaker, d.SessionValidator))
		// Mount Koda DB product endpoints here.
	})
}
