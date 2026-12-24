package http_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	httpAdapter "github.com/kodahq-cloud/api-server/internal/adapters/http"
	kodaapihandler "github.com/kodahq-cloud/api-server/internal/apps/koda_api/http/handler"
	platformhandler "github.com/kodahq-cloud/api-server/internal/platform/http/handler"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/security"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/validator"
)

// Platform, Koda API, and Koda DB routes must be reachable only under their /v1/<module> prefix.
func TestRouterModulePrefixes(t *testing.T) {
	val := validator.NewValidator()
	authH := platformhandler.NewAuthHandler(&dummyAuthService{}, val)
	userH := platformhandler.NewUserHandler(&dummyUserService{}, val)
	wsH := kodaapihandler.NewWorkspaceHandler(&dummyWorkspaceService{})
	projH := kodaapihandler.NewProjectHandler(&dummyProjectService{})
	tm, _ := security.NewPasetoMaker(&config.Config{TokenSymmetricKey: "12345678901234567890123456789012"})
	r := httpAdapter.NewRouter(userH, authH, wsH, projH, nil, nil, nil, nil, nil, nil, nil, nil, tm)

	// Protected routes: 401 (not 404) proves the route exists.
	for _, p := range []string{
		"/v1/platform/me",
		"/v1/koda-api/workspaces/pull",
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest("GET", p, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: expected 401, got %d", p, rec.Code)
		}
	}

	// Legacy root paths and cross-module paths must return 404.
	for _, p := range []string{
		"/me",
		"/workspaces/pull",
		"/v1/platform/workspaces/pull",
		"/v1/koda-api/me",
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest("GET", p, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: expected 404, got %d", p, rec.Code)
		}
	}

	// Koda DB and Koda Term module prefixes are mounted and isolated.
	for _, p := range []string{
		"/v1/koda-db/health",
		"/v1/koda-term/health",
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest("GET", p, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s: expected 200, got %d", p, rec.Code)
		}
	}
}
