package api_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIdempotencyKeyDeduplicatesReplay(t *testing.T) {
	srv := seededAuthServer(t) // rate limit off
	h := srv.Handler()
	token := sessionToken(t, srv, "u-runner", "tournament_runner")
	key := "ow-test-123"

	do := func(auth bool) int {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/fights/fight-03/start", strings.NewReader(`{"seconds":30,"round":1}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		if auth {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	// A rejected request must not consume the key. Otherwise an offline-outbox
	// replay that hits an expired session would be answered as a duplicate on
	// retry after re-login and the write would be silently lost.
	if code := do(false); code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated request = %d, want 401", code)
	}
	if code := do(true); code != http.StatusOK {
		t.Fatalf("first authenticated request = %d, want 200", code)
	}
	if code := do(true); code != http.StatusConflict {
		t.Fatalf("replay = %d, want 409", code)
	}
}
