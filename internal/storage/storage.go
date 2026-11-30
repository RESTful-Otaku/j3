// Package storage is the persistence PORT for J3. Transport (internal/api)
// depends on these narrow interfaces, not on *sql.DB or dialect-specific SQL.
//
// Status (see docs/ARCHITECTURE_AND_DEPLOYMENT_PLAN.md, Phase B):
//   - The verified default adapter is internal/storage/sqlite wrapping the
//     existing pure-Go SQLite store (internal/db), preserving all current
//     behaviour, migrations, determinism and tests.
//   - `internal/api` is being incrementally moved off raw `s.Store.*` + inline
//     SQL onto these ports; SQLite remains the source of truth throughout.
//   - A Postgres/Cockroach adapter (Phase C) implements the SAME interfaces
//     with a per-dialect translation layer; the `storagetest` contract suite
//     runs identically against every adapter.
package storage

import "context"

// Queryer is the read surface. Implemented by DB and Tx.
type Queryer interface {
	Query(ctx context.Context, query string, args ...any) (Rows, error)
	QueryRow(ctx context.Context, query string, args ...any) Row
}

// Execer is the write surface. Implemented by DB and Tx.
type Execer interface {
	Exec(ctx context.Context, query string, args ...any) (Result, error)
}

// DB is a connected store.
type DB interface {
	Queryer
	Execer
	// Tx runs fn inside a transaction; rollback on error, commit on nil.
	Tx(ctx context.Context, fn func(Tx) error) error
	// Migrate applies embedded forward-only migrations transactionally.
	Migrate(ctx context.Context) error
	// Ping verifies liveness (readiness probe).
	Ping(ctx context.Context) error
	// Close releases resources.
	Close() error
	// Driver returns the adapter name ("sqlite", "postgres", ...).
	Driver() string
}

// Tx is an in-flight transaction.
type Tx interface {
	Queryer
	Execer
}

// Rows is a forward-only result set. Close it.
type Rows interface {
	Next() bool
	Scan(dest ...any) error
	Close() error
	Err() error
}

// Row is a single result. Scan returns sql.ErrNoRows-style "not found" when empty.
type Row interface {
	Scan(dest ...any) error
}

// Result is the outcome of an Exec.
type Result interface {
	LastInsertId() (int64, error)
	RowsAffected() (int64, error)
}

