package rules_test

import (
	"fmt"
	"testing"

	"github.com/restful-otaku/j3/internal/rules"
)

func TestSeedEntrantsSpreadsClubs(t *testing.T) {
	input := make([]rules.Entrant, 12)
	for i := range input {
		input[i] = rules.Entrant{ID: fmt.Sprintf("f%02d", i), ClubID: fmt.Sprintf("club-%d", i%3), Seed: 12 - i}
	}
	ordered := rules.SeedEntrants(input, true)
	seen := map[string]bool{}
	for _, entrant := range ordered {
		if seen[entrant.ID] {
			t.Fatal("duplicate entrant")
		}
		seen[entrant.ID] = true
	}
	if len(seen) != len(input) {
		t.Fatal("lost entrants")
	}
	// Top three should come from three different clubs where possible.
	clubs := map[string]bool{}
	for _, entrant := range ordered[:3] {
		clubs[entrant.ClubID] = true
	}
	if len(clubs) < 3 {
		t.Fatalf("clubs clustered at the top: %v", clubs)
	}
}

func TestWithByes(t *testing.T) {
	// Three entrants: the top seed gets the bye, 2 v 3 play.
	got := rules.WithByes([]string{"a", "b", "c"})
	want := []string{"a", "BYE", "b", "c"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("WithByes(3) = %v, want %v", got, want)
		}
	}
	if got := rules.WithByes(nil); len(got) != 0 {
		t.Fatalf("empty input: %v", got)
	}
}

func TestWithByesSeedsSeparate(t *testing.T) {
	// Eight entrants fill the bracket exactly: 1 v 8, 4 v 5, 2 v 7, 3 v 6.
	ids := []string{"s1", "s2", "s3", "s4", "s5", "s6", "s7", "s8"}
	got := rules.WithByes(ids)
	want := []string{"s1", "s8", "s4", "s5", "s2", "s7", "s3", "s6"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("WithByes(8) = %v, want %v", got, want)
		}
	}
	// Five entrants: seeds 1-3 get byes and 4 v 5 is the only real match.
	five := rules.WithByes(ids[:5])
	byes, matches := 0, 0
	for i := 0; i+1 < len(five); i += 2 {
		if five[i] == "BYE" || five[i+1] == "BYE" {
			byes++
		} else {
			matches++
		}
	}
	if byes != 3 || matches != 1 {
		t.Fatalf("WithByes(5) = %v: byes=%d matches=%d, want 3 byes and 1 match", five, byes, matches)
	}
	if five[0] != "s1" || five[4] != "s2" || five[6] != "s3" {
		t.Fatalf("top seeds not protected: %v", five)
	}
}

func TestTieBreakChain(t *testing.T) {
	a := rules.TieBreakStats{Wins: 2, Submissions: 0, PointsScored: 9, PointsConceded: 6}
	b := rules.TieBreakStats{Wins: 2, Submissions: 1, PointsScored: 7, PointsConceded: 4}
	if got := rules.TieBreak(a, b, []string{"wins", "submissions"}); got != 1 {
		t.Fatalf("submissions should decide: %d", got)
	}
	if got := rules.TieBreak(a, b, []string{"wins", "points_scored"}); got != -1 {
		t.Fatalf("points should decide: %d", got)
	}
	if got := rules.TieBreak(a, a, nil); got != 0 {
		t.Fatalf("identical athletes should tie: %d", got)
	}
}

func FuzzWithByes(f *testing.F) {
	f.Add(uint8(1), uint8(3))
	f.Add(uint8(5), uint8(0))
	f.Add(uint8(9), uint8(7))
	f.Fuzz(func(t *testing.T, count uint8, salt uint8) {
		n := int(count%40) + 1
		ids := make([]string, n)
		for i := range ids {
			ids[i] = fmt.Sprintf("f%02d-%d", i, salt)
		}
		field := rules.WithByes(ids)
		if len(field)&(len(field)-1) != 0 {
			t.Fatalf("field size %d is not a power of two", len(field))
		}
		seen := map[string]bool{}
		for _, id := range field {
			if id == "BYE" {
				continue
			}
			if seen[id] {
				t.Fatalf("duplicate entrant %q", id)
			}
			seen[id] = true
		}
		if len(seen) != n {
			t.Fatalf("lost entrants: %d of %d", len(seen), n)
		}
		if len(ids) > 2 {
			// The two top seeds must never meet in round one.
			for i := 0; i+1 < len(field); i += 2 {
				if field[i] == ids[0] && field[i+1] == ids[1] || field[i] == ids[1] && field[i+1] == ids[0] {
					t.Fatalf("top two seeds paired in round one: %v", field)
				}
			}
		}
	})
}

func FuzzTieBreak(f *testing.F) {
	f.Add(uint8(2), uint8(1), uint8(9), uint8(6), uint8(1), uint8(0))
	f.Add(uint8(0), uint8(3), uint8(0), uint8(4), uint8(0), uint8(0))
	f.Fuzz(func(t *testing.T, aw, bw, ap, bp, as, bs uint8) {
		a := rules.TieBreakStats{Wins: int(aw % 5), PointsScored: int(ap % 30), Submissions: int(as % 5), PointsConceded: int(bp % 30)}
		b := rules.TieBreakStats{Wins: int(bw % 5), PointsScored: int(bp % 30), Submissions: int(bs % 5), PointsConceded: int(ap % 30)}
		ab := rules.TieBreak(a, b, nil)
		ba := rules.TieBreak(b, a, nil)
		if ab != -ba {
			t.Fatalf("tie-break is not antisymmetric: %d vs %d", ab, ba)
		}
		if ab == 0 && (a.Wins != b.Wins || a.Submissions != b.Submissions || a.PointsScored != b.PointsScored || a.PointsConceded != b.PointsConceded) {
			t.Fatalf("distinct records compared equal: %+v %+v", a, b)
		}
	})
}
