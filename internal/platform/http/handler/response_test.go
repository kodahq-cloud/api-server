package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kodahq-cloud/api-server/internal/platform/http/handler"
)

func TestResponseJSON(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()

	handler.ResponseOK(rec, req, "success", map[string]string{"foo": "bar"})

	if rec.Code != http.StatusOK {
		t.Errorf("expected status code 200, got %d", rec.Code)
	}

	var resp handler.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	if resp.Msg != "success" {
		t.Errorf("expected msg 'success', got '%s'", resp.Msg)
	}
}
