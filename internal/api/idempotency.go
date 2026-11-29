package api

import (
	"net/http"
	"strings"

	"github.com/restful-otaku/j3/internal/auth"
)

// idempotencyMiddleware de-duplicates replayed writes carrying an
// `Idempotency-Key` header (e.g. offline outbox replay). A key already recorded
// short-circuits with 409 + {idempotent:true} instead of re-executing.
// Only non-GET/HEAD with a key are considered. Successful keys are recorded.
func (s *Server) idempotencyMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
		method := r.Method
		if key == "" || method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		// already seen?
		var existing int
		err := s.Store.QueryRowContext(r.Context(), `SELECT 1 FROM idempotency_keys WHERE key = ?`, key).Scan(&existing)
		if err == nil {
			writeJSON(w, http.StatusConflict, map[string]any{"ok": true, "idempotent": true, "duplicate": true})
			return
		}

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		// record only if not a server error (client errors still dedupe replays)
		if rec.status < 500 {
			userID := ""
			if id, ok := identityFrom(r); ok {
				userID = id
			}
			_, _ = s.Store.ExecContext(r.Context(),
				`INSERT OR IGNORE INTO idempotency_keys (key, user_id, method, path) VALUES (?, ?, ?, ?)`,
				key, userID, method, r.URL.Path)
		}
	})
}

func identityFrom(r *http.Request) (string, bool) {
	if id, ok := auth.FromContext(r.Context()); ok {
		return id.UserID, true
	}
	return "", false
}
