// Package integrity holds abuse-resistance controls (§10): write rate limits. Anomaly
// signals are computed in SQL (db/queries/integrity.sql) for moderators to review;
// cross-profile validation is a later phase (V3).
//
// Controls throttle and queue for review; they never sanction irreversibly (§10.5).
package integrity

import (
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Limiter is an in-memory token bucket per key. Single-process only: move to
// PostgreSQL or Redis when the API scales horizontally.
type Limiter struct {
	rate  float64 // tokens per second
	burst float64
	mu    sync.Mutex
	b     map[string]*bucket
}

type bucket struct {
	tokens float64
	last   time.Time
}

func NewLimiter(perMinute, burst int) *Limiter {
	l := &Limiter{rate: float64(perMinute) / 60, burst: float64(burst), b: map[string]*bucket{}}
	go l.gc()
	return l
}

// Allow consumes one token for key and reports whether the action may proceed,
// plus the suggested retry delay when it may not.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	bk, ok := l.b[key]
	if !ok {
		bk = &bucket{tokens: l.burst, last: now}
		l.b[key] = bk
	}
	bk.tokens = min(l.burst, bk.tokens+now.Sub(bk.last).Seconds()*l.rate)
	bk.last = now
	if bk.tokens >= 1 {
		bk.tokens--
		return true, 0
	}
	return false, time.Duration((1 - bk.tokens) / l.rate * float64(time.Second))
}

func (l *Limiter) gc() {
	for range time.Tick(10 * time.Minute) {
		l.mu.Lock()
		for k, b := range l.b {
			if time.Since(b.last) > time.Hour {
				delete(l.b, k)
			}
		}
		l.mu.Unlock()
	}
}

// Middleware rate-limits mutating requests by the key returned from keyFn.
func (l *Limiter) Middleware(keyFn func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
				next.ServeHTTP(w, r)
				return
			}
			if ok, wait := l.Allow(keyFn(r)); !ok {
				w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"code":"rate_limited","message":"too many write requests; slow down"}`))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
