package metrics

import (
	"crypto/subtle"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// HTTP instruments the API: requests by route template (never raw paths, which carry
// ids), method and status class, and their latency.
type HTTP struct {
	requests *Counter
	duration *Histogram
	inFlight *Gauge
	n        int64
}

func NewHTTP(r *Registry) *HTTP {
	return &HTTP{
		requests: r.NewCounter("elenchi_http_requests_total", "HTTP requests by route, method and status code.", "route", "method", "code"),
		duration: r.NewHistogram("elenchi_http_request_duration_seconds", "HTTP request latency by route.", DefaultBuckets, "route", "method"),
		inFlight: r.NewGauge("elenchi_http_requests_in_flight", "Requests being served (event streams included)."),
	}
}

func (h *HTTP) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		h.inFlight.f.mu.Lock()
		h.n++
		h.inFlight.f.get(nil).value = float64(h.n)
		h.inFlight.f.mu.Unlock()
		defer func() {
			h.inFlight.f.mu.Lock()
			h.n--
			h.inFlight.f.get(nil).value = float64(h.n)
			h.inFlight.f.mu.Unlock()
			route := "unmatched"
			if rc := chi.RouteContext(r.Context()); rc != nil && rc.RoutePattern() != "" {
				route = rc.RoutePattern()
			}
			code := ww.Status()
			if code == 0 {
				code = http.StatusOK
			}
			h.requests.Inc(route, r.Method, strconv.Itoa(code))
			h.duration.Observe(time.Since(start).Seconds(), route, r.Method)
		}()
		next.ServeHTTP(ww, r)
	})
}

// Handler serves the registry. With a token, scrapers must send "Authorization: Bearer <token>".
func Handler(r *Registry, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if token != "" {
			got := req.Header.Get("Authorization")
			if subtle.ConstantTimeCompare([]byte(got), []byte("Bearer "+token)) != 1 {
				w.Header().Set("WWW-Authenticate", `Bearer realm="metrics"`)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		r.Write(w)
	})
}
