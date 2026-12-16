// Package sqlite implements internal/storage.DB over the existing pure-Go
// SQLite store (internal/db). This is the verified default adapter.
package sqlite

import (
	"context"
	"database/sql"

	j3db "github.com/restful-otaku/j3/internal/db"
	"github.com/restful-otaku/j3/internal/storage"
)

type Store struct{ db *j3db.DB }

func Open(dsn string) (*Store, error) {
	d, err := j3db.Open(dsn)
	if err != nil {
		return nil, err
	}
	return &Store{db: d}, nil
}

// Wrap adapts an already-open *j3db.DB (used to incrementally expose the
// existing store through the storage.DB port without opening a second handle).
func Wrap(d *j3db.DB) *Store { return &Store{db: d} }

func (s *Store) Driver() string                 { return "sqlite" }
func (s *Store) Close() error                   { return s.db.Close() }
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

func (s *Store) Migrate(ctx context.Context) error { return s.db.Migrate() }

func (s *Store) Exec(ctx context.Context, q string, args ...any) (storage.Result, error) {
	r, err := s.db.ExecContext(ctx, q, args...)
	return result{r}, err
}

func (s *Store) Query(ctx context.Context, q string, args ...any) (storage.Rows, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return rowsWrap{rows}, nil
}

func (s *Store) QueryRow(ctx context.Context, q string, args ...any) storage.Row {
	return rowWrap{s.db.QueryRowContext(ctx, q, args...)}
}

func (s *Store) Tx(ctx context.Context, fn func(storage.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(txWrap{tx}); err != nil {
		return err
	}
	return tx.Commit()
}

type result struct{ r sql.Result }

func (r result) LastInsertId() (int64, error) { return r.r.LastInsertId() }
func (r result) RowsAffected() (int64, error) { return r.r.RowsAffected() }

type rowsWrap struct{ r *sql.Rows }

func (w rowsWrap) Next() bool          { return w.r.Next() }
func (w rowsWrap) Scan(d ...any) error { return w.r.Scan(d...) }
func (w rowsWrap) Close() error        { return w.r.Close() }
func (w rowsWrap) Err() error          { return w.r.Err() }

type rowWrap struct{ r *sql.Row }

func (w rowWrap) Scan(d ...any) error { return w.r.Scan(d...) }

type txWrap struct{ tx *sql.Tx }

func (t txWrap) Exec(ctx context.Context, q string, args ...any) (storage.Result, error) {
	r, err := t.tx.ExecContext(ctx, q, args...)
	return result{r}, err
}
func (t txWrap) Query(ctx context.Context, q string, args ...any) (storage.Rows, error) {
	rows, err := t.tx.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return rowsWrap{rows}, nil
}
func (t txWrap) QueryRow(ctx context.Context, q string, args ...any) storage.Row {
	return rowWrap{t.tx.QueryRowContext(ctx, q, args...)}
}
