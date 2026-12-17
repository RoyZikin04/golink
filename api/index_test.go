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

func TestRestoreRequestPath(t *testing.T) {
	tests := []struct {
		name      string
		target    string
		wantPath  string
		wantQuery string
	}{
		{name: "root from __path", target: "/api/index?__path=/", wantPath: "/", wantQuery: ""},
		{name: "double slash health", target: "/api/index?__path=//health", wantPath: "/health", wantQuery: ""},
		{name: "static css", target: "/api/index?__path=/static/styles.css", wantPath: "/static/styles.css", wantQuery: ""},
		{name: "api shorten", target: "/api/index?__path=/api/shorten", wantPath: "/api/shorten", wantQuery: ""},
		{name: "preserves other query params", target: "/api/index?__path=/api/urls&limit=10", wantPath: "/api/urls", wantQuery: "limit=10"},
		{name: "short code redirect", target: "/api/index?__path=/golang", wantPath: "/golang", wantQuery: ""},
		{name: "direct /api/index without __path", target: "/api/index", wantPath: "/", wantQuery: ""},
		{name: "direct path without rewrite", target: "/health", wantPath: "/health", wantQuery: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			restoreRequestPath(req)

			if req.URL.Path != tc.wantPath {
				t.Fatalf("Path = %q, want %q", req.URL.Path, tc.wantPath)
			}
			if req.URL.RawQuery != tc.wantQuery {
				t.Fatalf("RawQuery = %q, want %q", req.URL.RawQuery, tc.wantQuery)
			}
		})
	}
}
