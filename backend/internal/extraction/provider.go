package extraction

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Request is the minimum content sent to a provider (§3.3: "LLM receives only the
// minimum content required under consent and privacy settings").
type Request struct {
	Text     string
	Language string
}

// Provider produces raw JSON conforming (hopefully) to extraction-output.json.
// Output is always re-validated by ParseAndValidate; providers are not trusted.
type Provider interface {
	Name() string
	ModelID() string
	Extract(ctx context.Context, req Request) ([]byte, error)
}

// ErrPermanent marks provider errors that must not be retried (e.g. auth failure).
var ErrPermanent = errors.New("extraction: permanent provider error")

// Limited bounds concurrent calls to a provider (§3.3 bounded worker pool).
type Limited struct {
	Provider
	sem chan struct{}
}

func NewLimited(p Provider, n int) *Limited {
	if n < 1 {
		n = 1
	}
	return &Limited{Provider: p, sem: make(chan struct{}, n)}
}

func (l *Limited) Extract(ctx context.Context, req Request) ([]byte, error) {
	select {
	case l.sem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-l.sem }()
	return l.Provider.Extract(ctx, req)
}

// MaxInputRunes is the preprocessing length limit (§6.1 step 1).
const MaxInputRunes = 8000

var (
	emailRe = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	phoneRe = regexp.MustCompile(`\+?\d[\d \-().]{8,}\d`)
)

// Preprocess applies safe preprocessing. Redaction replaces characters one-for-one
// with '•' so code-point offsets into the original text remain valid.
func Preprocess(text string, redact bool) (string, []string, error) {
	var warnings []string
	if !utf8.ValidString(text) {
		return "", nil, errors.New("text is not valid UTF-8")
	}
	if utf8.RuneCountInString(text) > MaxInputRunes {
		return "", nil, errors.New("text exceeds extraction length limit")
	}
	if redact {
		mask := func(s string) string { return strings.Repeat("•", utf8.RuneCountInString(s)) }
		red := emailRe.ReplaceAllStringFunc(text, mask)
		red = phoneRe.ReplaceAllStringFunc(red, mask)
		if red != text {
			warnings = append(warnings, "contact details were masked before extraction")
		}
		text = red
	}
	return text, warnings, nil
}
