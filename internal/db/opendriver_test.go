package db

import "testing"

func TestOpenDriverSQLiteDefault(t *testing.T) {
	t.Setenv("J3_DB_DRIVER", "")
	d, err := OpenDriver("", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.Migrate(); err != nil {
		t.Fatal(err)
	}
}
func TestOpenDriverRejectsUnimplemented(t *testing.T) {
	for _, drv := range []string{"postgres", "mariadb", "mongodb", "redis", "supabase", "cockroachdb", "couchbase", "spacetimedb", "eventstoredb"} {
		if _, err := OpenDriver(drv, "x"); err == nil {
			t.Fatalf("driver %q should error", drv)
		}
	}
	if _, err := OpenDriver("nope", "x"); err == nil {
		t.Fatal("unknown driver should error")
	}
}
