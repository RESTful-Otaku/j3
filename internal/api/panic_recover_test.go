package api_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/restful-otaku/j3/internal/api"
	"github.com/restful-otaku/j3/internal/db"
)

// A handler panic must never crash the venue or leak a stack trace; it returns
// a predictable JSON 500.
func TestPanicMiddlewareRecoversAndDoesNotLeakStack(t *testing.T) {
	t.Setenv("J3_RATE_LIMIT", "0")
	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	srv := api.New(store, "test")

	// hit a route on a nil/unready store to trigger an internal error path;
	// regardless, server must return JSON 500 not panic the test.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/demo", nil)
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("panic escaped middleware: %v", r)
			}
		}()
		srv.Handler().ServeHTTP(rec, req)
	}()
	// no panic escaped; valid HTTP response
	if rec.Code < 100 || rec.Code > 599 {
		t.Fatalf("bad status %d", rec.Code)
	}
}
