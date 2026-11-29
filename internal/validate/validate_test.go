package validate

import "testing"

func TestCleanString(t *testing.T) {
	if got := CleanString("  hi\x00 there \n", 100); got != "hi there" {
		t.Fatalf("got %q", got)
	}
	if got := CleanString(string([]byte{0xff, 0xfe})+"x", 100); got != "x" {
		t.Fatalf("invalid utf8 not stripped: %q", got)
	}
	if got := CleanString("aaaaa", 3); got != "aaa" {
		t.Fatalf("length cap failed: %q", got)
	}
}

func TestEmail(t *testing.T) {
	if !ValidEmail("A@B.co") {
		t.Fatal("valid email rejected")
	}
	for _, bad := range []string{"", "a", "a@", "@b", "a@b", "a b@c.d", "a@b.c d", "a..b@c.d"} {
		if ValidEmail(bad) {
			t.Fatalf("invalid email accepted: %q", bad)
		}
	}
	if Email("  A@B.CO ") != "a@b.co" {
		t.Fatalf("canonicalize failed")
	}
}

func TestClamp(t *testing.T) {
	if ClampInt(99, 0, 10) != 10 || ClampInt(-1, 0, 10) != 0 {
		t.Fatal("clamp int")
	}
	if ClampFloat(1e9, 0, 1) != 1 {
		t.Fatal("clamp float")
	}
}

func TestSafeSlug(t *testing.T) {
	if SafeSlug("Hello World!") != "helloworld" {
		t.Fatalf("got %q", SafeSlug("Hello World!"))
	}
}
