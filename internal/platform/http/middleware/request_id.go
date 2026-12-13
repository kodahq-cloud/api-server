package middleware

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
)

// RequestIDHeader is the HTTP header key used for Request ID
var RequestIDHeader = "X-Request-ID"

// RequestID is a custom middleware that generates or propagates a UUID v7 Request ID
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		// 1. Get Request ID from incoming header if present, or generate UUID v7
		reqID := r.Header.Get(RequestIDHeader)
		if reqID == "" {
			if u, err := uuid.NewV7(); err == nil {
				reqID = u.String()
			} else {
				reqID = uuid.New().String()
			}
		}

		// 2. Set X-Request-ID on HTTP response header
		w.Header().Set(RequestIDHeader, reqID)

		// 3. Inject Request ID into context
		ctx = context.WithValue(ctx, middleware.RequestIDKey, reqID)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
