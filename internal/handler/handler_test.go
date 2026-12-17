package handler

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"urlshortener/internal/store"
)

func setupTestRouter(t *testing.T) http.Handler {
	t.Helper()
	st, err := store.NewSQLiteStore(":memory:")
	if err != nil {
		t.Fatalf("NewSQLiteStore(:memory:) failed: %v", err)
	}
	t.Cleanup(func() {
		if err := st.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(st, "http://localhost:8080", logger).Routes()
}

func doRequest(t *testing.T, router http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var bodyReader io.Reader
	if body != "" {
		bodyReader = bytes.NewBufferString(body)
	}
	req := httptest.NewRequest(method, target, bodyReader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestHealthAndIndex(t *testing.T) {
	router := setupTestRouter(t)

	idx := doRequest(t, router, http.MethodGet, "/", "")
	if idx.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", idx.Code)
	}
	if ct := idx.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("GET / Content-Type = %q, want text/html...", ct)
	}
	idxBody := idx.Body.String()
	if !strings.Contains(idxBody, "<!DOCTYPE html>") || !strings.Contains(idxBody, "GoLink") {
		t.Fatalf("GET / body missing expected HTML markers")
	}

	css := doRequest(t, router, http.MethodGet, "/static/styles.css", "")
	if css.Code != http.StatusOK || strings.TrimSpace(css.Body.String()) == "" {
		t.Fatalf("GET /static/styles.css status = %d, len = %d", css.Code, css.Body.Len())
	}

	js := doRequest(t, router, http.MethodGet, "/static/app.js", "")
	if js.Code != http.StatusOK || strings.TrimSpace(js.Body.String()) == "" {
		t.Fatalf("GET /static/app.js status = %d, len = %d", js.Code, js.Body.Len())
	}

	apiInfo := doRequest(t, router, http.MethodGet, "/api", "")
	if apiInfo.Code != http.StatusOK {
		t.Fatalf("GET /api status = %d, want 200", apiInfo.Code)
	}
	var apiPayload map[string]any
	if err := json.Unmarshal(apiInfo.Body.Bytes(), &apiPayload); err != nil {
		t.Fatalf("decode /api JSON: %v", err)
	}
	if apiPayload["service"] != "urlshortener" {
		t.Fatalf("/api service = %v, want urlshortener", apiPayload["service"])
	}

	health := doRequest(t, router, http.MethodGet, "/health", "")
	if health.Code != http.StatusOK {
		t.Fatalf("GET /health status = %d, want 200", health.Code)
	}
	var payload map[string]string
	if err := json.Unmarshal(health.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode health JSON: %v", err)
	}
	if payload["status"] != "ok" {
		t.Fatalf("health status = %q, want ok", payload["status"])
	}
}

func TestShortenRedirectStatsListDeleteFlow(t *testing.T) {
	router := setupTestRouter(t)

	// 1. Auto-generated short code
	resAuto := doRequest(t, router, http.MethodPost, "/api/shorten", `{"url":"https://pkg.go.dev/net/http"}`)
	if resAuto.Code != http.StatusCreated {
		t.Fatalf("POST /api/shorten (auto) status = %d, want 201, body=%s", resAuto.Code, resAuto.Body.String())
	}
	var autoBody urlResponse
	if err := json.Unmarshal(resAuto.Body.Bytes(), &autoBody); err != nil {
		t.Fatalf("decode auto shorten response: %v", err)
	}
	if len(autoBody.Code) != 6 || !strings.HasSuffix(autoBody.ShortURL, "/"+autoBody.Code) {
		t.Fatalf("unexpected auto shorten payload: %+v", autoBody)
	}

	// 2. Custom short code
	resCustom := doRequest(t, router, http.MethodPost, "/api/shorten", `{"url":"https://go.dev","custom_code":"golang"}`)
	if resCustom.Code != http.StatusCreated {
		t.Fatalf("POST /api/shorten (custom) status = %d, want 201, body=%s", resCustom.Code, resCustom.Body.String())
	}

	// 3. Duplicate custom code -> 409 Conflict
	resDup := doRequest(t, router, http.MethodPost, "/api/shorten", `{"url":"https://go.dev","custom_code":"golang"}`)
	if resDup.Code != http.StatusConflict {
		t.Fatalf("duplicate custom_code status = %d, want 409", resDup.Code)
	}

	// 4. Redirect increments clicks -> 302
	resRedir := doRequest(t, router, http.MethodGet, "/golang", "")
	if resRedir.Code != http.StatusFound {
		t.Fatalf("GET /golang status = %d, want 302", resRedir.Code)
	}
	if loc := resRedir.Header().Get("Location"); loc != "https://go.dev" {
		t.Fatalf("Location header = %q, want https://go.dev", loc)
	}

	// 5. Stats reflects click count = 1
	resStats := doRequest(t, router, http.MethodGet, "/api/stats/golang", "")
	if resStats.Code != http.StatusOK {
		t.Fatalf("GET /api/stats/golang status = %d, want 200", resStats.Code)
	}
	var statsBody urlResponse
	if err := json.Unmarshal(resStats.Body.Bytes(), &statsBody); err != nil {
		t.Fatalf("decode stats response: %v", err)
	}
	if statsBody.Clicks != 1 {
		t.Fatalf("stats clicks = %d, want 1", statsBody.Clicks)
	}

	// 6. List returns both created URLs
	resList := doRequest(t, router, http.MethodGet, "/api/urls", "")
	if resList.Code != http.StatusOK {
		t.Fatalf("GET /api/urls status = %d, want 200", resList.Code)
	}
	var listBody struct {
		URLs  []urlResponse `json:"urls"`
		Count int           `json:"count"`
	}
	if err := json.Unmarshal(resList.Body.Bytes(), &listBody); err != nil {
		t.Fatalf("decode list response: %v", err)
	}
	if listBody.Count != 2 || len(listBody.URLs) != 2 {
		t.Fatalf("expected 2 listed URLs, got count=%d len=%d", listBody.Count, len(listBody.URLs))
	}

	// 7. Delete -> 204, then redirect -> 404, second delete -> 404
	resDel := doRequest(t, router, http.MethodDelete, "/api/urls/golang", "")
	if resDel.Code != http.StatusNoContent {
		t.Fatalf("DELETE /api/urls/golang status = %d, want 204", resDel.Code)
	}
	if resMissing := doRequest(t, router, http.MethodGet, "/golang", ""); resMissing.Code != http.StatusNotFound {
		t.Fatalf("GET /golang after delete status = %d, want 404", resMissing.Code)
	}
	if resDelAgain := doRequest(t, router, http.MethodDelete, "/api/urls/golang", ""); resDelAgain.Code != http.StatusNotFound {
		t.Fatalf("second DELETE /api/urls/golang status = %d, want 404", resDelAgain.Code)
	}
}

func TestShortenValidationErrors(t *testing.T) {
	router := setupTestRouter(t)

	cases := []struct {
		name string
		body string
	}{
		{name: "malformed json", body: `{"url":`},
		{name: "invalid url", body: `{"url":"ftp://example.com"}`},
		{name: "invalid custom code", body: `{"url":"https://go.dev","custom_code":"api"}`},
		{name: "short custom code", body: `{"url":"https://go.dev","custom_code":"ab"}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := doRequest(t, router, http.MethodPost, "/api/shorten", tc.body)
			if res.Code != http.StatusBadRequest {
				t.Fatalf("%s: status = %d, want 400, body=%s", tc.name, res.Code, res.Body.String())
			}
		})
	}

	if res := doRequest(t, router, http.MethodGet, "/doesnotexist", ""); res.Code != http.StatusNotFound {
		t.Fatalf("GET /doesnotexist status = %d, want 404", res.Code)
	}
}

func TestDynamicBaseURL(t *testing.T) {
	st, err := store.NewSQLiteStore(":memory:")
	if err != nil {
		t.Fatalf("NewSQLiteStore(:memory:) failed: %v", err)
	}
	t.Cleanup(func() {
		_ = st.Close()
	})

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := New(st, "", logger).Routes()

	req := httptest.NewRequest(http.MethodPost, "/api/shorten", bytes.NewBufferString(`{"url":"https://vercel.com","custom_code":"vercelflow"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("X-Forwarded-Host", "golink.vercel.app")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201, body=%s", rec.Code, rec.Body.String())
	}

	var resp urlResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.ShortURL != "https://golink.vercel.app/vercelflow" {
		t.Fatalf("ShortURL = %q, want %q", resp.ShortURL, "https://golink.vercel.app/vercelflow")
	}
}
