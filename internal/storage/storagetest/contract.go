// Package storagetest is a DB-agnostic contract suite. Every storage adapter
// (sqlite, postgres, mariadb, ...) must pass RunContract against a live DB.
// This is the "maximum integrity" guarantee across backends. Run with -race.
package storagetest

import (
	"context"
	"database/sql"
	"testing"

	"github.com/restful-otaku/j3/internal/storage"
)

// Factory opens a fresh migrated store for the adapter under test.
type Factory func(t *testing.T) storage.DB

func RunContract(t *testing.T, factory Factory) {
	t.Helper()
	ctx := context.Background()

	t.Run("MigrateAndPing", func(t *testing.T) {
		d := factory(t)
		if err := d.Migrate(ctx); err != nil {
			t.Fatalf("migrate: %v", err)
		}
		if err := d.Ping(ctx); err != nil {
			t.Fatalf("ping: %v", err)
		}
		if d.Driver() == "" {
			t.Fatal("empty driver")
		}
	})

	t.Run("CRUDAndRoundTrip", func(t *testing.T) {
		d := factory(t)
		mustMigrate(t, d, ctx)
		// use an adapter-neutral scratch table
		if _, err := d.Exec(ctx, `CREATE TABLE IF NOT EXISTS storage_contract_kv (k TEXT PRIMARY KEY, v TEXT NOT NULL)`); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Exec(ctx, `INSERT INTO storage_contract_kv (k, v) VALUES (?, ?)`, "a", "1"); err != nil {
			t.Fatal(err)
		}
		var v string
		if err := d.QueryRow(ctx, `SELECT v FROM storage_contract_kv WHERE k = ?`, "a").Scan(&v); err != nil {
			t.Fatal(err)
		}
		if v != "1" {
			t.Fatalf("got %q", v)
		}
		// not found
		err := d.QueryRow(ctx, `SELECT v FROM storage_contract_kv WHERE k = ?`, "zz").Scan(&v)
		if err != sql.ErrNoRows {
			t.Fatalf("want ErrNoRows, got %v", err)
		}
		// rows
		rows, err := d.Query(ctx, `SELECT k, v FROM storage_contract_kv ORDER BY k`)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for rows.Next() {
			n++
			var k, val string
			_ = rows.Scan(&k, &val)
		}
		_ = rows.Close()
		if rows.Err() != nil {
			t.Fatal(rows.Err())
		}
		if n != 1 {
			t.Fatalf("want 1 row, got %d", n)
		}
		// update + rows affected
		res, err := d.Exec(ctx, `UPDATE storage_contract_kv SET v = ? WHERE k = ?`, "2", "a")
		if err != nil {
			t.Fatal(err)
		}
		if aff, _ := res.RowsAffected(); aff != 1 {
			t.Fatalf("rows affected %d", aff)
		}
	})

	t.Run("TransactionCommitAndRollback", func(t *testing.T) {
		d := factory(t)
		mustMigrate(t, d, ctx)
		_, _ = d.Exec(ctx, `CREATE TABLE IF NOT EXISTS storage_contract_tx (k TEXT PRIMARY KEY)`)
		// rollback on error
		errBoom := &testError{"boom"}
		err := d.Tx(ctx, func(tx storage.Tx) error {
			if _, err := tx.Exec(ctx, `INSERT INTO storage_contract_tx (k) VALUES ('x')`); err != nil {
				return err
			}
			return errBoom
		})
		if err != errBoom {
			t.Fatalf("want propagated err, got %v", err)
		}
		var n int
		_ = d.QueryRow(ctx, `SELECT COUNT(*) FROM storage_contract_tx`).Scan(&n)
		if n != 0 {
			t.Fatalf("rollback failed, count=%d", n)
		}
		// commit on nil
		if err := d.Tx(ctx, func(tx storage.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO storage_contract_tx (k) VALUES ('x')`)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		_ = d.QueryRow(ctx, `SELECT COUNT(*) FROM storage_contract_tx`).Scan(&n)
		if n != 1 {
			t.Fatalf("commit failed, count=%d", n)
		}
	})
}

type testError struct{ s string }

func (e *testError) Error() string { return e.s }

func mustMigrate(t *testing.T, d storage.DB, ctx context.Context) {
	t.Helper()
	if err := d.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
}
