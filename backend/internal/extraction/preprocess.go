package extraction

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Request is a preprocessed post.
type Request struct {
	Text     string
	Language string
	Answered string // the claim it answers, if one is known
}

// MaxInputRunes is the preprocessing length limit (§6.1 step 1).
const MaxInputRunes = 20000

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
