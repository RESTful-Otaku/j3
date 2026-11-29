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
	body := `{"seconds":30,"round":1}`
	key := "ow-test-123"

	do := func() int {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/fights/none/clock/start", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	first := do()
	second := do()
	// key recorded when first wasn't a server error; replay must dedupe to 409
	if first < 500 && second != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate key, first=%d second=%d", first, second)
	}
}
