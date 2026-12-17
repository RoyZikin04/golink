package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// SQLiteStore implements Store backed by SQLite via modernc.org/sqlite.
type SQLiteStore struct {
	db *sql.DB
}

// NewSQLiteStore opens a SQLite database at dsn, applies pragmas, and ensures the schema exists.
func NewSQLiteStore(dsn string) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	// Keep a single open connection so :memory: shares state across queries and file DBs avoid SQLITE_BUSY.
	db.SetMaxOpenConns(1)

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	if dsn != ":memory:" {
		if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000;`); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("configure sqlite pragmas: %w", err)
		}
	}

	const schema = `
	CREATE TABLE IF NOT EXISTS urls (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		code TEXT NOT NULL UNIQUE,
		original_url TEXT NOT NULL,
		clicks INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL
	);`
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("create schema: %w", err)
	}

	return &SQLiteStore{db: db}, nil
}

// Create inserts a new short URL record.
func (s *SQLiteStore) Create(ctx context.Context, code, originalURL string) (*URLRecord, error) {
	now := time.Now().UTC().Truncate(time.Second)
	createdAtStr := now.Format(time.RFC3339)

	res, err := s.db.ExecContext(
		ctx,
		`INSERT INTO urls (code, original_url, clicks, created_at) VALUES (?, ?, 0, ?)`,
		code,
		originalURL,
		createdAtStr,
	)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return nil, ErrCodeExists
		}
		return nil, fmt.Errorf("insert url: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("read insert id: %w", err)
	}

	return &URLRecord{
		ID:          id,
		Code:        code,
		OriginalURL: originalURL,
		Clicks:      0,
		CreatedAt:   now,
	}, nil
}

// GetByCode retrieves a URLRecord without modifying its click count.
func (s *SQLiteStore) GetByCode(ctx context.Context, code string) (*URLRecord, error) {
	row := s.db.QueryRowContext(
		ctx,
		`SELECT id, code, original_url, clicks, created_at FROM urls WHERE code = ?`,
		code,
	)
	return scanURLRecord(row)
}

// ResolveAndIncrement atomically increments clicks and returns the updated URLRecord.
func (s *SQLiteStore) ResolveAndIncrement(ctx context.Context, code string) (*URLRecord, error) {
	row := s.db.QueryRowContext(
		ctx,
		`UPDATE urls SET clicks = clicks + 1 WHERE code = ? RETURNING id, code, original_url, clicks, created_at`,
		code,
	)
	return scanURLRecord(row)
}

// List returns up to limit URLRecords ordered from newest to oldest.
func (s *SQLiteStore) List(ctx context.Context, limit int) ([]URLRecord, error) {
	if limit <= 0 {
		limit = 50
	}

	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, code, original_url, clicks, created_at FROM urls ORDER BY id DESC LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("list urls: %w", err)
	}
	defer rows.Close()

	records := []URLRecord{}
	for rows.Next() {
		rec, err := scanURLRecord(rows)
		if err != nil {
			return nil, err
		}
		records = append(records, *rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate urls: %w", err)
	}

	return records, nil
}

// Delete removes the URLRecord matching code, returning ErrNotFound if none existed.
func (s *SQLiteStore) Delete(ctx context.Context, code string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM urls WHERE code = ?`, code)
	if err != nil {
		return fmt.Errorf("delete url: %w", err)
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check deleted rows: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// Close closes the underlying database connection pool.
func (s *SQLiteStore) Close() error {
	return s.db.Close()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanURLRecord(scanner rowScanner) (*URLRecord, error) {
	var rec URLRecord
	var createdAtStr string

	err := scanner.Scan(&rec.ID, &rec.Code, &rec.OriginalURL, &rec.Clicks, &createdAtStr)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("scan url record: %w", err)
	}

	parsedTime, err := time.Parse(time.RFC3339, createdAtStr)
	if err != nil {
		return nil, fmt.Errorf("parse created_at %q: %w", createdAtStr, err)
	}
	rec.CreatedAt = parsedTime.UTC()

	return &rec, nil
}
