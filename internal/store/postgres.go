package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const pgUniqueViolationCode = "23505"

// PostgresStore implements Store backed by PostgreSQL (e.g., Supabase) via pgxpool.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore connects to PostgreSQL using databaseURL, configures serverless-safe pool limits,
// and ensures the urls table exists.
func NewPostgresStore(ctx context.Context, databaseURL string) (*PostgresStore, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse postgres config: %w", err)
	}

	// Disable prepared statement caching so Supabase Transaction Pooler (port 6543) works reliably.
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	cfg.MaxConns = 4
	cfg.MinConns = 0
	cfg.MaxConnIdleTime = 2 * time.Minute
	cfg.MaxConnLifetime = 30 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open postgres pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	const schema = `
	CREATE TABLE IF NOT EXISTS urls (
		id BIGSERIAL PRIMARY KEY,
		code TEXT NOT NULL UNIQUE,
		original_url TEXT NOT NULL,
		clicks BIGINT NOT NULL DEFAULT 0,
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);`
	if _, err := pool.Exec(ctx, schema); err != nil {
		pool.Close()
		return nil, fmt.Errorf("create postgres schema: %w", err)
	}

	return &PostgresStore{pool: pool}, nil
}

// Create inserts a new short URL record.
func (s *PostgresStore) Create(ctx context.Context, code, originalURL string) (*URLRecord, error) {
	now := time.Now().UTC().Truncate(time.Second)

	row := s.pool.QueryRow(
		ctx,
		`INSERT INTO urls (code, original_url, clicks, created_at)
		 VALUES ($1, $2, 0, $3)
		 RETURNING id, code, original_url, clicks, created_at`,
		code,
		originalURL,
		now,
	)

	rec, err := scanPostgresRow(row)
	if err != nil {
		mapped := mapPostgresError(err)
		if errors.Is(mapped, ErrCodeExists) {
			return nil, ErrCodeExists
		}
		return nil, fmt.Errorf("insert postgres url: %w", mapped)
	}
	return rec, nil
}

// GetByCode retrieves a URLRecord without modifying its click count.
func (s *PostgresStore) GetByCode(ctx context.Context, code string) (*URLRecord, error) {
	row := s.pool.QueryRow(
		ctx,
		`SELECT id, code, original_url, clicks, created_at FROM urls WHERE code = $1`,
		code,
	)

	rec, err := scanPostgresRow(row)
	if err != nil {
		mapped := mapPostgresError(err)
		if errors.Is(mapped, ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get postgres url: %w", mapped)
	}
	return rec, nil
}

// ResolveAndIncrement atomically increments clicks and returns the updated URLRecord.
func (s *PostgresStore) ResolveAndIncrement(ctx context.Context, code string) (*URLRecord, error) {
	row := s.pool.QueryRow(
		ctx,
		`UPDATE urls
		 SET clicks = clicks + 1
		 WHERE code = $1
		 RETURNING id, code, original_url, clicks, created_at`,
		code,
	)

	rec, err := scanPostgresRow(row)
	if err != nil {
		mapped := mapPostgresError(err)
		if errors.Is(mapped, ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("resolve postgres url: %w", mapped)
	}
	return rec, nil
}

// List returns up to limit URLRecords ordered from newest to oldest.
func (s *PostgresStore) List(ctx context.Context, limit int) ([]URLRecord, error) {
	if limit <= 0 {
		limit = 50
	}

	rows, err := s.pool.Query(
		ctx,
		`SELECT id, code, original_url, clicks, created_at FROM urls ORDER BY id DESC LIMIT $1`,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("list postgres urls: %w", err)
	}
	defer rows.Close()

	records := []URLRecord{}
	for rows.Next() {
		rec, err := scanPostgresRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan postgres url row: %w", err)
		}
		records = append(records, *rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate postgres urls: %w", err)
	}

	return records, nil
}

// Delete removes the URLRecord matching code, returning ErrNotFound if none existed.
func (s *PostgresStore) Delete(ctx context.Context, code string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM urls WHERE code = $1`, code)
	if err != nil {
		return fmt.Errorf("delete postgres url: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Close closes the underlying connection pool.
func (s *PostgresStore) Close() error {
	s.pool.Close()
	return nil
}

func scanPostgresRow(row pgx.Row) (*URLRecord, error) {
	var rec URLRecord
	if err := row.Scan(&rec.ID, &rec.Code, &rec.OriginalURL, &rec.Clicks, &rec.CreatedAt); err != nil {
		return nil, err
	}
	rec.CreatedAt = rec.CreatedAt.UTC()
	return &rec, nil
}

func mapPostgresError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolationCode {
		return ErrCodeExists
	}
	return err
}
