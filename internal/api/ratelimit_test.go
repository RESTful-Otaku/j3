package api_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/restful-otaku/j3/internal/api"
)

func TestRateLimitReturns429OnSensitivePath(t *testing.T) {
	t.Setenv("J3_RATE_LIMIT", "1")
	t.Setenv("J3_RATE_LIMIT_AUTH_PER_MIN", "1")
	t.Setenv("J3_RATE_LIMIT_AUTH_BURST", "1")

	srv := seededAuthServerNoRL(t)
	h := srv.Handler()

	// first allowed, subsequent blocked within the window on a sensitive path
	codes := []int{}
	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
		req.RemoteAddr = "1.2.3.4:1234"
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		codes = append(codes, rec.Code)
	}
	if codes[0] == http.StatusTooManyRequests {
		t.Fatalf("first request should not be rate limited: %v", codes)
	}
	if codes[2] != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after burst, got %v", codes)
	}
}

func TestRateLimitDisabled(t *testing.T) {
	t.Setenv("J3_RATE_LIMIT", "0")
	srv := seededAuthServerNoRL(t)
	h := srv.Handler()
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/demo", nil)
		req.RemoteAddr = "9.9.9.9:1"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			t.Fatalf("rate limiting should be disabled, got 429 on %d", i)
		}
	}
}

func seededAuthServerNoRL(t *testing.T) *api.Server {
	t.Helper()
	// controls J3_RATE_LIMIT itself; builds a real seeded server without
	// forcing rate limiting off like seededAuthServer does.
	srv := seededAuthServer(t)
	t.Setenv("J3_RATE_LIMIT", "1")
	return srv
}
