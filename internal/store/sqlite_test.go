package store

import (
	"context"
	"errors"
	"testing"
)

func newTestStore(t *testing.T) *SQLiteStore {
	t.Helper()
	st, err := NewSQLiteStore(":memory:")
	if err != nil {
		t.Fatalf("NewSQLiteStore(:memory:) failed: %v", err)
	}
	t.Cleanup(func() {
		if err := st.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	return st
}

func TestSQLiteStoreCRUDAndClicks(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)

	rec, err := st.Create(ctx, "golang", "https://go.dev")
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if rec.Code != "golang" || rec.OriginalURL != "https://go.dev" || rec.Clicks != 0 {
		t.Fatalf("unexpected created record: %+v", rec)
	}

	if _, err := st.Create(ctx, "golang", "https://example.com"); !errors.Is(err, ErrCodeExists) {
		t.Fatalf("expected ErrCodeExists on duplicate code, got %v", err)
	}

	got, err := st.GetByCode(ctx, "golang")
	if err != nil {
		t.Fatalf("GetByCode failed: %v", err)
	}
	if got.Clicks != 0 {
		t.Fatalf("expected 0 clicks after GetByCode, got %d", got.Clicks)
	}

	resolved1, err := st.ResolveAndIncrement(ctx, "golang")
	if err != nil {
		t.Fatalf("ResolveAndIncrement #1 failed: %v", err)
	}
	if resolved1.Clicks != 1 {
		t.Fatalf("expected 1 click after first resolve, got %d", resolved1.Clicks)
	}

	resolved2, err := st.ResolveAndIncrement(ctx, "golang")
	if err != nil {
		t.Fatalf("ResolveAndIncrement #2 failed: %v", err)
	}
	if resolved2.Clicks != 2 {
		t.Fatalf("expected 2 clicks after second resolve, got %d", resolved2.Clicks)
	}

	if _, err := st.Create(ctx, "second", "https://pkg.go.dev"); err != nil {
		t.Fatalf("Create second failed: %v", err)
	}

	items, err := st.List(ctx, 10)
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
	if items[0].Code != "second" || items[1].Code != "golang" {
		t.Fatalf("expected newest-first order [second, golang], got [%s, %s]", items[0].Code, items[1].Code)
	}

	if err := st.Delete(ctx, "golang"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if err := st.Delete(ctx, "golang"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound on second delete, got %v", err)
	}
	if _, err := st.GetByCode(ctx, "golang"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
	if _, err := st.ResolveAndIncrement(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound on missing resolve, got %v", err)
	}
}
