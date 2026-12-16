package api

import (
	"net/http"
	"strings"

	"github.com/restful-otaku/j3/internal/auth"
)

// idempotencyMiddleware de-duplicates replayed writes carrying an
// `Idempotency-Key` header (offline outbox replay). The key is reserved
// atomically *before* the handler runs, so two concurrent replays cannot both
// execute the write. A rejected write (4xx) releases the key so a corrected
// retry can run; a successful one keeps it forever.
func (s *Server) idempotencyMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
		if key == "" || r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		userID := ""
		if identity, ok := auth.FromContext(r.Context()); ok {
			userID = identity.UserID
		}
		reserved, err := s.Store.ExecContext(r.Context(),
			`INSERT OR IGNORE INTO idempotency_keys (key, user_id, method, path) VALUES (?, ?, ?, ?)`,
			key, userID, r.Method, r.URL.Path)
		if err != nil {
			writeError(w, err)
			return
		}
		if n, _ := reserved.RowsAffected(); n == 0 {
			writeJSON(w, http.StatusConflict, map[string]any{"ok": true, "idempotent": true, "duplicate": true})
			return
		}
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if rec.status >= 400 && rec.status < 500 {
			_, _ = s.Store.ExecContext(r.Context(), `DELETE FROM idempotency_keys WHERE key = ?`, key)
		}
	})
}

func identityFrom(r *http.Request) (string, bool) {
	if id, ok := auth.FromContext(r.Context()); ok {
		return id.UserID, true
	}
	return "", false
}
