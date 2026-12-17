package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"urlshortener/internal/handler"
	"urlshortener/internal/store"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	port := envOrDefault("PORT", "8080")
	dbPath := envOrDefault("DB_PATH", "shortener.db")
	databaseURL := os.Getenv("DATABASE_URL")
	baseURL := envOrDefault("BASE_URL", "http://localhost:"+port)

	var (
		st      store.Store
		storage string
		err     error
	)
	if databaseURL != "" {
		initCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		st, err = store.NewPostgresStore(initCtx, databaseURL)
		cancel()
		storage = "postgres"
	} else {
		st, err = store.NewSQLiteStore(dbPath)
		storage = "sqlite"
	}
	if err != nil {
		logger.Error("failed to initialize store", "storage", storage, "error", err)
		os.Exit(1)
	}
	defer func() {
		if err := st.Close(); err != nil {
			logger.Error("failed to close store", "error", err)
		}
	}()

	h := handler.New(st, baseURL, logger)
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           h.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("starting url shortener server", "addr", srv.Addr, "base_url", baseURL, "storage", storage)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down server")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}
	logger.Info("server stopped cleanly")
}

func envOrDefault(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
