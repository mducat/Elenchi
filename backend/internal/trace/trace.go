// Package trace propagates W3C Trace Context (traceparent) through the API, the job
// queue and the worker, so one user action can be followed across processes in the
// logs, the domain events (correlation_id) and the jobs table (§12.9). It records ids
// only; spans can be exported later by putting an OpenTelemetry collector in front.
package trace

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"regexp"
)

// Header is the W3C Trace Context header.
const Header = "traceparent"

type ctxKey struct{}

// IDs identify the current trace and this process's span within it.
type IDs struct {
	TraceID string // 32 hex
	SpanID  string // 16 hex
	Parent  string // caller's span, if any
}

var parentRe = regexp.MustCompile(`^00-([0-9a-f]{32})-([0-9a-f]{16})-[0-9a-f]{2}$`)

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// New starts a trace, continuing the caller's when traceparent is valid.
func New(traceparent string) IDs {
	if m := parentRe.FindStringSubmatch(traceparent); m != nil && m[1] != "00000000000000000000000000000000" {
		return IDs{TraceID: m[1], SpanID: randomHex(8), Parent: m[2]}
	}
	return IDs{TraceID: randomHex(16), SpanID: randomHex(8)}
}

// Traceparent renders the header value for this span.
func (i IDs) Traceparent() string { return "00-" + i.TraceID + "-" + i.SpanID + "-01" }

func With(ctx context.Context, ids IDs) context.Context { return context.WithValue(ctx, ctxKey{}, ids) }

// Continue resumes a trace id stored with a job: a new span in the same trace.
func Continue(ctx context.Context, traceID string) context.Context {
	if len(traceID) != 32 {
		return With(ctx, New(""))
	}
	return With(ctx, IDs{TraceID: traceID, SpanID: randomHex(8)})
}

func From(ctx context.Context) IDs {
	ids, _ := ctx.Value(ctxKey{}).(IDs)
	return ids
}

// TraceID of ctx, or "".
func TraceID(ctx context.Context) string { return From(ctx).TraceID }

// Middleware accepts the caller's traceparent (or starts a trace), stores it in the
// request context and returns it, so clients can quote it when reporting a problem.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ids := New(r.Header.Get(Header))
		w.Header().Set(Header, ids.Traceparent())
		next.ServeHTTP(w, r.WithContext(With(r.Context(), ids)))
	})
}
