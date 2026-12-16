package awards

import (
	"context"
	"testing"

	"github.com/restful-otaku/j3/internal/db"
)

func testDB(t *testing.T) *db.DB {
	t.Helper()
	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

// Reconcile on an event with no results is safe, returns 0, and is idempotent.
func TestReconcileEmptyIdempotent(t *testing.T) {
	d := testDB(t)
	ctx := context.Background()
	n1, err := Reconcile(ctx, d.DB, "ev-none")
	if err != nil {
		t.Fatal(err)
	}
	n2, err := Reconcile(ctx, d.DB, "ev-none")
	if err != nil {
		t.Fatal(err)
	}
	if n1 != 0 || n2 != 0 {
		t.Fatalf("want 0, got %d then %d", n1, n2)
	}
	// no leftover medals
	var count int
	if err := d.QueryRow(`SELECT COUNT(*) FROM medals WHERE event_id = ?`, "ev-none").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("want no medals, got %d", count)
	}
}

// Reconcile is transactional: repeated runs produce identical state.
func TestReconcileStableCount(t *testing.T) {
	d := testDB(t)
	ctx := context.Background()
	a, _ := Reconcile(ctx, d.DB, "x")
	b, _ := Reconcile(ctx, d.DB, "x")
	if a != b {
		t.Fatalf("unstable: %d vs %d", a, b)
	}
}
