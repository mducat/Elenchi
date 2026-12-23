package extraction

import (
	"context"
	"sync/atomic"
)

// Usage counts the tokens a provider reports for the calls made with a context, so the
// pipeline can record model cost per job without changing the Provider interface.
type Usage struct {
	InputTokens  atomic.Int64
	OutputTokens atomic.Int64
	Calls        atomic.Int64
}

type usageKey struct{}

// WithUsage returns a context whose provider calls add their token counts to u.
func WithUsage(ctx context.Context, u *Usage) context.Context {
	return context.WithValue(ctx, usageKey{}, u)
}

// recordUsage is called by providers after each completed call.
func recordUsage(ctx context.Context, in, out int64) {
	if u, ok := ctx.Value(usageKey{}).(*Usage); ok && u != nil {
		u.InputTokens.Add(in)
		u.OutputTokens.Add(out)
		u.Calls.Add(1)
	}
}
