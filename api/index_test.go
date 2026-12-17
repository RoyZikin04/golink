package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerMissingDatabaseURL(t *testing.T) {
	routerMu.Lock()
	router = nil
	routerMu.Unlock()

	t.Setenv("DATABASE_URL", "")

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	Handler(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500, body=%s", rec.Code, rec.Body.String())
	}

	var payload map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode JSON error response: %v", err)
	}
	if !strings.Contains(payload["error"], "DATABASE_URL") {
		t.Fatalf("error message = %q, expected mention of DATABASE_URL", payload["error"])
	}
}
