package seed_test

import (
	"testing"

	"github.com/restful-otaku/j3/internal/db"
	"github.com/restful-otaku/j3/internal/seed"
)

func count(t *testing.T, store *db.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := store.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("count %q: %v", query, err)
	}
	return n
}

func TestParseScale(t *testing.T) {
	for raw, want := range map[string]seed.Scale{
		"": seed.ScaleMedium, "medium": seed.ScaleMedium, "regional": seed.ScaleMedium,
		"small": seed.ScaleSmall, "local": seed.ScaleSmall,
		"LARGE": seed.ScaleLarge, "international": seed.ScaleLarge,
	} {
		got, err := seed.ParseScale(raw)
		if err != nil || got != want {
			t.Fatalf("ParseScale(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	if _, err := seed.ParseScale("gigantic"); err == nil {
		t.Fatal("unknown scale should fail")
	}
}

func TestEnsureScaleProfiles(t *testing.T) {
	fightersByScale := map[seed.Scale]int{}
	for _, scale := range []seed.Scale{seed.ScaleSmall, seed.ScaleMedium, seed.ScaleLarge} {
		store, err := db.Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		if err := seed.EnsureScale(store, scale); err != nil {
			t.Fatalf("%s: %v", scale, err)
		}
		// Idempotent: a second boot must not duplicate or fail.
		if err := seed.EnsureScale(store, scale); err != nil {
			t.Fatalf("%s second run: %v", scale, err)
		}
		fightersByScale[scale] = count(t, store, `SELECT COUNT(*) FROM fighters`)

		if n := count(t, store, `SELECT COUNT(*) FROM fights f LEFT JOIN mats m ON m.id = f.mat_id WHERE m.id IS NULL`); n != 0 {
			t.Fatalf("%s: %d fights reference a missing mat", scale, n)
		}
		if n := count(t, store, `SELECT COUNT(*) FROM entrants e LEFT JOIN categories c ON c.id = e.category_id WHERE c.id IS NULL`); n != 0 {
			t.Fatalf("%s: %d entrants reference a missing category", scale, n)
		}
		if n := count(t, store, `SELECT COUNT(*) FROM fighters WHERE avatar_path IS NULL OR avatar_path = ''`); n != 0 {
			t.Fatalf("%s: %d fighters without a portrait path", scale, n)
		}
		if n := count(t, store, `SELECT COUNT(*) FROM kit_requirements WHERE event_id = 'ev-demo'`); n == 0 {
			t.Fatalf("%s: event details kit is empty", scale)
		}
		if n := count(t, store, `SELECT COUNT(*) FROM event_info WHERE event_id = 'ev-demo'`); n != 1 {
			t.Fatalf("%s: event_info rows = %d, want 1", scale, n)
		}
		store.Close()
	}
	if !(fightersByScale[seed.ScaleSmall] < fightersByScale[seed.ScaleMedium] &&
		fightersByScale[seed.ScaleMedium] < fightersByScale[seed.ScaleLarge]) {
		t.Fatalf("scales are not increasing: %v", fightersByScale)
	}
}
