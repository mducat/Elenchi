// Package i18n picks the language of server-written text (the debate overview,
// scheme names and catalog critical questions) from the Accept-Language header.
// Debate content itself is never translated: statements are quoted as written.
package i18n

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

const (
	EN = "en"
	FR = "fr"
	ES = "es"
	DE = "de"
	IT = "it"
	PT = "pt"
)

// Supported lists the languages the server writes, default first.
var Supported = []string{EN, FR, ES, DE, IT, PT}

// Words is one text in several languages.
type Words map[string]string

// In gives the text in a language, or in English when it is not translated there.
func (w Words) In(lang string) string {
	if s, ok := w[lang]; ok {
		return s
	}
	return w[EN]
}

// For gives the text in the language of the request.
func (w Words) For(ctx context.Context) string { return w.In(FromContext(ctx)) }

type ctxKey struct{}

// Parse returns the best supported language for an Accept-Language value
// (RFC 9110 §12.5.4: weighted list, "fr-BE" matches "fr"), or EN.
func Parse(header string) string {
	type cand struct {
		tag string
		q   float64
	}
	var cs []cand
	for _, part := range strings.Split(header, ",") {
		fields := strings.Split(strings.TrimSpace(part), ";")
		tag := strings.ToLower(strings.TrimSpace(fields[0]))
		if tag == "" {
			continue
		}
		q := 1.0
		for _, p := range fields[1:] {
			p = strings.TrimSpace(p)
			if v, ok := strings.CutPrefix(p, "q="); ok {
				if f, err := strconv.ParseFloat(v, 64); err == nil {
					q = f
				}
			}
		}
		if q > 0 {
			cs = append(cs, cand{tag, q})
		}
	}
	sort.SliceStable(cs, func(i, j int) bool { return cs[i].q > cs[j].q })
	for _, c := range cs {
		base, _, _ := strings.Cut(c.tag, "-")
		for _, s := range Supported {
			if base == s {
				return s
			}
		}
	}
	return EN
}

// WithLang stores the language in the context.
func WithLang(ctx context.Context, lang string) context.Context {
	return context.WithValue(ctx, ctxKey{}, lang)
}

// FromContext returns the request language (EN when unset).
func FromContext(ctx context.Context) string {
	if l, ok := ctx.Value(ctxKey{}).(string); ok && l != "" {
		return l
	}
	return EN
}

// Middleware resolves Accept-Language once per request.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Accept-Language")
		next.ServeHTTP(w, r.WithContext(WithLang(r.Context(), Parse(r.Header.Get("Accept-Language")))))
	})
}
