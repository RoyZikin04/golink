package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"urlshortener/internal/handler"
	"urlshortener/internal/store"
)

var (
	routerMu sync.Mutex
	router   http.Handler
)

// Handler is the Vercel Go Serverless Function entrypoint.
func Handler(w http.ResponseWriter, r *http.Request) {
	restoreRequestPath(r)

	h, err := getOrInitRouter()
	if err != nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	h.ServeHTTP(w, r)
}

func restoreRequestPath(r *http.Request) {
	q := r.URL.Query()
	if origPath := q.Get("__path"); origPath != "" {
		q.Del("__path")
		r.URL.RawQuery = q.Encode()

		if !strings.HasPrefix(origPath, "/") {
			origPath = "/" + origPath
		}
		for strings.HasPrefix(origPath, "//") {
			origPath = origPath[1:]
		}
		r.URL.Path = origPath
		r.URL.RawPath = ""
		return
	}

	if r.URL.Path == "/api/index" {
		r.URL.Path = "/"
		r.URL.RawPath = ""
	}
}

func getOrInitRouter() (http.Handler, error) {
	routerMu.Lock()
	defer routerMu.Unlock()

	if router != nil {
		return router, nil
	}

	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return nil, errMissingDatabaseURL
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	st, err := store.NewPostgresStore(ctx, databaseURL)
	if err != nil {
		logger.Error("failed to initialize postgres store", "error", err)
		return nil, err
	}

	// Leaving BASE_URL empty lets handler.New detect the Vercel domain from request headers.
	router = handler.New(st, os.Getenv("BASE_URL"), logger).Routes()
	return router, nil
}

type configError string

func (e configError) Error() string { return string(e) }

const errMissingDatabaseURL = configError("DATABASE_URL environment variable is not set")
