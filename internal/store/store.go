package store

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrNotFound is returned when a short code does not exist in storage.
	ErrNotFound = errors.New("short url not found")
	// ErrCodeExists is returned when attempting to create a duplicate short code.
	ErrCodeExists = errors.New("short code already exists")
)

// URLRecord represents a persisted shortened URL entry.
type URLRecord struct {
	ID          int64     `json:"id"`
	Code        string    `json:"code"`
	OriginalURL string    `json:"original_url"`
	Clicks      int64     `json:"clicks"`
	CreatedAt   time.Time `json:"created_at"`
}

// Store defines the persistence operations required by the URL shortener handlers.
type Store interface {
	Create(ctx context.Context, code, originalURL string) (*URLRecord, error)
	GetByCode(ctx context.Context, code string) (*URLRecord, error)
	ResolveAndIncrement(ctx context.Context, code string) (*URLRecord, error)
	List(ctx context.Context, limit int) ([]URLRecord, error)
	Delete(ctx context.Context, code string) error
	Close() error
}
