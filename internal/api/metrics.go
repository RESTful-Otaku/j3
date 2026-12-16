package api

import (
	"fmt"
	"net/http"
	"sync/atomic"
	"time"
)

// metrics holds lightweight Prometheus-style counters. No external deps.
type metrics struct {
	requests   atomic.Uint64
	status2xx  atomic.Uint64
	status4xx  atomic.Uint64
	status5xx  atomic.Uint64
	panics     atomic.Uint64
	inFlight   atomic.Int64
	totalNanos atomic.Uint64
	started    time.Time
}

var serverMetrics = &metrics{started: time.Now()}

func (m *metrics) observe(status int, dur time.Duration) {
	m.requests.Add(1)
	m.totalNanos.Add(uint64(dur.Nanoseconds()))
	switch {
	case status >= 500:
		m.status5xx.Add(1)
	case status >= 400:
		m.status4xx.Add(1)
	default:
		m.status2xx.Add(1)
	}
}

func (m *metrics) writePrometheus(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	total := m.requests.Load()
	var avgMs float64
	if total > 0 {
		avgMs = float64(m.totalNanos.Load()) / float64(total) / 1e6
	}
	fmt.Fprintf(w, "# HELP j3_http_requests_total Total HTTP requests.\n# TYPE j3_http_requests_total counter\nj3_http_requests_total %d\n", total)
	fmt.Fprintf(w, "# HELP j3_http_responses_total HTTP responses by class.\n# TYPE j3_http_responses_total counter\nj3_http_responses_total{class=\"2xx\"} %d\nj3_http_responses_total{class=\"4xx\"} %d\nj3_http_responses_total{class=\"5xx\"} %d\n",
		m.status2xx.Load(), m.status4xx.Load(), m.status5xx.Load())
	fmt.Fprintf(w, "# HELP j3_http_request_duration_ms_avg Average request duration ms.\n# TYPE j3_http_request_duration_ms_avg gauge\nj3_http_request_duration_ms_avg %.3f\n", avgMs)
	fmt.Fprintf(w, "# HELP j3_http_in_flight In-flight requests.\n# TYPE j3_http_in_flight gauge\nj3_http_in_flight %d\n", m.inFlight.Load())
	fmt.Fprintf(w, "# HELP j3_panics_total Recovered panics.\n# TYPE j3_panics_total counter\nj3_panics_total %d\n", m.panics.Load())
	fmt.Fprintf(w, "# HELP j3_uptime_seconds Uptime seconds.\n# TYPE j3_uptime_seconds gauge\nj3_uptime_seconds %.0f\n", time.Since(m.started).Seconds())
}

// statusRecorder captures the response status code.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) { r.status = code; r.ResponseWriter.WriteHeader(code) }
func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

// Flush preserves http.Flusher for SSE streaming endpoints.
func (r *statusRecorder) Flush() {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (s *Server) metricsHandler(w http.ResponseWriter, _ *http.Request) {
	serverMetrics.writePrometheus(w)
}
