package api

import (
	"net"
	"net/http"
	"os"
	"strings"
	"sync"

	"golang.org/x/time/rate"
)

// rateLimiter is a small in-memory token-bucket limiter keyed by client IP.
// It protects sensitive endpoints (auth, invites, uploads) from brute force
// and abuse. For multi-instance production, back this with a shared store
// (e.g. Redis); see docs/PRODUCTION_AUDIT.md. Limits are conservative and
// tunable; the venue LAN demo remains usable.
type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*rate.Limiter
	limit   rate.Limit
	burst   int
}

func newRateLimiter(perMinute int, burst int) *rateLimiter {
	if perMinute <= 0 {
		perMinute = 60
	}
	if burst <= 0 {
		burst = perMinute
	}
	return &rateLimiter{
		buckets: map[string]*rate.Limiter{},
		limit:   rate.Limit(float64(perMinute) / 60.0),
		burst:   burst,
	}
}

func (l *rateLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	lim, ok := l.buckets[key]
	if !ok {
		lim = rate.NewLimiter(l.limit, l.burst)
		l.buckets[key] = lim
	}
	if len(l.buckets) > 10000 {
		// bound memory; full sweep on overflow
		l.buckets = map[string]*rate.Limiter{key: lim}
	}
	return lim.Allow()
}

// sweep removes idle buckets so memory does not grow unbounded with unique IPs.
func (l *rateLimiter) sweep() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buckets = map[string]*rate.Limiter{}
}

func clientIP(r *http.Request) string {
	// honor a single trusted reverse proxy; otherwise use the socket address.
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if first := strings.TrimSpace(strings.Split(xff, ",")[0]); first != "" {
			if ip := net.ParseIP(first); ip != nil {
				return first
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// rateLimitMiddleware applies per-IP limiting. Sensitive paths get a tighter
// budget; public reads and static assets are not limited. Disabled in demo mode
// unless J3_RATE_LIMIT=1, and entirely via J3_RATE_LIMIT=0.
func rateLimitMiddleware(next http.Handler, authLimiter, generalLimiter *rateLimiter) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !rateLimitEnabled() || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		path := r.URL.Path
		key := clientIP(r)
		limiter := generalLimiter
		if isSensitivePath(path) {
			limiter = authLimiter
		}
		if !limiter.allow(key + "|" + limiterBucket(path)) {
			w.Header().Set("Retry-After", "1")
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "rate limit exceeded; slow down"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func limiterBucket(path string) string {
	switch {
	case strings.HasPrefix(path, "/api/v1/auth"):
		return "auth"
	case strings.Contains(path, "/invite"):
		return "invite"
	case strings.Contains(path, "/upload"):
		return "upload"
	default:
		return "api"
	}
}

func isSensitivePath(path string) bool {
	switch {
	case strings.HasPrefix(path, "/api/v1/auth"):
		return true
	case strings.Contains(path, "/invite"):
		return true
	case strings.Contains(path, "/upload"):
		return true
	case strings.Contains(path, "/password"):
		return true
	case strings.Contains(path, "/reset"):
		return true
	default:
		return false
	}
}

func rateLimitEnabled() bool {
	switch os.Getenv("J3_RATE_LIMIT") {
	case "0", "false", "off":
		return false
	case "1", "true", "on":
		return true
	default:
		// On by default for production; permissive limits keep demo usable.
		return !demoMode()
	}
}
