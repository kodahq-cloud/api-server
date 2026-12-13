package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	customMiddleware "github.com/kodahq-cloud/api-server/internal/platform/http/middleware"

	"github.com/go-chi/chi/v5/middleware"
)

func TestRequestIDMiddleware_GeneratesNewUUIDv7(t *testing.T) {
	handler := customMiddleware.RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := middleware.GetReqID(r.Context())
		if reqID == "" {
			t.Error("expected request ID in context, got empty")
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	respHeaderID := rec.Header().Get("X-Request-ID")
	if respHeaderID == "" {
		t.Error("expected X-Request-ID header in response, got empty")
	}
}

func TestRequestIDMiddleware_PreservesExistingHeader(t *testing.T) {
	existingID := "existing-custom-id-123"

	handler := customMiddleware.RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := middleware.GetReqID(r.Context())
		if reqID != existingID {
			t.Errorf("expected request ID '%s', got '%s'", existingID, reqID)
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("X-Request-ID", existingID)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Header().Get("X-Request-ID") != existingID {
		t.Errorf("expected X-Request-ID header '%s', got '%s'", existingID, rec.Header().Get("X-Request-ID"))
	}
}
