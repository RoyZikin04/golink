package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestMapPostgresError(t *testing.T) {
	if got := mapPostgresError(nil); got != nil {
		t.Fatalf("mapPostgresError(nil) = %v, want nil", got)
	}
	if got := mapPostgresError(pgx.ErrNoRows); !errors.Is(got, ErrNotFound) {
		t.Fatalf("mapPostgresError(pgx.ErrNoRows) = %v, want ErrNotFound", got)
	}
	uniqueErr := &pgconn.PgError{Code: pgUniqueViolationCode}
	if got := mapPostgresError(uniqueErr); !errors.Is(got, ErrCodeExists) {
		t.Fatalf("mapPostgresError(23505) = %v, want ErrCodeExists", got)
	}
	otherErr := errors.New("connection refused")
	if got := mapPostgresError(otherErr); !errors.Is(got, otherErr) {
		t.Fatalf("mapPostgresError(otherErr) = %v, want original error", got)
	}
}

func TestPostgresStoreIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run Postgres integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	st, err := NewPostgresStore(ctx, dsn)
	if err != nil {
		t.Fatalf("NewPostgresStore failed: %v", err)
	}
	defer st.Close()

	code := fmt.Sprintf("pgtest-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		_ = st.Delete(context.Background(), code)
	})

	rec, err := st.Create(ctx, code, "https://supabase.com")
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if rec.Code != code || rec.Clicks != 0 {
		t.Fatalf("unexpected created record: %+v", rec)
	}

	if _, err := st.Create(ctx, code, "https://example.com"); !errors.Is(err, ErrCodeExists) {
		t.Fatalf("expected ErrCodeExists, got %v", err)
	}

	got, err := st.GetByCode(ctx, code)
	if err != nil {
		t.Fatalf("GetByCode failed: %v", err)
	}
	if got.Clicks != 0 {
		t.Fatalf("expected 0 clicks, got %d", got.Clicks)
	}

	resolved, err := st.ResolveAndIncrement(ctx, code)
	if err != nil {
		t.Fatalf("ResolveAndIncrement failed: %v", err)
	}
	if resolved.Clicks != 1 {
		t.Fatalf("expected 1 click, got %d", resolved.Clicks)
	}

	items, err := st.List(ctx, 10)
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(items) == 0 {
		t.Fatal("expected at least 1 item from List")
	}

	if err := st.Delete(ctx, code); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if err := st.Delete(ctx, code); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound on second delete, got %v", err)
	}
}
