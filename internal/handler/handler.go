package handler

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"urlshortener/internal/shortener"
	"urlshortener/internal/store"
)

//go:embed web/*
var webAssets embed.FS

const (
	defaultCodeLength = 6
	maxGenerateTries  = 5
	maxBodyBytes      = 1 << 20 // 1 MiB
)

// Handler exposes HTTP endpoints for the URL shortener API.
type Handler struct {
	store   store.Store
	baseURL string
	logger  *slog.Logger
}

type shortenRequest struct {
	URL        string `json:"url"`
	CustomCode string `json:"custom_code"`
}

type urlResponse struct {
	Code        string    `json:"code"`
	ShortURL    string    `json:"short_url"`
	OriginalURL string    `json:"original_url"`
	Clicks      int64     `json:"clicks"`
	CreatedAt   time.Time `json:"created_at"`
}

// New creates a Handler with the given store, base URL, and logger.
func New(s store.Store, baseURL string, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{
		store:   s,
		baseURL: strings.TrimRight(baseURL, "/"),
		logger:  logger,
	}
}

// Routes builds the HTTP router and wraps it with request logging.
func (h *Handler) Routes() http.Handler {
	webSub, err := fs.Sub(webAssets, "web")
	if err != nil {
		panic("embed web assets: " + err.Error())
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", h.handleIndex(webSub))
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(webSub)))
	mux.HandleFunc("GET /api", h.handleAPIInfo)
	mux.HandleFunc("GET /health", h.handleHealth)
	mux.HandleFunc("POST /api/shorten", h.handleShorten)
	mux.HandleFunc("GET /api/urls", h.handleList)
	mux.HandleFunc("GET /api/stats/{code}", h.handleStats)
	mux.HandleFunc("DELETE /api/urls/{code}", h.handleDelete)
	mux.HandleFunc("GET /{code}", h.handleRedirect)
	return h.loggingMiddleware(mux)
}

func (h *Handler) handleIndex(webSub fs.FS) http.HandlerFunc {
	indexBytes, err := fs.ReadFile(webSub, "index.html")
	if err != nil {
		panic("read embedded index.html: " + err.Error())
	}

	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(indexBytes)
	}
}

func (h *Handler) handleAPIInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service": "urlshortener",
		"endpoints": []string{
			"GET /health",
			"POST /api/shorten",
			"GET /api/urls",
			"GET /api/stats/{code}",
			"DELETE /api/urls/{code}",
			"GET /{code}",
		},
	})
}

func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) handleShorten(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	defer r.Body.Close()

	var req shortenRequest
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}

	validURL, err := shortener.ValidateURL(req.URL)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	var rec *store.URLRecord
	if req.CustomCode != "" {
		if err := shortener.ValidateCustomCode(req.CustomCode); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		rec, err = h.store.Create(r.Context(), req.CustomCode, validURL)
		if err != nil {
			if errors.Is(err, store.ErrCodeExists) {
				writeError(w, http.StatusConflict, store.ErrCodeExists.Error())
				return
			}
			h.logger.Error("create custom short url failed", "error", err)
			writeError(w, http.StatusInternalServerError, "failed to create short url")
			return
		}
	} else {
		rec, err = h.createWithGeneratedCode(r, validURL)
		if err != nil {
			h.logger.Error("create generated short url failed", "error", err)
			writeError(w, http.StatusInternalServerError, "failed to generate unique short code")
			return
		}
	}

	writeJSON(w, http.StatusCreated, h.toURLResponse(r, rec))
}

func (h *Handler) createWithGeneratedCode(r *http.Request, validURL string) (*store.URLRecord, error) {
	for range maxGenerateTries {
		code, err := shortener.GenerateCode(defaultCodeLength)
		if err != nil {
			return nil, err
		}
		rec, err := h.store.Create(r.Context(), code, validURL)
		if err == nil {
			return rec, nil
		}
		if !errors.Is(err, store.ErrCodeExists) {
			return nil, err
		}
	}
	return nil, store.ErrCodeExists
}

func (h *Handler) handleList(w http.ResponseWriter, r *http.Request) {
	records, err := h.store.List(r.Context(), 50)
	if err != nil {
		h.logger.Error("list urls failed", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to list urls")
		return
	}

	items := make([]urlResponse, 0, len(records))
	for i := range records {
		items = append(items, h.toURLResponse(r, &records[i]))
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"urls":  items,
		"count": len(items),
	})
}

func (h *Handler) handleStats(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	rec, err := h.store.GetByCode(r.Context(), code)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, store.ErrNotFound.Error())
			return
		}
		h.logger.Error("get stats failed", "code", code, "error", err)
		writeError(w, http.StatusInternalServerError, "failed to fetch url stats")
		return
	}

	writeJSON(w, http.StatusOK, h.toURLResponse(r, rec))
}

func (h *Handler) handleDelete(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	err := h.store.Delete(r.Context(), code)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, store.ErrNotFound.Error())
			return
		}
		h.logger.Error("delete url failed", "code", code, "error", err)
		writeError(w, http.StatusInternalServerError, "failed to delete short url")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleRedirect(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	rec, err := h.store.ResolveAndIncrement(r.Context(), code)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, store.ErrNotFound.Error())
			return
		}
		h.logger.Error("resolve url failed", "code", code, "error", err)
		writeError(w, http.StatusInternalServerError, "failed to resolve short url")
		return
	}

	http.Redirect(w, r, rec.OriginalURL, http.StatusFound)
}

func (h *Handler) toURLResponse(r *http.Request, rec *store.URLRecord) urlResponse {
	return urlResponse{
		Code:        rec.Code,
		ShortURL:    h.resolveBaseURL(r) + "/" + rec.Code,
		OriginalURL: rec.OriginalURL,
		Clicks:      rec.Clicks,
		CreatedAt:   rec.CreatedAt,
	}
}

func (h *Handler) resolveBaseURL(r *http.Request) string {
	if h.baseURL != "" {
		return h.baseURL
	}
	if r == nil {
		return ""
	}

	scheme := firstHeaderValue(r.Header.Get("X-Forwarded-Proto"))
	if scheme == "" {
		if r.TLS != nil {
			scheme = "https"
		} else {
			scheme = "http"
		}
	}

	host := firstHeaderValue(r.Header.Get("X-Forwarded-Host"))
	if host == "" {
		host = strings.TrimSpace(r.Host)
	}
	if host == "" {
		return ""
	}

	return scheme + "://" + host
}

func firstHeaderValue(val string) string {
	if val == "" {
		return ""
	}
	first, _, _ := strings.Cut(val, ",")
	return strings.TrimSpace(first)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

func (h *Handler) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{
			ResponseWriter: w,
			status:         http.StatusOK,
		}
		next.ServeHTTP(rec, r)
		h.logger.Info("http request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration", time.Since(start).String(),
		)
	})
}
